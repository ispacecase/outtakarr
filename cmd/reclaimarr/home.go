package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/ispacecase/reclaimarr/web"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// home is one install: a folder with the database, its key, the log, and how to run.
type home struct {
	dir    string
	Listen string `json:"listen"`
	Base   string `json:"base,omitempty"`

	role string   // empty for Reclaimarr itself, or helper
	args []string // how the helper was started
}

func dataDir() string {
	if d := os.Getenv("RECLAIMARR_DATA"); d != "" {
		return d
	}
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "reclaimarr")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", "reclaimarr")
}

func (h *home) at(name string) string { return filepath.Join(h.dir, name) }

// flags reads what every command shares. What start or serve is told is remembered for next time.
func flags(name string, args []string) (*home, []string, error) {
	f := flag.NewFlagSet(name, flag.ExitOnError)
	dir := f.String("data", dataDir(), "where settings are kept")
	at := f.String("listen", "", "address and port")
	base := f.String("base", "-", "path behind another web server, like /reclaimarr")
	f.Parse(args)
	d, err := filepath.Abs(*dir)
	if err != nil {
		return nil, nil, err
	}
	h := &home{dir: d}
	if b, err := os.ReadFile(h.at("run.json")); err == nil {
		json.Unmarshal(b, h)
	}
	if *at == "" && *base == "-" {
		return h, f.Args(), nil
	}
	if *at != "" {
		h.Listen = *at
	}
	if *base != "-" {
		h.Base = strings.TrimRight(*base, "/")
		if h.Base != "" && !strings.HasPrefix(h.Base, "/") {
			h.Base = "/" + h.Base
		}
	}
	return h, f.Args(), h.save()
}

func (h *home) save() error {
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(h, "", "  ")
	return os.WriteFile(h.at("run.json"), append(b, '\n'), 0o600)
}

func (h *home) url() string {
	host, port, _ := strings.Cut(h.Listen, ":")
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	return "http://" + host + ":" + port + h.Base + "/"
}

var errRunning = errors.New("Reclaimarr is already running")

// lock makes sure one copy at a time uses this folder. The kernel drops it when the program ends, however it ends.
func (h *home) lock() (*os.File, error) {
	if err := os.MkdirAll(h.dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(h.at(h.role+"lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		f.Close()
		return nil, errRunning
	}
	f.Truncate(0)
	f.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0)
	return f, nil
}

// pid is the running copy, or 0. Only a held lock counts, so an old number can never point at somebody else.
func (h *home) pid() int {
	f, err := os.OpenFile(h.at(h.role+"lock"), os.O_RDWR, 0o600)
	if err != nil {
		return 0
	}
	defer f.Close()
	if unix.Flock(int(f.Fd()), unix.LOCK_SH|unix.LOCK_NB) == nil {
		return 0
	}
	b := make([]byte, 20)
	n, _ := f.ReadAt(b, 0)
	p, _ := strconv.Atoi(string(b[:n]))
	return p
}

var in = bufio.NewReader(os.Stdin)

func ask(q string) string {
	fmt.Print(q)
	s, _ := in.ReadString('\n')
	return strings.TrimSpace(s)
}

// askSecret does not show what is typed.
func askSecret(q string) string {
	fd := int(os.Stdin.Fd())
	if t, err := unix.IoctlGetTermios(fd, unix.TCGETS); err == nil {
		quiet := *t
		quiet.Lflag &^= unix.ECHO
		unix.IoctlSetTermios(fd, unix.TCSETS, &quiet)
		defer func() { unix.IoctlSetTermios(fd, unix.TCSETS, t); fmt.Println() }()
	}
	return ask(q)
}

// page is the web page, built in. While working on it, RECLAIMARR_WEB names a folder to serve instead.
func page() fs.FS {
	if d := os.Getenv("RECLAIMARR_WEB"); d != "" {
		return os.DirFS(d)
	}
	return web.Files
}
