package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/server"
	"github.com/ispacecase/outtakarr/internal/store"
)

// open finds the address to listen on. The first time, if 8787 is taken, the next free number is used and
// remembered, because on a shared server somebody else often has it already.
func (h *home) open() (net.Listener, error) {
	if h.Listen != "" {
		l, err := net.Listen("tcp", h.Listen)
		if err != nil {
			return nil, fmt.Errorf("%s cannot be used (%w). Choose another with --listen 127.0.0.1:PORT", h.Listen, err)
		}
		return l, nil
	}
	for p := 8787; p < 8887; p++ {
		at := fmt.Sprintf("127.0.0.1:%d", p)
		if l, err := net.Listen("tcp", at); err == nil {
			h.Listen = at
			return l, h.save()
		}
	}
	return nil, errors.New("no free port was found; choose one with --listen 127.0.0.1:PORT")
}

func serve(args []string) error {
	h, _, err := flags("serve", args)
	if err != nil {
		return err
	}
	k, err := h.lock()
	if err != nil {
		return err
	}
	defer k.Close()
	db, err := store.Open(h.dir)
	if err != nil {
		return err
	}
	defer db.Close()
	e, err := core.NewEngine(db)
	if err != nil {
		return err
	}
	mine, _ := os.UserHomeDir()
	e.Seek = append([]string{mine}, core.Usual...)
	if d := env("SEEK"); d != "" { // for testing on a machine with real media
		e.Seek = filepath.SplitList(d)
	}
	ctx, end := context.WithCancel(context.Background())
	defer end()
	s := &server.Server{E: e, Web: page(), Base: h.Base, Version: version, Was: isLink(share(oldName)), Used: func() { os.Remove(h.at("setup-code")) }}
	s.Belong()
	if err := e.Start(ctx); err != nil {
		return err
	}
	l, err := h.open()
	if err != nil {
		return err
	}
	if us, err := store.All[server.User](db, "user"); err == nil && len(us) == 0 {
		if s.Code, err = h.newCode(); err != nil {
			return err
		}
		log.Printf("no account yet; the setup code is in %s", h.at("setup-code"))
	} else {
		os.Remove(h.at("setup-code"))
	}
	go e.Live(ctx)
	go s.Stay(ctx)
	os.Remove(h.at(unproven))
	log.Printf("version %s is at %s", version, h.url())
	return listen(l, s.Handler())
}

// newCode proves that whoever makes the first account can read this user's files. It has no letters that look alike.
func (h *home) newCode() (string, error) {
	if b, err := os.ReadFile(h.at("setup-code")); err == nil && len(b) > 8 {
		return strings.TrimSpace(string(b)), nil
	}
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = "abcdefghjkmnpqrstuvwxyz23456789"[b[i]%31]
	}
	c := string(b[:4]) + "-" + string(b[4:])
	return c, os.WriteFile(h.at("setup-code"), []byte(c+"\n"), 0o600)
}

func start(args []string) error {
	quiet := len(args) > 0 && args[0] == "--keep" // the once-a-minute look from cron: says nothing when all is well
	if quiet {
		args = args[1:]
	}
	h, _, err := flags("start", args)
	if err != nil {
		return err
	}
	if h.pid() != 0 {
		if quiet {
			return nil
		}
		fmt.Println("Outtakarr is already running. Use “outtakarr restart” if you changed something.")
		return h.tell()
	}
	if quiet {
		return h.launch()
	}
	if err := h.oneLine(); err != nil {
		return err
	}
	after := h.stay()
	if err := h.launch(); err != nil {
		h.unstay() // or it would be tried again every minute
		return err
	}
	fmt.Println("Outtakarr is running.", after)
	return h.tell()
}

// launch starts a copy that belongs to nobody's terminal, and waits until it really answers.
func (h *home) launch() error {
	me, err := os.Executable()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return err
	}
	if i, err := os.Stat(h.at("log")); err == nil && i.Size() > 5<<20 {
		os.Rename(h.at("log"), h.at("log.old"))
	}
	out, err := os.OpenFile(h.at("log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer out.Close()
	from, _ := out.Seek(0, io.SeekEnd)
	c := exec.Command(me, "serve", "--data", h.dir)
	if name, p := h.unit(); exists(p) {
		c = exec.Command("systemctl", "--user", "start", name)
	}
	c.Stdout, c.Stderr, c.Dir = out, out, h.dir
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() { c.Wait(); close(ended) }()
	for i := 0; i < 300; i++ {
		select {
		case <-ended:
			if c.ProcessState.Success() || h.pid() != 0 { // systemd took it over, or cron was a moment faster
				time.Sleep(100 * time.Millisecond)
				break
			}
			b, _ := os.ReadFile(h.at("log"))
			return fmt.Errorf("it did not start:\n%s", strings.TrimSpace(string(b[min(int(from), len(b)):])))
		case <-time.After(100 * time.Millisecond):
		}
		h, _, _ = flags("start", []string{"--data", h.dir}) // it may have chosen its own port
		if h.Listen != "" && h.pid() != 0 {
			if x, err := net.DialTimeout("tcp", strings.Replace(h.Listen, "0.0.0.0", "127.0.0.1", 1), time.Second); err == nil {
				x.Close()
				return nil
			}
		}
	}
	return errors.New("it is taking very long to start; look in " + h.at("log"))
}

// tell explains how to open the page from where the owner is.
func (h *home) tell() error {
	h, _, err := flags("status", []string{"--data", h.dir})
	if err != nil {
		return err
	}
	host, port, _ := net.SplitHostPort(h.Listen)
	fmt.Printf("\n  Open   %s\n", h.url())
	if host == "127.0.0.1" || host == "localhost" {
		name, _ := os.Hostname()
		if u, err := user.Current(); err == nil {
			name = u.Username + "@" + name
		}
		if os.Getenv("SSH_CONNECTION") != "" {
			fmt.Printf("\n  Only this machine can reach it. From your own computer, first run\n\n    ssh -N -L %s:127.0.0.1:%s %s\n\n  and then open http://127.0.0.1:%s%s/ there.\n", port, port, name, port, h.Base)
		} else {
			fmt.Println("         Only this machine can reach it.")
		}
	}
	if c, err := os.ReadFile(h.at("setup-code")); err == nil {
		fmt.Printf("\n  Setup code   %s\n         It is asked for once, to make the first account.\n", strings.TrimSpace(string(c)))
	}
	fmt.Println()
	return nil
}

func stop(args []string) error {
	h, _, err := flags("stop", args)
	if err != nil {
		return err
	}
	h.unstay()
	if err := h.halt(); err != nil {
		return err
	}
	fmt.Println("Outtakarr is stopped, and stays stopped until you start it.")
	return nil
}

func (h *home) halt() error {
	p := h.pid()
	if p == 0 {
		return nil
	}
	if err := syscall.Kill(p, syscall.SIGTERM); err != nil {
		return err
	}
	for i := 0; i < 200; i++ {
		if h.pid() != p {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return errors.New("it is still finishing something; try again in a minute")
}

func restart(args []string) error {
	h, _, err := flags("restart", args)
	if err != nil {
		return err
	}
	if err := h.halt(); err != nil {
		return err
	}
	return start([]string{"--data", h.dir})
}

func status(args []string) error {
	h, _, err := flags("status", args)
	if err != nil {
		return err
	}
	if h.pid() == 0 {
		fmt.Println("Outtakarr is not running. Start it with “outtakarr start”.")
		return nil
	}
	fmt.Println("Outtakarr", version, "is running.")
	return h.tell()
}

func code(args []string) error {
	h, _, err := flags("code", args)
	if err != nil {
		return err
	}
	c, err := os.ReadFile(h.at("setup-code"))
	if err != nil {
		return errors.New("there is no setup code: either the first account exists already, or it was never started")
	}
	fmt.Print(string(c))
	return nil
}

func password(args []string) error {
	h, rest, err := flags("password", args)
	if err != nil {
		return err
	}
	db, err := store.Open(h.dir)
	if err != nil {
		return err
	}
	defer db.Close()
	name := strings.Join(rest, " ")
	if name == "" {
		name = ask("Whose password? ")
	}
	p := askSecret("New password (at least 10 characters): ")
	if askSecret("Once more: ") != p {
		return errors.New("those two were not the same")
	}
	if err := (&server.Server{E: &core.Engine{DB: db}}).Reset(name, p); err != nil {
		return err
	}
	fmt.Println("Done. They can sign in with it now.")
	return nil
}

// Staying up needs one line in the user's own crontab. It is looked at every minute, so it covers both a machine
// that restarted and a program that crashed. Where there is no cron, the user's own systemd does the same.
func (h *home) mark() string {
	return "# outtakarr" + h.role + ": keep running " + strings.ReplaceAll(h.dir, "%", `\%`)
}

// oneLine refuses names that would not stay on one line there: a line break in a folder's name would start a line
// of its own, and with it another command.
func (h *home) oneLine() error {
	me, _ := os.Executable()
	for _, s := range append([]string{me, h.dir}, h.args...) {
		if strings.ContainsFunc(s, unicode.IsControl) {
			return fmt.Errorf("%q has a line break or another hidden character in it, so it cannot be used here", s)
		}
	}
	return nil
}

func (h *home) line() string {
	me, _ := os.Executable()
	q := func(s string) string {
		return "'" + strings.ReplaceAll(strings.ReplaceAll(s, "'", `'\''`), "%", `\%`) + "'"
	}
	run := " start --keep --data " + q(h.dir)
	if h.role != "" {
		run = " " + h.role
		for _, a := range h.args {
			run += " " + q(a)
		}
	}
	return "* * * * * " + q(me) + run + " >/dev/null 2>&1 " + h.mark()
}

func (h *home) unit() (string, string) {
	d, _ := os.UserConfigDir()
	return "outtakarr" + h.role + ".service", filepath.Join(d, "systemd", "user", "outtakarr"+h.role+".service")
}

func cron() ([]string, error) {
	if _, err := exec.LookPath("crontab"); err != nil {
		return nil, err
	}
	var e strings.Builder
	c := exec.Command("crontab", "-l")
	c.Stderr = &e
	b, err := c.Output()
	if err != nil && !strings.Contains(e.String(), "no crontab") { // never overwrite one that could not be read
		return nil, errors.New("your crontab could not be read: " + strings.TrimSpace(e.String()))
	}
	if len(b) == 0 {
		return nil, nil
	}
	return strings.Split(strings.TrimRight(string(b), "\n"), "\n"), nil
}

func setCron(ls []string) error {
	c := exec.Command("crontab", "-")
	c.Stdin = strings.NewReader(strings.Join(ls, "\n") + "\n")
	if len(ls) == 0 {
		c = exec.Command("crontab", "-r")
	}
	return c.Run()
}

func (h *home) others(ls []string) (out []string) {
	for _, l := range ls {
		if !strings.HasSuffix(l, h.mark()) {
			out = append(out, l)
		}
	}
	return
}

// stay makes it come back after a restart, and says how sure that is.
func (h *home) stay() string {
	if ls, err := cron(); err == nil && cronAlive() {
		if setCron(append(h.others(ls), h.line())) == nil {
			return "It also starts by itself after a restart."
		}
	}
	name, p := h.unit()
	if exec.Command("systemctl", "--user", "show-environment").Run() == nil {
		me, _ := os.Executable()
		esc := func(s string) string {
			return strings.NewReplacer("%", "%%", `\`, `\\`, `"`, `\"`, "$", "$$").Replace(s)
		}
		text := fmt.Sprintf("[Unit]\nDescription=Outtakarr\n\n[Service]\nExecStart=\"%s\" serve --data \"%s\"\nRestart=on-failure\nRestartSec=30\nStandardOutput=append:%s\nStandardError=append:%s\n\n[Install]\nWantedBy=default.target\n", esc(me), esc(h.dir), esc(h.at("log")), esc(h.at("log")))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if os.WriteFile(p, []byte(text), 0o644) == nil && exec.Command("systemctl", "--user", "daemon-reload").Run() == nil && exec.Command("systemctl", "--user", "enable", name).Run() == nil {
			if exec.Command("loginctl", "enable-linger").Run() == nil {
				return "It also starts by itself after a restart."
			}
			return "After a restart it starts when you next sign in to this machine."
		}
	}
	return "This machine offers no way to start it after a restart, so run “outtakarr start” again then."
}

// cronAlive looks for a running cron, since some machines have the command but nothing that reads it.
func cronAlive() bool {
	ps, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, p := range ps {
		b, _ := os.ReadFile(p)
		switch strings.TrimSpace(string(b)) {
		case "cron", "crond", "fcron", "dcron", "busybox-cron":
			return true
		}
	}
	hidden, _ := filepath.Glob("/proc/1/comm") // on shared servers other people's programs are often hidden
	return len(hidden) == 0
}

func (h *home) unstay() {
	if ls, err := cron(); err == nil {
		if o := h.others(ls); len(o) != len(ls) {
			setCron(o)
		}
	}
	if name, p := h.unit(); exists(p) {
		exec.Command("systemctl", "--user", "disable", name).Run()
		os.Remove(p)
		exec.Command("systemctl", "--user", "daemon-reload").Run()
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }
