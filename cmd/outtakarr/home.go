package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/ispacecase/outtakarr/web"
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

	Address string `json:"address,omitempty"` // the web address the owner opens it with
	Also    string `json:"also,omitempty"`    // a second address to listen on, in a private network
	Guard   bool   `json:"guard,omitempty"`   // it listens to more than this machine; the internet only gets in through Address
	Through string `json:"through,omitempty"` // the web server that comes in from another machine
	Asked   bool   `json:"asked,omitempty"`   // how to open it has been settled
	Doors   []door `json:"doors,omitempty"`   // what was added to a web server's settings

	role string   // empty for Outtakarr itself, or helper
	args []string // how the helper was started
}

// env reads a setting from the environment, also under the name it had when the app was called Reclaimarr.
func env(name string) string {
	if v := os.Getenv("OUTTAKARR_" + name); v != "" {
		return v
	}
	return os.Getenv("RECLAIMARR_" + name)
}

func dataDir() string {
	if d := env("DATA"); d != "" {
		return d
	}
	if d := share(oldName); !exists(share(name)) && exists(d) { // not moved yet, because it is running
		return d
	}
	return share(name)
}

func share(name string) string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, name)
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".local", "share", name)
}

func (h *home) at(name string) string { return filepath.Join(h.dir, name) }

// flags reads what every command shares. What start or serve is told is remembered for next time.
func flags(cmd string, args []string) (*home, []string, error) {
	f := flag.NewFlagSet(cmd, flag.ExitOnError)
	dir := f.String("data", dataDir(), "where settings are kept")
	at := f.String("listen", "", "address and port")
	base := f.String("base", "-", "path behind another web server, like /outtakarr")
	f.Parse(args)
	d, err := filepath.Abs(*dir)
	if err != nil {
		return nil, nil, err
	}
	if d == share(oldName) && isLink(d) {
		d = share(name)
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

type door struct {
	Kind string `json:"kind"`
	File string `json:"file"`
}

var errRunning = errors.New("Outtakarr is already running")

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

// Questions go to the person at the terminal, also when this was started by “curl … | sh” and the input is the script.
var (
	tty = terminal()
	in  = bufio.NewReader(tty)
)

func terminal() *os.File {
	if _, err := unix.IoctlGetTermios(int(os.Stdin.Fd()), unix.TCGETS); err != nil {
		if f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0); err == nil {
			return f
		}
	}
	return os.Stdin
}

// somebody says whether there is anyone to answer a question.
func somebody() bool {
	_, err := unix.IoctlGetTermios(int(tty.Fd()), unix.TCGETS)
	_, out := unix.IoctlGetTermios(int(os.Stdout.Fd()), unix.TCGETS)
	return err == nil && out == nil && os.Getenv("CI") == "" && env("QUIET") == ""
}

func ask(q string) string {
	fmt.Print(q)
	s, _ := in.ReadString('\n')
	return strings.TrimSpace(s)
}

// askSecret does not show what is typed.
func askSecret(q string) string {
	fd := int(tty.Fd())
	if t, err := unix.IoctlGetTermios(fd, unix.TCGETS); err == nil {
		quiet := *t
		quiet.Lflag &^= unix.ECHO
		unix.IoctlSetTermios(fd, unix.TCSETS, &quiet)
		defer func() { unix.IoctlSetTermios(fd, unix.TCSETS, t); fmt.Println() }()
	}
	return ask(q)
}

// page is the web page, built in. While working on it, OUTTAKARR_WEB names a folder to serve instead.
func page() fs.FS {
	if d := env("WEB"); d != "" {
		return os.DirFS(d)
	}
	return web.Files
}
