// Reclaimarr shows what fills your drives, and safely gets the space back.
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

	"github.com/ispacecase/reclaimarr/internal/demo"
	"github.com/ispacecase/reclaimarr/internal/server"
	"github.com/ispacecase/reclaimarr/web"
)

var version = "dev"

func main() {
	cmd := "help"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "demo":
		err = runDemo(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println("reclaimarr", version)
	default:
		fmt.Println("reclaimarr demo   try it on made-up films, without touching anything real")
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "reclaimarr:", err)
		os.Exit(1)
	}
}

func runDemo(args []string) error {
	f := flag.NewFlagSet("demo", flag.ExitOnError)
	at := f.String("listen", "127.0.0.1:8788", "address and port")
	base := f.String("base", "", "path behind another web server, like /reclaimarr")
	small := f.Bool("small", false, "only the eight-title sample from the checks")
	n := f.Int("films", 110, "how many films to make up")
	f.Parse(args)
	e, w, err := demo.New(demo.Sample)
	if err != nil {
		return err
	}
	if !*small {
		demo.Fill(e, w, demo.Films(*n))
	}
	if e.Covers, err = os.MkdirTemp("", "reclaimarr-demo-"); err != nil {
		return err
	}
	defer os.RemoveAll(e.Covers)
	go e.Hang(context.Background())
	s := &server.Server{E: e, Web: web.Files, Base: *base, Version: version, Open: true}
	fmt.Printf("The demo is at http://%s%s/\nNothing in it is real. Press Ctrl+C to stop.\n", *at, *base)
	return listen(*at, s.Handler())
}

func listen(at string, h http.Handler) error {
	l, err := net.Listen("tcp", at)
	if err != nil {
		return err
	}
	x := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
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
