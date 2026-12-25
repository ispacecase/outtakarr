package core

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Finding is something that looks wrong. Nothing is ever done about it without being asked.
type Finding struct {
	ID     string    `json:"id"`
	Kind   string    `json:"kind"` // vanished, orphan, copies, import, stuck, ghost
	Title  string    `json:"title"`
	Text   string    `json:"text"`
	Detail []string  `json:"detail,omitempty"`
	Size   int64     `json:"size,omitempty"`
	At     time.Time `json:"at,omitzero"`
	Rows   []string  `json:"rows,omitempty"`
	Finish *Choice   `json:"finish,omitempty"` // offered next step, always previewed first
	Keep   string    `json:"keep,omitempty"`   // for copies: the two exact files
	Other  string    `json:"other,omitempty"`
	Gone   bool      `json:"dismissed,omitempty"`
}

// Heap is what findings that are really one problem have in common: a season stored twice, the chapters of one audiobook.
// The page gathers them the same way (web/places.js).
func (f Finding) Heap() string {
	switch {
	case f.Kind == "copies":
		return "copies:" + f.Title
	case f.Kind == "orphan" && len(f.Detail) > 0 && sound(f.Title):
		return "orphan:" + path.Dir(f.Detail[0])
	}
	return ""
}

func sound(p string) bool {
	return slices.Contains([]string{".mp3", ".m4a", ".m4b", ".flac", ".ogg", ".opus", ".wav"}, strings.ToLower(path.Ext(p)))
}

var video = map[string]bool{".mkv": true, ".mp4": true, ".avi": true, ".m4v": true, ".ts": true, ".m2ts": true, ".wmv": true, ".mov": true, ".mpg": true, ".mpeg": true, ".webm": true, ".iso": true, ".flac": true, ".mp3": true, ".m4a": true, ".ogg": true, ".opus": true, ".wav": true, ".m4b": true, ".epub": true, ".mobi": true, ".azw3": true, ".pdf": true, ".cbz": true, ".cbr": true}

// WhyBack reads a manager's history after a moment and says why it fetched something again.
func WhyBack(since time.Time, es []model.Event) string {
	var ev []model.Event
	for _, e := range es {
		if e.At.After(since) {
			ev = append(ev, e)
		}
	}
	sort.Slice(ev, func(i, j int) bool { return ev[i].At.Before(ev[j].At) })
	grabbed, missing, upgrade := false, false, false
	for _, e := range ev {
		switch e.Type {
		case "grabbed":
			grabbed = true
		case "deleted":
			switch strings.ToLower(e.Reason) {
			case "upgrade":
				upgrade = true
			case "missingfromdisk", "missing", "manual":
				missing = missing || !grabbed
			}
		}
	}
	switch {
	case !grabbed:
		return ""
	case missing && !upgrade:
		return "missing"
	case upgrade && !missing:
		return "upgrade"
	}
	return "unknown"
}

func (e *Engine) Trouble() []Finding {
	l := e.Lib()
	out := []Finding{}
	vs, _ := store.All[Vanish](e.DB, "vanish")
	for _, v := range vs {
		var t *T
		for _, k := range v.Keys {
			if x := l.byKey[k]; x != nil {
				t = x
			}
		}
		if t == nil {
			continue
		}
		lib, src := []string{}, map[string]bool{}
		for _, o := range t.Objs {
			for _, p := range o.Paths {
				if r := l.role(p); (r == "library" || r == "both") && !p.Missing {
					lib = append(lib, l.Show(p))
				}
			}
		}
		if len(t.Jobs) > 0 {
			f := Finding{ID: "vanish:" + v.ID, Kind: "vanished", Title: t.Name, At: v.At, Text: "“" + v.Name + "” disappeared from " + l.W.name(v.Conn) + ", and there is a download for it again."}
			for _, r := range t.Refs {
				s := l.W.source(r.Conn)
				var es []model.Event
				for _, x := range s.Snap.Events {
					if x.TitleID == r.ID {
						es = append(es, x)
					}
				}
				switch WhyBack(v.At, es) {
				case "missing":
					f.Detail = append(f.Detail, s.Name+" downloaded it again because the file was missing.")
				case "upgrade":
					f.Detail = append(f.Detail, s.Name+" replaced it with a better version. That is not the old one coming back.")
				case "unknown":
					f.Detail = append(f.Detail, s.Name+" downloaded something for it since. Its history does not say why.")
				}
			}
			out = append(out, f)
			continue
		}
		for _, r := range t.Refs {
			if r.Monitored == nil || *r.Monitored {
				src[l.W.name(r.Conn)] = true
			}
		}
		if len(lib) == 0 && len(src) == 0 {
			continue
		}
		f := Finding{ID: "vanish:" + v.ID, Kind: "vanished", Title: t.Name, At: v.At, Rows: []string{"t:" + t.Key}, Text: "“" + v.Name + "” was removed from " + l.W.name(v.Conn) + " outside Outtakarr."}
		if len(lib) > 0 {
			f.Detail = append(f.Detail, "The library copy is still there, so its space has not come back: "+brief(lib, 3))
		}
		for _, n := range sortedKeys(src) {
			f.Detail = append(f.Detail, n+" is still watching for it and may download it again.")
		}
		if s := l.Scope("t:" + t.Key); s != nil {
			f.Size = l.row("title", s).Size
		}
		c := Choice{Rows: f.Rows, How: How{Jobs: "remove", Copies: []string{"library", "download"}, Manager: "remove", Block: true, Refresh: true}}
		if len(t.Refs) == 0 {
			c.Manager = "leave"
		}
		f.Finish = &c
		out = append(out, f)
	}
	// requests that were only meant to last a while
	for _, t := range l.Ts {
		for _, q := range t.Reqs {
			end, ok := l.W.Ends[q.Key()]
			if !ok || end.After(l.W.Now) || q.Status == "declined" || len(t.Objs) == 0 {
				continue
			}
			row := "t:" + t.Key
			if len(q.Groups) == 1 && l.Scope("g:"+t.Key+sep+q.Groups[0]) != nil {
				row = "g:" + t.Key + sep + q.Groups[0]
			}
			s := l.Scope(row)
			r := l.row(levelOf(row), s)
			f := Finding{ID: "ended:" + q.Key(), Kind: "ended", Title: r.Title, At: end, Size: r.Size, Rows: []string{row}, Text: or(q.Name, "Someone") + " asked for this until " + end.Format("2 January 2006") + "."}
			switch l.reqSeen(q, r.Viewers) {
			case Yes:
				f.Detail = append(f.Detail, or(q.Name, "Someone")+" has played it.")
			case No:
				f.Detail = append(f.Detail, or(q.Name, "Someone")+" has not played it.")
			}
			f.Finish = &Choice{Rows: []string{row}, How: How{Jobs: "remove", Copies: []string{"library", "download"}, Manager: map[bool]string{true: "unmonitor", false: "leave"}[len(t.Refs) > 0], Refresh: true}}
			out = append(out, f)
		}
	}
	// files nothing knows about, and separate files that look alike
	bySize := map[string][]*Obj{}
	orphans := map[string]*Finding{}
	for _, k := range sortedKeys(l.Objs) {
		o := l.Objs[k]
		if !o.Known || len(o.Paths) == 0 {
			continue
		}
		p := o.Paths[0]
		if video[strings.ToLower(path.Ext(p.Path))] && o.Size > 0 {
			bySize[fmt.Sprintf("%s|%d", o.Pool, o.Size)] = append(bySize[fmt.Sprintf("%s|%d", o.Pool, o.Size)], o)
		}
		known := false
		for _, q := range o.Paths {
			known = known || len(q.Jobs)+len(q.Files)+len(q.Items) > 0
		}
		if known || !video[strings.ToLower(path.Ext(p.Path))] || e.fresher(p) {
			continue
		}
		id := "orphan:" + p.Key()
		orphans[id] = &Finding{ID: id, Kind: "orphan", Title: base(p.Path), Size: o.Size, Rows: []string{"f:" + o.Key}, Text: "No download, manager or media server knows this file.", Detail: []string{l.Show(p)}, Finish: &Choice{Rows: []string{"f:" + o.Key}, How: How{Jobs: "keep", Copies: []string{"download", "library", "other"}, Manager: "leave"}}}
	}
	for _, s := range l.W.Sources { // if someone is not answering, their files would look like orphans
		if s.Trouble != "" && !s.Optional || s.Snap == nil {
			orphans = nil
		}
	}
	for _, j := range l.Jobs { // a download whose files are not known could be the one using them
		if s := l.W.source(j.Conn); hidden(j) && s != nil {
			for id, f := range orphans {
				if o := l.Objs[strings.TrimPrefix(f.Rows[0], "f:")]; o != nil && o.Host == s.Host {
					delete(orphans, id)
				}
			}
		}
	}
	for _, k := range sortedKeys(orphans) {
		out = append(out, *orphans[k])
	}
	for _, k := range sortedKeys(bySize) {
		os := bySize[k]
		for i := 1; i < len(os); i++ {
			a, b := os[0], os[i]
			if len(a.Ts) == 0 || len(b.Ts) == 0 || a.Ts[0] != b.Ts[0] {
				if a.Size < 50<<20 {
					continue
				}
			}
			t := base(b.Paths[0].Path)
			if len(b.Ts) > 0 {
				t = b.Ts[0].Name
			}
			keep, other := a.Paths[0], b.Paths[0] // keep the one a download needs
			if len(jobsOf([]*Obj{b})) > 0 && len(jobsOf([]*Obj{a})) == 0 {
				keep, other = other, keep
			}
			out = append(out, Finding{ID: "copies:" + keep.Key() + ":" + other.Key(), Kind: "copies", Title: t, Size: b.Size, Keep: keep.Key(), Other: other.Key(), Text: "Two separate files of exactly the same size. If their contents match, they can share one copy.", Detail: []string{l.Show(keep), l.Show(other)}})
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil {
			continue
		}
		at := map[string]int{} // a manager lists a season once for every episode in it; it is one download
		for _, q := range s.Snap.Queue {
			if q.State != "blocked" {
				continue
			}
			k := q.Name
			if k == "" {
				k = q.ID
			}
			i, ok := at[k]
			if !ok {
				i = len(out)
				at[k] = i
				out = append(out, Finding{ID: "import:" + s.ID + "|" + k, Kind: "import", Title: q.Name, Text: s.Name + " could not import this."})
			}
			for _, m := range q.Messages {
				if !slices.Contains(out[i].Detail, m) {
					out[i].Detail = append(out[i].Detail, m)
				}
			}
		}
	}
	for _, j := range l.Jobs {
		idle := time.Duration(0)
		if j.ActiveAt != nil {
			idle = l.W.Now.Sub(*j.ActiveAt)
		} else if j.AddedAt != nil {
			idle = l.W.Now.Sub(*j.AddedAt)
		}
		days := int(idle.Hours() / 24)
		if j.State == "error" || !j.Complete && !j.Usenet && days >= 7 {
			f := Finding{ID: "stuck:" + j.Key(), Kind: "stuck", Title: j.Name, Size: j.Size, Rows: []string{"j:" + j.Key()}, Text: fmt.Sprintf("Unfinished in %s, with nothing happening for %d days.", j.Src.Name, days), Finish: &Choice{Rows: []string{"j:" + j.Key()}, How: How{Jobs: "remove", Copies: []string{"download"}, Manager: "leave"}}}
			if j.State == "error" {
				f.Text = j.Src.Name + " reports an error with this download."
				if j.Error != "" {
					f.Detail = []string{j.Error}
				}
			}
			out = append(out, f)
		}
	}
	for _, i := range l.Stale {
		out = append(out, Finding{ID: "ghost:" + i.Conn + "|" + i.ID, Kind: "ghost", Title: i.Name, Text: l.W.name(i.Conn) + " still lists this, but its file is gone. It usually notices by itself within a few minutes."})
	}
	for i := range out {
		var x struct{ By string }
		out[i].Gone = e.DB.Get("dismiss", out[i].ID, &x) == nil
	}
	gone := map[string]bool{}
	ds, _ := store.All[Dismissed](e.DB, "dismiss")
	for _, d := range ds {
		gone[d.ID] = true
	}
	for i := range out {
		out[i].Gone = gone[out[i].ID]
	}
	return out
}

// fresher spares files that appeared moments ago; an import may still be on its way.
func (e *Engine) fresher(p *Path) bool {
	return p.E != nil && e.Clock().Sub(time.Unix(0, p.E.ID.Mtime)) < 10*time.Minute
}

type Dismissed struct {
	ID string    `json:"id"`
	At time.Time `json:"at"`
}

// Dismiss hides a finding, or brings it back.
func (e *Engine) Dismiss(id string, hide bool) error {
	if hide {
		return e.DB.Put("dismiss", id, Dismissed{id, e.Clock()})
	}
	return e.DB.Del("dismiss", id)
}
