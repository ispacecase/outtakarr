package main

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"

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

  reclaimarr helper --allow /home/me/media [--look /home/me/photos] [--never-delete]

`)
		f.PrintDefaults()
	}
	f.Var(&allow, "allow", "a folder it may look in and clean up; repeat for more")
	f.Var(&look, "look", "a folder it may only look in; repeat for more")
	bin := f.Bool("never-delete", false, "it may use the recycle bin, but never delete for good")
	at := f.String("listen", "127.0.0.1:8790", "address and port")
	dir := f.String("data", dataDir(), "where its key is kept")
	f.Parse(args)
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
	l, err := net.Listen("tcp", *at)
	if err != nil {
		return err
	}
	fmt.Printf("The helper is ready at %s.\n\n", *at)
	for _, a := range s.Allowed {
		fmt.Printf("  %-12s %s\n", map[bool]string{true: "may look in", false: "may clean"}[a.Look], a.Path)
	}
	fmt.Printf("\n  Key   %s\n\nIn Reclaimarr, open Settings, Machines, and enter the address and this key.\n", s.Key)
	mux := http.NewServeMux()
	mux.Handle("/", s)
	return listen(l, mux)
}
