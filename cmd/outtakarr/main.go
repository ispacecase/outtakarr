// Outtakarr shows what fills your drives, and safely gets the space back.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ispacecase/outtakarr/internal/demo"
	"github.com/ispacecase/outtakarr/internal/server"
)

var version = "dev"

const help = `Outtakarr shows what fills your drives, and safely gets the space back.

  outtakarr start       run it in the background, now and after every restart
  outtakarr stop        stop it, and keep it stopped
  outtakarr status      is it running, and how to open it
  outtakarr open        choose again how you open it: a web address, your house, a tunnel
  outtakarr code        show the setup code for the first account
  outtakarr password    give someone a new password
  outtakarr update      get the newest version, keeping your settings
  outtakarr backup      save settings and history to one file
  outtakarr restore     bring a backup back
  outtakarr uninstall   remove it; asks before removing your settings
  outtakarr demo        try it on made-up films, touching nothing real
  outtakarr island      put a place somebody wrote in the game
  outtakarr helper      run on a second machine, so Outtakarr can reach its files

  outtakarr serve       run in this terminal instead of the background
     --listen 127.0.0.1:8787    where the page is; only this machine can reach it by default
     --base /outtakarr         the path, when it sits behind another web server
     --data FOLDER              where settings are kept

start remembers --listen and --base.
`

var commands = map[string]func([]string) error{
	"serve": serve, "start": start, "stop": stop, "restart": restart, "status": status, "open": reopen, "code": code, "password": password,
	"update": update, "backup": backup, "restore": restore, "uninstall": uninstall, "demo": runDemo, "island": island, "helper": runHelper,
	"version":   func([]string) error { fmt.Println(called(), version); return nil },
	"--version": func([]string) error { fmt.Println("outtakarr", version); return nil },
	"help":      func([]string) error { fmt.Print(help); return nil },
	"--help":    func([]string) error { fmt.Print(help); return nil },
	"-h":        func([]string) error { fmt.Print(help); return nil },
}

func main() {
	if len(os.Args) > 1 && !quietly[os.Args[1]] {
		if err := moveIn(); err != nil {
			fmt.Fprintln(os.Stderr, "Your Reclaimarr settings stay where they are for now:", err)
		}
	}
	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"help"}
	}
	run := commands[args[0]]
	if run == nil {
		fmt.Fprintf(os.Stderr, "There is no command called %s.\n\n%s", args[0], help)
		os.Exit(2)
	}
	if err := run(args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "outtakarr:", err)
		os.Exit(1)
	}
}

func runDemo(args []string) error {
	f := flag.NewFlagSet("demo", flag.ExitOnError)
	at := f.String("listen", "127.0.0.1:8788", "address and port")
	base := f.String("base", "", "path behind another web server, like /outtakarr")
	small := f.Bool("small", false, "only the eight-title sample from the checks")
	n := f.Int("films", 110, "how many films to make up")
	f.Parse(args)
	e, w, err := demo.New(demo.Sample)
	if err != nil {
		return err
	}
	if e.Covers, err = os.MkdirTemp("", "outtakarr-demo-"); err != nil {
		return err
	}
	defer os.RemoveAll(e.Covers)
	if !*small {
		demo.Fill(e, w, demo.Films(*n))
	}
	began, frozen := time.Now(), w.Now
	e.Clock = func() time.Time { return frozen.Add(time.Since(began)) }
	e.SyncAll(context.Background())
	go e.Live(context.Background())
	s := &server.Server{E: e, Web: page(), Base: *base, Version: version, Open: true}
	fmt.Printf("The demo is at http://%s%s/\nNothing in it is real. Press Ctrl+C to stop.\n", *at, *base)
	l, err := net.Listen("tcp", *at)
	if err != nil {
		return err
	}
	return listen(l, s.Handler())
}

func listen(l net.Listener, h http.Handler) error {
	x := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, end := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer end()
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		x.Shutdown(c)
	}()
	if err := x.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		log.Print(err)
		return err
	}
	return nil
}
