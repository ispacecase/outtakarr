package core

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/model"
)

// Spine is one title on the shelf (or several that can only leave together), as thick as the space it takes.
type Spine struct {
	Rows  []string `json:"rows"`
	Name  string   `json:"name"`
	More  int      `json:"more,omitempty"` // how many others are tied to it
	Kind  string   `json:"kind"`
	Form  string   `json:"form,omitempty"` // of a book: audiobook or comic
	Year  int      `json:"year,omitempty"`
	Res   int      `json:"resolution,omitempty"`
	Bytes int64    `json:"bytes"` // what it takes up here; for one that can go, exactly what comes back
	Ready bool     `json:"ready"`
	Score float64  `json:"score"`
	Art   string   `json:"art,omitempty"` // the main color of its cover, once there is one
	Why   []Reason `json:"why"`           // why it is a good one to lose, or why it stays
}

type Shelf struct {
	Pool    string  `json:"pool"`
	Name    string  `json:"name"`
	Free    int64   `json:"free"`
	Total   int64   `json:"total"`
	Waiting int64   `json:"waiting"` // in the recycle bin
	Other   int64   `json:"other"`   // space used by things that are not titles
	Spines  []Spine `json:"spines"`  // staying first, then the least missed last
	Trouble string  `json:"trouble,omitempty"`
	Early   *Early  `json:"early,omitempty"` // when it is nearly full and the bin could help
}

// Shelves lays out every pool. The end of each shelf holds what would be missed the least.
func (e *Engine) Shelves() []Shelf { return e.ShelvesFor(e.Lib()) }

func (e *Engine) ShelvesFor(l *Library) []Shelf {
	var out []Shelf
	seen := map[string]int{}
	for _, r := range l.W.Roots {
		k := r.Host + "/" + r.Pool
		if r.Pool == "" || !r.OK {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = len(out)
		out = append(out, Shelf{Pool: k, Name: l.poolName(k), Free: r.Free, Total: r.Total, Waiting: e.binWaiting(k), Spines: []Spine{}})
	}
	rows, arts := map[string]*Row{}, e.arts()
	for _, r := range l.Rows("title") {
		rows[r.Key] = r
	}
	for _, c := range l.clusters() {
		sizes, objs := map[string]int64{}, map[*Obj]bool{}
		s := Spine{Ready: true, Why: []Reason{}, More: len(c) - 1}
		var hold []Reason
		for _, t := range c {
			r := rows["t:"+t.Key]
			if r == nil {
				continue
			}
			if s.Name == "" {
				s.Name, s.Kind, s.Form, s.Year, s.Art, s.Res = r.Title, r.Kind, r.Form, r.Year, arts[artID(t.Key)], r.Res
			}
			s.Rows = append(s.Rows, r.Key)
			s.Score += r.Score / float64(len(c))
			s.Why = append(s.Why, r.ScoreWhy...)
			hold = append(hold, r.Reasons...)
			s.Ready = s.Ready && r.Ready != nil && *r.Ready && len(r.Reasons) == 0
			for _, o := range t.Objs {
				if o.Known && !objs[o] {
					objs[o] = true
					sizes[o.Pool] += o.Alloc
				}
			}
		}
		if len(s.Rows) == 0 || len(sizes) == 0 {
			continue
		}
		var plan *Plan
		if s.Ready {
			ch := CleanAll()
			ch.Rows, ch.Forever = s.Rows, true
			plan = l.Plan(ch)
			if bs := append(append([]Block{}, plan.Blocks...), plan.Auto...); len(bs) > 0 {
				s.Ready = false
				for _, b := range bs {
					hold = append(hold, Reason{b.Code, b.Text})
				}
			}
		} else if len(hold) == 0 {
			ch := CleanAll()
			ch.Rows, ch.Forever = s.Rows, true
			for _, b := range l.Plan(ch).Blocks {
				hold = append(hold, Reason{b.Code, b.Text})
			}
			if len(hold) == 0 {
				hold = append(hold, Reason{"unknown", "not enough is known about it to be sure"})
			}
		}
		if !s.Ready {
			s.Why = dedupe(hold)
		}
		for _, k := range sortedKeys(sizes) {
			i, ok := seen[k]
			if !ok {
				continue
			}
			x := s
			x.Bytes = sizes[k]
			if s.Ready {
				x.Bytes = 0
				for _, p := range plan.Pools {
					if p.Pool == k {
						x.Bytes = p.Now
					}
				}
				if x.Bytes == 0 { // removing it would give nothing back here
					x.Bytes, x.Ready, x.Why = sizes[k], false, []Reason{{"nogain", "removing it would not free space for certain"}}
				}
			}
			out[i].Spines = append(out[i].Spines, x)
		}
	}
	for i := range out {
		s := &out[i]
		var sum int64
		for _, x := range s.Spines {
			sum += x.Bytes
		}
		s.Other = max(0, s.Total-s.Free-sum-s.Waiting)
		sort.SliceStable(s.Spines, func(a, b int) bool {
			x, y := s.Spines[a], s.Spines[b]
			if x.Ready != y.Ready {
				return !x.Ready
			}
			if x.Ready && x.Score != y.Score {
				return x.Score < y.Score
			}
			if !x.Ready && x.Bytes != y.Bytes {
				return x.Bytes > y.Bytes
			}
			return x.Rows[0] < y.Rows[0]
		})
	}
	return out
}

func dedupe(rs []Reason) []Reason {
	out := []Reason{}
	seen := map[string]bool{}
	for _, r := range rs {
		if !seen[r.Text] {
			seen[r.Text] = true
			out = append(out, r)
		}
	}
	return out
}

// Thread is one thing holding on to a file.
type Thread struct {
	Kind  string   `json:"kind"` // download, library, manager, player, request, unseen
	Name  string   `json:"name"`
	In    string   `json:"in"` // which program
	Row   string   `json:"row,omitempty"`
	Facts []string `json:"facts,omitempty"`
	OK    *bool    `json:"ok,omitempty"` // for a download: is its seeding rule met
	Why   string   `json:"why,omitempty"`
	Free  *bool    `json:"free,omitempty"` // freeleech, when anyone knows
	Said  string   `json:"said,omitempty"` // whose word that is
}

type Name struct {
	Shown   string   `json:"shown"`
	Role    string   `json:"role"` // download, library, other
	Missing bool     `json:"missing,omitempty"`
	Threads []Thread `json:"threads"`
}

type FileShow struct {
	Key    string `json:"key"`
	Size   int64  `json:"size"`
	Alloc  int64  `json:"alloc"`
	Known  bool   `json:"known"`
	Links  uint64 `json:"links"`
	Unseen int    `json:"unseen"` // names it has that are outside the chosen folders
	Part   string `json:"part,omitempty"`
	Names  []Name `json:"names"`
}

type Detail struct {
	Art      string     `json:"art,omitempty"` // the main color of its cover
	Row      *Row       `json:"row"`
	Files    []FileShow `json:"files"`
	Lone     []Thread   `json:"lone"` // connected things without a file: managers, requests
	Parts    []*Row     `json:"parts"`
	Why      []string   `json:"why"`
	Marks    []Mark     `json:"marks"`
	Requests []Asked    `json:"requests"`
}

// Asked is one request for a title, and whether the person behind it got what they wanted.
type Asked struct {
	Key    string     `json:"key"`
	Name   string     `json:"name"`
	Status string     `json:"status"`
	At     *time.Time `json:"at,omitempty"`
	Is4K   bool       `json:"is4k,omitempty"`
	Groups []string   `json:"groups,omitempty"`
	Seen   *bool      `json:"seen"`
	End    *time.Time `json:"end,omitempty"`
}

func (l *Library) asked(s *Scope, r *Row) (out []Asked) {
	for _, q := range s.T.Reqs {
		a := Asked{Key: q.Key(), Name: q.Name, Status: q.Status, At: q.At, Is4K: q.Is4K, Groups: q.Groups, Seen: l.reqSeen(q, r.Viewers).ptr()}
		if e, ok := l.W.Ends[a.Key]; ok {
			a.End = &e
		}
		out = append(out, a)
	}
	return
}

func levelOf(row string) string {
	return map[string]string{"t:": "title", "g:": "group", "u:": "unit", "f:": "file", "j:": "job"}[row[:2]]
}

// Detail is everything known about one row and what it is connected to.
func (l *Library) Detail(row string) *Detail {
	s := l.Scope(row)
	if s == nil {
		return nil
	}
	y := l.W.House
	if l.eyes != nil {
		y = *l.eyes
	}
	mine := func(r *Row) *Row { return l.through([]*Row{r}, y)[0] }
	d := &Detail{Row: mine(l.row(levelOf(row), s)), Files: []FileShow{}, Lone: []Thread{}, Parts: []*Row{}, Why: []string{}, Marks: []Mark{}}
	for _, o := range s.Objs {
		f := FileShow{Key: "f:" + o.Key, Size: o.Size, Alloc: o.Alloc, Known: o.Known, Links: o.Nlink, Names: []Name{}}
		if n := int(o.Nlink) - o.names(func(p *Path) bool { return p.E != nil }); o.Known && n > 0 {
			f.Unseen = n
		}
		if s.T != nil && len(s.T.Units) > 1 {
			for _, u := range s.T.Units {
				if touches(u, []*Obj{o}) {
					if f.Part != "" {
						f.Part += ", "
					}
					f.Part += u.Key
				}
			}
		}
		for _, p := range o.Paths {
			n := Name{Shown: l.Show(p), Role: l.role(p), Missing: p.Missing, Threads: []Thread{}}
			for _, j := range p.Jobs {
				ok, why := l.seedOK(j)
				t := Thread{Kind: "download", Name: j.Name, In: j.Src.Name, Row: "j:" + j.Key(), OK: ok.ptr(), Why: why, Free: l.freeleech(j).ptr()}
				if src := l.W.source(got(j)); src != nil {
					t.Said = "The tracker said so when " + src.Name + " fetched it."
				}
				t.Facts = append(t.Facts, j.State)
				if j.Ratio != nil {
					t.Facts = append(t.Facts, "ratio "+num(*j.Ratio))
				}
				if j.SeedSecs != nil {
					t.Facts = append(t.Facts, "seeded "+days(time.Duration(*j.SeedSecs)*time.Second))
				}
				for _, k := range j.Trackers {
					t.Facts = append(t.Facts, k)
				}
				n.Threads = append(n.Threads, t)
			}
			for _, r := range p.Files {
				t := Thread{Kind: "manager", Name: r.T.Name, In: l.W.name(r.T.Conn)}
				if r.T.Monitored != nil {
					t.Facts = append(t.Facts, map[bool]string{true: "watching for it", false: "not watching for it"}[*r.T.Monitored])
				}
				if r.F.Quality != "" {
					t.Facts = append(t.Facts, r.F.Quality)
				}
				n.Threads = append(n.Threads, t)
			}
			for _, i := range p.Items {
				n.Threads = append(n.Threads, Thread{Kind: "player", Name: i.Name, In: l.W.name(i.Conn)})
			}
			f.Names = append(f.Names, n)
		}
		d.Files = append(d.Files, f)
	}
	if t := s.T; t != nil {
		d.Why = append(d.Why, t.Why...)
		for _, j := range s.Jobs {
			if j.Why != "" {
				d.Why = append(d.Why, "“"+j.Name+"”: "+j.Why)
			}
		}
		for _, r := range t.Refs {
			if len(r.Files) == 0 {
				d.Lone = append(d.Lone, Thread{Kind: "manager", Name: r.Name, In: l.W.name(r.Conn), Facts: []string{"listed, without a file"}})
			}
		}
		for _, q := range t.Reqs {
			d.Lone = append(d.Lone, Thread{Kind: "request", Name: q.Name, In: l.W.name(q.Conn), Facts: []string{q.Status}})
		}
		d.Requests = l.asked(s, d.Row)
		if s.Whole && len(t.Units) > 1 {
			gs := map[string]bool{}
			for _, u := range t.Units {
				if !gs[u.Group] && len(u.Objs) > 0 {
					gs[u.Group] = true
					k := "g:" + t.Key + sep + u.Group
					if g := l.Scope(k); g != nil {
						d.Parts = append(d.Parts, mine(l.row("group", g)))
					}
				}
			}
		} else if s.Group != "" && s.Unit == nil {
			for _, u := range s.Units {
				if len(u.Objs) > 0 {
					if g := l.Scope("u:" + t.Key + sep + u.Group + sep + u.Key); g != nil {
						d.Parts = append(d.Parts, mine(l.row("unit", g)))
					}
				}
			}
		}
	}
	for _, k := range []string{"keep", "waive", "freeleech", "notfree", "ask"} {
		d.Marks = append(d.Marks, l.marksOn(k, s)...)
	}
	return d
}

func num(f float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", f), "0"), ".")
}

func days(d time.Duration) string {
	switch n := int(d.Hours() / 24); {
	case n >= 730:
		return fmt.Sprintf("%.1f years", float64(n)/365)
	case n >= 60:
		return fmt.Sprintf("%d months", n/30)
	case n == 1:
		return "1 day"
	case n > 1:
		return fmt.Sprintf("%d days", n)
	}
	return fmt.Sprintf("%.0f hours", d.Hours())
}

// Search is the text a row can be found by.
func (r *Row) Search(people bool) string {
	t := append([]string{r.Title, r.Name, r.Sub, fmt.Sprint(r.Year)}, r.Trackers...)
	if people {
		t = append(t, r.Requester...)
	}
	return strings.ToLower(strings.Join(t, " "))
}

// Say puts one column of a row into words, for grouping.
func Say(r *Row, field string) string {
	v, ok := r.Field(field)
	if !ok {
		return "Unknown"
	}
	switch x := v.(type) {
	case bool:
		return map[bool]string{true: "Yes", false: "No"}[x]
	case []string:
		return strings.Join(x, ", ")
	case float64:
		switch Fields[field] {
		case "bytes":
			for _, g := range []float64{100, 50, 25, 10, 5, 1} {
				if x >= g*(1<<30) {
					return fmt.Sprintf("%.0f GiB or more", g)
				}
			}
			return "Under 1 GiB"
		case "days":
			for _, d := range []struct {
				n float64
				s string
			}{{365, "Over a year"}, {180, "Over 6 months"}, {90, "Over 3 months"}, {30, "Over a month"}} {
				if x >= d.n {
					return d.s
				}
			}
			return "Within a month"
		}
		if field == "year" && x > 0 {
			return fmt.Sprintf("%.0fs", float64(int(x)/10*10))
		}
		return num(float64(int(x)))
	case string:
		if x == "" {
			return "None"
		}
		return x
	}
	return fmt.Sprint(v)
}

type FolderMatch struct {
	Path  string `json:"path"`  // as the program says it
	Found string `json:"found"` // where that is in the chosen folders; empty when it is not in any
	There bool   `json:"there"` // and a file is really there
	From  string `json:"from,omitempty"`
	To    string `json:"to,omitempty"` // a suggested pair, found by looking for the same file under the chosen folders
}

// MatchPaths checks a few paths a program reports against the chosen folders. When one does not fit, it looks for
// the same file by its last parts, and suggests how the program's folder lines up with ours.
func (e *Engine) MatchPaths(c adapter.Conn, sample []string) []FolderMatch {
	l := e.Lib()
	out := []FolderMatch{}
	for _, s := range sample {
		m := FolderMatch{Path: s}
		if p, ok := model.Translate(c.Mappings, s); ok {
			if r := rootFor(l.W, c.Host, p); r != nil {
				m.Found = showPath(l.W, c.Host, p)
				m.There = l.Paths[c.Host+"|"+p] != nil
			}
		}
		if !m.There {
			parts := strings.Split(strings.ReplaceAll(s, "\\", "/"), "/")
			best := 1 // at least the file name and its folder must agree
			for _, p := range l.Paths {
				if p.Host != c.Host || p.E == nil {
					continue
				}
				q := strings.Split(p.Path, "/")
				n := 0
				for n < len(parts)-1 && n < len(q)-1 && parts[len(parts)-1-n] == q[len(q)-1-n] {
					n++
				}
				if n > best || n == best && n == 1 && len(parts) <= 3 {
					best, m.From, m.To = n, strings.Join(parts[:len(parts)-n], "/"), strings.Join(q[:len(q)-n], "/")
				}
			}
		}
		out = append(out, m)
	}
	return out
}

// got names the manager whose record says whether a download was freeleech.
func got(j *JobN) string {
	if j.Got == nil {
		return ""
	}
	return j.Got.Conn
}
