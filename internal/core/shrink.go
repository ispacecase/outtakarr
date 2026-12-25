package core

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/press"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Making something smaller is a cleanup where a smaller file takes the original's place. The same planner works it
// out and the same steps carry it out; what comes on top is the making, which can take a night. The owner approves
// everything once, at the start. Until the smaller files are finished and checked, nothing in the library changes, so
// calling it off is only a matter of throwing away what is half made.

// Shrink is one approved piece of work: the files that have to change together, because one download holds them.
type Shrink struct {
	ID      string       `json:"id"`
	Rows    []string     `json:"rows"`
	Name    string       `json:"name"`
	Part    string       `json:"part,omitempty"`
	By      string       `json:"by"`
	At      time.Time    `json:"at"`
	Level   string       `json:"level"`
	Forever bool         `json:"forever,omitempty"` // let the originals go once the new ones have proven themselves
	Files   []ShrinkFile `json:"files"`
	State   string       `json:"state"` // seeding, queued, working, made, placing, settling, ready, worse, stuck, over
	Note    string       `json:"note,omitempty"`
	Doing   string       `json:"doing,omitempty"`
	Share   float64      `json:"share"`
	Paused  bool         `json:"paused,omitempty"`
	Left    float64      `json:"left,omitempty"` // seconds, likely
	Agreed  []string     `json:"agreed"`         // what the owner saw it would do
	Op      string       `json:"op,omitempty"`   // the change itself
	Looked  time.Time    `json:"looked,omitzero"`
	Placed  time.Time    `json:"placed,omitzero"`
	Hidden  bool         `json:"hidden,omitempty"`
	Proven  bool         `json:"proven,omitempty"` // a program has shown the new files; without that no original is let go
	Tries   int          `json:"tries,omitempty"`  // how often it could not take its place
}

type ShrinkFile struct {
	Pressing
	New *fsx.Pressed `json:"new,omitempty"` // finished and checked
}

// Pressing is one file to make smaller, and what is known about how that will go.
type Pressing struct {
	Row    string    `json:"row"`
	Host   string    `json:"host"`
	Path   string    `json:"path"`
	Shown  string    `json:"shown"`
	Title  string    `json:"title"`
	Want   fsx.Ident `json:"want"`
	Alloc  int64     `json:"alloc"`
	Likely int64     `json:"likely"` // size
	Secs   float64   `json:"secs,omitempty"`
	Tried  bool      `json:"tried,omitempty"` // a part of it was made smaller for real, so the numbers are not a guess
	Little bool      `json:"little,omitempty"`
	Waits  string    `json:"waits,omitempty"`
	pool   string
	runs   float64
	res    int
}

// Heir is the smaller file that stands where an original used to be.
type Heir struct {
	Path string    `json:"path"`
	ID   fsx.Ident `json:"id"`
}

func (h *Heir) ids() map[string]string {
	return map[string]string{"keep": fmt.Sprintf("%d:%d:%d:%d", h.ID.Dev, h.ID.Ino, h.ID.Size, h.ID.Mtime)}
}

// Small is a smaller file as the planner sees it. Before it is made there is only a guess at its size.
type Small struct {
	Bin   string
	ID    fsx.Ident
	Alloc int64
}

// steps puts it in the place that s describes.
func (m *Small) steps(s Step, l *Library) []Step {
	to := fsx.PressName(s.Path)
	h := Heir{to, m.ID}
	if to == s.Path {
		s.Kind, s.Bin, s.IDs, s.Text = "trade", m.Bin, h.ids(), "Let the smaller one take the place of "+s.Shown+", and move the original to the recycle bin"
		return []Step{s}
	}
	n := Step{Kind: "put", Host: s.Host, Path: to, Bin: m.Bin, Want: m.ID, Alloc: m.Alloc, Name: s.Name, Title: s.Title, Shown: l.shown(s.Host, to)}
	n.Text = "Put the smaller one next to it, as " + n.Shown
	s.Kind, s.Dest, s.IDs, s.Text = "bin", to, h.ids(), "Move the original "+s.Shown+" to the recycle bin"
	s.IDs["heir"] = "yes"
	return []Step{n, s}
}

func (l *Library) shown(host, p string) string { return showPath(l.W, host, p) }

func (s *Shrink) open() bool { return s.State != "over" }

// busy: it is under way, so nothing else may happen to these files.
func (s *Shrink) busy() bool {
	return slices.Contains([]string{"seeding", "queued", "working", "made", "placing", "settling"}, s.State)
}

func (e *Engine) Shrinks() []Shrink {
	ss, _ := store.All[Shrink](e.DB, "shrink")
	sort.Slice(ss, func(i, j int) bool {
		if ss[i].At.Equal(ss[j].At) {
			return ss[i].ID < ss[j].ID
		}
		return ss[i].At.Before(ss[j].At)
	})
	return ss
}

func (l *Library) pressing(s *Scope) string {
	for _, o := range s.Objs {
		for _, p := range o.Paths {
			if l.W.Pressing[p.Key()] {
				return base(p.Path)
			}
		}
	}
	return ""
}

var videos = map[string]bool{".mkv": true, ".mp4": true, ".m4v": true, ".avi": true, ".ts": true, ".m2ts": true, ".mpg": true, ".mpeg": true, ".mov": true, ".wmv": true, ".webm": true, ".flv": true, ".divx": true}

// parts splits seasons and shows into the episodes there are files for. The rest of a show is none of our business: a
// manager must keep watching for what has not come out yet.
func (l *Library) parts(rows []string) (out []string) {
	for _, r := range rows {
		s := l.Scope(r)
		if s == nil || s.Obj != nil || s.Job != nil || len(s.Units) == 0 {
			out = append(out, r)
			continue
		}
		for _, u := range s.Units {
			for _, o := range u.Objs {
				if libraryPath(o) != nil {
					out = append(out, "u:"+s.T.Key+sep+u.Group+sep+u.Key)
					break
				}
			}
		}
	}
	return model.Uniq(out)
}

func libraryPath(o *Obj) *Path {
	for _, p := range o.Paths {
		if len(p.Files)+len(p.Items) > 0 && !p.Missing && videos[strings.ToLower(path.Ext(p.Path))] {
			return p
		}
	}
	return nil
}

// batch is files that share a download and so have to wait for each other, with the rows that name them.
type batch struct {
	rows  []string
	files []Pressing
	put   map[*Obj]*Small
}

var pressHow = How{Jobs: "remove", Copies: []string{"download", "library"}, Manager: "unmonitor", Refresh: true}

func (e *Engine) batches(l *Library, rows []string, level string) (out []*batch) {
	of := map[*Obj]*batch{}
	jobs := map[*JobN]*batch{}
	seen := map[*Obj]bool{}
	for _, r := range l.parts(rows) {
		s := l.Scope(r)
		if s == nil {
			continue
		}
		b := &batch{rows: []string{r}, put: map[*Obj]*Small{}}
		join := []*batch{b}
		for _, o := range s.Objs {
			if x := of[o]; x != nil {
				join = append(join, x)
			}
			for _, j := range jobsOf([]*Obj{o}) {
				if x := jobs[j]; x != nil {
					join = append(join, x)
				}
			}
			p := libraryPath(o)
			if p == nil || seen[o] {
				continue
			}
			seen[o] = true
			f := Pressing{Row: "f:" + o.Key, Host: p.Host, Path: p.Path, Shown: l.Show(p), Alloc: o.Alloc, pool: o.Pool}
			if s.T != nil {
				f.Title = s.T.Name
				if s.Unit != nil {
					f.Title += " " + s.Unit.Key
				}
			}
			if p.E != nil {
				f.Want = p.E.ID
			}
			v := l.version(o)
			f.res, f.runs = v.Res, runs(o)
			e.guess(&f, level)
			b.files, b.put[o] = append(b.files, f), &Small{Alloc: f.Likely}
		}
		all := join[0]
		for _, x := range join[1:] {
			if x == all {
				continue
			}
			x.rows, x.files = append(x.rows, all.rows...), append(x.files, all.files...)
			for k, v := range all.put {
				x.put[k] = v
			}
			all.rows, all.files, all.put = nil, nil, map[*Obj]*Small{}
			for k, v := range of {
				if v == all {
					of[k] = x
				}
			}
			for k, v := range jobs {
				if v == all {
					jobs[k] = x
				}
			}
			all = x
		}
		for _, o := range s.Objs {
			of[o] = all
			for _, j := range jobsOf([]*Obj{o}) {
				jobs[j] = all
			}
		}
		out = append(out, all)
	}
	var kept []*batch
	for _, b := range out {
		if len(b.rows) > 0 && !slices.Contains(kept, b) {
			b.rows = model.Uniq(b.rows)
			kept = append(kept, b)
		}
	}
	return kept
}

func runs(o *Obj) (secs float64) {
	for _, p := range o.Paths {
		for _, f := range p.Files {
			secs = max(secs, f.F.Runtime)
		}
		for _, i := range p.Items {
			secs = max(secs, i.Runtime)
		}
	}
	return
}

// taste is what a try at a file said. It holds as long as the file is the same one.
type taste struct {
	press.Taste
	At time.Time `json:"at"`
}

func tasteKey(host string, i fsx.Ident, level string) string {
	return fmt.Sprintf("%s|%d:%d:%d:%d|%s", host, i.Dev, i.Ino, i.Size, i.Mtime, level)
}

// hourly is about what an hour takes afterwards, for the four usual sizes of picture. Only used until a real try.
var hourly = map[int]float64{2160: 7e9, 1080: 2.4e9, 720: 1.2e9, 480: .6e9}

// guess fills in what is known, or likely, about how small a file will get and how long that takes.
func (e *Engine) guess(f *Pressing, level string) {
	var t taste
	if e.DB.Get("taste", tasteKey(f.Host, f.Want, level), &t) == nil && t.Refuse == "" {
		f.Likely, f.Secs, f.Tried = t.Size, t.Secs, true
	} else {
		n := .45 * float64(f.Alloc)
		if f.runs > 0 {
			n = min(hourly[tier(f.res)]*f.runs/3600, .85*float64(f.Alloc))
		}
		if level == press.Small {
			n *= .6
		}
		f.Likely = int64(n)
		var pace float64
		if e.DB.Get("pace", f.Host, &pace) == nil && f.runs > 0 {
			f.Secs = pace * f.runs * float64(tier(f.res)*tier(f.res))
		}
	}
	f.Little = f.Likely > f.Alloc*85/100
}

// Studio says what the machines with the owner's files can do.
func (e *Engine) Studio(ctx context.Context) map[string]press.Studio {
	out := map[string]press.Studio{}
	for _, r := range e.Settings().Roots {
		f := e.FS(r.Host)
		if _, ok := out[r.Host]; ok || f == nil {
			continue
		}
		x, cancel := context.WithTimeout(ctx, 90*time.Second) // the first time, it tries out what there is
		s, err := f.Studio(x)
		cancel()
		if err != nil {
			s = press.Studio{Why: err.Error()}
		}
		out[r.Host] = s
	}
	return out
}

// Taste makes a few seconds of one file smaller, for real, and says what that means for all of it.
func (e *Engine) Taste(ctx context.Context, row, level string) (*press.Taste, error) {
	if level != press.Same && level != press.Small {
		return nil, errors.New("choose how small it may get")
	}
	l := e.Lib()
	s := l.Scope(row)
	if s == nil || s.Obj == nil {
		return nil, errors.New("that file is no longer there")
	}
	p := libraryPath(s.Obj)
	if p == nil || p.E == nil {
		return nil, errors.New("that file cannot be read from here")
	}
	k := tasteKey(p.Host, p.E.ID, level)
	var t taste
	if e.DB.Get("taste", k, &t) == nil {
		return &t.Taste, nil
	}
	f := e.FS(p.Host)
	if f == nil {
		return nil, errors.New("the machine holding it is not connected")
	}
	e.tasting.Lock() // one at a time, or they would measure each other
	defer e.tasting.Unlock()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	o, err := f.Taste(ctx, fsx.Press{Path: p.Path, Want: p.E.ID, Level: level})
	if err != nil {
		return nil, err
	}
	if res := tier(l.version(s.Obj).Res); o.Length > 0 && o.Secs > 0 {
		e.DB.Put("pace", p.Host, o.Secs/o.Length/float64(res*res))
	}
	return o, e.DB.Put("taste", k, taste{*o, e.Clock()})
}

// PreviewPress shows everything that making these smaller will do, from the first second to the last.
func (e *Engine) PreviewPress(ctx context.Context, user string, c Choice) (*Plan, error) {
	p, err := e.pressPlan(ctx, c)
	if err != nil {
		return nil, err
	}
	return e.freeze(user, p)
}

func (e *Engine) pressPlan(ctx context.Context, c Choice) (*Plan, error) {
	if c.Level != press.Same && c.Level != press.Small {
		return nil, errors.New("choose how small it may get")
	}
	l := e.fresh(ctx, c.Rows)
	bs := e.batches(l, c.Rows, c.Level)
	all := Choice{How: pressHow}
	put := map[*Obj]*Small{}
	var files []Pressing
	for _, b := range bs {
		all.Rows = append(all.Rows, b.rows...)
		for o, m := range b.put {
			put[o] = m
		}
		files = append(files, b.files...)
	}
	for _, r := range c.Rows { // what is gone still has to be mentioned
		if l.Scope(r) == nil {
			all.Rows = append(all.Rows, r)
		}
	}
	p := l.plan(all, put)
	steps := p.Steps
	p.Kind, p.Choice, p.Steps, p.Press = "press", c, []Step{}, files
	studio := e.Studio(ctx)
	saves, room := map[string]int64{}, map[string]int64{}
	for i := range p.Press {
		f := &p.Press[i]
		s := studio[f.Host]
		o := l.Paths[f.Host+"|"+f.Path].Obj
		block := func(code, text, fix string) {
			p.Blocks = append(p.Blocks, Block{Code: code, Row: rowOf(c.Rows, l, o), Title: f.Title, Text: text, Fix: fix})
		}
		var t taste
		switch {
		case f.Want == fsx.Ident{}:
			block("remote", "Outtakarr cannot reach the disk "+f.Shown+" is on.", "Run the helper on that machine.")
			continue
		case !s.Ready:
			if !slices.ContainsFunc(p.Blocks, func(b Block) bool { return b.Code == "studio" }) {
				p.Blocks = append(p.Blocks, Block{Code: "studio", Text: "Nothing can be made smaller here: " + s.Why + ".", Fix: "Ask whoever runs the machine to install ffmpeg."})
			}
		case twoHomes(l, o):
			block("twice", f.Title+" is in your library under two names, so there is no one place for a smaller file.", "Do without one of them first.")
		case e.DB.Get("taste", tasteKey(f.Host, f.Want, c.Level), &t) == nil && t.Refuse != "":
			block("refuse", f.Title+": "+t.Refuse, "Leave it as it is, or look for a smaller version to download.")
		case f.Tried && f.Little:
			block("little", small(f.Title, f.Alloc, f.Likely)+".", "")
		}
		if x := l.Scope(f.Row); l.W.Pressing[f.Host+"|"+f.Path] || x != nil && x.T != nil && l.W.Swapping[x.T.Key] {
			block("busy", f.Title+" is already on its way to being smaller.", "")
		}
		saves[f.pool] += f.Alloc - f.Likely
		room[f.pool] += f.Likely
		for _, j := range o.jobs() {
			if ok, why := l.seedOK(j); ok == No {
				f.Waits = why
			}
		}
		p.Steps = append(p.Steps, Step{Kind: "press", Host: f.Host, Path: f.Path, Want: f.Want, Shown: f.Shown, Text: "Make a smaller " + f.Shown + ", and compare every picture, sound track and subtitle with the original"})
	}
	if len(files) == 0 && len(p.Blocks) == 0 {
		p.Blocks = append(p.Blocks, Block{Code: "empty", Text: "There is no video file in your library for this.", Fix: "Only video can be made smaller."})
	}
	// What the space comes to. Later is what is really gained: the original's room, less what the new one takes.
	for i := range p.Pools {
		x := &p.Pools[i]
		x.Later = max(0, x.Later-room[x.Pool])
		x.Logical = saves[x.Pool]
	}
	for _, r := range e.oldRoots() {
		k := r.Host + "/" + r.Pool
		if need := biggest(bs, k); need > 0 && r.Free < need+spare(r.Total) && !e.Demo {
			p.Blocks = append(p.Blocks, Block{Code: "space", Text: fmt.Sprintf("%s has %s free. The new file needs up to %s next to the original before anything can go.", l.poolName(k), Bytes(r.Free), Bytes(need)), Fix: "Make a little room first."})
			delete(room, k)
			break
		}
	}
	p.Steps = append(p.Steps, steps...)
	if c.Forever {
		p.Steps = append(p.Steps, Step{Kind: "letgo", NoUndo: true, Text: "Once your media server has opened the smaller ones, delete the originals for good"})
	}
	p.Returns, p.Stays, p.Items = nil, nil, nil
	p.Locks = nil // nothing is locked by looking; every change locks what it needs when its turn comes
	for i := range p.Steps {
		p.Steps[i].ID = fmt.Sprintf("s%03d", i+1)
	}
	sealSteps(p)
	return p, nil
}

func (o *Obj) jobs() []*JobN { return jobsOf([]*Obj{o}) }

func twoHomes(l *Library, o *Obj) bool {
	return o.names(func(p *Path) bool { return l.role(p) != "download" && !p.Missing }) > 1
}

// rowOf finds what the owner picked that this file belongs to, so it can be left out by that.
func rowOf(rows []string, l *Library, o *Obj) string {
	for _, r := range rows {
		if s := l.Scope(r); s != nil && slices.Contains(s.Objs, o) {
			return r
		}
	}
	return ""
}

// biggest is the most room any one batch needs. They go one after the other.
func biggest(bs []*batch, pool string) (most int64) {
	for _, b := range bs {
		var n int64
		for _, f := range b.files {
			if f.pool == pool {
				n += f.Likely
			}
		}
		most = max(most, n)
	}
	return
}

// spare is free space that is left alone, because a full drive breaks everything else on it.
func spare(total int64) int64 { return min(20<<30, max(1<<30, total/50)) }

// signs is what the owner agreed to, in a form that can be compared later. What only tidies up is not in it.
func signs(steps []Step) (out []string) {
	for _, s := range steps {
		if !s.Soft {
			out = append(out, strings.Join([]string{s.Kind, s.Conn, s.Target, s.Host, s.Path, strings.Join(s.Units, ",")}, "|"))
		}
	}
	return
}

// BeginPress takes the owner's yes and lines everything up. Nothing has changed when it returns.
func (e *Engine) BeginPress(ctx context.Context, user, id string) ([]Shrink, error) {
	e.run.Lock()
	defer e.run.Unlock()
	var p Plan
	switch err := e.DB.Get("plan", id, &p); {
	case err != nil || p.Kind != "press":
		return nil, errors.New("there is no such preview")
	case p.By != user:
		return nil, errors.New("this preview belongs to someone else")
	case p.Used:
		return nil, errors.New("this preview was already used")
	case e.Clock().After(p.Expires):
		return nil, errors.New("this preview is too old; make a new one")
	case len(p.Blocks) > 0:
		return nil, errors.New("this cannot start: " + p.Blocks[0].Text)
	}
	p.Used = true
	if err := e.DB.Put("plan", id, &p); err != nil {
		return nil, err
	}
	n, err := e.pressPlan(ctx, p.Choice)
	if err != nil {
		return nil, err
	}
	if n.Digest != p.Digest {
		if n, err = e.freeze(user, n); err != nil {
			return nil, err
		}
		return nil, Changed{n}
	}
	l := e.Lib()
	var out []Shrink
	for i, b := range e.batches(l, p.Choice.Rows, p.Choice.Level) {
		one := l.plan(Choice{Rows: b.rows, How: pressHow}, b.put)
		s := Shrink{ID: fmt.Sprintf("%s%03d", strings.ReplaceAll(id, "-", ""), i), Rows: b.rows, By: user, At: e.Clock(), Level: p.Choice.Level, Forever: p.Choice.Forever, State: "queued", Agreed: signs(one.Steps), Hidden: one.Hidden, Name: strings.Join(one.Titles, ", ")}
		if len(b.files) == 0 {
			continue
		}
		if sc := l.Scope(b.rows[0]); sc != nil && sc.Unit != nil {
			s.Part = sc.Unit.Key
			if len(b.files) > 1 {
				s.Part = sc.Group
			}
		}
		for _, f := range b.files {
			s.Files = append(s.Files, ShrinkFile{Pressing: f})
			s.Left += f.Secs
		}
		if len(one.Later) > 0 && one.Later[0].Code == "seeding" {
			s.State, s.Note = "seeding", one.Later[0].Text
		}
		if err := e.DB.Put("shrink", s.ID, s); err != nil {
			return out, err
		}
		out = append(out, s)
	}
	e.rebuild()
	return out, nil
}

// shrinkPlan is the change itself, once the smaller files are there: worked out again from how things are by then.
func (e *Engine) shrinkPlan(ctx context.Context, c Choice) (*Plan, error) {
	var s Shrink
	if len(c.Rows) != 1 || e.DB.Get("shrink", c.Rows[0], &s) != nil || !s.open() {
		return nil, errors.New("that is already finished")
	}
	l := e.fresh(ctx, s.Rows)
	put := map[*Obj]*Small{}
	var lost []Block
	for _, f := range s.Files {
		p := l.Paths[f.Host+"|"+f.Path]
		if p == nil || p.E == nil || p.E.ID != f.Want || f.New == nil {
			lost = append(lost, Block{Code: "changed", Title: f.Title, Text: f.Shown + " is not the file it was, so the smaller one does not belong there."})
			continue
		}
		put[p.Obj] = &Small{Bin: f.New.Bin, ID: f.New.ID, Alloc: f.New.Alloc}
	}
	p := l.plan(Choice{Rows: s.Rows, How: pressHow}, put)
	p.Kind, p.Choice, p.Returns = "shrink", c, nil
	p.Blocks = append(append(p.Blocks, lost...), p.Later...) // this is the moment itself, so waiting is refusing
	whole := p.Digest                                        // covers the rules and everything around it
	sealSteps(p)
	p.Digest += whole
	for _, x := range signs(p.Steps) {
		if !slices.Contains(s.Agreed, x) {
			p.Warn = append(p.Warn, "Something is different from when you said yes. Look at the steps again.")
			break
		}
	}
	return p, nil
}

// PreviewShrink lets the owner look at a change that did not go ahead by itself.
func (e *Engine) PreviewShrink(ctx context.Context, user, id string) (*Plan, error) {
	p, err := e.shrinkPlan(ctx, Choice{Rows: []string{id}})
	if err != nil {
		return nil, err
	}
	return e.freeze(user, p)
}

func (s *Shrink) work(i int) string { return fmt.Sprintf("%s-%03d", s.ID, i) }

// keepShrink saves a new state unless somebody was faster, for example by calling it off.
func (e *Engine) keepShrink(s *Shrink, was string) bool {
	e.shrinking.Lock()
	defer e.shrinking.Unlock()
	var now Shrink
	if e.DB.Get("shrink", s.ID, &now) != nil || now.State != was {
		return false
	}
	return e.DB.Put("shrink", s.ID, *s) == nil
}

// claim ties the change to its record before anything moves, whoever set it off.
func (e *Engine) claim(id, op string) error {
	e.shrinking.Lock()
	defer e.shrinking.Unlock()
	var s Shrink
	if err := e.DB.Get("shrink", id, &s); err != nil || s.State != "made" {
		return errors.New("that is no longer waiting to take its place")
	}
	s.State, s.Op, s.Note = "placing", op, ""
	return e.DB.Put("shrink", id, s)
}

// Line is how the whole of it is going.
type Line struct {
	Paused bool   `json:"paused"` // by the owner
	Yields string `json:"yields"` // why it holds back by itself
	Quiet  bool   `json:"quiet"`  // hold back while somebody is watching
}

func (e *Engine) Line() (l Line) {
	l.Quiet = true
	e.DB.Get("line", "press", &l)
	return
}

// PauseLine stops the work where it is, or goes on with it.
func (e *Engine) PauseLine(ctx context.Context, on bool) error {
	l := e.Line()
	l.Paused = on
	if err := e.DB.Put("line", "press", l); err != nil {
		return err
	}
	e.steer(ctx, on || l.Yields != "")
	return nil
}

// Hush says whether the work waits while somebody is watching.
func (e *Engine) Hush(ctx context.Context, on bool) error {
	l := e.Line()
	if l.Quiet = on; !on {
		l.Yields = ""
	}
	if err := e.DB.Put("line", "press", l); err != nil {
		return err
	}
	e.steer(ctx, l.Paused || l.Yields != "")
	return nil
}

func (e *Engine) steer(ctx context.Context, hold bool) {
	for _, s := range e.Shrinks() {
		if s.State != "working" {
			continue
		}
		for i, f := range s.Files {
			if fs := e.FS(f.Host); fs != nil && f.New == nil {
				fs.Steer(ctx, s.work(i), map[bool]string{true: "pause", false: "go"}[hold])
			}
		}
	}
}

// CallOff ends one of them and clears up after it. The original was never touched.
func (e *Engine) CallOff(ctx context.Context, id string) error {
	e.shrinking.Lock()
	var s Shrink
	err := e.DB.Get("shrink", id, &s)
	switch {
	case err != nil || !s.open():
		err = errors.New("that is already finished")
	case s.State == "placing":
		err = errors.New("it is moving into place this moment; try again when that is done")
	case s.State == "settling" || s.State == "ready" || s.State == "worse":
		err = errors.New("the smaller one is already in place; put the original back instead")
	default:
		s.State = "over"
		err = e.DB.Put("shrink", id, s)
	}
	e.shrinking.Unlock()
	if err != nil {
		return err
	}
	e.sweep(ctx, &s)
	e.rebuild()
	return nil
}

// sweep throws away what was made and never used.
func (e *Engine) sweep(ctx context.Context, s *Shrink) {
	for i, f := range s.Files {
		fs := e.FS(f.Host)
		if fs == nil {
			continue
		}
		if o, err := fs.Press(ctx, fsx.Press{Op: s.work(i), Path: f.Path, Want: f.Want, Look: true}); err == nil && o.State == "done" && f.New == nil {
			f.New = &o
		}
		if err := fs.Steer(ctx, s.work(i), "stop"); err != nil {
			log.Printf("making smaller: %v", err)
		}
		if f.New != nil { // named exactly, so whatever else might be in that place stays
			if err := fs.Purge(ctx, fsx.Move{Bin: f.New.Bin, Want: f.New.ID}); err != nil {
				log.Printf("making smaller: %v", err)
			}
		}
	}
}

// Shrink moves everything along by one look: whose seeding is done, what is finished, what comes next.
func (e *Engine) Shrink(ctx context.Context) {
	ss := e.Shrinks()
	if !slices.ContainsFunc(ss, func(s Shrink) bool { return s.busy() || s.State == "ready" || s.State == "worse" }) {
		return
	}
	line := e.Line()
	if e.Settings().Automatic.Stop { // the owner said stop to everything that goes by itself
		if !line.Paused {
			e.PauseLine(ctx, true)
		}
		return
	}
	if line.Quiet && slices.ContainsFunc(ss, func(s Shrink) bool { return s.State == "working" || s.State == "queued" }) {
		if e.Clock().Sub(e.watched) > 30*time.Second {
			e.watched = e.Clock()
			e.liveStreams(ctx)
		}
		why := e.somebody()
		if why != line.Yields {
			line = e.Line()
			line.Yields = why
			e.DB.Put("line", "press", line)
			e.steer(ctx, line.Paused || why != "")
		}
	}
	hold := line.Paused || line.Yields != ""
	busy := map[string]bool{} // one at a time on each machine
	for _, s := range ss {
		if s.State == "working" {
			busy[s.Files[0].Host] = true
		}
	}
	for i := range ss {
		s, was := &ss[i], ss[i].State
		switch s.State {
		case "seeding":
			if e.Clock().Sub(s.Looked) < 5*time.Minute {
				continue
			}
			s.Looked = e.Clock()
			e.seeded(s)
		case "queued":
			if busy[s.Files[0].Host] || hold {
				continue
			}
			if e.begin(ctx, s); s.State == "working" {
				busy[s.Files[0].Host] = true
			}
		case "working":
			e.working(ctx, s, hold)
		case "made":
			if e.Clock().Sub(s.Looked) < time.Minute {
				continue
			}
			s.Looked = e.Clock()
			if e.place(ctx, s) {
				continue // it saves itself
			}
		case "placing":
			e.placed(s)
		case "settling":
			if e.Clock().Sub(s.Looked) < 15*time.Second {
				continue
			}
			s.Looked = e.Clock()
			e.settling(ctx, s)
		case "ready", "worse":
			e.close(ctx, s)
		default:
			continue
		}
		if !e.keepShrink(s, was) {
			var now Shrink
			if e.DB.Get("shrink", s.ID, &now) == nil && now.State == "over" { // called off while it was being worked on
				e.sweep(ctx, s)
			}
			continue
		}
		if s.State != was {
			switch s.State {
			case "stuck":
				e.sweep(ctx, s)
				e.Tell("trouble", "Something was not made smaller", s.title()+": "+s.Note, "", s.Hidden)
			case "worse":
				e.Tell("trouble", "A smaller file needs a look", s.title()+": "+s.Note, "", s.Hidden)
			case "ready":
				e.Tell("done", "Made smaller", s.title()+": "+s.Note, "", s.Hidden)
			}
			if s.State != "working" && s.State != "made" {
				e.rebuild()
			}
		}
	}
}

func (s *Shrink) title() string { return strings.TrimSpace(s.Name + " " + s.Part) }

// somebody says who is watching right now, if anyone is. When a server does not say, the work goes on: it is gentle
// anyway, and changing a file is held to a stricter rule.
func (e *Engine) somebody() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for _, c := range e.conns {
		if ss := e.streams[c.ID]; len(ss) > 0 && !c.Off {
			return "Someone is watching something on " + c.Name
		}
	}
	return ""
}

func (e *Engine) seeded(s *Shrink) {
	l := e.Lib()
	for _, r := range s.Rows {
		sc := l.Scope(r)
		if sc == nil {
			s.State, s.Note = "stuck", "It is no longer in the library."
			return
		}
		for _, j := range sc.Jobs {
			if ok, why := l.seedOK(j); ok != Yes {
				s.Note = "“" + j.Name + "” must keep seeding: " + why + "."
				return
			}
		}
	}
	s.State, s.Note = "queued", ""
}

func (e *Engine) begin(ctx context.Context, s *Shrink) {
	var need int64
	for i := range s.Files {
		f := &s.Files[i]
		if f.New != nil {
			continue
		}
		if !f.Tried { // the owner saw a guess; now it is found out before hours go into it
			t, err := e.Taste(ctx, f.Row, s.Level)
			switch {
			case err != nil:
				s.State, s.Note = "stuck", up(err.Error())+"."
				return
			case t.Refuse != "":
				s.State, s.Note = "stuck", t.Refuse
				return
			}
			f.Likely, f.Secs, f.Tried = t.Size, t.Secs, true
		}
		if f.Likely > f.Alloc*85/100 {
			s.State, s.Note = "stuck", small(f.Title, f.Alloc, f.Likely)+", so it stays as it is."
			return
		}
		need += f.Likely
	}
	e.look(ctx)
	if r := e.rootOf(s.Files[0].Host, s.Files[0].Path); r != nil && r.OK && r.Free < need*11/10+spare(r.Total) {
		s.Note = fmt.Sprintf("Waiting for room. It needs %s next to the original, and %s is free.", Bytes(need*11/10+spare(r.Total)), Bytes(r.Free))
		return
	}
	s.State, s.Note = "working", ""
	e.working(ctx, s, false)
}

func (e *Engine) rootOf(host, p string) *fsx.RootInfo {
	return rootFor(&World{Roots: e.oldRoots()}, host, p)
}

func (e *Engine) working(ctx context.Context, s *Shrink, hold bool) {
	done, all, left := 0.0, 0.0, 0.0
	busy, was := false, s.State
	if fresh := s.Share == 0 && s.Doing == ""; fresh {
		was = "queued"
	}
	for i := range s.Files {
		f := &s.Files[i]
		size := float64(max(1, f.Alloc))
		all += size
		if f.New != nil {
			done += size
			continue
		}
		if busy {
			left += f.Secs
			continue
		}
		fs := e.FS(f.Host)
		if fs == nil {
			s.Note = "The machine holding it is not connected."
			return
		}
		var total int64
		if r := e.rootOf(f.Host, f.Path); r != nil {
			total = r.Total
		}
		o, err := fs.Press(ctx, fsx.Press{Op: s.work(i), Path: f.Path, Want: f.Want, Level: s.Level, Spare: spare(total) / 2, Hold: hold})
		if err != nil {
			if errors.Is(err, fsx.ErrChanged) || errors.Is(err, fsx.ErrGone) || errors.Is(err, fsx.ErrLookOnly) || errors.Is(err, fsx.ErrProtected) || errors.Is(err, fsx.ErrOutside) || errors.Is(err, fsx.ErrOtherDisk) {
				s.State, s.Note = "stuck", f.Shown+": "+err.Error()+"."
			} else {
				s.Note = up(err.Error()) + "."
			}
			return
		}
		switch o.State {
		case "done":
			f.New = &o
			if !e.keepShrink(s, was) { // written down before anyone else forgets where it is
				return
			}
			fs.Steer(ctx, s.work(i), "stop")
			done += size
		case "failed":
			s.State, s.Note = "stuck", f.Shown+" stays as it is: "+o.Err+"."
			return
		default:
			busy = true
			share := o.Share * .75
			if o.Part == "checking" {
				share = .75 + o.Share*.25
			}
			done, left = done+size*share, left+f.Secs*(1-share)
			s.Doing, s.Paused = o.Part, o.Paused
		}
	}
	s.Share, s.Left, s.Note = done/all, left, ""
	if !busy {
		s.State, s.Paused, s.Looked = "made", false, time.Time{}
	}
}

// place carries out the change the owner agreed to, if it still is that change. It says whether it saved the outcome.
func (e *Engine) place(ctx context.Context, s *Shrink) bool {
	if s.Tries > 2 { // trying again and again would only fill the history
		return false
	}
	p, err := e.shrinkPlan(ctx, Choice{Rows: []string{s.ID}})
	switch {
	case err != nil:
		s.Note = up(err.Error()) + "."
		return false
	case len(p.Later) > 0:
		s.Note = "It is ready. " + p.Later[0].Text + " It waits for that."
		return false
	case len(p.Blocks) > 0 && (p.Blocks[0].Code == "stale" || p.Blocks[0].Code == "locked"):
		s.Note = "It is ready. " + p.Blocks[0].Text
		return false
	case len(p.Blocks) > 0 && p.Blocks[0].Code == "changed":
		s.State, s.Note = "stuck", p.Blocks[0].Text
		return false
	case len(p.Blocks) > 0:
		s.Note = "It is ready, but it may not take its place: " + p.Blocks[0].Text
		return false
	}
	for _, x := range signs(p.Steps) {
		if !slices.Contains(s.Agreed, x) {
			s.Note = "It is ready, but something changed since you said yes. Look it over once more."
			return false
		}
	}
	if p, err = e.freeze(s.By, p); err != nil {
		return false
	}
	if _, err := e.Run(ctx, s.By, p.ID); err != nil { // nothing was done
		s.Note = "It is ready. " + up(err.Error()) + "."
		return false
	}
	e.idle()
	return true
}

// placed reads what came of the change.
func (e *Engine) placed(s *Shrink) {
	var op Op
	if e.DB.Get("op", s.Op, &op) != nil {
		s.State, s.Op = "made", ""
		return
	}
	moved := false
	for _, x := range op.Steps {
		moved = moved || (x.Kind == "trade" || x.Kind == "put") && x.State == "done"
	}
	switch {
	case op.State == "running":
	case op.State == "unsure":
		s.Note = "One step gave no clear answer. Settle it in History first."
	case op.State == "done":
		s.State, s.Note, s.Placed = "settling", "In place. Waiting for the others to notice.", e.Clock()
	case moved:
		s.State, s.Note = "worse", "It took its place, but not everything around it worked out. Look at it in History."
	default:
		why := ""
		for _, x := range op.Steps {
			if x.State == "failed" && !x.Soft {
				why = " " + up(x.Note) + "."
				break
			}
		}
		s.State, s.Note, s.Op, s.Tries = "made", "It is ready, but could not take its place."+why, "", s.Tries+1
	}
}

// settling waits until the managers and media servers show the new file, and have opened it where that can be seen.
func (e *Engine) settling(ctx context.Context, s *Shrink) {
	l := e.Lib()
	for _, src := range l.W.Sources {
		if src.Family == "manager" || src.Family == "player" {
			e.Sync(ctx, src.ID)
		}
	}
	l = e.rebuild()
	late := e.Clock().Sub(s.Placed) > 30*time.Minute
	var seen, not []string
	for _, src := range l.W.Sources {
		if src.Family != "manager" && src.Family != "player" || src.Host != s.Files[0].Host || !e.knew(s, src.ID) {
			continue
		}
		all := true
		for _, f := range s.Files {
			all = all && l.shows(src, f.Host, fsx.PressName(f.Path), f.New.ID.Size)
		}
		if all {
			seen = append(seen, src.Name)
		} else {
			not = append(not, src.Name)
		}
	}
	was, is := s.sizes()
	what := fmt.Sprintf("%s became %s.", Bytes(was), Bytes(is))
	switch {
	case len(not) == 0:
		s.State, s.Note, s.Proven = "ready", what, len(seen) > 0
		if !s.Proven {
			s.Note += " No program here could confirm it, so the original stays in the recycle bin."
		} else {
			s.Note += " " + strings.Join(seen, " and ") + " have taken it in."
		}
		for _, b := range e.Bin() { // the originals' days in the recycle bin start now
			if b.Op == s.Op {
				b.Expires = e.Clock().Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour)
				e.DB.Put("bin", b.ID, b)
			}
		}
	case late:
		s.State, s.Note = "worse", what+" But "+strings.Join(not, " and ")+" has not taken the new file in yet."
	default:
		s.Note = "In place. Waiting for " + strings.Join(not, " and ") + " to take it in."
	}
}

func (s *Shrink) sizes() (was, is int64) {
	for _, f := range s.Files {
		was += f.Alloc
		if f.New != nil {
			is += f.New.Alloc
		} else {
			is += f.Likely
		}
	}
	return
}

// knew says whether a program had these files before: the change told it to look again, or it is not concerned.
func (e *Engine) knew(s *Shrink, conn string) bool {
	op, err := e.Op(s.Op)
	return err != nil || slices.ContainsFunc(op.Steps, func(x OpStep) bool {
		return x.Conn == conn && (x.Kind == "rescan" || x.Kind == "refresh")
	})
}

func (l *Library) shows(src *Source, host, p string, size int64) bool {
	x := l.Paths[host+"|"+p]
	if x == nil || src.Snap == nil {
		return false
	}
	for _, f := range x.Files {
		if f.T.Conn == src.ID && f.F.Size == size {
			return true
		}
	}
	for _, i := range x.Items {
		for n, q := range i.Paths {
			if to, _ := model.Translate(src.Mappings, q); i.Conn == src.ID && to == p && n < len(i.Sizes) && i.Sizes[n] == size {
				return true
			}
		}
	}
	return false
}

// close looks after one that is in place: it lets the originals go if that was the agreement, and closes
// the book once they are gone or back.
func (e *Engine) close(ctx context.Context, s *Shrink) {
	var rows []string
	for _, b := range e.Bin() {
		if b.Op == s.Op && b.State == "here" {
			rows = append(rows, b.ID)
		}
	}
	if len(rows) == 0 {
		s.State = "over"
		return
	}
	if !s.Forever || !s.Proven || s.State != "ready" || e.Clock().Sub(s.Looked) < time.Minute {
		return
	}
	s.Looked = e.Clock()
	p, err := e.PreviewBin(ctx, s.By, "empty", Choice{Rows: rows})
	if err == nil && len(p.Blocks) > 0 {
		s.Note = "The originals are still in the recycle bin: " + p.Blocks[0].Text
		return
	}
	if err == nil {
		_, err = e.Run(ctx, s.By, p.ID)
		e.idle()
	}
	if err != nil {
		s.Note = "The originals are still in the recycle bin: " + adapter.Redact(err.Error()) + "."
	}
}

// small says why there is no point in it.
func small(title string, now, then int64) string {
	if then >= now {
		return title + " is packed as tightly as this machine can already. Doing it again would only make it bigger"
	}
	return fmt.Sprintf("%s would only go from %s to %s. That is not worth losing quality for", title, Bytes(now), Bytes(then))
}
