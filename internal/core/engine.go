package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

type Engine struct {
	looking sync.Mutex // one look at the drives at a time, so an older one never lands on top of a newer one
	DB      *store.DB
	Clock   func() time.Time
	Hook    func(point string, s *Step) error // tests use this to simulate a crash
	Make    func(adapter.Conn) (adapter.Adapter, error)
	Demo    bool
	Seek    []string     // where to look for folders the programs know by another name
	Ver     atomic.Int64 // goes up whenever the picture changes

	Covers  string      // where posters are kept; empty means they are not
	Hanging atomic.Bool // posters are being fetched right now

	mu       sync.RWMutex
	set      Settings
	conns    []adapter.Conn
	ads      map[string]adapter.Adapter
	hosts    map[string]fsx.FS
	snaps    map[string]*model.Snapshot
	trouble  map[string]string
	hold     map[string]*model.Snapshot // a suspiciously small answer waiting for the owner's word
	ours     map[string]int             // how many entries we ourselves just removed from a source
	inv      map[string][]fsx.Entry
	invAt    map[string]time.Time
	roots    []fsx.RootInfo
	streams  map[string][]model.Stream
	streamX  map[string]string
	lib      *Library
	busy     map[string]bool
	doubts   map[string]int  // how often
	unsure   map[string]bool // connections of which it is not certain that the people in them are who they were; also in the database
	building sync.Mutex
	taking   sync.Mutex // one answer is taken in at a time, and never while its connection is being changed

	run     sync.Mutex                                             // one set of changes at a time
	vote    sync.Mutex                                             // somebody is answering a proposal, or it is about to run
	Tell    func(kind, title, text, personal string, private bool) // tests listen in here
	setting sync.Mutex                                             // held while settings change
	sought  sought

	mem memory // the evenings

	away    atomic.Bool // see Hold
	wishing sync.Mutex

	tasting   sync.Mutex // one try at a time
	shrinking sync.Mutex // the record of something being made smaller is being changed
	watched   time.Time  // when it was last asked whether somebody is watching
}

func NewEngine(db *store.DB) (*Engine, error) {
	e := &Engine{DB: db, Clock: func() time.Time { return time.Now().UTC() }, Make: adapter.New, ads: map[string]adapter.Adapter{}, hosts: map[string]fsx.FS{}, snaps: map[string]*model.Snapshot{}, trouble: map[string]string{}, hold: map[string]*model.Snapshot{}, ours: map[string]int{}, inv: map[string][]fsx.Entry{}, invAt: map[string]time.Time{}, streams: map[string][]model.Stream{}, streamX: map[string]string{}, busy: map[string]bool{}, unsure: map[string]bool{}, doubts: map[string]int{}}
	e.Tell = func(k, t, x, who string, p bool) { e.tell(k, t, x, who, p, "") }
	e.set = Defaults()
	views := e.set.Views
	e.set.Views = nil // a saved list never lands on top of the one that comes with the program
	if db.Dir != "" {
		e.Covers = filepath.Join(db.Dir, "covers")
	}
	if err := db.Get("settings", "main", &e.set); err != nil && !errors.Is(err, store.ErrNone) {
		return nil, err
	}
	if e.set.Views == nil {
		e.set.Views = views
	}
	for i := range e.set.Notify {
		sec, err := db.Unseal(e.set.Notify[i].Secret["sealed"])
		if err != nil {
			log.Printf("notifications to %s: %v", e.set.Notify[i].Name, err)
		}
		e.set.Notify[i].Secret = sec
	}
	return e, nil
}

// Start loads the last good information and settles anything that was cut off.
func (e *Engine) Start(ctx context.Context) error {
	if e.IsAway() {
		return e.LookAgain()
	}
	e.mu.Lock()
	e.hosts["local"] = &fsx.Local{Roots: func() []fsx.Root { return e.rootsOf("local") }}
	e.mu.Unlock()
	return e.Load(ctx)
}

func (e *Engine) Load(ctx context.Context) error {
	if e.IsAway() {
		return e.LookAgain()
	}
	cs, err := store.All[adapter.Conn](e.DB, "conn")
	if err != nil {
		return err
	}
	hs, err := store.All[HostConf](e.DB, "host")
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.conns = nil
	for _, c := range cs {
		if doubt := false; e.DB.Get("unsure", c.ID, &doubt) == nil && doubt {
			e.unsure[c.ID] = true
		}
		sec, err := e.DB.Unseal(c.Secret["sealed"])
		if err != nil {
			e.trouble[c.ID] = err.Error()
		}
		c.Secret = sec
		e.conns = append(e.conns, c)
		if e.ads[c.ID] == nil {
			if a, err := e.Make(c); err == nil {
				e.ads[c.ID] = a
			} else {
				e.trouble[c.ID] = err.Error()
			}
		}
		if e.snaps[c.ID] == nil {
			var s model.Snapshot
			if e.DB.Get("snap", c.ID, &s) == nil {
				e.snaps[c.ID] = &s
			}
		}
	}
	for _, h := range hs {
		if e.hosts[h.ID] == nil {
			if f, err := h.open(e); err == nil {
				e.hosts[h.ID] = f
			}
		}
	}
	for _, r := range e.set.Roots {
		if e.inv[r.ID] == nil {
			var es []fsx.Entry
			if e.DB.Get("inv", r.ID, &es) == nil {
				e.inv[r.ID] = es
			}
		}
	}
	e.mu.Unlock()
	e.look(ctx)
	e.rebuild()
	return e.recover(ctx)
}

func (e *Engine) SetFS(host string, f fsx.FS) { e.mu.Lock(); e.hosts[host] = f; e.mu.Unlock() }

func (e *Engine) rootsOf(host string) []fsx.Root {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var out []fsx.Root
	for _, r := range e.set.Roots {
		if r.Host == host {
			out = append(out, r)
		}
	}
	return out
}

// Settings hands out a copy of its own, so nobody can change the live ones by accident.
func (e *Engine) Settings() (s Settings) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	b, _ := json.Marshal(e.set)
	json.Unmarshal(b, &s)
	return s
}

// SaveSettings replaces all of them.
func (e *Engine) SaveSettings(x Settings) error {
	return e.Change(func(s *Settings) error { *s = x; return nil })
}

// Change is the only way settings change: one at a time, each starting from what the last one left.
func (e *Engine) Change(f func(s *Settings) error) error {
	if e.IsAway() {
		return ErrAway
	}
	e.setting.Lock()
	defer e.setting.Unlock()
	s := e.Settings()
	s.Roots, s.Keep, s.Seeding, s.Views = slices.Clone(s.Roots), slices.Clone(s.Keep), slices.Clone(s.Seeding), slices.Clone(s.Views)
	s.Automatic.Rules = slices.Clone(s.Automatic.Rules) // readers still hold the old ones
	if err := f(&s); err != nil {
		return err
	}
	s.Rev = e.Settings().Rev + 1
	d := s
	d.Notify = append([]Destination{}, s.Notify...)
	for i := range d.Notify {
		d.Notify[i].Secret = map[string]string{"sealed": e.DB.Seal(d.Notify[i].Secret)}
	}
	if err := e.DB.Put("settings", "main", d); err != nil {
		return err
	}
	e.mu.Lock()
	e.set = s
	e.mu.Unlock()
	e.look(context.Background())
	e.rebuild()
	return nil
}

func (e *Engine) Conns() []adapter.Conn {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return append([]adapter.Conn{}, e.conns...)
}

func (e *Engine) Conn(id string) (adapter.Conn, bool) {
	for _, c := range e.Conns() {
		if c.ID == id {
			return c, true
		}
	}
	return adapter.Conn{}, false
}

func (e *Engine) SaveConn(c adapter.Conn) error {
	if e.IsAway() {
		return ErrAway
	}
	e.taking.Lock()
	defer e.taking.Unlock()
	if err := e.doubt(c.ID); err != nil { // until its next answer nobody knows whether it is still the same server
		return err
	}
	d := c
	d.Secret = map[string]string{"sealed": e.DB.Seal(c.Secret)}
	if err := e.DB.Put("conn", c.ID, d); err != nil {
		return err
	}
	e.mu.Lock()
	delete(e.ads, c.ID)
	delete(e.trouble, c.ID)
	e.mu.Unlock()
	return e.Load(context.Background())
}

func (e *Engine) DropConn(id string) error {
	e.taking.Lock()
	defer e.taking.Unlock()
	for _, k := range []string{"conn", "snap"} {
		if err := e.DB.Del(k, id); err != nil {
			return err
		}
	}
	e.mu.Lock()
	delete(e.ads, id)
	delete(e.snaps, id)
	delete(e.trouble, id)
	delete(e.hold, id)
	e.mu.Unlock()
	return e.Load(context.Background())
}

func (e *Engine) Adapter(id string) adapter.Adapter {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.ads[id]
}
func (e *Engine) FS(host string) fsx.FS { e.mu.RLock(); defer e.mu.RUnlock(); return e.hosts[host] }

func (e *Engine) Lib() *Library { e.mu.RLock(); defer e.mu.RUnlock(); return e.lib }

// look reads folder health and free space from every machine.
func (e *Engine) look(ctx context.Context) []fsx.RootInfo {
	if e.IsAway() {
		return e.oldRoots()
	}
	e.looking.Lock()
	defer e.looking.Unlock()
	e.mu.RLock()
	hosts := map[string]fsx.FS{}
	for k, v := range e.hosts {
		hosts[k] = v
	}
	e.mu.RUnlock()
	var all []fsx.RootInfo
	for _, r := range e.Settings().Roots { // folders on a machine that is not connected still exist and still have rules
		if _, ok := hosts[r.Host]; !ok {
			hosts[r.Host] = nil
		}
	}
	for id, h := range hosts {
		want := e.rootsOf(id)
		if len(want) == 0 {
			continue
		}
		var is []fsx.RootInfo
		err := errors.New("not connected")
		if h != nil {
			c, cancel := context.WithTimeout(ctx, 20*time.Second)
			is, err = h.Info(c)
			cancel()
		}
		got := map[string]fsx.RootInfo{}
		for _, i := range is {
			got[i.ID] = i
		}
		for _, r := range want {
			i, ok := got[r.ID]
			if err != nil || !ok {
				i = fsx.RootInfo{Problem: "That machine is not answering."}
				for _, o := range e.oldRoots() { // keep what we knew about its disk
					if o.ID == r.ID {
						i.Pool, i.Total, i.Free, i.FSType, i.Fuzzy = o.Pool, o.Total, o.Free, o.FSType, o.Fuzzy
					}
				}
			}
			i.Root = r
			all = append(all, i)
		}
	}
	e.mu.Lock()
	e.roots = all
	e.mu.Unlock()
	return all
}

func (e *Engine) oldRoots() []fsx.RootInfo { e.mu.RLock(); defer e.mu.RUnlock(); return e.roots }

func family(kind string) string {
	if k := adapter.Find(kind); k != nil {
		return k.Family
	}
	return "extra"
}

// holds: this kind of program can have downloads, so while it is silent there may be one nobody sees.
func holds(kind string) bool {
	k := adapter.Find(kind)
	return k != nil && (k.Family == "downloads" || k.Holds)
}

func (e *Engine) world() *World {
	marks, _ := store.All[Mark](e.DB, "mark")
	ends := map[string]time.Time{}
	es, _ := store.All[EndDate](e.DB, "end")
	for _, x := range es {
		ends[x.Request] = x.At
	}
	locks, house := e.locks(), e.Eyes("")
	if a := e.Alone(); a != "" {
		house.See[a] = "*"
	}
	paid, back := e.paid(), e.returns()
	pins := map[string]uint64{}
	for _, b := range e.Bin() {
		if b.Pin {
			pins[pinKey(b.Host, b.Want)]++
		}
	}
	swapping := map[string]bool{}
	for _, x := range e.Swaps() {
		if x.busy() && len(x.Row) > 2 {
			swapping[strings.Split(x.Row[2:], sep)[0]] = true
		}
	}
	pressing := map[string]bool{}
	for _, x := range e.Shrinks() {
		for _, f := range x.Files {
			if x.busy() {
				pressing[f.Host+"|"+f.Path] = true
			}
		}
	}
	e.mu.RLock()
	defer e.mu.RUnlock()
	w := &World{Swapping: swapping, Pressing: pressing, Now: e.Clock(), Set: e.set, Roots: e.roots, Inv: map[string][]fsx.Entry{}, InvAt: e.invAt, Streams: map[string][]model.Stream{}, StreamX: map[string]string{}, Marks: marks, Ends: ends, Locks: locks, Pins: pins, Paid: paid, House: house, Back: back}
	for k, v := range e.inv {
		w.Inv[k] = v
	}
	for k, v := range e.streams {
		w.Streams[k] = v
	}
	for k, v := range e.streamX {
		w.StreamX[k] = v
	}
	for _, c := range e.conns {
		if c.Off {
			continue
		}
		f := family(c.Kind)
		w.Sources = append(w.Sources, &Source{ID: c.ID, Kind: c.Kind, Name: c.Name, Family: f, Host: c.Host, Mappings: c.Mappings, Holds: holds(c.Kind), Optional: f == "extra" || f == "requests", Trouble: e.trouble[c.ID], Snap: e.snaps[c.ID]})
	}
	return w
}

type EndDate struct {
	Request string    `json:"request"`
	At      time.Time `json:"at"`
}

func (e *Engine) rebuild() *Library {
	e.building.Lock() // one after the other, so what is known last is what stays
	defer e.building.Unlock()
	l := Build(e.world())
	e.mu.Lock()
	e.lib = l
	e.mu.Unlock()
	e.Ver.Add(1)
	return l
}

func (e *Engine) Rebuild() { e.rebuild() }

// Sync refreshes one source. On any doubt the last good information stays.
func (e *Engine) Sync(ctx context.Context, id string) (err error) {
	for range 5 { // changed while it was being read: read it again as it is now
		if err = e.sync(ctx, id); err != errStale {
			return err
		}
	}
	return err
}

var errStale = errors.New("the connection was changed while it was being read")

func (e *Engine) sync(ctx context.Context, id string) error {
	c, ok := e.Conn(id)
	if !ok || c.Off {
		return nil
	}
	e.mu.Lock()
	if e.busy[id] {
		e.mu.Unlock()
		return nil
	}
	e.busy[id] = true
	a, prev := e.ads[id], e.snaps[id]
	e.mu.Unlock()
	defer func() { e.mu.Lock(); delete(e.busy, id); e.mu.Unlock() }()
	if a == nil {
		return errors.New("not connected")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	s, err := a.Fetch(ctx, prev)
	if err != nil {
		if now, ok := e.Conn(id); !ok || !reflect.DeepEqual(now, c) {
			return errStale
		}
		return e.fail(c, err)
	}
	return e.accept(c, s, false)
}

func (e *Engine) fail(c adapter.Conn, err error) error {
	msg := adapter.Redact(err.Error())
	e.mu.Lock()
	was := e.trouble[c.ID]
	e.trouble[c.ID] = msg
	e.mu.Unlock()
	if was == "" {
		log.Printf("%s: %s", c.Name, msg)
	}
	return err
}

func (e *Engine) accept(c adapter.Conn, s *model.Snapshot, sure bool) error {
	e.taking.Lock()
	defer e.taking.Unlock()
	if now, ok := e.Conn(c.ID); !ok || !reflect.DeepEqual(now, c) { // this is an answer to a question nobody asks any more
		return errStale
	}
	s.Conn, s.At = c.ID, e.Clock()
	if err := e.sameServer(c, s); err != nil {
		return err
	}
	e.mu.Lock()
	prev := e.snaps[c.ID]
	ours := e.ours[c.ID]
	e.mu.Unlock()
	if prev != nil && !sure {
		was, now := prev.Count()-ours, s.Count() // only what we removed ourselves may be missing without question
		if was > 0 && now == 0 || was >= 20 && now*2 < was {
			e.mu.Lock()
			e.hold[c.ID] = s
			e.mu.Unlock()
			return e.fail(c, fmt.Errorf("it suddenly lists %d things instead of %d. The last good information is kept until you say whether that is right", now, was))
		}
	}
	if prev != nil {
		e.vanished(c, prev, s)
	}
	if err := e.DB.Put("snap", c.ID, s); err != nil {
		return err
	}
	e.mu.Lock()
	e.snaps[c.ID] = s
	delete(e.trouble, c.ID)
	delete(e.hold, c.ID)
	delete(e.ours, c.ID)
	doubt := e.unsure[c.ID]
	e.mu.Unlock()
	if doubt { // now everything here is from the server that answers
		if err := e.DB.Del("unsure", c.ID); err != nil {
			return err
		}
		e.mu.Lock()
		delete(e.unsure, c.ID)
		e.streams[c.ID] = faceless(e.streams[c.ID])
		e.mu.Unlock()
	}
	return nil
}

// doubt keeps a connection's people from being taken for anybody, also after a restart, until an answer is taken in.
func (e *Engine) doubt(id string) error {
	if err := e.DB.Put("unsure", id, true); err != nil {
		return err
	}
	e.mu.Lock()
	e.unsure[id] = true
	e.doubts[id]++
	e.streams[id] = faceless(e.streams[id])
	e.mu.Unlock()
	return nil
}

// faceless keeps what is playing, because that protects it, and forgets who plays it.
func faceless(ss []model.Stream) []model.Stream {
	out := slices.Clone(ss)
	for i := range out {
		out[i].User, out[i].UserID = "", ""
	}
	return out
}

func (e *Engine) doubted(id string) bool { e.mu.RLock(); defer e.mu.RUnlock(); return e.unsure[id] }

// sameServer notices when a connection starts speaking to another server. The same numbers mean other people there, so
// everybody it knew until then is put under a name of that server's own, together with their evenings. Whoever they
// belong to keeps them, and nobody on the new server gets them.
func (e *Engine) sameServer(c adapter.Conn, s *model.Snapshot) error {
	is, was := s.Machine, e.Machine(c.ID)
	if is == "" { // it does not say
		if was != "" && !strings.HasPrefix(was, "at:") && !e.doubted(c.ID) {
			return nil
		}
		is = "at:" + artID(c.Kind+"\x00"+c.URL+"\x00"+c.Options["folder"]) // so its address has to do
	}
	if was == is {
		return nil
	}
	if was == "" {
		return e.DB.Put("machine", c.ID, is)
	}
	if err := e.doubt(c.ID); err != nil {
		return err
	}
	e.mu.Lock()
	if x := e.snaps[c.ID]; x != nil { // should its answer have to wait, what stays is without anybody's name on it
		n := *x
		n.Users, n.Plays, n.Past, n.Items = nil, nil, nil, slices.Clone(x.Items)
		for i := range n.Items {
			n.Items[i].Watch, n.Items[i].Fav = nil, nil
		}
		e.snaps[c.ID] = &n
	}
	e.mu.Unlock()
	defer e.rebuild() // so nobody is still in there under their old name
	aside := func(machine string) string { return c.ID + "~" + artID(machine)[:8] }
	if err := e.rename(c.ID, aside(was)); err != nil {
		return err
	}
	if err := e.DB.Put("machine", c.ID, is); err != nil {
		return err
	}
	return e.rename(aside(is), c.ID) // it was only away, and here are its people again
}

// rename moves everything about the accounts of one connection to another name.
func (e *Engine) rename(from, to string) error {
	now := func(a string) string {
		if id, had := strings.CutPrefix(a, from+"|"); had {
			return to + "|" + id
		}
		return a
	}
	moved := map[string]string{} // by what is left of them in a forgotten evening
	for _, l := range e.Lights() {
		changed := false
		for _, as := range [][]string{l.Accts, l.Was} {
			for i, a := range as {
				if n := now(a); n != a {
					as[i], moved[artID(a)], changed = n, a, true
				}
			}
		}
		if changed {
			if err := e.DB.Put("light", l.ID, l); err != nil {
				return err
			}
		}
	}
	ts, err := store.All[Trail](e.DB, "trail")
	if err != nil {
		return err
	}
	for _, t := range ts {
		if a := now(t.Acct); a != t.Acct {
			t.Acct = a
			if err := e.DB.Put("trail", t.ID, t); err != nil {
				return err
			}
		}
	}
	titles := []string{}
	if l := e.Lib(); l != nil {
		titles = sortedKeys(l.byKey)
	}
	m := e.recall()
	defer m.Unlock()
	for _, w := range m.works {
		if w.Key != "" {
			titles = append(titles, w.Key)
		}
	}
	for _, n := range m.nights {
		if now(n.Acct) != n.Acct {
			moved[artID(n.Acct)] = n.Acct
		}
	}
	quiet, again := map[string]string{}, map[string]*Night{}
	for _, a := range moved {
		for _, t := range titles {
			quiet[hush(a, t)] = hush(now(a), t)
		}
	}
	for _, n := range m.nights {
		switch a := moved[n.By]; {
		case now(n.Acct) != n.Acct:
			n.Acct = now(n.Acct)
			n.K = nightKey(n.Acct, n.Work, n.Unit)
		case n.By != "" && a != "": // forgotten: what it was cannot be read any more, so it only gets out of the way
			n.By = artID(now(a))
			if k, had := strings.CutPrefix(n.K, from+"|"); had {
				n.K = k
			} else {
				n.K = to + "|" + n.K
			}
		default:
			again[n.ID] = n
			continue
		}
		if h := quiet[n.Hush]; h != "" {
			n.Hush = h
		}
		// under another number too: the same evening told by the other server may not write over this one
		was := n.ID
		n.ID = artID(to + "\x00" + was)
		if err := e.DB.Put("night", n.ID, n); err != nil {
			return err
		}
		if err := e.DB.Del("night", was); err != nil {
			return err
		}
		again[n.ID] = n
	}
	m.nights = again
	m.byK = map[string][]*Night{}
	for _, n := range m.nights {
		m.byK[n.K] = append(m.byK[n.K], n)
	}
	for k, d := range m.dares {
		if now(d.Acct) != d.Acct {
			delete(m.dares, k)
		}
	}
	m.on = map[string]time.Time{}
	return nil
}

// Machine is which server a connection has been speaking to, also after it was forgotten and made again.
func (e *Engine) Machine(id string) (m string) {
	if e.DB.Get("machine", id, &m) != nil || m == "" {
		e.mu.RLock()
		defer e.mu.RUnlock()
		if s := e.snaps[id]; s != nil {
			return s.Machine
		}
	}
	return m
}

// Believe accepts a held answer after the owner confirms it.
func (e *Engine) Believe(id string) error {
	c, ok := e.Conn(id)
	e.mu.RLock()
	s := e.hold[id]
	e.mu.RUnlock()
	if !ok || s == nil {
		return errors.New("there is nothing waiting for an answer")
	}
	err := e.accept(c, s, true)
	e.rebuild()
	return err
}

func (e *Engine) Held(id string) bool { e.mu.RLock(); defer e.mu.RUnlock(); return e.hold[id] != nil }

// Vanish is a download that disappeared without Outtakarr doing it.
type Vanish struct {
	ID    string    `json:"id"`
	Conn  string    `json:"conn"`
	Job   string    `json:"job"`
	Name  string    `json:"name"`
	At    time.Time `json:"at"`
	Keys  []string  `json:"keys"`
	Title string    `json:"title"`
	Priv  bool      `json:"private,omitempty"`
}

func (e *Engine) vanished(c adapter.Conn, prev, now *model.Snapshot) {
	if len(prev.Jobs) == 0 {
		return
	}
	have := map[string]bool{}
	for i := range now.Jobs {
		have[now.Jobs[i].ID] = true
	}
	lib := e.Lib()
	for i := range prev.Jobs {
		j := &prev.Jobs[i]
		if have[j.ID] {
			e.DB.Del("vanish", j.Key())
			continue
		}
		var mine struct{ Op string }
		if e.DB.Get("removed", j.Key(), &mine) == nil || j.Usenet {
			continue
		}
		v := Vanish{ID: j.Key(), Conn: c.ID, Job: j.ID, Name: j.Name, At: e.Clock()}
		if lib != nil {
			if n := lib.jobs[j.Key()]; n != nil {
				for _, t := range n.Ts {
					if t.Key != "j:"+j.Key() {
						v.Keys, v.Title, v.Priv = append(v.Keys, t.Key), t.Name, v.Priv || t.Priv
						if len(n.At) > 0 {
							v.Name = n.Name
						}
					}
				}
			}
		}
		e.DB.Put("vanish", v.ID, v)
		if v.Title != "" {
			e.Tell("trouble", "A download disappeared", v.Title+" is no longer in "+c.Name+", but it is still in the library.", "", v.Priv)
		}
	}
}

// Scan reads one folder again.
func (e *Engine) Scan(ctx context.Context, root fsx.Root) error {
	f := e.FS(root.Host)
	if f == nil {
		return errors.New("that machine is not connected")
	}
	es, err := f.Scan(ctx, root.ID)
	if err != nil {
		return err
	}
	if es == nil {
		es = []fsx.Entry{}
	}
	e.DB.Put("inv", root.ID, es)
	e.mu.Lock()
	e.inv[root.ID], e.invAt[root.ID] = es, e.Clock()
	e.mu.Unlock()
	return nil
}

// SyncAll refreshes everything and takes the storage samples trends are built from.
func (e *Engine) SyncAll(ctx context.Context) {
	if e.IsAway() {
		return
	}
	var wg sync.WaitGroup
	for _, c := range e.Conns() {
		wg.Add(1)
		go func() { defer wg.Done(); e.Sync(ctx, c.ID) }()
	}
	e.look(ctx)
	for _, r := range e.Settings().Roots {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := e.Scan(ctx, r); err != nil {
				log.Printf("folder %s: %v", r.Label, err)
			}
		}()
	}
	wg.Wait()
	e.liveStreams(ctx)
	e.rebuild()
	e.Remember()
	e.rebuild() // what comes back every year is known only now
	e.sample()
}

func (e *Engine) liveStreams(ctx context.Context) {
	for _, c := range e.Conns() {
		e.mu.RLock()
		a, then := e.ads[c.ID], e.doubts[c.ID]
		e.mu.RUnlock()
		p, ok := a.(adapter.Player)
		if !ok || c.Off {
			continue
		}
		x, cancel := context.WithTimeout(ctx, 20*time.Second)
		ss, err := p.Streams(x)
		cancel()
		e.mu.Lock()
		delete(e.streamX, c.ID)
		if err != nil {
			e.streamX[c.ID] = adapter.Redact(err.Error())
		} else {
			if e.unsure[c.ID] || e.doubts[c.ID] != then { // asked of one server, and by now it may be another
				ss = faceless(ss)
			}
			e.streams[c.ID] = ss
		}
		e.mu.Unlock()
	}
}

func (e *Engine) sample() {
	now := e.Clock().Truncate(time.Hour)
	l := e.Lib()
	seen := map[string]bool{}
	for _, r := range l.W.Roots {
		if k := r.Host + "/" + r.Pool; r.OK && !seen[k] {
			seen[k] = true
			e.DB.Sample("space", k, now, r.Free, r.Total)
		}
	}
	day := e.Clock().Truncate(24 * time.Hour)
	for _, s := range l.W.Sources {
		if s.Snap == nil || s.Trouble != "" {
			continue
		}
		var up, size int64
		for i := range s.Snap.Jobs {
			if u := s.Snap.Jobs[i].Uploaded; u != nil {
				up += *u
				size += s.Snap.Jobs[i].Size
			}
		}
		if size > 0 {
			e.DB.Sample("upload", s.ID, day, up, size)
		}
	}
}

// fresh asks again about everything a selection touches, right before it is previewed or run.
func (e *Engine) fresh(ctx context.Context, rows []string) *Library {
	l := e.Lib()
	if e.IsAway() {
		return l
	}
	jobs, items, titles := map[string][]string{}, map[string][]string{}, map[string][]string{}
	stat := map[string][]string{}
	for _, r := range rows {
		s := l.Scope(r)
		if s == nil {
			continue
		}
		for _, j := range s.Jobs {
			jobs[j.Conn] = append(jobs[j.Conn], j.ID)
		}
		ts := []*T{}
		if s.T != nil {
			ts = append(ts, s.T)
		}
		for _, o := range s.Objs {
			for _, p := range o.Paths {
				stat[p.Host] = append(stat[p.Host], p.Path)
				for _, i := range p.Items {
					items[i.Conn] = append(items[i.Conn], i.ID)
				}
			}
			for _, t := range o.Ts {
				ts = addT(ts, t)
			}
		}
		for _, t := range ts {
			for _, r := range t.Refs {
				titles[r.Conn] = append(titles[r.Conn], r.ID)
			}
		}
	}
	e.look(ctx)
	e.liveStreams(ctx)
	var wg sync.WaitGroup
	for _, c := range e.Conns() {
		a := e.Adapter(c.ID)
		if a == nil || c.Off {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			e.mu.RLock()
			snap := e.snaps[c.ID]
			e.mu.RUnlock()
			if d, ok := a.(adapter.Downloads); ok { // the whole list: a new cross-seed may have appeared
				var prev *model.Snapshot
				if snap != nil { // forget the file lists that matter here, so they are read again
					p := *snap
					p.Jobs = append([]model.Job{}, snap.Jobs...)
					want := map[string]bool{}
					for _, id := range jobs[c.ID] {
						want[id] = true
					}
					for i := range p.Jobs {
						if want[p.Jobs[i].ID] {
							p.Jobs[i].FilesKnown = false
						}
					}
					prev = &p
				}
				_ = d
				s, err := a.Fetch(ctx, prev)
				if err != nil {
					e.fail(c, err)
					return
				}
				e.accept(c, s, false)
				return
			}
			if snap == nil {
				return
			}
			n := *snap
			if m, ok := a.(adapter.Manager); ok && len(titles[c.ID]) > 0 {
				q, err := m.Queue(ctx)
				if err != nil {
					e.fail(c, err)
					return
				}
				n.Queue = q
				n.Titles = append([]model.Title{}, snap.Titles...)
				for _, id := range model.Uniq(titles[c.ID]) {
					t, err := m.Title(ctx, id)
					if err != nil {
						e.fail(c, err)
						return
					}
					for i := range n.Titles {
						if n.Titles[i].ID == id {
							if t == nil {
								n.Titles = append(n.Titles[:i], n.Titles[i+1:]...)
							} else {
								n.Titles[i] = *t
							}
							break
						}
					}
				}
			}
			if p, ok := a.(adapter.Player); ok && len(items[c.ID]) > 0 {
				is, err := p.Recheck(ctx, model.Uniq(items[c.ID]))
				if err != nil {
					e.fail(c, err)
					return
				}
				by := map[string]model.Item{}
				for _, i := range is {
					by[i.ID] = i
				}
				n.Items = append([]model.Item{}, snap.Items...)
				for i := range n.Items {
					if x, ok := by[n.Items[i].ID]; ok { // what it is does not change; a short answer must not make it less known
						o := n.Items[i]
						x.Kind, x.Section = o.Kind, o.Section
						if len(x.IDs) == 0 {
							x.IDs = o.IDs
						}
						if len(x.ShowIDs) == 0 {
							x.ShowIDs = o.ShowIDs
						}
						n.Items[i] = x
					}
				}
			}
			e.mu.Lock()
			e.snaps[c.ID] = &n
			if e.hold[c.ID] == nil {
				delete(e.trouble, c.ID)
			}
			e.mu.Unlock()
		}()
	}
	wg.Wait()
	for h, ps := range stat {
		f := e.FS(h)
		if f == nil {
			continue
		}
		ps = model.Uniq(ps)
		ss, err := f.Stat(ctx, ps)
		if err != nil { // a machine that stopped answering says nothing about its files, so none of them may be moved
			ss = nil
			for _, p := range ps {
				ss = append(ss, fsx.Stat{Entry: fsx.Entry{Path: p}, Err: err.Error()})
			}
		}
		e.restat(h, ss)
	}
	return e.rebuild()
}

// restat folds fresh facts about a few paths into the folder listings.
func (e *Engine) restat(host string, ss []fsx.Stat) {
	e.mu.Lock()
	defer e.mu.Unlock()
	w := &World{Roots: e.roots}
	by := map[string]map[string]*fsx.Stat{}
	for i := range ss {
		if r := rootFor(w, host, ss[i].Path); r != nil {
			if by[r.ID] == nil {
				by[r.ID] = map[string]*fsx.Stat{}
			}
			by[r.ID][ss[i].Path] = &ss[i]
		}
	}
	for id, m := range by {
		out := make([]fsx.Entry, 0, len(e.inv[id]))
		for _, x := range e.inv[id] {
			s := m[x.Path]
			if s == nil {
				out = append(out, x)
				continue
			}
			if s.Err != "" {
				x.Stuck = s.Err
				out = append(out, x)
			} else if s.Exists {
				out = append(out, s.Entry)
			}
			delete(m, x.Path)
		}
		for _, s := range m {
			if s.Exists {
				out = append(out, s.Entry)
			}
		}
		e.inv[id] = out
	}
}

func NewID() string {
	b := make([]byte, 6)
	rand.Read(b)
	return time.Now().UTC().Format("20060102-150405-") + hex.EncodeToString(b)
}

const planLife = 15 * time.Minute

// Preview freezes what a choice would do. Running it later does exactly this or nothing.
func (e *Engine) Preview(ctx context.Context, user string, c Choice) (*Plan, error) {
	l := e.fresh(ctx, c.Rows)
	return e.freeze(user, l.Plan(c))
}

func (e *Engine) freeze(user string, p *Plan) (*Plan, error) {
	if e.IsAway() {
		return nil, ErrAway
	}
	p.ID, p.By, p.At = NewID(), user, e.Clock()
	p.Expires = p.At.Add(planLife)
	return p, e.DB.Put("plan", p.ID, p)
}

type Changed struct{ Plan *Plan }

func (c Changed) Error() string {
	return "something changed since the preview, so nothing was done. Look at the new preview and confirm again"
}

// Run carries out a frozen plan. It returns once the plan is accepted; the work continues in the background.
func (e *Engine) Run(ctx context.Context, user, id string) (*Op, error) {
	if e.IsAway() {
		return nil, ErrAway
	}
	e.run.Lock()
	ok := false
	defer func() {
		if !ok {
			e.run.Unlock()
		}
	}()
	var p Plan
	if err := e.DB.Get("plan", id, &p); err != nil {
		return nil, errors.New("there is no such preview")
	}
	switch {
	case p.By != user:
		return nil, errors.New("this preview belongs to someone else")
	case p.Used:
		return nil, errors.New("this preview was already used")
	case e.Clock().After(p.Expires):
		return nil, errors.New("this preview is too old; make a new one")
	case len(p.Blocks) > 0:
		return nil, errors.New("this cannot run: " + p.Blocks[0].Text)
	case len(p.Steps) == 0:
		return nil, errors.New("there is nothing to do")
	case p.Kind == "press": // that is lined up, not run
		return nil, errors.New("start this one under Slim down")
	}
	p.Used = true
	if err := e.DB.Put("plan", id, &p); err != nil {
		return nil, err
	}
	n, err := e.again(ctx, &p)
	if err != nil {
		return nil, err
	}
	if n.Digest != p.Digest {
		n.Rule = p.Rule
		if n, err = e.freeze(user, n); err != nil {
			return nil, err
		}
		return nil, Changed{n}
	}
	op := &Op{ID: strings.ReplaceAll(id, "-", ""), Plan: p, By: user, State: "running", Started: e.Clock(), Locks: p.Locks}
	for _, s := range p.Steps {
		op.Steps = append(op.Steps, OpStep{Step: s, State: "waiting"})
	}
	op.Before = e.measure(ctx, &p)
	if err := e.DB.Put("op", op.ID, op); err != nil {
		return nil, err
	}
	if p.Kind == "shrink" {
		if err := e.claim(p.Choice.Rows[0], op.ID); err != nil {
			e.DB.Del("op", op.ID)
			return nil, err
		}
	}
	ok = true
	out := *op
	go func() {
		defer e.run.Unlock()
		e.perform(context.Background(), op)
	}()
	return &out, nil
}

func (e *Engine) again(ctx context.Context, p *Plan) (*Plan, error) {
	switch p.Kind {
	case "restore", "empty":
		return e.binPlan(ctx, p.Kind, p.Choice)
	case "join":
		return e.joinPlan(ctx, p.Choice.Rows)
	case "replace", "place", "unreplace":
		return e.swapPlan(ctx, p.Kind, p.Choice)
	case "press":
		return e.pressPlan(ctx, p.Choice)
	case "shrink":
		return e.shrinkPlan(ctx, p.Choice)
	}
	return e.fresh(ctx, p.Choice.Rows).Plan(p.Choice), nil
}

func (e *Engine) measure(ctx context.Context, p *Plan) []model.Space {
	e.look(ctx)
	var out []model.Space
	seen := map[string]bool{}
	for _, s := range p.Pools {
		for _, r := range e.oldRoots() {
			if k := r.Host + "/" + r.Pool; k == s.Pool && r.Pool != "" && r.Problem != "That machine is not answering." && !seen[k] {
				seen[k] = true
				out = append(out, model.Space{Path: k, Free: r.Free, Total: r.Total})
			}
		}
		if !seen[s.Pool] && strings.HasSuffix(s.Pool, "/?") { // no direct access: ask the programs that can see it
			for _, st := range p.Steps {
				if st.Conn == "" || len(out) > 0 {
					continue
				}
				if a := e.Adapter(st.Conn); a != nil {
					e.mu.RLock()
					prev := e.snaps[st.Conn]
					e.mu.RUnlock()
					if n, err := a.Fetch(ctx, prev); err == nil {
						best := model.Space{}
						for _, x := range n.Spaces {
							if len(x.Path) >= len(best.Path) && (st.Path == "" || model.Under(st.Path, x.Path)) {
								best = x
							}
						}
						if best.Path != "" {
							seen[s.Pool] = true
							out = append(out, model.Space{Path: s.Pool, Free: best.Free, Total: best.Total})
						}
					}
				}
			}
		}
	}
	return out
}

func baseDir(p string) string { return path.Dir(p) }
