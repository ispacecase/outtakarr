package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ispacecase/reclaimarr/internal/helper"
)

type list []string

func (l *list) String() string     { return strings.Join(*l, ", ") }
func (l *list) Set(s string) error { *l = append(*l, s); return nil }

func runHelper(args []string) error {
	var allow, look list
	f := flag.NewFlagSet("helper", flag.ExitOnError)
	f.Usage = func() {
		fmt.Print(`Run this on the machine that has the files. Reclaimarr, running elsewhere, can then reach only what you allow here.

  reclaimarr helper --allow /home/me/media [--look /home/me/photos] [--never-delete] [--stay]

Add --stay to keep it running in the background, also after a restart. “reclaimarr helper --stop” ends that.

`)
		f.PrintDefaults()
	}
	f.Var(&allow, "allow", "a folder it may look in and clean up; repeat for more")
	f.Var(&look, "look", "a folder it may only look in; repeat for more")
	bin := f.Bool("never-delete", false, "it may use the recycle bin, but never delete for good")
	at := f.String("listen", "127.0.0.1:8790", "address and port")
	dir := f.String("data", dataDir(), "where its key is kept")
	stay := f.Bool("stay", false, "keep running in the background, also after a restart")
	end := f.Bool("stop", false, "stop the one that stays, and keep it stopped")
	quiet := f.Bool("quiet", false, "used by cron: say nothing if it already runs")
	f.Parse(args)
	if d, err := filepath.Abs(*dir); err == nil {
		*dir = d
	}
	h := &home{dir: *dir, role: "helper"}
	if *end {
		h.unstay()
		if err := h.halt(); err != nil {
			return err
		}
		fmt.Println("The helper is stopped, and stays stopped.")
		return nil
	}
	s := &helper.Server{Bin: *bin}
	for i, l := range []list{allow, look} {
		for _, p := range l {
			p, err := filepath.EvalSymlinks(p)
			if err != nil {
				return err
			}
			if p, err = filepath.Abs(p); err != nil {
				return err
			}
			if p == "/" {
				return errors.New("the whole machine is too much; name the folders")
			}
			s.Allowed = append(s.Allowed, helper.Allow{Path: p, Look: i == 1})
		}
	}
	if len(s.Allowed) == 0 {
		f.Usage()
		return errors.New("name at least one folder")
	}
	if *stay {
		h.args = []string{"--quiet", "--listen", *at, "--data", *dir}
		for _, a := range s.Allowed {
			h.args = append(h.args, map[bool]string{true: "--look", false: "--allow"}[a.Look], a.Path)
		}
		if *bin {
			h.args = append(h.args, "--never-delete")
		}
		return h.stayHelper()
	}
	kp := filepath.Join(*dir, "helper.key")
	b, err := os.ReadFile(kp)
	if errors.Is(err, os.ErrNotExist) {
		b = []byte(helper.NewKey() + "\n")
		if err = os.MkdirAll(*dir, 0o700); err == nil {
			err = os.WriteFile(kp, b, 0o600)
		}
	}
	if err != nil {
		return err
	}
	if s.Key = strings.TrimSpace(string(b)); len(s.Key) < 32 {
		return errors.New("the key in " + kp + " is damaged; delete that file and start again")
	}
	lock, err := h.lock()
	if errors.Is(err, errRunning) && *quiet {
		return nil
	} else if err != nil {
		return err
	}
	defer lock.Close()
	l, err := net.Listen("tcp", *at)
	if err != nil {
		return err
	}
	fmt.Printf(ready+" at %s.\n\n", *at)
	for _, a := range s.Allowed {
		fmt.Printf("  %-12s %s\n", map[bool]string{true: "may look in", false: "may clean"}[a.Look], a.Path)
	}
	if !*quiet { // quiet writes to a file, and the key does not belong in one
		tellKey(s.Key)
	}
	mux := http.NewServeMux()
	mux.Handle("/", s)
	return listen(l, mux)
}

const ready = "The helper is ready"

func tellKey(k string) {
	fmt.Printf("\n  Key   %s\n\nIn Reclaimarr, open Settings, Folders, Add a machine, and enter the address and this key.\n", k)
}

// stayHelper starts the same helper without a terminal, and has cron look after it.
func (h *home) stayHelper() error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	if err := h.oneLine(); err != nil {
		return err
	}
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return err
	}
	h.unstay()
	if err := h.halt(); err != nil { // so new folders count at once
		return err
	}
	c := exec.Command(me, append([]string{"helper"}, h.args...)...)
	os.Remove(h.at("helper.log")) // an older one may be readable by others
	log, err := os.OpenFile(h.at("helper.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	c.Stdout, c.Stderr, c.SysProcAttr = log, log, &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() { c.Wait(); close(ended) }()
	for i := 0; i < 50; i++ {
		b, _ := os.ReadFile(h.at("helper.log"))
		if strings.Contains(string(b), ready) {
			fmt.Print(string(b))
			k, err := os.ReadFile(h.at("helper.key"))
			if err != nil {
				return err
			}
			tellKey(strings.TrimSpace(string(k)))
			fmt.Println()
			ls, err := cron()
			if err == nil && cronAlive() && setCron(append(h.others(ls), h.line())) == nil {
				fmt.Println("It keeps running, also after a restart.")
			} else {
				fmt.Println("It keeps running until this machine restarts. There is no cron here to start it again.")
			}
			return nil
		}
		select {
		case <-ended:
			return errors.New(strings.TrimSpace(string(b)))
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("it is taking very long to start; look in " + h.at("helper.log"))
}
