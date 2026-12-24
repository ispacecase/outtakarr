package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/model"
	"github.com/ispacecase/reclaimarr/internal/store"
)

// Swap is a big file on its way to being a smaller one. The old file keeps a second name in the recycle bin from
// before anything is fetched until the owner lets it go, so every moment of a swap can be taken back.
type Swap struct {
	ID       string        `json:"id"` // of the operation that began it
	Row      string        `json:"row"`
	Name     string        `json:"name"`
	By       string        `json:"by"`
	At       time.Time     `json:"at"`
	Conn     string        `json:"conn"`
	Title    string        `json:"title"` // the manager's id for it
	Units    []string      `json:"units,omitempty"`
	Release  model.Release `json:"release"`
	Old      []OldFile     `json:"old"`
	New      []model.MFile `json:"new,omitempty"`
	Watch    bool          `json:"watch,omitempty"`   // the manager was looking for something better
	Watched  []string      `json:"watched,omitempty"` // for these units, or none for the whole title
	State    string        `json:"state"`             // fetching, placing, checking, ready, worse, stuck, over
	Note     string        `json:"note,omitempty"`
	Lost     []string      `json:"lost,omitempty"` // languages the new one turned out not to have
	Download string        `json:"download,omitempty"`
	Here     bool          `json:"here,omitempty"` // the download was already there, so no queue will mention it
	Looked   time.Time     `json:"looked,omitzero"`
	Placed   time.Time     `json:"placed,omitzero"`
	Hidden   bool          `json:"hidden,omitempty"`
}

type OldFile struct {
	model.MFile
	Host  string `json:"host"`
	Here  string `json:"here"` // its path on this machine
	Shown string `json:"shown"`
	Bin   string `json:"bin"` // the held copy's id
}

func (s *Swap) open() bool { return s.State != "over" }

// busy: the held copy is all that stands behind the old file, so it may not be emptied yet.
func (s *Swap) busy() bool {
	return s.State == "fetching" || s.State == "placing" || s.State == "checking"
}

func (e *Engine) Swaps() []Swap {
	ss, _ := store.All[Swap](e.DB, "swap")
	sort.Slice(ss, func(i, j int) bool { return ss[i].At.After(ss[j].At) })
	return ss
}

func (e *Engine) swapOf(row string) *Swap {
	for _, s := range e.Swaps() {
		if s.open() && s.Row == row {
			return &s
		}
	}
	return nil
}

// swapping finds the manager in charge of a row and the files it has for it.
func (e *Engine) swapping(l *Library, row string) (*Scope, *Source, *model.Title, []string, []OldFile, error) {
	s := l.Scope(row)
	if s == nil || s.T == nil || s.Job != nil || s.Obj != nil {
		return nil, nil, nil, nil, nil, errors.New("choose a title, season, album or episode")
	}
	for _, t := range s.T.Refs {
		src := l.W.source(t.Conn)
		if src == nil {
			continue
		}
		if _, ok := e.Adapter(t.Conn).(adapter.Swapper); !ok {
			continue
		}
		units := []string{} // the parts there are files for; the rest of a season is none of our business
		var old []OldFile
		for _, o := range s.Objs {
			for _, p := range o.Paths {
				for _, f := range p.Files {
					if f.T == t && !p.Missing {
						units = append(units, f.F.Units...)
						old = append(old, OldFile{MFile: *f.F, Host: p.Host, Here: p.Path, Shown: l.Show(p)})
					}
				}
			}
		}
		if len(old) > 0 {
			sort.Slice(old, func(i, j int) bool { return old[i].Here < old[j].Here })
			return s, src, t, model.Uniq(units), old, nil
		}
	}
	return nil, nil, nil, nil, nil, errors.New("no movie, show, music or book manager has a file for this, so there is nobody to ask for another")
}

type Offers struct {
	Have     []OldFile       `json:"have"`
	Size     int64           `json:"size"`
	In       string          `json:"in"`
	Releases []model.Release `json:"releases"` // smaller ones only, smallest first
	Bigger   int             `json:"bigger"`   // how many were left out
}

// Smaller asks the manager what it could get instead. Looking costs its indexers one search and changes nothing.
func (e *Engine) Smaller(ctx context.Context, row string) (*Offers, error) {
	l := e.Lib()
	_, src, t, units, old, err := e.swapping(l, row)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute) // indexers can be slow
	defer cancel()
	if len(t.Units) > 0 && len(units) == 0 {
		return nil, errors.New("choose one season, album or episode at a time")
	}
	rs, err := e.Adapter(t.Conn).(adapter.Swapper).Releases(ctx, *t, units)
	if err != nil {
		return nil, err
	}
	o := &Offers{Have: old, In: src.Name, Releases: []model.Release{}}
	for _, f := range old {
		o.Size += f.Size
	}
	for _, r := range rs {
		if r.Size >= o.Size*95/100 {
			o.Bigger++
			continue
		}
		h := sha256.Sum256([]byte(r.Conn + "|" + t.ID + "|" + r.ID))
		id := hex.EncodeToString(h[:12])
		if err := e.DB.Put("offer", id, offer{r, row, t.ID, units, e.Clock()}); err != nil {
			return nil, err
		}
		r.ID = id
		o.Releases = append(o.Releases, r)
	}
	sort.SliceStable(o.Releases, func(i, j int) bool { return o.Releases[i].Size < o.Releases[j].Size })
	return o, nil
}

// offer is one release as the manager named it, tied to the exact files it was looked up for. The real name can
// hold an indexer's private key, so it stays in here; everyone else sees only the offer's own number.
type offer struct {
	Release model.Release `json:"release"`
	Row     string        `json:"row"`
	Title   string        `json:"title"`
	Units   []string      `json:"units"`
	At      time.Time     `json:"at"`
}

const offerLife = 2 * time.Hour

func (e *Engine) offer(id string) (*offer, error) {
	var o offer
	if id == "" || e.DB.Get("offer", id, &o) != nil || e.Clock().Sub(o.At) > offerLife {
		return nil, errors.New("look for smaller versions again, and pick one from the list")
	}
	return &o, nil
}

func gone(have, now []string) (out []string) {
	for _, a := range have {
		found := false
		for _, b := range now {
			found = found || a == b
		}
		if !found {
			out = append(out, a)
		}
	}
	return
}

func (e *Engine) PreviewSwap(ctx context.Context, user, kind string, c Choice) (*Plan, error) {
	p, err := e.swapPlan(ctx, kind, c)
	if err != nil {
		return nil, err
	}
	return e.freeze(user, p)
}

func (e *Engine) swapPlan(ctx context.Context, kind string, c Choice) (*Plan, error) {
	switch {
	case len(c.Rows) != 1:
		return nil, errors.New("choose one thing at a time")
	case kind == "replace":
		return e.replacePlan(ctx, c)
	case kind == "place", kind == "unreplace":
		var s Swap
		if err := e.DB.Get("swap", c.Rows[0], &s); err != nil || !s.open() {
			return nil, errors.New("that replacement is already finished")
		}
		if kind == "place" {
			return e.placePlan(ctx, c, &s)
		}
		return e.unreplacePlan(ctx, c, &s)
	}
	return nil, errors.New("unknown action")
}

// replacePlan holds on to the old files, then has the manager fetch exactly one release. Nothing is removed.
func (e *Engine) replacePlan(ctx context.Context, c Choice) (*Plan, error) {
	p := newPlan("replace", c)
	l := e.fresh(ctx, c.Rows)
	s, src, t, units, old, err := e.swapping(l, c.Rows[0])
	if err != nil {
		return nil, err
	}
	of, err := e.offer(c.Get)
	if err != nil {
		return nil, err
	}
	r := of.Release
	if of.Row != c.Rows[0] || r.Conn != t.Conn || of.Title != t.ID || !slices.Equal(of.Units, units) {
		return nil, errors.New("that version was found for something else. Look for smaller versions again")
	}
	name := l.row(levelOf(c.Rows[0]), s).Title
	p.Titles = []string{name}
	p.Hidden = s.T.Priv
	block := func(code, text, fix string) {
		p.Blocks = append(p.Blocks, Block{Code: code, Row: c.Rows[0], Title: name, Text: text, Fix: fix})
	}
	if src.Trouble != "" || src.Snap == nil {
		block("stale", src.Name+" is not answering.", "Try again when it is back.")
	}
	if e.swapOf(c.Rows[0]) != nil {
		block("busy", "It is already being replaced.", "")
	}
	for _, q := range l.protections(s, l.row(levelOf(c.Rows[0]), s)) {
		switch q.Code {
		case "keep", "rule", "favorite": // someone wants this one as it is
			block(q.Code, up(q.Text)+".", "Change that first if you changed your mind.")
		default: // it is not going away, only getting smaller
			p.Warn = append(p.Warn, up(q.Text)+".")
		}
	}
	var size int64
	pool := ""
	for i, f := range old {
		size += f.Size
		o := l.Paths[f.Host+"|"+f.Here]
		if o == nil || o.E == nil || o.Obj == nil {
			block("unseen", f.Shown+" cannot be reached, so the old one could not be kept safe.", "Allow its folder first, or connect a helper on that machine.")
			continue
		}
		p.Blocks = append(p.Blocks, e.folderRules(f.Host, f.Here, f.Shown)...)
		pool = o.Obj.Pool
		p.Steps = append(p.Steps, Step{Kind: "hold", Host: f.Host, Path: f.Here, Want: o.E.ID, Alloc: o.Obj.Alloc, Shown: f.Shown, Name: name, Title: s.T.Key, Text: "Keep a safety copy of " + f.Shown + ". It takes no extra space"})
		p.Locks = append(p.Locks, "o:"+o.Obj.Key)
		for _, x := range f.Audio {
			if i == 0 && len(r.Langs) > 0 && len(gone([]string{x}, r.Langs)) > 0 {
				p.Warn = append(p.Warn, "You have it in "+adapter.LangName(x)+", and the listing does not mention that. Listings are often incomplete. It is checked once the file is here, and nothing is let go without telling you.")
			}
		}
		if i == 0 && !strings.EqualFold(f.Edition, r.Edition) {
			p.Warn = append(p.Warn, "Yours is "+or(f.Edition, "the ordinary cut")+", this one is "+or(r.Edition, "the ordinary cut")+".")
		}
	}
	if r.Size >= size {
		block("bigger", "That one is not smaller any more.", "")
	}
	if r.Doubt != "" {
		p.Warn = append(p.Warn, src.Name+" says about this one: "+r.Doubt)
	}
	if r.Seeders != nil && *r.Seeders == 0 {
		p.Warn = append(p.Warn, "Nobody is sharing it right now, so it may never arrive.")
	}
	for _, x := range e.oldRoots() {
		if x.Host+"/"+x.Pool == pool && x.Free < r.Size+1<<30 && !e.Demo {
			block("space", fmt.Sprintf("There is only %s free, and the new one needs %s before the old one can go.", Bytes(x.Free), Bytes(r.Size)), "Make a little room first.")
			break
		}
	}
	if on, watched := watching(t, units); on {
		p.Steps = append(p.Steps, Step{Kind: "unmonitor", Conn: t.Conn, Target: t.ID, Name: name, Units: watched, IDs: t.IDs, Text: "Tell " + src.Name + " to stop looking for a better version, or it would fetch the big one again"})
	}
	get := Step{Kind: "grab", Conn: t.Conn, Target: t.ID, Name: r.Title, Dest: c.Get, Alloc: r.Size, Text: fmt.Sprintf("Have %s download “%s”, %s", src.Name, r.Title, Bytes(r.Size))}
	if j := l.already(r, src.Host); j != nil {
		get.IDs, get.Text = map[string]string{"here": j.ID}, fmt.Sprintf("Use “%s”, which is already in %s. Nothing has to be downloaded", r.Title, j.Src.Name)
	}
	p.Steps = append(p.Steps, get)
	p.Stays = append(p.Stays, Survivor{Title: name, Text: "The one you have stays where it is until the new one has arrived. Then the new one takes its place, and the old one waits in the recycle bin until you let it go."})
	p.Locks = append(p.Locks, "t:"+s.T.Key)
	sealSteps(p)
	return p, nil
}

// already finds a finished download of exactly this release whose files are still there, such as one left seeding from an earlier swap. Whether
// it really holds this title is asked of the manager later, as with any other download.
func (l *Library) already(r model.Release, host string) *JobN {
	for _, j := range l.Jobs {
		if j.Name == r.Title && j.Complete && !j.Busy && len(j.Objs) > 0 && j.Src.Host == host && j.Src.Trouble == "" && math.Abs(float64(j.Size-r.Size)) <= float64(r.Size)*.05 {
			return j
		}
	}
	return nil
}

func or(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// watching says whether the manager watches for these units, and which. A movie has none.
func watching(t *model.Title, units []string) (bool, []string) {
	if len(t.Units) == 0 {
		return t.Monitored == nil || *t.Monitored, nil
	}
	var on []string
	for _, u := range t.Units {
		for _, x := range units {
			if u.ID == x && (u.Monitored == nil || *u.Monitored) {
				on = append(on, x)
			}
		}
	}
	return len(on) > 0, on
}

// placePlan puts an arrived download in the old file's place, by the manager's own hand.
func (e *Engine) placePlan(ctx context.Context, c Choice, s *Swap) (*Plan, error) {
	p := newPlan("place", c)
	p.Titles, p.Hidden = []string{s.Name}, s.Hidden
	for _, o := range s.Old {
		var b BinItem
		f := e.FS(o.Host)
		if e.DB.Get("bin", o.Bin, &b) != nil || f == nil {
			p.Blocks = append(p.Blocks, Block{Code: "lost", Title: s.Name, Text: "The safety copy of " + o.Shown + " is gone, so nothing will be replaced."})
			continue
		}
		if ss, err := f.Stat(ctx, []string{b.Bin}); err != nil || !ss[0].Exists || ss[0].ID != b.Want {
			p.Blocks = append(p.Blocks, Block{Code: "lost", Title: s.Name, Text: "The safety copy of " + o.Shown + " is not as it was, so nothing will be replaced."})
		}
	}
	ids := []string{}
	for _, o := range s.Old {
		ids = append(ids, o.ID)
	}
	p.Steps = append(p.Steps, Step{Kind: "place", Conn: s.Conn, Target: s.Title, Name: s.Release.Title, Dest: s.Download, Units: s.Units, Paths: ids, Text: "Have " + e.name(s.Conn) + " put the new one in the old one's place"})
	p.Steps = append(p.Steps, e.refreshers(s)...)
	p.Locks = []string{"s:" + s.ID}
	sealSteps(p)
	return p, nil
}

func (e *Engine) refreshers(s *Swap) (out []Step) {
	l := e.Lib()
	for _, src := range l.W.Sources {
		if src.Family != "player" || src.Trouble != "" {
			continue
		}
		var ps []string
		for _, o := range s.Old {
			if o.Host == src.Host {
				ps = append(ps, model.Back(src.Mappings, o.Here))
			}
		}
		if len(ps) > 0 {
			out = append(out, Step{Kind: "refresh", Conn: src.ID, Paths: ps, Soft: true, Text: "Refresh just this part of " + src.Name})
		}
	}
	return
}

// unreplacePlan goes back to how it was, from wherever a swap has got to.
func (e *Engine) unreplacePlan(ctx context.Context, c Choice, s *Swap) (*Plan, error) {
	p := newPlan("unreplace", c)
	p.Titles, p.Hidden = []string{s.Name}, s.Hidden
	src := e.name(s.Conn)
	block := func(text, fix string) {
		p.Blocks = append(p.Blocks, Block{Code: "restore", Title: s.Name, Text: text, Fix: fix})
	}
	if s.State == "placing" {
		block("The new one is being put in place this moment.", "Try again when that is done.")
	}
	l := e.fresh(ctx, []string{s.Row})
	back := false
	var takes, puts []Step
	held := map[string]string{}
	for _, o := range s.Old {
		var b BinItem
		f := e.FS(o.Host)
		if err := e.DB.Get("bin", o.Bin, &b); err != nil || f == nil {
			block("The safety copy of "+o.Shown+" is gone, so it cannot be put back.", "")
			continue
		}
		ss, err := f.Stat(ctx, []string{b.Bin, b.Path})
		if err != nil || !ss[0].Exists || ss[0].ID != b.Want {
			block("The safety copy of "+o.Shown+" is not as it was.", "")
			continue
		}
		x := Step{Host: b.Host, Path: b.Path, Bin: b.Bin, Want: b.Want, Shown: b.Shown, Name: s.Name, Title: b.Key, Target: b.ID, Alloc: b.Alloc}
		p.Locks = append(p.Locks, "b:"+b.ID)
		if ss[1].Exists && ss[1].ID.Dev == b.Want.Dev && ss[1].ID.Ino == b.Want.Ino { // it never left
			x.Kind, x.Text = "purge", "Let go of the extra name that kept "+b.Shown+" safe. The file itself stays"
			puts = append(puts, x)
			continue
		}
		back = true
		if ss[1].Exists { // looked at just now, unlike the library, which may still show what was there
			held[b.Host+"|"+b.Path] = b.Shown
		}
		x.Kind, x.Text = "restore", "Put "+b.Shown+" back"
		puts = append(puts, x)
	}
	if back {
		for _, n := range s.New {
			o := l.Paths[l.local(s.Conn, n.Path)]
			if o == nil || o.E == nil || o.Obj == nil {
				continue
			}
			p.Blocks = append(p.Blocks, e.folderRules(o.Host, o.Path, l.Show(o))...)
			takes = append(takes, Step{Kind: "bin", Host: o.Host, Path: o.Path, Want: o.E.ID, Nlink: o.E.Nlink, Alloc: o.Obj.Alloc, Shown: l.Show(o), Name: s.Name, Title: s.Row, Text: "Move the new " + l.Show(o) + " to the recycle bin"})
			delete(held, o.Key())
		}
		for _, k := range sortedKeys(held) {
			block("Something else is at "+held[k]+" now. It will not be overwritten.", "Move that file away first.")
		}
	}
	p.Steps = append(takes, puts...)
	if back {
		p.Steps = append(p.Steps, Step{Kind: "rescan", Conn: s.Conn, Target: s.Title, Name: s.Name, Soft: true, Text: "Have " + src + " look at the files again"})
		p.Steps = append(p.Steps, e.refreshers(s)...)
	}
	if s.Watch {
		p.Steps = append(p.Steps, Step{Kind: "monitor", Conn: s.Conn, Target: s.Title, Name: s.Name, Units: s.Watched, Soft: true, Text: "Have " + src + " watch for it again, as before"})
	}
	if s.State == "fetching" || s.State == "stuck" {
		p.Stays = append(p.Stays, Survivor{Title: s.Name, Text: "The new download itself is left alone. Clean it up like any other if you do not want it."})
	}
	p.Locks = append(p.Locks, "s:"+s.ID)
	sealSteps(p)
	return p, nil
}

// swapped keeps the record of a swap in step with an operation that touched it.
func (e *Engine) swapped(op *Op) {
	switch op.Plan.Kind {
	case "replace":
		var of offer
		if e.DB.Get("offer", op.Plan.Choice.Get, &of) != nil {
			return
		}
		r := of.Release
		r.ID = ""
		defer e.DB.Del("offer", op.Plan.Choice.Get)
		s := Swap{ID: op.ID, Row: op.Plan.Choice.Rows[0], By: op.By, At: e.Clock(), Name: op.Plan.Titles[0], Release: r, Conn: r.Conn, State: "fetching", Hidden: op.Plan.Hidden}
		held := map[string]string{}
		for _, x := range op.Steps {
			switch {
			case x.Kind == "hold" && x.State == "done":
				held[x.Host+"|"+x.Path] = op.ID + "-" + x.ID
			case x.Kind == "unmonitor" && x.State == "done":
				s.Watch, s.Watched = true, x.Units
			case x.Kind == "grab":
				s.Title, s.Download, s.Here = x.Target, x.IDs["here"], x.IDs["here"] != ""
				if x.State != "done" {
					s.State, s.Note = "stuck", "The new one could not be fetched, so nothing was replaced."
				}
			}
		}
		if len(held) == 0 {
			return
		}
		_, _, _, units, old, err := e.swapping(e.Lib(), s.Row)
		if err != nil {
			return
		}
		s.Units = units
		for _, o := range old {
			if o.Bin = held[o.Host+"|"+o.Here]; o.Bin != "" {
				s.Old = append(s.Old, o)
			}
		}
		if err := e.DB.Put("swap", s.ID, s); err != nil {
			log.Printf("replacement: %v", err)
		}
	case "place", "unreplace":
		var s Swap
		if e.DB.Get("swap", op.Plan.Choice.Rows[0], &s) != nil {
			return
		}
		switch {
		case op.Plan.Kind == "unreplace" && op.State == "done":
			s.State = "over"
		case op.Plan.Kind == "place" && op.Steps[0].State == "done":
			s.State, s.Note, s.Placed = "checking", "", e.Clock()
		case op.Plan.Kind == "place":
			s.State, s.Note = "stuck", "The new one arrived, but could not be put in place: "+op.Steps[0].Note
		}
		e.DB.Put("swap", s.ID, s)
	case "empty", "restore":
		for _, s := range e.Swaps() {
			left := 0
			for _, o := range s.Old {
				var b BinItem
				if e.DB.Get("bin", o.Bin, &b) == nil {
					left++
				}
			}
			if s.open() && !s.busy() && left == 0 {
				s.State = "over"
				e.DB.Put("swap", s.ID, s)
			}
		}
	}
}

// Follow moves every open swap along: has it arrived, is it in place, does it play.
func (e *Engine) Follow(ctx context.Context) {
	for _, s := range e.Swaps() {
		if !s.busy() {
			continue
		}
		x, was := s, s.State
		wait := 20 * time.Second
		if age := e.Clock().Sub(s.At); age > time.Hour {
			wait = 5 * time.Minute
		}
		if e.Clock().Sub(s.Looked) < wait {
			continue
		}
		x.Looked = e.Clock()
		switch s.State {
		case "fetching":
			e.arriving(ctx, &x)
		case "placing": // the app stopped in the middle: ask what really happened
			m, _ := e.Adapter(s.Conn).(adapter.Manager)
			if m == nil {
				continue
			}
			t, err := m.Title(ctx, s.Title)
			if err != nil || t == nil {
				continue
			}
			x.State = "checking"
			for _, f := range t.Files {
				for _, o := range s.Old {
					if f.ID == o.ID {
						x.State = "fetching"
					}
				}
			}
			x.Placed = e.Clock()
		case "checking":
			e.judge(ctx, &x)
		}
		var now Swap // an operation may have moved it on meanwhile
		if e.DB.Get("swap", s.ID, &now) != nil || now.State != was {
			continue
		}
		e.DB.Put("swap", x.ID, x)
		if x.State != was && x.State != "placing" {
			e.rebuild()
			switch x.State {
			case "ready":
				e.Tell("done", "A smaller version is in place", x.Name+": "+x.Note+" The old one is waiting in the recycle bin for your word.", "", x.Hidden)
			case "worse", "stuck":
				e.Tell("trouble", "A replacement needs a look", x.Name+": "+x.Note, "", x.Hidden)
			}
		}
	}
}

func (e *Engine) arriving(ctx context.Context, s *Swap) {
	m, ok := e.Adapter(s.Conn).(adapter.Manager)
	if !ok {
		s.Note = "Its manager is not connected."
		return
	}
	x, ok := m.(adapter.Swapper)
	if !ok {
		return
	}
	q, err := m.Queue(ctx)
	if err != nil {
		s.Note = "Waiting for " + e.name(s.Conn) + " to answer."
		return
	}
	state, why, left := "", "", int64(0)
	for _, i := range q {
		if i.TitleID == s.Title && (i.DownloadID == s.Download && s.Download != "" || i.Name == s.Release.Title) {
			s.Download, state, why, left = i.DownloadID, i.State, strings.Join(i.Messages, " "), i.Left
			break
		}
	}
	unlisted := false
	if state == "" && !s.Here { // a manager that once imported this very download does not list it a second time
		if j := e.landed(ctx, s); j != nil {
			unlisted, s.Here, s.Download = true, true, j.ID
		}
	}
	switch {
	case s.Here:
	case state == "" && (s.Download != "" || e.Clock().Sub(s.At) > 10*time.Minute):
		s.State, s.Note = "stuck", e.name(s.Conn)+" no longer lists the download. Nothing was replaced."
		return
	case state == "" || state == "downloading" || left > 0: // it can be called blocked long before it is here
		s.Note = "Downloading."
		if left > 0 {
			s.Note = "Downloading, " + Bytes(left) + " to go."
		}
		return
	}
	t, err := m.Title(ctx, s.Title)
	if err != nil || t == nil {
		return
	}
	if unlisted && slices.ContainsFunc(s.Old, func(o OldFile) bool {
		return !slices.ContainsFunc(t.Files, func(f model.MFile) bool { return f.ID == o.ID })
	}) {
		s.State, s.Note = "stuck", e.name(s.Conn)+" no longer has the old file, though Reclaimarr did not replace it. The safety copy is in the recycle bin."
		return
	}
	fs, err := x.Arrived(ctx, *t, s.Download)
	if err != nil {
		s.Note = "It has arrived. " + e.name(s.Conn) + " could not read it yet: " + err.Error()
		return
	}
	var units []string
	var size, had int64
	for _, i := range adapter.Wanted(fs, s.Units) {
		f := fs[i]
		units, size = append(units, f.Units...), size+f.Size
	}
	var need []string
	for _, o := range s.Old {
		need, had = append(need, o.Units...), had+o.Size
	}
	switch {
	case size == 0:
		s.State, s.Note = "stuck", "The download finished, but holds nothing usable for this title. Nothing was replaced. "+why
		return
	case len(gone(need, units)) > 0:
		s.State, s.Note = "stuck", fmt.Sprintf("The download is missing %d of the episodes or tracks you have. Nothing was replaced.", len(gone(model.Uniq(need), units)))
		return
	case size >= had:
		s.State, s.Note = "stuck", "What arrived is not smaller than what you have. Nothing was replaced."
		return
	}
	l := e.fresh(ctx, []string{s.Row})
	for id, x := range l.W.StreamX {
		if x != "" {
			s.Note = "It has arrived. " + e.name(id) + " does not say what is being played right now, so it waits."
			return
		}
	}
	if sc := l.Scope(s.Row); sc != nil {
		for _, r := range l.protections(sc, l.row(levelOf(s.Row), sc)) {
			switch r.Code {
			case "playing":
				s.Note = "It has arrived. " + up(r.Text) + ", so it waits until that is over."
				return
			case "keep", "rule", "favorite":
				s.Note = "It has arrived. " + up(r.Text) + ", so nothing is replaced."
				return
			}
		}
	}
	s.State = "placing"
	if e.DB.Put("swap", s.ID, *s) != nil {
		return
	}
	p, err := e.PreviewSwap(ctx, s.By, "place", Choice{Rows: []string{s.ID}})
	if err == nil && len(p.Blocks) > 0 {
		s.State, s.Note = "stuck", p.Blocks[0].Text
		e.DB.Put("swap", s.ID, *s)
		return
	}
	if err == nil {
		_, err = e.Run(ctx, s.By, p.ID)
	}
	if err != nil {
		s.State, s.Note = "fetching", "It has arrived. "+up(err.Error())
		e.DB.Put("swap", s.ID, *s)
		return
	}
	e.idle()
}

// landed asks the download programs themselves whether it has arrived.
func (e *Engine) landed(ctx context.Context, s *Swap) *JobN {
	src := e.Lib().W.source(s.Conn)
	if src == nil {
		return nil
	}
	for _, c := range e.Lib().W.Sources {
		if c.Holds && c.Host == src.Host && e.Sync(ctx, c.ID) != nil {
			return nil
		}
	}
	return e.rebuild().already(s.Release, src.Host)
}

// judge compares the new file with the old one. Length and languages come from the file itself, as the manager
// read them, and a media server has to have opened it too before anyone is told the old one can go.
func (e *Engine) judge(ctx context.Context, s *Swap) {
	e.Sync(ctx, s.Conn)
	l := e.rebuild()
	src := l.W.source(s.Conn)
	if src == nil || src.Snap == nil {
		return
	}
	s.New = nil
	oldID := map[string]bool{}
	var need, had, has []string
	var was, runs float64
	for _, o := range s.Old {
		oldID[o.ID] = true
		need, had, was = append(need, o.Units...), append(had, o.Audio...), was+o.Runtime
	}
	for _, t := range src.Snap.Titles {
		if t.ID != s.Title {
			continue
		}
		for _, f := range t.Files {
			if !oldID[f.ID] && (len(need) == 0 || len(gone(f.Units, need)) < len(f.Units)) {
				s.New = append(s.New, f)
				has, runs = append(has, f.Audio...), runs+f.Runtime
			}
		}
	}
	late := e.Clock().Sub(s.Placed) > 30*time.Minute
	if len(s.New) == 0 {
		if late {
			s.State, s.Note = "worse", src.Name+" does not show the new file."
		}
		return
	}
	s.Lost = gone(model.Uniq(had), has)
	switch {
	case was > 0 && runs > 0 && math.Abs(runs-was) > was*.05:
		s.State, s.Note = "worse", fmt.Sprintf("The new one runs %s and the old one ran %s.", clock(runs), clock(was))
		return
	case len(s.Lost) > 0:
		names := []string{}
		for _, x := range s.Lost {
			names = append(names, adapter.LangName(x))
		}
		s.State, s.Note = "worse", "The new one has no "+strings.Join(names, " or ")+" sound, and the old one did."
		return
	}
	players, seen := 0, []string{}
	for _, p := range l.W.Sources {
		if p.Family != "player" || p.Trouble != "" {
			continue
		}
		had := false
		for _, o := range s.Old {
			had = had || p.Host == o.Host
		}
		if !had {
			continue
		}
		players++
		e.Sync(ctx, p.ID)
		now, all := e.rebuild(), true
		for _, n := range s.New {
			ok := false
			if o := now.Paths[l.local(s.Conn, n.Path)]; o != nil {
				for _, i := range o.Items {
					ok = ok || i.Conn == p.ID && i.Runtime > 0
				}
			}
			all = all && ok
		}
		if all {
			seen = append(seen, p.Name)
		}
	}
	length := ""
	if runs > 0 {
		length = " It runs " + clock(runs) + ", like the old one."
	}
	switch {
	case len(seen) > 0:
		s.State, s.Note = "ready", strings.Join(seen, " and ")+" opened it."+length
	case players == 0 && runs > 0:
		s.State, s.Note = "ready", src.Name+" opened it. There is no media server to check with."+length
	case late:
		s.State, s.Note = "worse", "It is in place, but no media server has picked it up."
	default:
		s.Note = "In place. Waiting for a media server to open it."
	}
	if s.State == "ready" { // its days in the recycle bin start now
		for _, o := range s.Old {
			var b BinItem
			if e.DB.Get("bin", o.Bin, &b) == nil {
				b.Expires = e.Clock().Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour)
				e.DB.Put("bin", b.ID, b)
			}
		}
	}
}

func clock(secs float64) string {
	m := int(math.Round(secs / 60))
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %02d min", m/60, m%60)
}

func up(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// local is the key of a path as one connection writes it.
func (l *Library) local(conn, remote string) string {
	s := l.W.source(conn)
	if s == nil {
		return ""
	}
	p, _ := model.Translate(s.Mappings, remote)
	return s.Host + "|" + p
}
