package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/ispacecase/outtakarr/internal/store"
)

// This app was called Reclaimarr until version 1.0.3. An install from then moves in here, the first time the new
// program runs and nothing else is using it: the program, its settings, and the line that keeps it running all get
// the new name. The old command and the old folder stay behind as signposts to the new ones, so that whatever still
// uses them goes on working, and so that an update can still be turned back if the new version does not start.

const name, oldName = "outtakarr", "reclaimarr"

// unproven is a note in the folder until the new version has really started once.
const unproven = "moved-in"

// quietly are the commands that change nothing and so do not set this off. The old program asks a new one for its
// version before it trusts it with anything.
var quietly = map[string]bool{"version": true, "--version": true, "help": true, "--help": true, "-h": true, "demo": true}

// called is the name to answer with: an old program that is about to update looks for its own.
func called() string {
	if strings.HasPrefix(filepath.Base(os.Args[0]), oldName) {
		return oldName
	}
	return name
}

func isLink(p string) bool { i, err := os.Lstat(p); return err == nil && i.Mode()&os.ModeSymlink != 0 }

func moveIn() error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	prog := me
	if filepath.Base(me) == oldName {
		prog = filepath.Join(filepath.Dir(me), name)
	}
	from, to := share(oldName), share(name)
	if trial := filepath.Join(to, unproven); exists(trial) && exists(from) && !isLink(from) {
		// the last update was turned back, so what it moved is out of date and the old folder is the real one again
		if err := os.Rename(to, to+".before-"+time.Now().Format("20060102-150405")); err != nil {
			return err
		}
	}
	folder := exists(from) && !isLink(from) && !exists(to)
	dirs := []string{to}
	if d := env("DATA"); d != "" {
		dirs = append(dirs, d)
	}
	for i, a := range os.Args {
		if a == "--data" && i+1 < len(os.Args) {
			dirs = append(dirs, os.Args[i+1])
		}
	}
	if folder {
		dirs[0] = from
	}
	busy := false
	for _, d := range dirs {
		if !exists(filepath.Join(d, store.OldFile)) {
			continue
		}
		h := &home{dir: d}
		k, err := h.lock()
		if errors.Is(err, errRunning) { // the old one is running; its turn comes when it stops
			busy = true
			continue
		} else if err != nil {
			return err
		}
		defer k.Close()
		if err := store.Rename(d); err != nil {
			return err
		}
	}
	if busy {
		return nil
	}
	if folder {
		os.WriteFile(filepath.Join(from, unproven), nil, 0o600)
		if err := os.Rename(from, to); err != nil {
			return err
		}
		if err := os.Symlink(name, from); err != nil {
			return err
		}
	}
	if prog != me && !exists(prog) {
		if err := os.Rename(me, prog); err != nil {
			prog = me // a folder that is not ours to change; it works under the old name too
		} else {
			os.Symlink(name, me)
		}
	}
	keepRunning(me, prog, from, to)
	if folder && !slices.Contains(os.Args, "--keep") && !slices.Contains(os.Args, "--quiet") {
		fmt.Println("Reclaimarr is now called Outtakarr. Your settings, history and recycle bin came along.\nFrom now on type “outtakarr”. The old command still works too.")
	}
	if prog != me && exists(prog) { // carry on as the new one
		return syscall.Exec(prog, append([]string{prog}, os.Args[1:]...), os.Environ())
	}
	return nil
}

// keepRunning gives the lines in the crontab and the systemd service their new names.
func keepRunning(me, prog, from, to string) {
	q := func(s string) string {
		return strings.ReplaceAll(strings.ReplaceAll(s, "'", `'\''`), "%", `\%`)
	}
	if ls, err := cron(); err == nil {
		changed := false
		for i, l := range ls {
			for _, role := range []string{"", "helper"} {
				old := " # " + oldName + role + ": keep running "
				if !strings.Contains(l, old) {
					continue
				}
				l = strings.Replace(l, old, " # "+name+role+": keep running ", 1)
				l = strings.Replace(l, " '"+q(me)+"' ", " '"+q(prog)+"' ", 1)
				l = strings.ReplaceAll(l, "'"+q(from)+"'", "'"+q(to)+"'")
				if end := "keep running " + strings.ReplaceAll(from, "%", `\%`); strings.HasSuffix(l, end) {
					l = strings.TrimSuffix(l, end) + "keep running " + strings.ReplaceAll(to, "%", `\%`)
				}
				ls[i], changed = l, true
			}
		}
		if changed {
			setCron(ls)
		}
	}
	d, _ := os.UserConfigDir()
	old := filepath.Join(d, "systemd", "user", oldName+".service")
	b, err := os.ReadFile(old)
	if err != nil {
		return
	}
	text := strings.NewReplacer("Description=Reclaimarr", "Description=Outtakarr", `"`+me+`"`, `"`+prog+`"`, from+`"`, to+`"`, from+"/log", to+"/log").Replace(string(b))
	unit := name + ".service"
	if os.WriteFile(filepath.Join(filepath.Dir(old), unit), []byte(text), 0o644) != nil {
		return
	}
	exec.Command("systemctl", "--user", "disable", oldName+".service").Run()
	os.Remove(old)
	exec.Command("systemctl", "--user", "daemon-reload").Run()
	if err := exec.Command("systemctl", "--user", "enable", unit).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "It could not be set to start by itself after a restart. “outtakarr start” tries again.")
	}
}
