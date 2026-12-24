package core

import (
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

// Thing is one film, show, record or book as one person knows it. The town and the game are made of these.
type Thing struct {
	Key     string     `json:"key,omitempty"`  // its title in the library, when it is there
	Work    string     `json:"work,omitempty"` // what evenings remember it by
	Name    string     `json:"name"`
	Year    int        `json:"year,omitempty"`
	Kind    string     `json:"kind"`
	Form    string     `json:"form,omitempty"` // of a book: audiobook or comic
	Color   string     `json:"color,omitempty"`
	Minutes int        `json:"minutes,omitempty"` // of a film, or of one episode
	Size    int64      `json:"size,omitempty"`
	Added   *time.Time `json:"added,omitempty"`
	Done    bool       `json:"done,omitempty"`    // this person got to the end, as far as anybody can tell
	Stopped int        `json:"stopped,omitempty"` // the minute they left it at
	Part    float64    `json:"part,omitempty"`    // of a book or a series of them: how much is behind them, from 0 to 1
	Last    *time.Time `json:"last,omitempty"`
	Nights  int        `json:"nights,omitempty"` // how many evenings they spent with it
	Gone    *time.Time `json:"gone,omitempty"`   // since when no file is left
	Copies  int        `json:"copies,omitempty"`
	Gist    string     `json:"-"`
	From    []string   `json:"-"` // the programs, their libraries and the folders it is in
	Motifs  []string   `json:"-"`
	Ties    []string   `json:"-"`
	Heavy   bool       `json:"-"` // about something nobody should be teased with
}

// Things lists what is here, and what is not any more but was once part of this person's evenings.
func (e *Engine) Things(login string) []Thing {
	y, l, arts := e.Eyes(login), e.Lib(), e.arts()
	own := y.Own
	rows := map[string]*Row{}
	for _, r := range l.Rows("title") {
		rows[r.Key] = r
	}
	m := e.recall()
	defer m.Unlock()
	type past struct {
		n    int
		done bool
		last time.Time
		stop int
	}
	been, byKey := map[string]*past{}, map[string]*Work{}
	for _, w := range m.works {
		if w.Key != "" {
			byKey[w.Key] = w
		}
	}
	for _, n := range m.nights {
		if !own[n.Acct] || n.Gone {
			continue
		}
		p := been[n.Work]
		if p == nil {
			p = &past{}
			been[n.Work] = p
		}
		p.n++
		if p.done = p.done || n.done(); n.End.After(p.last) {
			p.last = n.End
			if n.Percent != nil && !n.done() {
				p.stop = int(*n.Percent / 100 * float64(n.Runtime))
			}
		}
	}
	var out []Thing
	for _, t := range l.Ts {
		if t.Priv || len(t.Objs) == 0 {
			continue
		}
		x := Thing{Key: t.Key, Name: t.Name, Year: t.Year, Kind: t.Kind, Form: t.form(), Color: arts[artID(t.Key)], Motifs: t.about(), Ties: t.ties(), Heavy: t.heavy(), Gist: t.gist(), From: t.from()}
		if r := rows["t:"+t.Key]; r != nil {
			x.Size, x.Added, x.Copies = r.Size, r.Added, r.Copies
		}
		var long []float64
		played, all := 0, 0
		for _, i := range t.Items {
			if i.Runtime > 0 {
				long = append(long, i.Runtime)
			}
			all++
			done, at, last := seen(i, own)
			x.Part += share(i, own)
			if done {
				played++
			} else if at > 0 && t.Kind == model.Movie {
				x.Stopped = max(1, int(at/60))
			}
			if last != nil && (x.Last == nil || last.After(*x.Last)) {
				x.Last = last
			}
		}
		if len(long) == 0 {
			for _, r := range t.Refs {
				for _, f := range r.Files {
					if f.Runtime > 0 {
						long = append(long, f.Runtime)
					}
				}
			}
		}
		if len(long) > 0 {
			slices.Sort(long)
			x.Minutes = int(math.Round(long[len(long)/2] / 60))
		}
		if x.Part /= float64(max(1, all)); t.Kind != model.Book {
			x.Part = 0
		}
		x.Done = all > 0 && played == all || t.Kind == model.Movie && played > 0
		if w := byKey[t.Key]; w != nil {
			if p := been[w.ID]; p != nil {
				x.Work = w.ID // that there is one says somebody played it, so it is only told to who did
				x.Nights = p.n
				x.Done = x.Done || t.Kind == model.Movie && p.done
				if x.Last == nil || p.last.After(*x.Last) {
					x.Last = &p.last
				}
				if x.Stopped == 0 && t.Kind == model.Movie {
					x.Stopped = p.stop
				}
			}
		}
		if x.Done {
			x.Stopped = 0
		}
		out = append(out, x)
	}
	for _, w := range m.works {
		if p := been[w.ID]; p != nil && (w.Key == "" || l.byKey[w.Key] == nil || len(l.byKey[w.Key].Objs) == 0) {
			since := w.Left
			if since == nil {
				since = &p.last
			}
			out = append(out, Thing{Work: w.ID, Name: w.Name, Year: w.Year, Kind: w.Kind, Form: w.Form, Color: arts[w.Art], Done: p.done, Stopped: p.stop, Last: &p.last, Nights: p.n, Gone: since, Motifs: w.Motifs, Ties: w.Ties})
		}
	}
	slices.SortFunc(out, func(a, b Thing) int {
		return strings.Compare(a.Key+"\x00"+a.Work, b.Key+"\x00"+b.Work)
	})
	return out
}

func (t *T) gist() string {
	for _, r := range t.Refs {
		if r.Gist != "" {
			return r.Gist
		}
	}
	for _, i := range t.Items {
		if i.Gist != "" {
			return i.Gist
		}
	}
	return ""
}

func (t *T) from() (out []string) {
	for _, r := range t.Refs {
		out = append(out, r.Conn)
	}
	for _, i := range t.Items {
		if out = append(out, i.Conn); i.Section != "" {
			out = append(out, i.Conn+"|"+i.Section)
		}
	}
	for _, o := range t.Objs {
		for _, p := range o.Paths {
			if p.E != nil {
				out = append(out, "root|"+p.E.Root)
			}
		}
	}
	return model.Uniq(out)
}

func (t *T) heavy() bool {
	for _, r := range t.Refs {
		if slices.Contains(r.Motifs, motif.Heavy) {
			return true
		}
	}
	for _, i := range t.Items {
		if slices.Contains(i.Motifs, motif.Heavy) {
			return true
		}
	}
	return false
}

// seen is how far these accounts got with one item, in seconds.
func seen(i *model.Item, own map[string]bool) (done bool, at float64, last *time.Time) {
	for id, w := range i.Watch {
		if !own[i.Conn+"|"+id] {
			continue
		}
		done = done || w.Played != nil && *w.Played
		if w.Percent != nil {
			at = max(at, *w.Percent/100*i.Runtime)
		}
		if w.Last != nil && (last == nil || w.Last.After(*last)) {
			last = w.Last
		}
	}
	return done, at, last
}

// share is how much of it is behind them, from 0 to 1.
func share(i *model.Item, own map[string]bool) (p float64) {
	for id, w := range i.Watch {
		if own[i.Conn+"|"+id] {
			if w.Played != nil && *w.Played {
				return 1
			}
			if w.Percent != nil {
				p = max(p, min(1, *w.Percent/100))
			}
		}
	}
	return p
}

// Real is one file that can be read, and how much of it this person has already seen.
type Real struct {
	Path    string // on this machine; empty for a file the demo only pretends to have
	Ident   string
	Name    string // of the episode or the track
	Runtime float64
	Upto    float64 // seconds that hold no surprises
	Part    float64 // the same, from 0 to 1, for what has no running time
}

var kinds = map[string][]string{
	"song": {".mp3", ".flac", ".m4a", ".ogg", ".opus", ".oga", ".wav", ".aac", ".m4b"},
	"clip": {".mkv", ".mp4", ".m4v", ".avi", ".mov", ".webm", ".ts", ".mpg", ".mpeg", ".wmv", ".m2ts"},
	"page": {".epub", ".txt", ".cbz"},
}

// Reals finds the files of one title that suit a song, a clip or a page. It only looks; opening is up to the caller,
// and nothing that calls it is able to write.
func (e *Engine) Reals(login, key, what string) (out []Real) {
	l, own := e.Lib(), e.Eyes(login).Own
	t := l.byKey[key]
	if t == nil || t.Priv {
		return nil
	}
	done, far := map[*Obj]*model.Item{}, map[*Obj]float64{}
	for _, i := range t.Items {
		for _, p := range i.Paths {
			if s := l.W.source(i.Conn); s != nil {
				local, _ := model.Translate(s.Mappings, p)
				if x := l.Paths[s.Host+"|"+local]; x != nil && x.Obj != nil {
					if f := share(i, own); done[x.Obj] == nil || f > far[x.Obj] {
						done[x.Obj], far[x.Obj] = i, f // of the programs that have it, the one that knows most
					}
				}
			}
		}
	}
	for _, o := range t.Objs {
		if !o.Known || o.Host != "local" && o.Host != "demo" {
			continue
		}
		for _, p := range o.Paths {
			if p.E == nil || p.Symlink || !slices.Contains(kinds[what], strings.ToLower(path.Ext(p.Path))) || strings.Contains(strings.ToLower(p.Path), "sample") {
				continue
			}
			r := Real{Path: p.Path, Ident: p.E.Root + "|" + p.Path, Name: strings.TrimSuffix(path.Base(p.Path), path.Ext(p.Path))}
			if o.Host == "demo" {
				r.Path = ""
			}
			if i := done[o]; i != nil {
				ok, at, _ := seen(i, own)
				r.Name, r.Runtime, r.Part = i.Name, i.Runtime, far[o]
				if r.Upto = at; ok {
					r.Upto = i.Runtime
				}
			}
			for _, f := range p.Files {
				if r.Runtime == 0 {
					r.Runtime = f.F.Runtime
				}
			}
			out = append(out, r)
			break
		}
	}
	slices.SortFunc(out, func(a, b Real) int { return strings.Compare(a.Ident, b.Ident) })
	if t.Kind != model.Book || len(out) < 2 {
		return out
	}
	// A book in pieces is only opened where they have been, or at the very beginning.
	if whole := out[0].Name == out[len(out)-1].Name; whole { // the tracks of one audiobook
		return out[:max(1, int(out[0].Part*float64(len(out))))]
	}
	if had := slices.DeleteFunc(slices.Clone(out), func(r Real) bool { return r.Part == 0 }); len(had) > 0 {
		return had
	}
	return out[:1]
}
