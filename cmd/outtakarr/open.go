package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/find"
	"github.com/ispacecase/outtakarr/internal/open"
	"github.com/ispacecase/outtakarr/internal/server"
)

// reopen goes through the ways in again.
func reopen(args []string) error {
	f := flag.NewFlagSet("open", flag.ExitOnError)
	dir := f.String("data", dataDir(), "where settings are kept")
	ports := f.String("ports", "", "the ports your host allows, like 10000-10100")
	f.Parse(args)
	h, _, err := flags("open", []string{"--data", *dir})
	if err != nil {
		return err
	}
	if h.pid() == 0 {
		return errors.New("it is not running yet. Start it with “outtakarr start”")
	}
	if !somebody() {
		return h.tell()
	}
	from, to, err := span(*ports)
	if err != nil {
		return err
	}
	return h.settle(from, to)
}

func span(s string) (from, to int, err error) {
	if s = strings.ReplaceAll(s, " ", ""); s == "" {
		return
	}
	a, b, two := strings.Cut(strings.ReplaceAll(s, "–", "-"), "-")
	from, err = strconv.Atoi(a)
	if to = from; two && err == nil {
		to, err = strconv.Atoi(b)
	}
	if err != nil || from < 1 || to > 65535 || to < from {
		return 0, 0, errors.New("write the ports like 10000-10100, or one number")
	}
	return
}

func yes(q string, usual bool) bool {
	for {
		switch strings.ToLower(ask(q + map[bool]string{true: " [Y/n] ", false: " [y/N] "}[usual])) {
		case "":
			return usual
		case "y", "yes":
			return true
		case "n", "no":
			return false
		}
	}
}

// way is one way in. do says whether it worked, after saying what went wrong if it did not.
type way struct {
	title, note string
	do          func() bool
}

func (h *home) port() string { _, p, _ := net.SplitHostPort(h.Listen); return p }

// settle finds out what this machine can do, and offers only that, the best one first.
func (h *home) settle(from, to int) error {
	h, _, _ = flags("open", []string{"--data", h.dir})
	if h.Asked = true; from > 0 {
		if err := h.move(from, to); err != nil {
			return err
		}
	}
	h.save()
	fmt.Println("\nNow the way in. For the moment only this machine can see it. Looking at what is possible here…")
	mine, _ := os.UserHomeDir()
	ports := map[string]string{}
	for _, f := range find.Look(mine) {
		if u, err := url.Parse(f.URL); err == nil {
			ports[u.Port()] = strings.ToUpper(f.Kind[:1]) + f.Kind[1:]
		}
	}
	here := open.Look(mine, "", ports)
	near := !here.SSH.On || here.SSH.Near
	hosted := len(here.Public) > 0 || !near
	var ws []way
	if !here.SSH.On {
		ws = append(ws, way{"On this computer only", "Nothing to set up.", func() bool { return h.done(func() { h.Listen = "127.0.0.1:" + h.port() }) }})
	}
	web := len(ws)
	seen := map[string]bool{}
	for _, s := range here.Spots {
		if len(seen) == 2 || seen[s.File] || len(seen) > 0 && s.Like == "" {
			continue
		}
		seen[s.File] = true
		t := "A normal web address, on your own web server"
		if s.Like != "" {
			t = "A normal web address, the way " + s.Like + " is opened here"
		}
		ws = append(ws, way{t, "Adds a few lines to " + short(s.File) + ". You see them first.", func() bool { return h.web(here, s) }})
	}
	if len(here.Pages) > 0 && (slices.Contains([]string{"apache", "litespeed"}, here.Front) || exists(filepath.Join(here.Pages[0], ".htaccess"))) {
		s := open.Spot{Kind: "htaccess", File: filepath.Join(here.Pages[0], "outtakarr", ".htaccess"), Path: "/outtakarr/"}
		ws = append(ws, way{"A normal web address, through your website’s folder", "Adds one small file in " + short(filepath.Dir(s.File)) + ". Not every host allows it, so it is tested.", func() bool { return h.web(here, s) }})
	}
	if hosted {
		w := way{"A normal web address, through my host’s own page", "For hosts with a page where you add an app by name and port.", func() bool { return h.hostPage(here) }}
		if len(ws) > web {
			ws = append(ws, w)
		} else if fmt.Println("\nSome hosts have a page on their website where you add an app by its name and port, and get a web address for it."); yes("Does your host have a page for adding your own app?", false) {
			if w.do() {
				return nil
			}
		}
	}
	if here.Tail.IsValid() {
		ws = append(ws, way{"From your own devices, through your private network", "This machine is " + here.Tail.String() + " there.", func() bool { return h.done(func() { h.Also = here.Tail.String() + ":" + h.port() }) }})
	}
	if !hosted && len(here.House) > 0 {
		at := here.House[0].String() + ":" + h.port()
		n := "At http://" + at + "/. Nobody outside gets in."
		for p, name := range ports {
			if open.Seen(p) {
				n = "The way " + name + " is opened too: http://" + at + "/. Nobody outside gets in."
				break
			}
		}
		ws = append(ws, way{"From any device in my house", n, func() bool {
			return h.done(func() { h.Listen, h.Guard = "0.0.0.0:"+h.port(), true })
		}})
	}
	if len(here.Spots) == 0 && (len(here.Closed) > 0 || here.Front != "") {
		ws = append(ws, way{"Give me the lines for whoever runs the web server", "There is one here, but you are not allowed to change it.", func() bool { return h.byHand(here) }})
	}
	if here.SSH.On {
		ws = append(ws, way{"A private tunnel, from my own computer", "One command there. Always works, and nobody else can see it.", func() bool {
			return h.done(func() {})
		}})
	}
	for {
		if len(ws) == 0 {
			return h.tell()
		}
		n := 0
		if len(ws) > 1 {
			fmt.Println("\nHow would you like to open it?")
			for i, w := range ws {
				fmt.Printf("\n  %d  %s\n     %s\n", i+1, w.title, w.note)
			}
			fmt.Println()
			for n = -1; n < 0; {
				s := ask("Type a number, or press Enter for 1: ")
				if x, err := strconv.Atoi(s); err == nil && x > 0 && x <= len(ws) {
					n = x - 1
				} else if s == "" {
					n = 0
				}
			}
		}
		if ws[n].do() {
			return nil
		}
		ws = slices.Delete(ws, n, n+1)
	}
}

func short(p string) string {
	if d, _ := os.UserHomeDir(); d != "" && strings.HasPrefix(p, d+"/") {
		return "~" + p[len(d):]
	}
	return p
}

// move takes a port the host allows.
func (h *home) move(from, to int) error {
	if p, _ := strconv.Atoi(h.port()); p >= from && p <= to {
		return nil
	}
	p := open.FreePort(from, to)
	if p == 0 {
		return fmt.Errorf("none of the ports from %d to %d is free", from, to)
	}
	h.Listen = "127.0.0.1:" + strconv.Itoa(p)
	return h.anew()
}

// anew has the running copy pick up what was just settled.
func (h *home) anew() error {
	if err := h.save(); err != nil {
		return err
	}
	if err := h.halt(); err != nil {
		return err
	}
	return h.launch()
}

// done closes the ways that were open before, opens this one, and says how to use it.
func (h *home) done(set func()) bool {
	keep := h.Doors
	h.Address, h.Also, h.Through, h.Guard, h.Doors, h.Base = "", "", "", false, nil, ""
	h.Listen = "127.0.0.1:" + h.port()
	set()
	h.shut(keep, h.Doors)
	if err := h.anew(); err != nil {
		fmt.Println("That did not work:", err)
		return false
	}
	h.tell()
	return true
}

// shut takes our lines out of web servers again, except where they are still in use.
func (h *home) shut(was, in []door) {
	for _, d := range was {
		if !slices.Contains(in, d) {
			if err := open.Strip(&open.Here{}, d.Kind, d.File); err != nil {
				fmt.Printf("The lines for Outtakarr are still in %s: %v\n", d.File, err)
			}
		}
	}
}

func (h *home) check(at string) open.Answer {
	p, err := os.ReadFile(h.at("proof"))
	if err != nil {
		return open.Answer{Text: "Outtakarr is not running"}
	}
	b := make([]byte, 12)
	rand.Read(b)
	n := hex.EncodeToString(b)
	os.WriteFile(h.at("asking"), []byte(n), 0o600)
	defer os.Remove(h.at("asking"))
	return open.Check(context.Background(), at, n, server.Word(string(p), n))
}

// patient asks a few times, since a web server needs a moment to take something new in.
func (h *home) patient(ats []string, tries int) (string, open.Answer) {
	best, a := "", open.Answer{Blind: true, Text: "no address is known for it"}
	for i := 0; i < tries; i++ {
		if i > 0 {
			time.Sleep(1500 * time.Millisecond)
		}
		for _, at := range ats {
			x := h.check(at)
			if x.OK {
				return at, x
			}
			if best == "" || a.Blind && !x.Blind || x.Lock {
				best, a = at, x
			}
		}
		if a.Lock {
			break
		}
	}
	return best, a
}

func (h *home) web(here *open.Here, s open.Spot) bool {
	c, err := s.Change(h.port())
	if err != nil {
		fmt.Println("That does not work:", err)
		return false
	}
	verb := "These lines go into"
	if c.New() {
		verb = "This becomes a new file,"
	}
	fmt.Printf("\n%s %s:\n\n%s\n", verb, short(s.File), indent(c.Piece))
	if len(s.Wary) > 0 {
		fmt.Printf("%s has this in front of it, which may be a login of its own. It cannot be copied for sure:\n\n%s\nWithout it, Outtakarr’s own sign-in is what keeps others out.\n\n", s.Like, indent(strings.Join(s.Wary, "\n")))
		if !yes("Is that all right?", false) {
			return false
		}
	}
	if !c.New() {
		fmt.Println("A copy of the file as it is now is kept.")
	}
	fmt.Println("The web server tests the new one, and I open the address to see that it works.\nIf anything is wrong, everything goes back to how it was.")
	if !yes("Shall I?", true) {
		return false
	}
	if err := c.Do(here, h.at("web-server")); err != nil {
		fmt.Printf("\nNothing was changed: %v.\n", err)
		return false
	}
	fmt.Println("\nAdded. Opening the address…")
	names := s.Names
	if len(names) == 0 {
		names = here.Names
	}
	var ats []string
	for _, n := range names {
		ats = append(ats, "https://"+n+s.Path)
		if s.Kind == "htaccess" {
			ats = append(ats, "https://"+n+"/~"+here.Me+s.Path, "https://"+n+"/"+here.Me+s.Path)
		} else if !strings.HasPrefix(s.Path, "/"+here.Me+"/") {
			ats = append(ats, "https://"+n+"/"+here.Me+s.Path)
		}
	}
	at, a := h.patient(ats, 4)
	if !a.OK && !a.Lock {
		if !c.Again(here) {
			fmt.Printf("Not yet: %s.\nYour host runs the web server, and it may have to be restarted before it sees this.\nIf your host has a button or a command for that, use it now.\n", a.Text)
			ask("Then press Enter: ")
			at, a = h.patient(ats, 4)
		}
		what := s.Like
		if what == "" {
			what = "one of your other programs, or your website,"
		}
		for i := 0; i < 2 && !a.OK && !a.Lock; i++ {
			t := ask("\nI cannot work out the address by myself. What address do you open " + what + " with? Paste it, or press Enter to stop: ")
			if t == "" {
				break
			}
			o, err := open.Address(t)
			if err != nil {
				fmt.Println("That will not do:", err.Error()+".")
				continue
			}
			u, _ := url.Parse(o)
			up := strings.TrimSuffix(path.Dir(strings.TrimRight(u.Path, "/")), "/")
			ats = []string{"https://" + u.Host + s.Path, "https://" + u.Host + up + "/outtakarr/", "https://" + u.Host + strings.TrimRight(u.Path, "/") + "/outtakarr/"}
			at, a = h.patient(ats, 3)
			if !a.OK {
				fmt.Printf("%s: %s.\n", at, a.Text)
			}
		}
	}
	if !a.OK && !h.look(at, a) {
		if err := c.Undo(here); err != nil {
			fmt.Printf("\nIt did not work, and %s could not be put back: %v\nThe old one is kept at %s\n", s.File, err, c.Kept)
			return false
		}
		fmt.Printf("\nThat way does not work here: %s. Everything is back as it was.\n", a.Text)
		return false
	}
	return h.address(at, door{s.Kind, s.File})
}

// look asks the owner to see for themselves, where this machine cannot.
func (h *home) look(at string, a open.Answer) bool {
	if at == "" || !a.Lock && !a.Blind {
		return false
	}
	if a.Lock {
		fmt.Printf("\nThe address answers, but %s, so I cannot see past it.\n", a.Text)
	} else {
		fmt.Printf("\nI cannot see it from here: %s. Some machines cannot open their own address, while everyone else can.\n", a.Text)
	}
	fmt.Printf("Please open it in your browser:\n\n    %s\n\n", at)
	return yes("Do you see Outtakarr there?", false)
}

func (h *home) address(at string, ds ...door) bool {
	u, _ := url.Parse(at)
	return h.done(func() { h.Address, h.Base, h.Doors = at, strings.TrimRight(u.Path, "/"), ds })
}

func (h *home) hostPage(here *open.Here) bool {
	for {
		from, to, err := span(ask("\nIf your host only allows certain ports, type them, like 10000-10100. Otherwise press Enter: "))
		if err == nil && from > 0 {
			err = h.move(from, to)
		}
		if err == nil {
			break
		}
		fmt.Println(up(err.Error()) + ".")
	}
	fmt.Printf("\nOn that page of your host, add an app with\n\n    Name   outtakarr\n    Port   %s\n\nIf it asks for a type, choose http. If it asks where the app runs, that is 127.0.0.1, or localhost.\n", h.port())
	open1 := false
	os.Remove(h.at("through"))
	for i := 0; i < 4; i++ {
		t := ask("\nThen paste the address it gives you here, or press Enter to stop: ")
		if t == "" {
			break
		}
		at, err := open.Address(t)
		if err != nil {
			fmt.Println(up(err.Error()) + ".")
			continue
		}
		fmt.Println("Opening it. A new address can take a minute.")
		_, a := h.patient([]string{at}, 8)
		if !a.OK && !a.Lock && a.Code >= 500 && !open1 {
			fmt.Println("\nThe address is there, but it does not get through to Outtakarr. Your host probably comes in from another machine.\nOuttakarr can listen to other machines too. From the internet it then only answers through that https address,\nand making the first account still takes the setup code.")
			if yes("Do that?", true) {
				open1 = true
				h.Listen, h.Guard, h.Address = "0.0.0.0:"+h.port(), true, at
				if err := h.anew(); err != nil {
					fmt.Println(up(err.Error()) + ".")
					break
				}
				_, a = h.patient([]string{at}, 8)
			}
		}
		if a.OK || h.look(at, a) {
			u, _ := url.Parse(at)
			wide := open1
			return h.done(func() {
				h.Address, h.Base = at, strings.TrimRight(u.Path, "/")
				if wide {
					h.Listen, h.Guard = "0.0.0.0:"+h.port(), true
					b, _ := os.ReadFile(h.at("through"))
					h.Through = string(b)
				}
			})
		}
		fmt.Printf("\nThat address does not lead to Outtakarr: %s.\n", a.Text)
	}
	if h.Address, h.Guard = "", false; open1 {
		h.Listen = "127.0.0.1:" + h.port()
		h.anew()
	}
	fmt.Println("\nThen another way. You can come back to this with: outtakarr open")
	return false
}

func (h *home) byHand(here *open.Here) bool {
	kind, where := map[string]string{"openresty": "nginx", "litespeed": "apache"}[here.Front], ""
	if kind == "" {
		kind = here.Front
	}
	if len(here.Closed) > 0 {
		kind, where = here.Closed[0].Kind, here.Closed[0].File
	}
	if !slices.Contains([]string{"nginx", "caddy", "apache"}, kind) {
		kind = "nginx"
	}
	name, _ := os.Hostname()
	if len(here.Closed) > 0 && len(here.Closed[0].Names) > 0 {
		name = here.Closed[0].Names[0]
	} else if len(here.Names) > 0 {
		name = here.Names[0]
	}
	f := h.at("for-the-web-server.txt")
	text := "# For the web server on " + name + " (" + kind + "). Put this where that name is opened over https,\n"
	if where != "" {
		text += "# which is in " + where + ",\n"
	}
	text += "# and have the web server read its settings again.\n\n" + open.ByHand(kind, h.port())
	os.WriteFile(f, []byte(text), 0o644)
	fmt.Printf("\nGive this to whoever runs the web server. It is also in %s\n\n%s\n", short(f), indent(text))
	at := "https://" + name + "/outtakarr/"
	fmt.Printf("When it is in place, the address is %s\n", at)
	if yes("Is it in place already?", false) {
		if t := ask("The address, or press Enter if that one is right: "); t != "" {
			if x, err := open.Address(t); err == nil {
				at = x
			}
		}
		_, a := h.patient([]string{at}, 3)
		if a.OK || h.look(at, a) {
			return h.address(at)
		}
		fmt.Printf("Not yet: %s.\n", a.Text)
	}
	fmt.Println("\nRun “outtakarr open” once it is. Until then, another way:")
	return false
}

func up(s string) string { return strings.ToUpper(s[:1]) + s[1:] }

func indent(s string) string {
	return "    " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n    ") + "\n"
}
