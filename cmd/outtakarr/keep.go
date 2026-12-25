package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/store"
)

// A backup is a small archive: the database, the key that opens the passwords in it, and how to run.
var kept = []string{store.File, "secret.key", "run.json"}

// used: there are settings here.
func (h *home) used() bool { return exists(h.at(store.File)) || exists(h.at(store.OldFile)) }

func (h *home) backup(to string) error {
	db, err := store.Open(h.dir)
	if err != nil {
		return err
	}
	defer db.Close()
	tmp, err := os.MkdirTemp(h.dir, "backup-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := db.Copy(filepath.Join(tmp, store.File)); err != nil {
		return err
	}
	for _, n := range kept[1:] {
		if b, err := os.ReadFile(h.at(n)); err == nil {
			os.WriteFile(filepath.Join(tmp, n), b, 0o600)
		}
	}
	f, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	z := gzip.NewWriter(f)
	t := tar.NewWriter(z)
	for _, n := range kept {
		b, err := os.ReadFile(filepath.Join(tmp, n))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			err = t.WriteHeader(&tar.Header{Name: n, Mode: 0o600, Size: int64(len(b)), ModTime: time.Now()})
		}
		if err == nil {
			_, err = t.Write(b)
		}
		if err != nil {
			f.Close()
			os.Remove(to)
			return err
		}
	}
	return errors.Join(t.Close(), z.Close(), f.Sync(), f.Close())
}

func backup(args []string) error {
	h, rest, err := flags("backup", args)
	if err != nil {
		return err
	}
	if !h.used() {
		return errors.New("there is nothing to back up yet")
	}
	to := "outtakarr-backup-" + time.Now().Format("2006-01-02-150405") + ".tar.gz"
	if len(rest) > 0 {
		to = rest[0]
	}
	err = h.backup(to)
	if home, no := os.UserHomeDir(); errors.Is(err, os.ErrPermission) && len(rest) == 0 && no == nil { // started somewhere that is not ours to write
		to = filepath.Join(home, to)
		err = h.backup(to)
	}
	if err != nil {
		return err
	}
	fmt.Printf("Saved to %s\nIt can open the passwords you gave Outtakarr, so keep it somewhere private.\nIt holds settings and history, not your media.\n", to)
	return nil
}

func restore(args []string) error {
	h, rest, err := flags("restore", args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return errors.New("which one? Use: outtakarr restore FILE")
	}
	f, err := os.Open(rest[0])
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return errors.New("that is not a Outtakarr backup")
	}
	if err := os.MkdirAll(filepath.Dir(h.dir), 0o755); err != nil {
		return err
	}
	fresh, err := os.MkdirTemp(filepath.Dir(h.dir), "outtakarr-restore-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	for t := tar.NewReader(z); ; {
		x, err := t.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.New("that backup is damaged")
		}
		for _, n := range kept { // only these three names, whatever else the file says
			if (x.Name == n || n == store.File && x.Name == store.OldFile) && x.Typeflag == tar.TypeReg {
				o, err := os.OpenFile(filepath.Join(fresh, n), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
				if err != nil {
					return err
				}
				if _, err := io.Copy(o, t); err != nil {
					return errors.New("that backup is damaged")
				}
				o.Close()
			}
		}
	}
	if !exists(filepath.Join(fresh, store.File)) || !exists(filepath.Join(fresh, "secret.key")) {
		return errors.New("that is not a Outtakarr backup")
	}
	db, err := store.Open(fresh) // it has to open, and be one this version understands, before anything is replaced
	if err != nil {
		return err
	}
	if _, err := core.NewEngine(db); err != nil {
		return err
	}
	db.Close()
	was := h.pid() != 0
	h.unstay()
	if err := h.halt(); err != nil {
		return err
	}
	if exists(h.dir) {
		old := h.dir + ".before-" + time.Now().Format("20060102-150405")
		if err := os.Rename(h.dir, old); err != nil {
			return err
		}
		os.Rename(filepath.Join(old, "covers"), filepath.Join(fresh, "covers"))
		fmt.Println("What was there before is kept in", old)
	}
	if err := os.Rename(fresh, h.dir); err != nil {
		return err
	}
	fmt.Println("The backup is back in place.")
	if was {
		return start([]string{"--data", h.dir})
	}
	return nil
}

const releases = "https://github.com/ispacecase/outtakarr/releases/latest/download"

func from() string {
	if s := env("FROM"); s != "" {
		return strings.TrimRight(s, "/")
	}
	return releases
}

func fetch(url string, most int64) ([]byte, error) {
	ctx, end := context.WithTimeout(context.Background(), 10*time.Minute)
	defer end()
	r, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	a, err := http.DefaultClient.Do(r)
	if err != nil {
		return nil, err
	}
	defer a.Body.Close()
	if a.StatusCode != 200 {
		return nil, fmt.Errorf("%s answered with error %d", r.URL.Host, a.StatusCode)
	}
	return io.ReadAll(io.LimitReader(a.Body, most))
}

func update(args []string) error {
	h, _, err := flags("update", args)
	if err != nil {
		return err
	}
	me, err := os.Executable()
	if err != nil {
		return err
	}
	name := "outtakarr-linux-" + runtime.GOARCH + ".gz"
	sums, err := fetch(from()+"/SHA256SUMS", 1<<20)
	if err != nil {
		return err
	}
	z, err := fetch(from()+"/"+name, 200<<20)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(z)
	if !strings.Contains(string(sums), hex.EncodeToString(sum[:])+"  "+name) {
		return errors.New("the download does not match its checksum, so it was thrown away")
	}
	r, err := gzip.NewReader(strings.NewReader(string(z)))
	if err != nil {
		return err
	}
	next := me + ".new"
	f, err := os.OpenFile(next, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return fmt.Errorf("the program's own folder cannot be written: %w", err)
	}
	_, err = io.Copy(f, r)
	if err = errors.Join(err, f.Close()); err != nil {
		os.Remove(next)
		return err
	}
	out, err := exec.Command(next, "version").Output()
	if err != nil {
		os.Remove(next)
		return errors.New("the new version does not run on this machine, so the old one stays")
	}
	v := strings.TrimSpace(string(out))
	v = v[strings.LastIndex(v, " ")+1:]
	if v == version {
		os.Remove(next)
		fmt.Println("This is already the newest version,", version+".")
		return nil
	}
	was, safe := h.pid() != 0, h.at("before-"+v+".tar.gz")
	if h.used() {
		os.Remove(safe)
		if err := h.backup(safe); err != nil {
			os.Remove(next)
			return fmt.Errorf("no backup could be made first, so nothing was changed: %w", err)
		}
	}
	old := me + ".old"
	os.Remove(old)
	if err := errors.Join(os.Link(me, old), os.Rename(next, me)); err != nil {
		return err
	}
	if was {
		if err := h.halt(); err != nil {
			return err
		}
		if b, err := exec.Command(me, "start", "--keep", "--data", h.dir).CombinedOutput(); err != nil {
			os.Rename(old, me)
			restore([]string{"--data", h.dir, safe})
			exec.Command(me, "start", "--data", h.dir).Run() // also puts back the line that keeps it running
			return fmt.Errorf("version %s did not start, so %s is back:\n%s", v, version, b)
		}
	}
	os.Remove(old)
	fmt.Printf("Updated from %s to %s. Your settings are the same.\n", version, v)
	return nil
}

func uninstall(args []string) error {
	h, _, err := flags("uninstall", args)
	if err != nil {
		return err
	}
	me, err := os.Executable()
	if err != nil {
		return err
	}
	waiting := map[string]int{}
	if h.used() {
		if db, err := store.Open(h.dir); err == nil {
			for _, b := range (&core.Engine{DB: db}).Bin() {
				if b.State == "here" && !b.Pin {
					waiting[filepath.Dir(b.Path)]++
				}
			}
			db.Close()
		}
	}
	if len(waiting) > 0 {
		n := 0
		for _, x := range waiting {
			n += x
		}
		fmt.Printf("Still in the recycle bin: %d. Without Outtakarr nothing puts that back or removes it.\nIt stays on the drive, in folders called .outtakarr-recycle or .reclaimarr-recycle.\n", n)
		if ask("Uninstall anyway? Type yes: ") != "yes" {
			fmt.Println("Nothing was changed.")
			return nil
		}
	}
	h.unstay()
	if err := h.halt(); err != nil {
		return err
	}
	h.shut(h.Doors, nil)
	if exists(h.dir) {
		if len(waiting) == 0 && ask("Remove your settings and history too? Type yes, or press Enter to keep them: ") == "yes" {
			if err := os.RemoveAll(h.dir); err != nil {
				return err
			}
			up := filepath.Dir(h.dir) // the copies a restore put aside hold the same passwords
			es, _ := os.ReadDir(up)
			var left error
			for _, e := range es {
				n, was := e.Name(), h.dir == share(name) && strings.HasPrefix(e.Name(), oldName+".before-")
				if was || strings.HasPrefix(n, filepath.Base(h.dir)+".before-") {
					left = errors.Join(left, os.RemoveAll(filepath.Join(up, n)))
				}
			}
			if left != nil {
				return fmt.Errorf("an older copy of your settings, with its passwords, could not be removed: %w", left)
			}
			if isLink(share(oldName)) && h.dir == share(name) {
				os.Remove(share(oldName))
			}
			fmt.Println("Settings and history are gone.")
		} else {
			fmt.Println("Your settings are still in", h.dir)
		}
	}
	os.Remove(me + ".old")
	if l := filepath.Join(filepath.Dir(me), oldName); isLink(l) {
		os.Remove(l)
	}
	if err := os.Remove(me); err != nil {
		return err
	}
	fmt.Println("Outtakarr is uninstalled. Your media was not touched.")
	return nil
}
