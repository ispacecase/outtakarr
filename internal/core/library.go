package core

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
)

// Source is one connection's place in the world.
type Source struct {
	ID, Kind, Name, Family, Host string
	Mappings                     []model.Mapping
	Optional                     bool
	Holds                        bool   // it can have downloads
	Trouble                      string // why the last refresh failed; empty when fine
	Snap                         *model.Snapshot
}

// World is every fact the engine has at one moment.
type World struct {
	Swapping map[string]bool // titles with a replacement under way
	Pressing map[string]bool // files that something smaller is being made of
	Now      time.Time
	Set      Settings
	Sources  []*Source
	Roots    []fsx.RootInfo
	Inv      map[string][]fsx.Entry // by root id
	InvAt    map[string]time.Time
	Streams  map[string][]model.Stream // by source, only when just asked
	StreamX  map[string]string         // sources whose streams could not be read
	Marks    []Mark
	Pins     map[string]uint64            // object key -> extra names we ourselves are holding it by
	Ends     map[string]time.Time         // request key -> end date
	Locks    map[string]string            // resource -> operation
	Back     map[string]map[string]string // title and account -> how it comes back
	House    Eyes                         // what is shared with everyone here
	Paid     map[string][]string          // title -> streaming services the owner pays for that also have it
}

func (w *World) source(id string) *Source {
	for _, s := range w.Sources {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func (w *World) name(id string) string {
	if s := w.source(id); s != nil {
		return s.Name
	}
	return id
}

// Path is one place on disk.
type Path struct {
	Host, Path string
	E          *fsx.Entry // nil when it cannot be seen
	Missing    bool       // we looked and it is not there
	Symlink    bool       // it is a symbolic link, which is never followed or removed
	Obj        *Obj
	Jobs       []*JobN
	Files      []FileRef
	Items      []*model.Item
}

type FileRef struct {
	T *model.Title
	F *model.MFile
}

func (p *Path) Key() string { return p.Host + "|" + p.Path }

// Obj is one real file: the data, whatever it is called and however many names it has.
type Obj struct {
	Key   string
	Host  string
	Paths []*Path
	Nlink uint64
	Alloc int64
	Size  int64
	Pool  string
	Known bool // seen on disk
	Fuzzy bool // its blocks may be shared in ways link counts do not show
	Ts    []*T
}

// names counts distinct directory entries, so a second mount of the same folder adds nothing.
func (o *Obj) names(pick func(*Path) bool) int {
	seen := map[string]bool{}
	for _, p := range o.Paths {
		if p.E != nil && (pick == nil || pick(p)) {
			seen[dirent(p.E)] = true
		}
	}
	return len(seen)
}

func dirent(e *fsx.Entry) string { return fmt.Sprintf("%d:%d:%s", e.PDev, e.PIno, path.Base(e.Path)) }

type JobN struct {
	*model.Job
	Src  *Source
	Objs []*Obj
	At   []*Path
	Ts   []*T
	Why  string       // evidence that ties it to its titles
	Got  *model.Event // how a manager last fetched it, when the indexer said whether it was freeleech
}

type UnitN struct {
	Key, Name, Group string
	Refs             []UnitRef
	Objs             []*Obj
	Items            []*model.Item
}

type UnitRef struct {
	T *model.Title
	U *model.Unit
}

// T is one title, joined from every source that knows it.
type T struct {
	Key   string
	Keys  map[string]bool // every name it could go by, so a mark survives a new connection
	Kind  string
	Name  string
	Year  int
	IDs   map[string]string
	Refs  []*model.Title
	Items []*model.Item
	Objs  []*Obj
	Jobs  []*JobN
	Units []*UnitN
	Reqs  []*model.Request
	Priv  bool
	Why   []string
}

// form says what a book is: an audiobook, a comic, or "" for pages.
func (t *T) form() string {
	for _, i := range t.Items {
		if i.Form != "" {
			return i.Form
		}
	}
	return ""
}

// done is what people do with it, for sentences.
func (t *T) done() string {
	switch {
	case t.Kind == model.Book && t.form() != model.Audiobook:
		return "read"
	case t.Kind == model.Book, t.Kind == model.Music:
		return "listened to"
	}
	return "played"
}

type Library struct {
	W      *World
	eyes   *Eyes // whose; without, those of the house
	Ts     []*T
	Objs   map[string]*Obj
	Paths  map[string]*Path
	Jobs   []*JobN
	byKey  map[string]*T
	jobs   map[string]*JobN
	marks  map[string][]Mark
	people []Person
	plays  map[string][]model.Play // item key -> plays
	dirs   map[string][]*Path      // folder -> what is in it
	rows   map[string][]*Row
	links  map[string]bool
	anchor map[string]bool
	Stale  []*model.Item // a media server still lists these, but their files are gone
}

func rootFor(w *World, host, p string) *fsx.RootInfo {
	best := -1
	for i, r := range w.Roots {
		if r.Host == host && model.Under(p, r.Path) && (best < 0 || len(r.Path) > len(w.Roots[best].Path)) {
			best = i
		}
	}
	if best < 0 {
		return nil
	}
	return &w.Roots[best]
}

func Build(w *World) *Library {
	l := &Library{W: w, Objs: map[string]*Obj{}, Paths: map[string]*Path{}, byKey: map[string]*T{}, jobs: map[string]*JobN{}, marks: map[string][]Mark{}, plays: map[string][]model.Play{}, dirs: map[string][]*Path{}, rows: map[string][]*Row{}, links: map[string]bool{}}
	for _, r := range w.Roots {
		es := w.Inv[r.ID]
		for i := range es {
			e := &es[i]
			if e.Link {
				l.links[r.Host+"|"+e.Path] = true
				continue
			}
			l.see(r.Host, e, r)
		}
	}
	l.persons()
	b := &joiner{l: l, parent: map[string]string{}, ids: map[string]string{}, obj: map[string]string{}}
	for _, s := range w.Sources {
		if s.Snap == nil {
			continue
		}
		for i := range s.Snap.Titles {
			b.title(s, &s.Snap.Titles[i])
		}
	}
	machine := map[string]string{}
	add := func(ss []*Source, take func(*model.Item) bool) {
		for _, s := range ss {
			for i := range s.Snap.Items {
				if it := &s.Snap.Items[i]; !take(it) {
					continue
				} else if l.allGone(s, it) {
					l.Stale = append(l.Stale, it) // servers take a while to notice; the disk is the truth
				} else {
					b.item(s, it)
				}
			}
		}
	}
	players, extras := l.players(true), l.players(false)
	for _, s := range players {
		if s.Snap.Machine != "" {
			machine[s.Snap.Machine] = s.ID
		}
	}
	add(players, func(*model.Item) bool { return true })
	add(extras, func(i *model.Item) bool { return len(i.Paths) > 0 })
	add(extras, func(i *model.Item) bool { return len(i.Paths) == 0 && b.knows(i) }) // may add to a title, not invent one
	for _, s := range w.Sources {
		if s.Snap == nil {
			continue
		}
		for _, p := range s.Snap.Plays { // a history service names the media server by its own number
			if c := machine[p.Server]; c != "" {
				l.plays[c+"|"+p.ItemID] = append(l.plays[c+"|"+p.ItemID], p)
			}
		}
	}
	b.finish()
	l.addJobs()
	l.requests()
	for _, m := range w.Marks {
		if m.Until == nil || m.Until.After(w.Now) {
			l.marks[m.Row] = append(l.marks[m.Row], m)
		}
	}
	for _, t := range l.Ts {
		for k := range t.Keys {
			l.byKey[k] = t
		}
	}
	for _, p := range l.Paths {
		d := p.Host + "|" + path.Dir(p.Path)
		l.dirs[d] = append(l.dirs[d], p)
	}
	return l
}

func (l *Library) see(host string, e *fsx.Entry, r fsx.RootInfo) *Path {
	k := host + "|" + e.Path
	if p := l.Paths[k]; p != nil {
		return p // overlapping roots
	}
	ok := fmt.Sprintf("%s|%d|%d", host, e.ID.Dev, e.ID.Ino)
	o := l.Objs[ok]
	if o == nil {
		o = &Obj{Key: ok, Host: host, Alloc: e.Alloc, Size: e.ID.Size, Pool: host + "/" + r.Pool, Known: true, Fuzzy: r.Fuzzy || e.Shared}
		l.Objs[ok] = o
	}
	links := e.Nlink
	if n := l.W.Pins[ok]; n < links { // our own temporary hold is not a reason the space would stay taken
		links -= n
	}
	o.Nlink = max(o.Nlink, links)
	o.Fuzzy = o.Fuzzy || e.Shared
	p := &Path{Host: host, Path: e.Path, E: e, Obj: o}
	o.Paths = append(o.Paths, p)
	l.Paths[k] = p
	return p
}

func (l *Library) throughLink(k string) bool {
	for d := range l.links {
		if strings.HasPrefix(k, d+"/") {
			return true
		}
	}
	return false
}

func (l *Library) allGone(s *Source, it *model.Item) bool {
	for _, p := range it.Paths {
		local, _ := model.Translate(s.Mappings, p)
		k := s.Host + "|" + local
		r := rootFor(l.W, s.Host, local)
		if l.Paths[k] != nil || l.links[k] || r == nil || !r.OK || l.W.Inv[r.ID] == nil {
			return false
		}
		if l.throughLink(k) { // it may be reached through a linked folder
			return false
		}
	}
	return len(it.Paths) > 0
}

// at finds the path a service talks about, making a placeholder when the disk cannot show it.
func (l *Library) at(s *Source, remote string, size int64) *Path {
	local, _ := model.Translate(s.Mappings, remote)
	k := s.Host + "|" + local
	p := l.Paths[k]
	if p == nil {
		o := &Obj{Key: "unseen|" + k, Host: s.Host, Size: size}
		p = &Path{Host: s.Host, Path: local, Obj: o}
		if l.links[k] {
			p.Symlink = true
		} else if l.throughLink(k) {
			p.Symlink = true
		} else if r := rootFor(l.W, s.Host, local); r != nil && r.OK && l.W.Inv[r.ID] != nil {
			p.Missing = true
		}
		o.Paths = []*Path{p}
		l.Objs[o.Key], l.Paths[k] = o, p
	}
	return p
}

// joiner works out which entries of which services are the same title. Names are never used.
type joiner struct {
	l      *Library
	parent map[string]string
	nodes  []node
	ids    map[string]string // kind:service:id -> node
	obj    map[string]string // object -> node
}

type node struct {
	key  string
	kind string
	name string
	year int
	ids  map[string]string
	t    *model.Title
	i    *model.Item
	objs []*Obj
	priv bool
}

func (b *joiner) root(k string) string {
	for b.parent[k] != k {
		b.parent[k] = b.parent[b.parent[k]]
		k = b.parent[k]
	}
	return k
}

func (b *joiner) union(x, y string) {
	x, y = b.root(x), b.root(y)
	if x != y {
		b.parent[y] = x
	}
}

func (b *joiner) add(n node) {
	if b.parent[n.key] == "" {
		b.parent[n.key] = n.key
	}
	for s, id := range n.ids {
		k := n.kind + ":" + s + ":" + id
		if o := b.ids[k]; o != "" {
			b.union(o, n.key)
		} else {
			b.ids[k] = n.key
		}
	}
	for _, o := range n.objs {
		k := n.kind + "|" + o.Key
		if x := b.obj[k]; x != "" {
			b.union(x, n.key)
		} else {
			b.obj[k] = n.key
		}
	}
	b.nodes = append(b.nodes, n)
}

// knows: some real title already goes by one of this item's numbers.
func (b *joiner) knows(i *model.Item) bool {
	ids := i.IDs
	if i.ShowIDs != nil {
		ids = i.ShowIDs
	}
	for s, id := range ids {
		if b.ids[i.Kind+":"+s+":"+id] != "" {
			return true
		}
	}
	return false
}

func (b *joiner) title(s *Source, t *model.Title) {
	n := node{key: "m:" + t.Key(), kind: t.Kind, name: t.Name, year: t.Year, ids: t.IDs, t: t, priv: t.Private}
	for i := range t.Files {
		p := b.l.at(s, t.Files[i].Path, t.Files[i].Size)
		p.Files = append(p.Files, FileRef{t, &t.Files[i]})
		n.objs = append(n.objs, p.Obj)
	}
	b.add(n)
}

func (b *joiner) item(s *Source, i *model.Item) {
	n := node{key: "i:" + i.Conn + "|" + i.ID, kind: i.Kind, name: i.Name, year: i.Year, ids: i.IDs, i: i}
	if i.Kind == model.Music && nobody(i.Show) {
		// Songs without an artist have only that in common. An album is held together, anything else stands alone.
		if i.Group != "" && i.ShowID != "" {
			n.key, n.name = "s:"+i.Conn+"|music|#"+i.ShowID+"|"+strings.ToLower(i.Group), i.Group
		}
	} else if i.Kind == model.Show || i.Kind == model.Music {
		if i.ShowID != "" || i.Show != "" { // all episodes of a show belong together
			id := i.ShowID
			if id == "" { // a server that leaves it out must not make every show one show
				id = "name:" + strings.ToLower(i.Show)
			}
			n.key, n.name, n.ids = "s:"+i.Conn+"|"+i.Kind+"|"+id, i.Show, i.ShowIDs
			if i.Kind == model.Music {
				n.key = "s:" + i.Conn + "|music|" + strings.ToLower(i.Show)
				n.ids = i.IDs
			}
		}
	} else if i.Kind == model.Book {
		if i.ShowID != "" && i.Show != "" { // comics that run on
			n.key, n.name, n.ids, n.year = "s:"+i.Conn+"|book|"+i.ShowID, i.Show, nil, 0
		}
	}
	for x, pth := range i.Paths {
		sz := int64(0)
		if x < len(i.Sizes) {
			sz = i.Sizes[x]
		}
		p := b.l.at(s, pth, sz)
		p.Items = append(p.Items, i)
		n.objs = append(n.objs, p.Obj)
	}
	b.add(n)
}

func nobody(artist string) bool {
	switch strings.ToLower(strings.Trim(artist, " []<>()")) {
	case "", "unknown", "unknown artist":
		return true
	}
	return false
}

func (b *joiner) finish() {
	l := b.l
	by := map[string]*T{}
	for _, n := range b.nodes {
		r := b.root(n.key)
		t := by[r]
		if t == nil {
			t = &T{Kind: n.kind, Name: n.name, Year: n.year, IDs: map[string]string{}, Keys: map[string]bool{}}
			by[r] = t
			l.Ts = append(l.Ts, t)
		}
		t.Keys[n.key] = true
		for s, id := range n.ids {
			t.Keys[n.kind+":"+s+":"+id] = true
			if t.IDs[s] == "" {
				t.IDs[s] = id
			}
		}
		if n.t != nil {
			t.Refs = append(t.Refs, n.t)
			t.Priv = t.Priv || n.priv
		}
		if n.i != nil {
			t.Items = append(t.Items, n.i)
		}
		if t.Year == 0 {
			t.Year = n.year
		}
		for _, o := range n.objs {
			t.own(o)
		}
	}
	for _, t := range l.Ts {
		t.Key = best(t.Keys)
		t.units(l)
	}
}

func best(ks map[string]bool) string {
	rank := func(k string) int {
		for i, s := range []string{":tmdb:", ":tvdb:", ":mbid:", ":goodreads:", ":tpdb:", ":imdb:"} {
			if strings.Contains(k, s) {
				return i
			}
		}
		if strings.HasPrefix(k, "m:") {
			return 10
		}
		if strings.HasPrefix(k, "s:") {
			return 11
		}
		return 12
	}
	out := ""
	for k := range ks {
		if out == "" || rank(k) < rank(out) || rank(k) == rank(out) && k < out {
			out = k
		}
	}
	return out
}

func (t *T) own(o *Obj) {
	for _, x := range o.Ts {
		if x == t {
			return
		}
	}
	o.Ts = append(o.Ts, t)
	t.Objs = append(t.Objs, o)
}

func (t *T) units(l *Library) {
	by := map[string]*UnitN{}
	get := func(group, key, name string) *UnitN {
		k := group + "\x1f" + strings.ToLower(key)
		u := by[k]
		if u == nil {
			u = &UnitN{Key: key, Name: name, Group: group}
			by[k] = u
			t.Units = append(t.Units, u)
		}
		return u
	}
	addObj := func(u *UnitN, o *Obj) {
		for _, x := range u.Objs {
			if x == o {
				return
			}
		}
		u.Objs = append(u.Objs, o)
	}
	fileUnits := map[*Obj][]*UnitN{}
	type said struct {
		u    *UnitN
		conn string
	}
	bound := map[*Obj][]said{} // programs number the issues of a comic differently, but the same file is the same issue
	for _, r := range t.Refs {
		ids := map[string]*UnitN{}
		for i := range r.Units {
			u := &r.Units[i]
			n := get(u.Group, u.Key, u.Name)
			n.Refs = append(n.Refs, UnitRef{r, u})
			ids[u.ID] = n
		}
		s := l.W.source(r.Conn)
		for i := range r.Files {
			p := l.at(s, r.Files[i].Path, r.Files[i].Size)
			for _, id := range r.Files[i].Units {
				if n := ids[id]; n != nil {
					addObj(n, p.Obj)
					fileUnits[p.Obj] = append(fileUnits[p.Obj], n)
				}
			}
		}
	}
	for _, it := range t.Items {
		s := l.W.source(it.Conn)
		var us []*UnitN
		var objs []*Obj
		for x, pth := range it.Paths {
			sz := int64(0)
			if x < len(it.Sizes) {
				sz = it.Sizes[x]
			}
			o := l.at(s, pth, sz).Obj
			objs = append(objs, o)
			us = append(us, fileUnits[o]...)
		}
		if len(us) == 0 && t.Kind == model.Book {
			for _, o := range objs {
				for _, b := range bound[o] {
					if b.conn != it.Conn {
						us = append(us, b.u)
					}
				}
			}
		}
		if len(us) == 0 && t.Kind != model.Movie && t.Kind != model.Other {
			key, group := it.UnitKey, it.Group
			if key == "" {
				key = it.Name
			}
			us = []*UnitN{get(group, key, it.Name)}
		}
		for _, u := range us {
			dup := false
			for _, x := range u.Items {
				dup = dup || x == it
			}
			if !dup {
				u.Items = append(u.Items, it)
			}
			for _, o := range objs {
				addObj(u, o)
				bound[o] = append(bound[o], said{u, it.Conn})
			}
		}
	}
	sort.SliceStable(t.Units, func(i, j int) bool {
		a, b := t.Units[i], t.Units[j]
		if a.Group != b.Group {
			return Natural(a.Group, b.Group)
		}
		return Natural(a.Key, b.Key)
	})
}

func Natural(a, b string) bool { // so Season 10 follows Season 9
	for a != "" && b != "" {
		if a[0] >= '0' && a[0] <= '9' && b[0] >= '0' && b[0] <= '9' {
			i, j, x, y := 0, 0, 0, 0
			for ; i < len(a) && a[i] >= '0' && a[i] <= '9'; i++ {
				x = x*10 + int(a[i]-'0')
			}
			for ; j < len(b) && b[j] >= '0' && b[j] <= '9'; j++ {
				y = y*10 + int(b[j]-'0')
			}
			if x != y {
				return x < y
			}
			a, b = a[i:], b[j:]
			continue
		}
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		a, b = a[1:], b[1:]
	}
	return len(a) < len(b)
}

func (l *Library) addJobs() {
	got := map[string]*model.Event{}
	hist := map[string][]*T{} // download id -> titles, as the managers recorded it
	ref := map[string]*T{}
	for _, t := range l.Ts {
		for _, r := range t.Refs {
			ref[r.Key()] = t
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil {
			continue
		}
		for i := range s.Snap.Events {
			e := &s.Snap.Events[i]
			if k := strings.ToLower(e.DownloadID); e.Free != nil && k != "" && (got[k] == nil || e.At.After(got[k].At)) {
				got[k] = e
			}
			if t := ref[e.Conn+"|"+e.TitleID]; t != nil && e.DownloadID != "" && (e.Type == "grabbed" || e.Type == "imported") {
				hist[strings.ToLower(e.DownloadID)] = addT(hist[strings.ToLower(e.DownloadID)], t)
			}
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil {
			continue
		}
		for i := range s.Snap.Jobs {
			j := &JobN{Job: &s.Snap.Jobs[i], Src: s, Got: got[strings.ToLower(s.Snap.Jobs[i].ID)]}
			for _, f := range j.Files {
				p := l.at(s, f.Path, f.Size)
				p.Jobs = append(p.Jobs, j)
				j.At = append(j.At, p)
				j.Objs = append(j.Objs, p.Obj)
				for _, t := range p.Obj.Ts {
					j.Ts = addT(j.Ts, t)
				}
			}
			if len(j.Ts) > 0 {
				j.Why = "same file on disk"
			} else if ts := hist[strings.ToLower(j.ID)]; len(ts) > 0 {
				j.Ts, j.Why = ts, "the manager's own history names this download"
			}
			l.Jobs = append(l.Jobs, j)
			l.jobs[j.Key()] = j
		}
	}
	for _, j := range l.Jobs {
		if len(j.Ts) == 0 { // another job may already have made a title for the same data
			for _, o := range j.Objs {
				for _, t := range o.Ts {
					j.Ts = addT(j.Ts, t)
				}
			}
		}
		if len(j.Ts) == 0 {
			t := &T{Key: "j:" + j.Key(), Keys: map[string]bool{"j:" + j.Key(): true}, Kind: model.Other, Name: j.Name, IDs: map[string]string{}}
			l.Ts = append(l.Ts, t)
			j.Ts = []*T{t}
		}
		for _, t := range j.Ts {
			t.Jobs = append(t.Jobs, j)
			t.Keys["j:"+j.Key()] = true
			for _, o := range j.Objs {
				if len(o.Ts) == 0 || len(j.Ts) == 1 {
					t.own(o)
				}
			}
		}
	}
}

func addT(ts []*T, t *T) []*T {
	for _, x := range ts {
		if x == t {
			return ts
		}
	}
	return append(ts, t)
}

func (l *Library) requests() {
	ids := map[string]*T{}
	for _, t := range l.Ts {
		for s, id := range t.IDs {
			ids[t.Kind+":"+s+":"+id] = t
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil {
			continue
		}
		for i := range s.Snap.Requests {
			r := &s.Snap.Requests[i]
			for _, k := range []string{"tmdb", "tvdb", "imdb"} {
				if t := ids[r.Kind+":"+k+":"+r.IDs[k]]; t != nil && r.IDs[k] != "" {
					t.Reqs = append(t.Reqs, r)
					break
				}
			}
		}
	}
}

// players are the sources that say who watched what: media servers, or everything else that does.
func (l *Library) players(real bool) (out []*Source) {
	for _, s := range l.W.Sources {
		if s.Snap != nil && (s.Family == "player") == real {
			out = append(out, s)
		}
	}
	return
}

// persons lists the viewers. Accounts nobody grouped each count as their own person.
func (l *Library) persons() {
	used := map[string]bool{}
	for _, p := range l.W.Set.People {
		l.people = append(l.people, p)
		for _, a := range p.Accounts {
			used[a] = true
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil || s.Family != "player" && len(s.Snap.Items) == 0 {
			continue
		}
		for _, u := range s.Snap.Users {
			if !used[u.Key()] {
				l.people = append(l.people, Person{ID: u.Key(), Name: u.Name, Accounts: []string{u.Key()}, Counts: true})
			}
		}
	}
}

// Scope is what one row stands for.
type Scope struct {
	Row   string
	T     *T
	Group string
	Unit  *UnitN
	Obj   *Obj
	Job   *JobN
	Objs  []*Obj
	Jobs  []*JobN
	Units []*UnitN
	Whole bool // the entire title
}

const sep = "\x1f"

func (l *Library) Scope(row string) *Scope {
	if len(row) < 3 {
		return nil
	}
	s := &Scope{Row: row}
	rest := row[2:]
	switch row[:2] {
	case "t:":
		t := l.byKey[rest]
		if t == nil {
			return nil
		}
		s.T, s.Objs, s.Jobs, s.Units, s.Whole = t, t.Objs, t.Jobs, t.Units, true
	case "g:", "u:":
		f := strings.Split(rest, sep)
		t := l.byKey[f[0]]
		if t == nil || len(f) < 2 {
			return nil
		}
		s.T, s.Group = t, f[1]
		for _, u := range t.Units {
			if u.Group == f[1] && (row[:2] == "g:" || len(f) > 2 && u.Key == f[2]) {
				s.Units = append(s.Units, u)
				for _, o := range u.Objs {
					s.Objs = addO(s.Objs, o)
				}
			}
		}
		if len(s.Units) == 0 {
			return nil
		}
		if row[:2] == "u:" {
			s.Unit = s.Units[0]
		}
		s.Jobs = jobsOf(s.Objs)
	case "f:":
		o := l.Objs[rest]
		if o == nil {
			return nil
		}
		s.Obj, s.Objs, s.Jobs = o, []*Obj{o}, jobsOf([]*Obj{o})
		if len(o.Ts) > 0 {
			s.T = o.Ts[0]
			for _, u := range s.T.Units {
				for _, x := range u.Objs {
					if x == o {
						s.Units = append(s.Units, u)
					}
				}
			}
		}
	case "j:":
		j := l.jobs[rest]
		if j == nil {
			return nil
		}
		s.Job, s.Jobs, s.Objs = j, []*JobN{j}, j.Objs
		if len(j.Ts) > 0 {
			s.T = j.Ts[0]
		}
	default:
		return nil
	}
	return s
}

func addO(os []*Obj, o *Obj) []*Obj {
	for _, x := range os {
		if x == o {
			return os
		}
	}
	return append(os, o)
}

func jobsOf(os []*Obj) []*JobN {
	var out []*JobN
	seen := map[*JobN]bool{}
	for _, o := range os {
		for _, p := range o.Paths {
			for _, j := range p.Jobs {
				if !seen[j] {
					seen[j] = true
					out = append(out, j)
				}
			}
		}
	}
	return out
}

// Show gives a path as the owner knows it: folder label, then the rest. Never the machine's full path.
func (l *Library) Show(p *Path) string { return showPath(l.W, p.Host, p.Path) }

func showPath(w *World, host, p string) string {
	if r := rootFor(w, host, p); r != nil {
		s := strings.TrimPrefix(strings.TrimPrefix(p, strings.TrimRight(r.Path, "/")), "/")
		return r.Label + "/" + s
	}
	return "outside your folders: …/" + path.Base(p)
}
