// Package server is the web page and the API behind it. Other tools use the same API with a token.
package server

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"net/netip"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

type Server struct {
	Islands string // a folder with islands for the game that somebody wrote or fetched
	E       *core.Engine
	Web     fs.FS
	Base    string // the part of the address before ours, when behind another web server
	Version string
	Address string            // the web address the owner opens it with, when there is one
	Guard   bool              // it listens to more than this machine, so the internet has to come in through Address
	Proof   string            // known to this copy only, so “outtakarr open” can tell that an address leads here
	Asking  func(string) bool // whether “outtakarr open” is asking this question right now
	Through func(netip.Addr)  // the web server its question came through, which may keep coming in
	Trust   atomic.Pointer[netip.Addr]
	Open    bool   // the demo needs no sign-in, because nothing in it is real
	Code    string // shown once in the terminal, to make the first account
	Was     bool   // it was installed when the app was called Reclaimarr
	Used    func() // called when it has been
	g       gate
	first   sync.Mutex
	syncing sync.Mutex
	gaming  sync.Map   // one line at a time for each person
	owning  sync.Mutex // nobody's own things are written while accounts change hands
	hashing chan struct{}
	easel   chan struct{}
	plexing slips
	copies  copies
}

type call struct {
	*http.Request
	W   http.ResponseWriter
	Who *who
	S   *Server
}

type fail struct {
	Code int
	Text string
	Data any
}

func (f fail) Error() string { return f.Text }

func bad(f string, a ...any) error { return fail{400, fmt.Sprintf(f, a...), nil} }

func (c *call) into(v any) error {
	d := json.NewDecoder(http.MaxBytesReader(c.W, c.Body, 4<<20))
	if err := d.Decode(v); err != nil {
		return bad("that request could not be read")
	}
	return nil
}

type route struct {
	min int // who may use it; 0 is anyone
	f   func(*call) (any, error)
}

func (s *Server) Handler() http.Handler {
	s.g.m, s.hashing = map[string][]time.Time{}, make(chan struct{}, 4)
	s.easel = make(chan struct{}, 4)
	s.Base = strings.TrimRight(s.Base, "/")
	rs := s.routes()
	mux := http.NewServeMux()
	for k, r := range rs {
		m, p, _ := strings.Cut(k, " ")
		mux.HandleFunc(m+" /api/"+p, s.serve(m, s.across(m, p, r)))
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		send(w, 404, map[string]string{"error": "there is nothing at that address"})
	})
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if n := r.URL.Query().Get("try"); n != "" && len(n) < 100 && s.Proof != "" {
			if a, err := netip.ParseAddr(addr(r)); err == nil && s.Guard && s.Asking != nil && s.Asking(n) {
				a = a.Unmap()
				s.Trust.Store(&a)
				s.Through(a)
			}
			w.Write([]byte(Word(s.Proof, n) + "\n"))
			return
		}
		w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("/", s.page)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; media-src 'self'; connect-src 'self'; manifest-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		if s.Guard && r.TLS == nil && fromAfar(r) && !s.known(r) {
			http.Error(w, "Outtakarr does not open from here. Use its https address.", http.StatusForbidden)
			return
		}
		if s.Base != "" {
			if r.URL.Path == s.Base {
				http.Redirect(w, r, s.Base+"/", http.StatusPermanentRedirect)
				return
			}
			if p, ok := strings.CutPrefix(r.URL.Path, s.Base+"/"); ok { // some proxies strip it, some do not
				r2 := r.Clone(r.Context())
				r2.URL.Path = "/" + p
				r = r2
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func (s *Server) page(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if p == "" {
		p = "index.html"
	}
	b, err := fs.ReadFile(s.Web, p)
	if err != nil || strings.HasSuffix(p, ".go") {
		http.NotFound(w, r)
		return
	}
	t := map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".webmanifest": "application/manifest+json", ".png": "image/png", ".txt": "text/plain; charset=utf-8"}[path.Ext(p)]
	if t == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("Cache-Control", map[bool]string{true: "public, max-age=2592000", false: "no-cache"}[strings.HasSuffix(p, ".woff2")])
	w.Write(b)
}

func send(w http.ResponseWriter, code int, v any) {
	if l := reflect.ValueOf(v); l.Kind() == reflect.Slice && l.IsNil() {
		v = []any{} // nothing found is an empty list, not the absence of an answer
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) serve(method string, rt route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c := &call{r, w, s.who(r), s}
		defer func() {
			if x := recover(); x != nil {
				log.Printf("%s %s: %v", method, r.URL.Path, x)
				send(w, 500, map[string]string{"error": "something went wrong inside Outtakarr; the log has more"})
			}
		}()
		if strings.HasPrefix(r.Header.Get("Authorization"), "Copy ") {
			w.Header().Set("X-Outtakarr-Home", s.homeID()) // so the other copy knows who answers
		}
		switch {
		case method != "GET" && !s.ownPage(r):
			send(w, 403, map[string]string{"error": "this must come from Outtakarr's own page, or use a token"})
			return
		case rt.min > 0 && c.Who == nil:
			send(w, 401, map[string]string{"error": "sign in first"})
			return
		case c.Who != nil && c.Who.Copy && !forCopies[method+" "+strings.TrimPrefix(r.URL.Path, "/api/")]:
			send(w, 403, map[string]string{"error": "that can only be done at home, on the copy next to your files"})
			return
		case rt.min > 0 && c.Who.Level < rt.min:
			send(w, 403, map[string]string{"error": "your account is not allowed to do that"})
			return
		}
		v, err := rt.f(c)
		if err != nil {
			var f fail
			if !errors.As(err, &f) {
				f = fail{Code: 400, Text: err.Error()}
			}
			send(w, f.Code, map[string]any{"error": adapter.Redact(f.Text), "data": f.Data})
			return
		}
		if v != nil {
			send(w, 200, v)
		}
	}
}

var ok = map[string]bool{"ok": true}

// PlanShow is a plan without machine paths or file identities. The full one stays on the server.
type PlanShow struct {
	core.Plan
	Choice any        `json:"choice,omitempty"`
	Digest string     `json:"digest,omitempty"`
	Locks  []string   `json:"locks,omitempty"`
	Steps  []StepShow `json:"steps"`
	Totals struct {
		Now     int64 `json:"now"`
		Later   int64 `json:"later"`
		Unsure  int64 `json:"unsure"`
		Logical int64 `json:"logical"`
	} `json:"totals"`
}

type StepShow struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"`
	Text  string     `json:"text"`
	Name  string     `json:"name,omitempty"`
	Row   string     `json:"row,omitempty"`
	In    string     `json:"in,omitempty"`
	Alloc int64      `json:"alloc,omitempty"`
	State string     `json:"state,omitempty"`
	Note  string     `json:"note,omitempty"`
	At    *time.Time `json:"at,omitempty"`
}

func (s *Server) stepShow(x core.Step) StepShow {
	k, _ := s.E.Conn(x.Conn)
	return StepShow{ID: x.ID, Kind: x.Kind, Text: x.Text, Name: x.Name, Row: "t:" + x.Title, In: k.Name, Alloc: x.Alloc}
}

func (s *Server) planShow(p *core.Plan) *PlanShow {
	o := &PlanShow{Plan: *p, Steps: []StepShow{}}
	o.Press = slices.Clone(p.Press)
	for i := range o.Press { // where it is on the machine stays between the machine and Outtakarr
		o.Press[i].Path = ""
	}
	for _, x := range p.Steps {
		o.Steps = append(o.Steps, s.stepShow(x))
	}
	t := &o.Totals
	t.Now, t.Later, t.Unsure, t.Logical = p.Totals()
	return o
}

type OpShow struct {
	core.Op
	Plan  *PlanShow  `json:"plan"`
	Steps []StepShow `json:"steps"`
	Locks []string   `json:"locks,omitempty"`
	Can   bool       `json:"canRestore"`
}

func (s *Server) opShow(o *core.Op) *OpShow {
	x := &OpShow{Op: *o, Plan: s.planShow(&o.Plan), Steps: []StepShow{}}
	x.Plan.Steps = []StepShow{}
	for _, p := range o.Steps {
		q := s.stepShow(p.Step)
		q.State, q.Note, q.At = p.State, p.Note, p.At
		x.Steps = append(x.Steps, q)
	}
	for _, b := range s.E.Bin() {
		if strings.HasPrefix(b.Op, o.ID) && b.State == "here" && !b.Pin {
			x.Can = true
		}
	}
	return x
}

// neutral says why something stays without naming anybody.
var neutral = map[string]string{"favorite": "a favorite", "watching": "someone is part way through it", "playing": "it is being played right now", "request": "it was asked for and not played yet", "keep": "it was marked to keep", "seeding": "it still has to be shared for a while", "rare": "few others share it", "busy": "it is still being worked on", "rule": "a rule keeps it", "returns": "it comes back", "someone": "somebody here still needs it"}

// private columns say something about a person, so people who only look cannot search, sort or group by them:
// an answer that depends on a hidden value gives the value away.
var private = map[string]bool{"watchedBy": true, "requester": true, "requesterWatched": true, "requestEnded": true, "lastWatched": true, "percent": true, "protectedBy": true}

func asksPrivate(f *core.Filter) bool {
	if f == nil {
		return false
	}
	for _, g := range append(append([]core.Filter{}, f.All...), f.Any...) {
		if asksPrivate(&g) {
			return true
		}
	}
	return private[f.Field]
}

// hide leaves out who watched what for people who only look.
func hide(w *who, rs []*core.Row) []*core.Row {
	if w.Level >= Operator {
		return rs
	}
	out := make([]*core.Row, len(rs))
	for i, r := range rs {
		x := *r
		x.Viewers = nil
		for _, v := range r.Viewers {
			x.Viewers = append(x.Viewers, v) // already only those who share it with this person
		}
		if w.Person == "" || !contains(r.Requester, w.Person) {
			x.Requester = nil
		}
		x.LastSeen, x.Percent, x.Reasons = nil, nil, nil
		for _, z := range r.Reasons {
			t := neutral[z.Code]
			if t == "" {
				t = "something needs it"
			}
			x.Reasons = append(x.Reasons, core.Reason{Code: z.Code, Text: t})
		}
		out[i] = &x
	}
	return out
}

func contains(a []string, s string) bool {
	for _, x := range a {
		if x == s {
			return true
		}
	}
	return false
}

type Ask struct {
	Level  string       `json:"level"`
	Filter *core.Filter `json:"filter"`
	Q      string       `json:"q"`
	Sort   string       `json:"sort"`
	Desc   bool         `json:"desc"`
	Group  string       `json:"group"`
	Offset int          `json:"offset"`
	Limit  int          `json:"limit"`
	Keys   bool         `json:"keys"` // also every matching key, for “select all matching”
	Only   []string     `json:"only"` // just these rows
}

type Group struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Size  int64  `json:"size"`
	Start int    `json:"start"`
}

// lib is the library as this person may see it.
func (s *Server) lib(c *call) *core.Library { return s.E.Lib().See(s.E.Eyes(c.Who.Login)) }

func (s *Server) list(c *call) (any, error) {
	var a Ask
	if err := c.into(&a); err != nil {
		return nil, err
	}
	if !contains([]string{"title", "group", "unit", "file", "job"}, a.Level) {
		return nil, bad("choose titles, seasons, episodes, files or downloads")
	}
	if a.Filter != nil {
		if err := a.Filter.Check(); err != nil {
			return nil, bad("%v", err)
		}
	}
	if c.Who.Level < Operator && (private[a.Sort] || private[a.Group] || asksPrivate(a.Filter)) {
		return nil, fail{403, "that column is about other people, so your account cannot use it", nil}
	}
	all := s.lib(c).Rows(a.Level)
	words := strings.Fields(strings.ToLower(a.Q))
	only := map[string]bool{}
	for _, k := range a.Only {
		only[k] = true
	}
	rs, unsure := []*core.Row{}, 0
	for _, r := range all {
		if len(only) > 0 && !only[r.Key] {
			continue
		}
		if t := r.Search(c.Who.Level >= Operator); !every(words, t) {
			continue
		}
		switch a.Filter.Test(r) {
		case core.Yes:
			rs = append(rs, r)
		case core.Unknown:
			unsure++
		}
	}
	field := a.Sort
	if field == "" {
		field = "title"
	}
	core.Sort(rs, field, a.Desc)
	var gs []Group
	if a.Group != "" {
		if core.Fields[a.Group] == "" {
			return nil, bad("that column cannot be grouped")
		}
		name := func(r *core.Row) string { return core.Say(r, a.Group) }
		sort.SliceStable(rs, func(i, j int) bool { return core.Natural(name(rs[i]), name(rs[j])) })
		for i, r := range rs {
			n := name(r)
			if len(gs) == 0 || gs[len(gs)-1].Name != n {
				gs = append(gs, Group{Name: n, Start: i})
			}
			g := &gs[len(gs)-1]
			g.Count, g.Size = g.Count+1, g.Size+r.Size
		}
	}
	var size int64
	keys := []string{}
	for _, r := range rs {
		size += r.Size
		if a.Keys {
			keys = append(keys, r.Key)
		}
	}
	if a.Limit <= 0 || a.Limit > 500 {
		a.Limit = 100
	}
	n := len(rs)
	lo := min(max(0, a.Offset), n)
	return map[string]any{"rows": hide(c.Who, rs[lo:min(n, lo+a.Limit)]), "total": n, "size": size, "of": len(all), "unsure": unsure, "groups": gs, "keys": keys, "ver": s.E.Ver.Load()}, nil
}

func every(ws []string, t string) bool {
	for _, w := range ws {
		if !strings.Contains(t, w) {
			return false
		}
	}
	return true
}

type SourceShow struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Kind    string     `json:"kind"`
	Family  string     `json:"family"`
	At      *time.Time `json:"at"`
	Trouble string     `json:"trouble,omitempty"`
	Held    bool       `json:"held,omitempty"` // it suddenly shrank, and waits for the owner's word
	Off     bool       `json:"off,omitempty"`
	Counts  []string   `json:"counts"`
}

func (s *Server) sources() []SourceShow {
	out := []SourceShow{}
	have := map[string]*core.Source{}
	for _, x := range s.E.Lib().W.Sources {
		have[x.ID] = x
	}
	for _, c := range s.E.Conns() {
		o := SourceShow{ID: c.ID, Name: c.Name, Kind: c.Kind, Off: c.Off, Held: s.E.Held(c.ID), Counts: []string{}}
		if k := adapter.Find(c.Kind); k != nil {
			o.Family = k.Family
		}
		if x := have[c.ID]; x != nil {
			o.Trouble = x.Trouble
			if n := x.Snap; n != nil {
				o.At = &n.At
				for _, z := range []struct {
					n    int
					w, p string
				}{{len(n.Jobs), "download", "downloads"}, {len(n.Titles), "title", "titles"}, {len(n.Items), "item", "items"}, {len(n.Requests), "request", "requests"}, {len(n.Users), "person", "people"}} {
					if z.n > 0 {
						o.Counts = append(o.Counts, fmt.Sprintf("%d %s", z.n, map[bool]string{true: z.w, false: z.p}[z.n == 1]))
					}
				}
			}
		}
		out = append(out, o)
	}
	return out
}

func (s *Server) home(c *call) (any, error) {
	n, twice := 0, map[string]bool{}
	for _, f := range s.E.Trouble() {
		if f.Gone || f.Kind == "copies" && twice[f.Title] { // a season stored twice is one problem
			continue
		}
		twice[f.Title] = twice[f.Title] || f.Kind == "copies"
		n++
	}
	var run *OpShow
	stuck := []*OpShow{}
	var ops []core.Op
	if c.Who.Level >= Operator {
		ops = s.E.Ops()
	}
	for i := range ops {
		switch ops[i].State {
		case "running":
			run = s.opShow(&ops[i])
		case "unsure":
			stuck = append(stuck, s.opShow(&ops[i]))
		}
	}
	type root struct {
		Label   string `json:"label"`
		Problem string `json:"problem"`
	}
	rs := []root{}
	for _, r := range s.E.Lib().W.Roots {
		if !r.OK {
			rs = append(rs, root{r.Label, r.Problem})
		}
	}
	sh := s.E.ShelvesFor(s.lib(c))
	for i := range sh {
		if c.Who.Level >= Operator && sh[i].Waiting > 0 {
			sh[i].Early = s.E.Early(c.Context(), sh[i].Pool)
		}
	}
	if c.Who.Level < Operator {
		for i := range sh {
			for j := range sh[i].Spines {
				sh[i].Spines[j].Why = nil
			}
		}
	}
	leaving := []core.Proposal{}
	for _, p := range s.E.Proposals() {
		if p.State == "waiting" {
			leaving = append(leaving, p)
		}
	}
	asks := []core.Mark{}
	if c.Who.Level >= Operator {
		asks = s.asks()
	}
	return map[string]any{"leaving": len(leaving), "asks": asks, "shelves": sh, "sources": s.sources(), "trouble": n, "running": run, "unsure": stuck, "folders": rs, "hanging": s.E.Hanging.Load(), "ver": s.E.Ver.Load(), "now": s.E.Clock()}, nil
}

func (s *Server) routes() map[string]route {
	m := map[string]route{
		"GET me": {0, s.me}, "POST first": {0, s.makeFirst}, "POST login": {0, s.doLogin}, "POST logout": {Viewer, s.logout}, "POST password": {Viewer, s.password},
		"GET home": {Viewer, s.home},
		"GET tick": {Viewer, func(c *call) (any, error) {
			return map[string]any{"ver": s.E.Ver.Load(), "at": s.E.Clock()}, nil
		}},
		"POST rows":  {Viewer, s.list},
		"GET fields": {Viewer, func(c *call) (any, error) { return core.Fields, nil }},
		"GET detail": {Viewer, func(c *call) (any, error) {
			d := s.lib(c).Detail(c.URL.Query().Get("row"))
			if d == nil {
				return nil, fail{404, "that is not in the library any more", nil}
			}
			d.Row = hide(c.Who, []*core.Row{d.Row})[0]
			d.Parts = hide(c.Who, d.Parts)
			if x := s.E.Lib().Scope(d.Row.Key); x != nil && x.T != nil {
				d.Art = s.E.Hue(x.T.Key)
			}
			if c.Who.Level < Operator {
				d.Requests = nil
				for i := range d.Lone {
					if d.Lone[i].Kind == "request" {
						d.Lone[i].Name = "someone"
					}
				}
			}
			return d, nil
		}},
		"GET art": {Viewer, func(c *call) (any, error) {
			_, key, _ := strings.Cut(c.URL.Query().Get("row"), ":") // a season or a file shows the cover of its title
			if x := s.E.Lib().Scope(c.URL.Query().Get("row")); x != nil && x.T != nil {
				key = x.T.Key
			}
			s.easel <- struct{}{} // a wall of covers must not flood the programs they come from
			b, err := s.cover(c, key)
			<-s.easel
			if err != nil {
				return nil, fail{404, err.Error(), nil}
			}
			c.W.Header().Set("Content-Type", "image/jpeg")
			c.W.Header().Set("Cache-Control", "private, max-age=86400")
			c.W.Write(b)
			return nil, nil
		}},
		"POST suggest": {Operator, func(c *call) (any, error) {
			var g core.Goal
			if err := c.into(&g); err != nil {
				return nil, err
			}
			if err := g.Filter.Check(); err != nil {
				return nil, err
			}
			return s.E.SuggestTo(s.lib(c), g), nil
		}},
		"POST preview": {Operator, func(c *call) (any, error) {
			var x core.Choice
			if err := c.into(&x); err != nil {
				return nil, err
			}
			p, err := s.E.Preview(c.Context(), c.Who.Name, x)
			if err != nil {
				return nil, err
			}
			return s.planShow(p), nil
		}},
		"POST whatif": {Operator, func(c *call) (any, error) { // a quick look at what is already known; nothing is frozen
			var x core.Choice
			if err := c.into(&x); err != nil {
				return nil, err
			}
			p := s.planShow(s.E.Lib().Plan(x))
			p.Steps = []StepShow{}
			return p, nil
		}},
		"POST preview/bin": {Operator, func(c *call) (any, error) {
			var x struct {
				Kind string   `json:"kind"`
				Rows []string `json:"rows"`
				Op   string   `json:"op"`

				Jobs    string `json:"jobs"` // remove: also put the downloads back
				Manager string `json:"manager"`
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if x.Kind != "restore" && x.Kind != "empty" {
				return nil, bad("choose to restore or to empty")
			}
			if x.Op != "" {
				for _, b := range s.E.Bin() {
					if b.State == "here" && !b.Pin && strings.HasPrefix(b.Op, x.Op) {
						x.Rows = append(x.Rows, b.ID)
					}
				}
			}
			p, err := s.E.PreviewBin(c.Context(), c.Who.Name, x.Kind, core.Choice{Rows: x.Rows, How: core.How{Jobs: x.Jobs, Manager: x.Manager}})
			if err != nil {
				return nil, err
			}
			return s.planShow(p), nil
		}},
		"GET slim":        {Operator, func(c *call) (any, error) { return s.E.Slim(), nil }},
		"GET slim/offers": {Operator, func(c *call) (any, error) { return s.E.Smaller(c.Context(), c.URL.Query().Get("row")) }},
		"POST preview/swap": {Operator, func(c *call) (any, error) { // back undoes a swap from wherever it has got to
			var x struct{ Row, Get, Back string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			kind, ch := "replace", core.Choice{Rows: []string{x.Row}, Get: x.Get}
			if x.Back != "" {
				kind, ch = "unreplace", core.Choice{Rows: []string{x.Back}}
			}
			p, err := s.E.PreviewSwap(c.Context(), c.Who.Name, kind, ch)
			if err != nil {
				return nil, err
			}
			return s.planShow(p), nil
		}},
		"POST preview/join": {Operator, func(c *call) (any, error) {
			var x struct{ Pairs [][2]string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			rows := []string{}
			for _, k := range x.Pairs {
				rows = append(rows, k[0], k[1])
			}
			p, err := s.E.PreviewJoin(c.Context(), c.Who.Name, rows...)
			if err != nil {
				return nil, err
			}
			return s.planShow(p), nil
		}},
		"POST run": {Operator, func(c *call) (any, error) {
			var x struct{ Plan string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			o, err := s.E.Run(c.Context(), c.Who.Name, x.Plan)
			var ch core.Changed
			if errors.As(err, &ch) {
				return nil, fail{409, err.Error(), s.planShow(ch.Plan)}
			}
			if err != nil {
				return nil, err
			}
			return s.opShow(o), nil
		}},
		"GET ops": {Operator, func(c *call) (any, error) {
			os := s.E.Ops()
			sort.Slice(os, func(i, j int) bool { return os[i].Started.After(os[j].Started) })
			out := []*OpShow{}
			for i := range os {
				if i < 200 {
					out = append(out, s.opShow(&os[i]))
				}
			}
			return out, nil
		}},
		"GET op": {Operator, func(c *call) (any, error) {
			o, err := s.E.Op(c.URL.Query().Get("id"))
			if err != nil {
				return nil, fail{404, "there is no such cleanup", nil}
			}
			if c.URL.Query().Get("file") != "" {
				c.W.Header().Set("Content-Disposition", `attachment; filename="outtakarr-`+o.Started.Format("2006-01-02")+"-"+o.ID[:min(8, len(o.ID))]+`.json"`)
			}
			return s.opShow(o), nil
		}},
		"POST settle": {Operator, func(c *call) (any, error) {
			var x struct {
				ID    string
				Force bool
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			o, err := s.E.Settle(c.Context(), x.ID, c.Who.Name, x.Force)
			if err != nil {
				return nil, err
			}
			return s.opShow(o), nil
		}},
		"GET bin": {Operator, func(c *call) (any, error) {
			type item struct {
				ID      string    `json:"id"`
				Op      string    `json:"op"`
				Title   string    `json:"title"`
				Row     string    `json:"row"`
				Shown   string    `json:"shown"`
				Size    int64     `json:"size"`
				At      time.Time `json:"at"`
				Expires time.Time `json:"expires"`
				State   string    `json:"state"`
				Pin     bool      `json:"pin,omitempty"`
				Hold    bool      `json:"hold,omitempty"`
				File    int       `json:"file"` // names of the same file share a number, because its space comes back once
			}
			out, files := []item{}, map[string]int{}
			for _, b := range s.E.Bin() {
				k := fmt.Sprint(b.Host, b.Want.Dev, " ", b.Want.Ino)
				if files[k] == 0 {
					files[k] = len(files) + 1
				}
				out = append(out, item{b.ID, b.Op, b.Title, "t:" + b.Key, b.Shown, b.Alloc, b.At, b.Expires, b.State, b.Pin, b.Hold, files[k]})
			}
			sort.Slice(out, func(i, j int) bool { return out[i].Expires.Before(out[j].Expires) })
			return out, nil
		}},
		"GET trouble": {Operator, func(c *call) (any, error) { return s.E.Trouble(), nil }},
		"POST dismiss": {Operator, func(c *call) (any, error) {
			var x struct {
				ID   string
				Back bool
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.Dismiss(x.ID, !x.Back)
		}},
		"POST sync": {Operator, func(c *call) (any, error) {
			if !s.syncing.TryLock() {
				return ok, nil
			}
			defer s.syncing.Unlock()
			s.E.SyncAll(context.WithoutCancel(c.Context()))
			return s.home(c)
		}},
		"POST believe": {Admin, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.Believe(x.ID)
		}},
		"POST mark": {Viewer, s.mark}, "POST unmark": {Operator, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			err := s.E.DB.Del("mark", x.ID)
			s.E.Rebuild()
			return ok, err
		}},
		"GET trends": {Operator, s.trends},
	}
	maps.Copy(m, s.admin())
	maps.Copy(m, s.setup())
	maps.Copy(m, s.streetRoutes())
	maps.Copy(m, s.pressRoutes())
	maps.Copy(m, s.plexRoutes())
	maps.Copy(m, s.gameRoutes())
	maps.Copy(m, s.tellerRoutes())
	maps.Copy(m, s.linkRoutes())
	return m
}

func (s *Server) mark(c *call) (any, error) {
	var m core.Mark
	if err := c.into(&m); err != nil {
		return nil, err
	}
	if !contains([]string{"keep", "waive", "freeleech", "notfree", "ask"}, m.Kind) {
		return nil, bad("that is not something Outtakarr can remember")
	}
	if m.Kind != "ask" && c.Who.Level < Operator {
		return nil, fail{403, "you can ask to keep something, but only an operator can decide it", nil}
	}
	x := s.E.Lib().Scope(m.Row)
	if x == nil {
		return nil, bad("that is not in the library any more")
	}
	if (m.Kind == "waive" || m.Kind == "freeleech" || m.Kind == "notfree") && x.Job == nil {
		return nil, bad("that is for a single download")
	}
	if m.Name = s.E.Lib().Detail(m.Row).Row.Title; m.Name == "" {
		m.Name = m.Row
	}
	if len(m.Why) > 300 {
		m.Why = m.Why[:300]
	}
	m.ID, m.By, m.At = core.NewID(), c.Who.Name, s.E.Clock()
	if err := s.E.DB.Put("mark", m.ID, m); err != nil {
		return nil, err
	}
	s.E.Rebuild()
	if m.Kind == "ask" {
		x := s.E.Lib().Scope(m.Row)
		s.E.Tell("ask", "Somebody would like to keep "+m.Name, "Open Outtakarr to answer.", m.By+" asked for it to stay. "+m.Why, x != nil && x.T != nil && x.T.Priv)
	}
	return m, nil
}

func (s *Server) trends(c *call) (any, error) {
	space, up := s.E.Trends()
	return map[string]any{"space": space, "upload": up}, nil
}

// me also tells a fresh install that it has no accounts yet.
func (s *Server) me(c *call) (any, error) {
	o := map[string]any{"version": s.Version, "demo": s.Open, "was": s.Was, "fresh": !s.Open && len(s.users()) == 0}
	if c.Who != nil {
		set := s.E.Settings()
		o["name"], o["role"], o["setup"], o["away"], o["now"] = c.Who.Name, c.Who.Role, !set.SetupDone, s.E.IsAway(), s.E.Clock()
		if c.Who.Level >= Operator { // what a cleanup starts from
			o["how"], o["binDays"] = set.How, set.BinDays
		}
	}
	return o, nil
}

func (s *Server) makeFirst(c *call) (any, error) {
	var x struct{ Code, Name, Password string }
	if err := c.into(&x); err != nil {
		return nil, err
	}
	s.first.Lock()
	defer s.first.Unlock()
	now := time.Now()
	if s.Open || len(s.users()) > 0 {
		return nil, fail{403, "the first account already exists", nil}
	}
	if !s.g.try("first", 10, now) {
		return nil, fail{429, "too many tries; wait fifteen minutes", nil}
	}
	if s.Code == "" || subtle.ConstantTimeCompare([]byte(strings.ToLower(strings.TrimSpace(x.Code))), []byte(s.Code)) != 1 {
		return nil, bad("that is not the setup code shown in the terminal")
	}
	u := User{Name: x.Name, Role: "admin"}
	if err := s.saveUser(u, x.Password); err != nil {
		return nil, err
	}
	u, _ = s.user(strings.TrimSpace(x.Name))
	if s.Used != nil {
		s.Used()
	}
	return ok, s.signIn(c.W, c.Request, u)
}

func (s *Server) doLogin(c *call) (any, error) {
	var x struct{ Name, Password string }
	if err := c.into(&x); err != nil {
		return nil, err
	}
	if err := s.login(c.W, c.Request, x.Name, x.Password); err != nil {
		return nil, fail{401, err.Error(), nil}
	}
	return ok, nil
}

func (s *Server) logout(c *call) (any, error) {
	s.E.DB.Del("session", c.Who.Session)
	for _, n := range []string{s.cookie(c.Request), "reclaimarr"} {
		http.SetCookie(c.W, &http.Cookie{Name: n, Path: s.Base + "/", MaxAge: -1, HttpOnly: true})
	}
	return ok, nil
}

func (s *Server) password(c *call) (any, error) {
	var x struct{ Old, New string }
	if err := c.into(&x); err != nil {
		return nil, err
	}
	if strings.Contains(c.Who.Name, " (") || s.Open {
		return nil, bad("sign in on the page to change a password")
	}
	if err := s.login(c.W, c.Request, c.Who.Name, x.Old); err != nil {
		return nil, bad("the old password is not right")
	}
	u, _ := s.user(c.Who.Name)
	if err := s.saveUser(u, x.New); err != nil {
		return nil, err
	}
	s.E.Took(u.Name)
	s.dropSessions(u.Name, "")
	return ok, s.signIn(c.W, c.Request, u)
}

var _ = model.Movie
