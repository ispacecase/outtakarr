// Package demo runs the real engine on made-up data held in memory. It has no way to reach a real file or
// a real program: its disk is a map, and its services are the structs below.
package demo

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

//go:embed demo.json
var Sample []byte

const GiB = int64(1) << 30

type data struct {
	Clock  time.Time
	Policy struct {
		Viewers                      []string
		Watch                        string
		MinimumRatio, MinimumAgeDays float64
	}
	Items []struct {
		Title, ID, Manager string
		AgeDays            float64
		ActivePlayback     bool
		Watched            map[string]*bool
		Paths              map[string]string
		Files              []struct {
			ID, Pool     string
			AllocatedGiB int64
			LinkCount    uint64
			Entries      []string
		}
		Jobs []struct {
			ID, Client, Path string
			Ratio            float64
		}
	}
}

// World is the simulated outside.
type World struct {
	mu       sync.Mutex
	Now      time.Time
	Disk     *Disk
	JobsL    []model.Job
	TitlesL  []model.Title
	ItemsL   []model.Item
	UsersL   []model.User
	AskedL   []model.Request
	StreamsL []model.Stream
	PastL    []model.Play
	EventsL  []model.Event
	Blocked  map[string]bool
	Fail     map[string]error // "remove": err makes that action fail; tests use it
	After    map[string]error // the action works, then the answer is lost
	Down     map[string]error // whole service by id
	Calls    []string
	Refuses  bool
	Unproven string // the download program cannot promise to keep files
	Eats     bool   // and in fact deletes them
	Coming   []model.QueueItem
	Offers   map[string]model.Release // by download
	For      map[string][]string      // the units each was looked up for
	Asked    int                      // how many times anything was read from a program
	Poor     bool                     // what arrives lacks a language
	Takes    time.Duration            // how long making something smaller takes
	Stubborn bool                     // nothing gets smaller
	Spoils   string                   // what is wrong with every smaller file
	NoPress  string                   // why nothing can be made smaller here
}

// Shown lists every file outside the recycle bin, for comparing before and after.
func (w *World) Shown() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for p, n := range w.Disk.Files {
		if !strings.Contains(p, fsx.BinDir) {
			out = append(out, fmt.Sprintf("%s %d", p, n.id.Ino))
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func (w *World) call(kind, id string) error {
	w.Calls = append(w.Calls, kind+" "+id)
	return w.Fail[kind]
}

func (w *World) Did(kind string) (n int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, c := range w.Calls {
		if strings.HasPrefix(c, kind+" ") {
			n++
		}
	}
	return
}

type inode struct {
	id    fsx.Ident
	alloc int64
	nlink uint64
	pool  string
	body  string
}

// Disk is an imaginary disk.
type Disk struct {
	w     *World
	Files map[string]*inode
	Roots func() []fsx.Root
	Free  map[string]int64
	Total map[string]int64
	Gone  bool // not mounted
	next  uint64

	presses map[string]*pressing
}

// Move renames a file.
func (d *Disk) Move(p, to string) { d.Files[to] = d.Files[p]; delete(d.Files, p) }

// Drop deletes a file behind everyone's back.
func (d *Disk) Drop(p string) { d.drop(p) }

func (d *Disk) put(p string, n *inode) { d.Files[p] = n }

// Add makes a file, or another link when body names an existing one.
func (d *Disk) Add(p, body string, alloc int64) {
	d.next++
	d.Files[p] = &inode{id: fsx.Ident{Dev: 1, Ino: d.next, Size: alloc, Mtime: 1}, alloc: alloc, nlink: 1, pool: "A", body: body}
}

func (d *Disk) Link(p, to string) { n := d.Files[p]; n.nlink++; d.Files[to] = n }

func (d *Disk) Info(context.Context) ([]fsx.RootInfo, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	var out []fsx.RootInfo
	for _, r := range d.Roots() {
		i := fsx.RootInfo{Root: r, Pool: "A", FSType: "demo", Free: d.Free["A"], Total: d.Total["A"], OK: !d.Gone, Now: "demo"}
		if strings.HasPrefix(r.Path, "/demo/b") {
			i.Pool, i.Free, i.Total = "B", d.Free["B"], d.Total["B"]
		}
		if d.Gone {
			i.Problem = "This is not the folder you approved. The disk may not be mounted."
		}
		out = append(out, i)
	}
	return out, nil
}

func ino(s string) uint64 {
	h := uint64(14695981039346656037)
	for _, c := range []byte(s) {
		h = (h ^ uint64(c)) * 1099511628211
	}
	return h >> 1
}

func (d *Disk) entry(root, p string, n *inode) fsx.Entry {
	return fsx.Entry{Path: p, Root: root, ID: n.id, Nlink: n.nlink, Alloc: n.alloc, PDev: 1, PIno: ino(path.Dir(p))}
}

func (d *Disk) Scan(_ context.Context, root string) ([]fsx.Entry, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if d.Gone {
		return nil, fsx.ErrRoot
	}
	out := []fsx.Entry{}
	for _, r := range d.Roots() {
		if r.ID != root {
			continue
		}
		for p, n := range d.Files {
			if model.Under(p, r.Path) && !strings.Contains(p, fsx.BinDir) {
				out = append(out, d.entry(root, p, n))
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func (d *Disk) root(p string) (fsx.Root, error) {
	for _, r := range d.Roots() {
		if model.Under(p, r.Path) {
			return r, nil
		}
	}
	return fsx.Root{}, fsx.ErrOutside
}

func (d *Disk) Stat(_ context.Context, ps []string) ([]fsx.Stat, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	out := make([]fsx.Stat, len(ps))
	for i, p := range ps {
		out[i].Path = p
		r, err := d.root(p)
		if err == nil && d.Gone {
			err = fsx.ErrRoot
		}
		if err != nil {
			out[i].Err = err.Error()
		} else if n := d.Files[p]; n != nil {
			out[i].Entry, out[i].Exists = d.entry(r.ID, p, n), true
		}
	}
	return out, nil
}

func (d *Disk) drop(p string) {
	n := d.Files[p]
	delete(d.Files, p)
	if n.nlink--; n.nlink == 0 {
		d.Free[n.pool] += n.alloc
	}
}

func (d *Disk) Discard(_ context.Context, x fsx.Discard) (fsx.Outcome, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if err := d.w.call("discard", x.Path); err != nil {
		return fsx.Outcome{}, err
	}
	r, err := d.root(x.Path)
	if err != nil {
		return fsx.Outcome{}, err
	}
	n := d.Files[x.Path]
	if n == nil {
		return fsx.Outcome{}, fsx.ErrGone
	}
	if n.id != x.Want || x.Nlink != 0 && n.nlink != x.Nlink {
		return fsx.Outcome{}, fsx.ErrChanged
	}
	b := r.Path + "/" + fsx.BinDir + "/" + x.Op + "/" + path.Base(x.Path)
	if x.Permanent {
		d.drop(x.Path)
		b = ""
	} else {
		delete(d.Files, x.Path)
		d.Files[b] = n
	}
	return fsx.Outcome{BinPath: b}, d.w.After["discard"]
}

func (d *Disk) Restore(_ context.Context, m fsx.Move) error {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if err := d.w.call("restore", m.Dest); err != nil {
		return err
	}
	n := d.Files[m.Bin]
	if n == nil {
		return fsx.ErrGone
	}
	if d.Files[m.Dest] != nil {
		return fsx.ErrOccupied
	}
	delete(d.Files, m.Bin)
	d.Files[m.Dest] = n
	return nil
}

func (d *Disk) Purge(_ context.Context, m fsx.Move) error {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if d.Files[m.Bin] != nil {
		d.drop(m.Bin)
	}
	return nil
}

func (d *Disk) Same(_ context.Context, p fsx.Pair) (bool, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	a, b := d.Files[p.Keep], d.Files[p.Other]
	if a == nil || b == nil {
		return false, fsx.ErrGone
	}
	return a.body == b.body, nil
}

func (d *Disk) Join(ctx context.Context, p fsx.Pair) (fsx.Outcome, error) {
	if ok, err := d.Same(ctx, p); !ok || err != nil {
		return fsx.Outcome{}, fsx.ErrDiffer
	}
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	r, _ := d.root(p.Other)
	b := r.Path + "/" + fsx.BinDir + "/" + p.Op + "/" + path.Base(p.Other)
	d.Files[b] = d.Files[p.Other]
	k := d.Files[p.Keep]
	k.nlink++
	d.Files[p.Other] = k
	return fsx.Outcome{BinPath: b}, nil
}

func (d *Disk) Hold(_ context.Context, x fsx.Discard) (fsx.Outcome, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	r, err := d.root(x.Path)
	if err != nil {
		return fsx.Outcome{}, err
	}
	b := r.Path + "/" + fsx.BinDir + "/" + x.Op + "/" + path.Base(x.Path)
	d.Link(x.Path, b)
	return fsx.Outcome{BinPath: b}, nil
}

func (d *Disk) Tidy(context.Context, []string) ([]string, error) { return nil, nil }

// svc plays all three services; each connection sees only its own part.
type svc struct {
	w    *World
	id   string
	part string
}

type dl struct{ svc }
type mg struct{ svc }
type pl struct{ svc }

func (s svc) up() error { return s.w.Down[s.id] }

func (s svc) Probe(context.Context) (adapter.Probe, error) {
	return adapter.Probe{Product: "Demo", Version: "1", Can: map[string]string{"read": "yes"}}, s.up()
}

func (s svc) Fetch(context.Context, *model.Snapshot) (*model.Snapshot, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.up(); err != nil {
		return nil, err
	}
	s.w.Asked++
	o := &model.Snapshot{}
	switch s.part {
	case "downloads":
		o.Unproven, o.Refuses = s.w.Unproven, s.w.Refuses
		for _, j := range s.w.JobsL {
			if j.Conn == s.id {
				o.Jobs = append(o.Jobs, j)
			}
		}
	case "manager":
		for _, t := range s.w.TitlesL {
			if t.Conn == s.id {
				o.Titles = append(o.Titles, t)
			}
		}
		o.Events = s.w.EventsL
	case "requests":
		o.Requests = append(o.Requests, s.w.AskedL...)
		o.Users = []model.User{{Conn: s.id, ID: "7", Name: "Ada"}, {Conn: s.id, ID: "8", Name: "Ben"}}
	case "player":
		o.Machine = map[bool]string{false: "demo-player", true: s.id}[s.id == booksConn]
		for _, p := range s.w.PastL {
			if (p.Conn == booksConn) != (s.id == booksConn) {
				continue
			}
			p.Conn, p.Server = s.id, o.Machine
			o.Past = append(o.Past, p)
		}
		for _, i := range s.w.ItemsL {
			if (i.Conn == booksConn) == (s.id == booksConn) {
				o.Items = append(o.Items, i)
			}
		}
		for _, u := range s.w.UsersL {
			if (u.Conn == booksConn) == (s.id == booksConn) {
				o.Users = append(o.Users, u)
			}
		}
		o.Sections = []model.Section{{ID: "1", Name: "Movies", Paths: []string{"/demo/library"}}}
	}
	return o, nil
}

func (s dl) Job(_ context.Context, id string) (*model.Job, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.up(); err != nil {
		return nil, err
	}
	for _, j := range s.w.JobsL {
		if j.ID == id && j.Conn == s.id {
			return &j, nil
		}
	}
	return nil, nil
}

func (s dl) StopJob(_ context.Context, id string) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("stop", id); err != nil {
		return err
	}
	for i := range s.w.JobsL {
		if s.w.JobsL[i].ID == id {
			s.w.JobsL[i].State = "stopped"
		}
	}
	return s.w.After["stop"]
}

func (s dl) RemoveJob(_ context.Context, id string, _ bool) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("remove", id); err != nil {
		return err
	}
	for i := range s.w.JobsL {
		if s.w.JobsL[i].ID == id {
			if s.w.Eats {
				for _, f := range s.w.JobsL[i].Files {
					s.w.Disk.drop(f.Path)
				}
			}
			s.w.JobsL = append(s.w.JobsL[:i:i], s.w.JobsL[i+1:]...)
			break
		}
	}
	return s.w.After["remove"]
}

func (s dl) ExportJob(ctx context.Context, id string) ([]byte, error) {
	j, err := s.Job(ctx, id)
	b, _ := json.Marshal(j)
	return b, err
}

func (s dl) AddJob(_ context.Context, b []byte, _ model.Job) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	var j model.Job
	err := json.Unmarshal(b, &j)
	s.w.JobsL = append(s.w.JobsL, j)
	return err
}

func (s mg) Title(_ context.Context, id string) (*model.Title, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.up(); err != nil {
		return nil, err
	}
	for _, t := range s.w.TitlesL {
		if t.ID == id && t.Conn == s.id {
			return &t, nil
		}
	}
	return nil, nil
}

func (s mg) SetMonitored(_ context.Context, t model.Title, units []string, on bool) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("monitor", t.ID); err != nil {
		return err
	}
	for i := range s.w.TitlesL {
		x := &s.w.TitlesL[i]
		if x.ID != t.ID || x.Conn != s.id {
			continue
		}
		if len(units) == 0 {
			x.Monitored = &on
		}
		x.Units = append([]model.Unit{}, x.Units...)
		for u := range x.Units {
			for _, id := range units {
				if x.Units[u].ID == id {
					x.Units[u].Monitored = &on
				}
			}
		}
	}
	return s.w.After["monitor"]
}

func (s mg) Exclude(_ context.Context, t model.Title) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("exclude", t.Name); err != nil {
		return err
	}
	s.w.Blocked[s.id+t.Name] = true
	return s.w.After["exclude"]
}

func (s mg) Unexclude(_ context.Context, t model.Title) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	delete(s.w.Blocked, s.id+t.Name)
	return nil
}

func (s mg) Excluded(_ context.Context, t model.Title) (bool, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	return s.w.Blocked[s.id+t.Name], s.up()
}

func (s mg) RemoveTitle(_ context.Context, id string, _ bool) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("forget", id); err != nil {
		return err
	}
	for i := range s.w.TitlesL {
		if s.w.TitlesL[i].ID == id && s.w.TitlesL[i].Conn == s.id {
			s.w.TitlesL = append(s.w.TitlesL[:i:i], s.w.TitlesL[i+1:]...)
			break
		}
	}
	return s.w.After["forget"]
}

func (s mg) Rescan(_ context.Context, id string) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	for i := range s.w.TitlesL {
		t := &s.w.TitlesL[i]
		if t.ID != id || t.Conn != s.id {
			continue
		}
		fs := []model.MFile{}
		for _, f := range t.Files {
			if s.w.Disk.Files[f.Path] != nil {
				fs = append(fs, f)
			}
		}
		t.Files = fs
	}
	return s.w.call("rescan", id)
}

func (s mg) RemoveFile(context.Context, string) error { return adapter.ErrUnsupported }

func (s mg) Raw(ctx context.Context, id string) ([]byte, error) {
	t, err := s.Title(ctx, id)
	b, _ := json.Marshal(t)
	return b, err
}

func (s mg) PutBack(_ context.Context, raw []byte) (string, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	var t model.Title
	err := json.Unmarshal(raw, &t)
	s.w.TitlesL = append(s.w.TitlesL, t)
	return t.ID, err
}

func (s pl) Streams(context.Context) ([]model.Stream, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if s.id == booksConn {
		return nil, s.up()
	}
	return s.w.StreamsL, s.up()
}

func (s pl) Refresh(_ context.Context, ps []string) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	keep := []model.Item{}
	for _, i := range s.w.ItemsL {
		if len(i.Paths) == 0 || s.w.Disk.Files[i.Paths[0]] != nil {
			keep = append(keep, i)
		}
	}
	s.w.ItemsL = keep
	return s.w.call("refresh", strings.Join(ps, ","))
}

func (s pl) Recheck(_ context.Context, ids []string) ([]model.Item, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	var out []model.Item
	for _, i := range s.w.ItemsL {
		for _, id := range ids {
			if i.ID == id {
				out = append(out, i)
			}
		}
	}
	return out, s.up()
}

// New builds an engine whose whole world is the sample data. It never opens a real folder.
func New(raw []byte) (*core.Engine, *World, error) {
	var d data
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, nil, err
	}
	w := &World{Now: d.Clock, Blocked: map[string]bool{}, Offers: map[string]model.Release{}, For: map[string][]string{}, Fail: map[string]error{}, After: map[string]error{}, Down: map[string]error{}}
	w.Disk = &Disk{w: w, Files: map[string]*inode{}, Free: map[string]int64{"A": 14 * GiB, "B": 60 * GiB}, Total: map[string]int64{"A": 100 * GiB, "B": 100 * GiB}}
	for i, u := range d.Policy.Viewers {
		w.UsersL = append(w.UsersL, model.User{Conn: "plex-demo", ID: u, Name: []string{"Ada", "Ben", "Cleo", "Dev"}[i%4]})
	}
	conns := map[string]string{"plex-demo": "player"}
	for n, it := range d.Items {
		at := d.Clock.Add(-time.Duration(it.AgeDays*24) * time.Hour)
		conns[it.Manager] = "manager"
		size := map[string]int64{}
		for _, f := range it.Files {
			w.Disk.next++
			i := &inode{id: fsx.Ident{Dev: uint64(f.Pool[0]), Ino: w.Disk.next, Size: f.AllocatedGiB * GiB, Mtime: 1}, alloc: f.AllocatedGiB * GiB, nlink: f.LinkCount, pool: f.Pool, body: it.Title}
			for _, e := range f.Entries {
				w.Disk.Files[it.Paths[e]] = i
				size[e] = i.alloc
			}
		}
		id := fmt.Sprint(n + 1)
		w.TitlesL = append(w.TitlesL, model.Title{Conn: it.Manager, ID: id, Kind: model.Movie, Name: it.Title, Year: 2000 + n*3, IDs: map[string]string{"demo": it.ID}, Monitored: model.P(true), Folder: path.Dir(it.Paths["library"]),
			Files: []model.MFile{{ID: id, Path: it.Paths["library"], Size: size["library"], Quality: "Bluray-1080p", Resolution: 1080, Audio: []string{"eng"}, Runtime: 6000, AddedAt: &at}}})
		item := model.Item{Conn: "plex-demo", ID: it.ID, Kind: model.Movie, Name: it.Title, IDs: map[string]string{"demo": it.ID}, Paths: []string{it.Paths["library"]}, Sizes: []int64{size["library"]}, Runtime: 6000, Resolution: 1080, Audio: []string{"eng"}, AddedAt: &at, Watch: map[string]model.Watch{}}
		for u, v := range it.Watched {
			if v != nil {
				seen := d.Clock.Add(-time.Duration(it.AgeDays*12) * time.Hour)
				x := model.Watch{Played: v, Percent: model.P(map[bool]float64{true: 100}[*v])}
				if *v {
					x.Last = &seen
				}
				item.Watch[u] = x
			}
		}
		w.ItemsL = append(w.ItemsL, item)
		if it.ActivePlayback {
			w.StreamsL = append(w.StreamsL, model.Stream{Conn: "plex-demo", ItemID: it.ID, User: "Ben", UserID: "u2"})
		}
		for _, j := range it.Jobs {
			conns[j.Client] = "downloads"
			w.EventsL = append(w.EventsL, model.Event{Conn: it.Manager, ID: "e" + j.ID, TitleID: id, Type: "imported", DownloadID: strings.ToLower(j.ID), At: at})
			sz := size[j.Path]
			up := int64(j.Ratio * float64(sz))
			w.JobsL = append(w.JobsL, model.Job{Conn: j.Client, ID: j.ID, Name: strings.ReplaceAll(it.Title, " ", ".") + ".1080p-" + j.ID, State: "seeding", Complete: true, Files: []model.JobFile{{Path: it.Paths[j.Path], Size: sz}}, FilesKnown: true, Dir: path.Dir(it.Paths[j.Path]), Size: sz, Ratio: model.P(j.Ratio), Uploaded: &up, Downloaded: &sz, DoneAt: &at, AddedAt: &at, SeedSecs: model.P(int64(it.AgeDays * 86400 * 0.8)), ActiveAt: model.P(d.Clock.Add(-time.Duration(it.AgeDays*6) * time.Hour)), Trackers: []string{"tracker.example"}})
		}
	}
	db, err := store.Open("")
	if err != nil {
		return nil, nil, err
	}
	e, err := core.NewEngine(db)
	if err != nil {
		return nil, nil, err
	}
	e.Demo = true
	e.Clock = func() time.Time { return w.Now }
	e.Make = func(c adapter.Conn) (adapter.Adapter, error) {
		k := adapter.Find(c.Kind)
		if k == nil {
			return nil, adapter.ErrUnsupported
		}
		switch s := (svc{w, c.ID, k.Family}); k.Family {
		case "downloads":
			return dl{s}, nil
		case "manager":
			return mg{s}, nil
		case "player":
			return pl{s}, nil
		case "requests":
			return rq{s}, nil
		}
		return nil, errors.New("the demo cannot connect to real programs")
	}
	s := core.Defaults()
	s.SetupDone = true
	s.Roots = []fsx.Root{{ID: "dl", Host: "demo", Label: "Downloads", Path: "/demo/downloads", Purpose: "downloads", Ident: "demo"}, {ID: "lib", Host: "demo", Label: "Library", Path: "/demo/library", Purpose: "library", Ident: "demo"}}
	s.Seeding = []core.SeedRule{{MinRatio: &d.Policy.MinimumRatio}}
	w.Disk.Roots = func() []fsx.Root { return e.Settings().Roots }
	e.SetFS("demo", w.Disk)
	if err := e.SaveSettings(s); err != nil {
		return nil, nil, err
	}
	for _, id := range []string{"rtorrent-demo", "radarr-demo", "plex-demo"} {
		if conns[id] == "" {
			continue
		}
		kind := map[string]string{"downloads": "rtorrent", "manager": "radarr", "player": "plex"}[conns[id]]
		name := map[string]string{"downloads": "rTorrent (demo)", "manager": "Radarr (demo)", "player": "Plex (demo)"}[conns[id]]
		if err := e.SaveConn(adapter.Conn{ID: id, Kind: kind, Name: name, Host: "demo", URL: "http://demo.invalid"}); err != nil {
			return nil, nil, err
		}
	}
	for i, u := range d.Policy.Viewers { // in the sample house nobody minds
		e.DB.Put("light", []string{"you", "ben", "cleo", "dev"}[i%4], core.Light{ID: []string{"you", "ben", "cleo", "dev"}[i%4], Accts: []string{"plex-demo|" + u}, To: []string{"*"}})
	}
	e.SyncAll(context.Background())
	return e, w, nil
}

type rq struct{ svc }

func (w *World) Lock(f func()) { w.mu.Lock(); defer w.mu.Unlock(); f() }
