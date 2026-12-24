package core

import (
	"sort"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// Bulky is something that takes far more room than the owner's own other things like it. Nothing here knows what a
// film "should" weigh; the measure is what the rest of the shelf gets by on.
type Bulky struct {
	Row     string   `json:"row"`
	Title   string   `json:"title"`
	Year    int      `json:"year,omitempty"`
	Part    string   `json:"part,omitempty"`
	Size    int64    `json:"size"`
	Hourly  int64    `json:"hourly"`
	Usual   int64    `json:"usual"` // the middle of everything else at this resolution
	Res     int      `json:"res,omitempty"`
	Quality string   `json:"quality,omitempty"`
	Saves   int64    `json:"saves"` // if it came down to the usual
	Audio   []string `json:"audio,omitempty"`
	Seeding bool     `json:"seeding,omitempty"` // a download still uses the big file
}

// Twice is one film or episode kept in more than one version.
type Twice struct {
	Row   string    `json:"row"`
	Title string    `json:"title"`
	Part  string    `json:"part,omitempty"`
	Files []Version `json:"files"`
}

type Version struct {
	Row     string   `json:"row"`
	Shown   string   `json:"shown"`
	Size    int64    `json:"size"`
	Quality string   `json:"quality,omitempty"`
	Res     int      `json:"res,omitempty"`
	Edition string   `json:"edition,omitempty"`
	Audio   []string `json:"audio,omitempty"`
}

type Slim struct {
	Bulky []Bulky `json:"bulky"`
	Twice []Twice `json:"twice"`
	Swaps []Swap  `json:"swaps"`
}

func tier(res int) int {
	for _, t := range []int{2160, 1080, 720} {
		if res >= t {
			return t
		}
	}
	return 480
}

func (l *Library) version(o *Obj) Version {
	v := Version{Row: "f:" + o.Key, Size: o.Size}
	for _, p := range o.Paths {
		if v.Shown == "" || len(p.Files)+len(p.Items) > 0 {
			v.Shown = l.Show(p)
		}
		for _, f := range p.Files {
			v.Quality, v.Edition = or(v.Quality, f.F.Quality), or(v.Edition, f.F.Edition)
			v.Res = max(v.Res, f.F.Resolution)
			v.Audio = append(v.Audio, f.F.Audio...)
		}
		for _, i := range p.Items {
			v.Res = max(v.Res, i.Resolution)
			v.Audio = append(v.Audio, i.Audio...)
		}
	}
	v.Audio = model.Uniq(v.Audio)
	return v
}

func (e *Engine) Slim() *Slim {
	l := e.Lib()
	out := &Slim{Bulky: []Bulky{}, Twice: []Twice{}, Swaps: []Swap{}}
	for _, s := range e.Swaps() {
		if s.open() {
			out.Swaps = append(out.Swaps, s)
		}
	}
	rates := map[int][]int64{}
	var all []Bulky
	weigh := func(row, part string, t *T, objs []*Obj) {
		b := Bulky{Row: row, Title: t.Name, Year: t.Year, Part: part}
		secs := 0.0
		for _, o := range objs {
			for _, p := range o.Paths {
				for _, f := range p.Files {
					if f.F.Runtime > 0 {
						secs += f.F.Runtime
						b.Size += o.Size
						b.Res, b.Quality = max(b.Res, f.F.Resolution), f.F.Quality
						b.Audio = append(b.Audio, f.F.Audio...)
						goto next
					}
				}
			}
		next:
		}
		if secs < 60 || b.Size == 0 {
			return
		}
		b.Seeding = len(jobsOf(objs)) > 0
		b.Audio = model.Uniq(b.Audio)
		b.Hourly = int64(float64(b.Size) / secs * 3600)
		b.Saves = int64(secs) // held here until the usual is known
		rates[tier(b.Res)] = append(rates[tier(b.Res)], b.Hourly)
		all = append(all, b)
	}
	twice := func(row, part string, t *T, objs []*Obj) {
		var fs []Version
		for _, o := range objs {
			lib := false
			for _, p := range o.Paths {
				lib = lib || len(p.Files)+len(p.Items) > 0
			}
			if lib && o.Known {
				fs = append(fs, l.version(o))
			}
		}
		if len(fs) > 1 {
			sort.Slice(fs, func(i, j int) bool { return fs[i].Size > fs[j].Size })
			out.Twice = append(out.Twice, Twice{Row: row, Title: t.Name, Part: part, Files: fs})
		}
	}
	for _, t := range l.Ts {
		if len(t.Units) == 0 {
			weigh("t:"+t.Key, "", t, t.Objs)
			if t.Kind == model.Movie { // a book in two formats, or an album's tracks, is not two versions
				twice("t:"+t.Key, "", t, t.Objs)
			}
			continue
		}
		groups := map[string][]*Obj{}
		for _, u := range t.Units {
			for _, o := range u.Objs {
				groups[u.Group] = addO(groups[u.Group], o)
			}
			if t.Kind == model.Show && len(u.Objs) > 1 {
				twice("u:"+t.Key+sep+u.Group+sep+u.Key, u.Key, t, u.Objs)
			}
		}
		for _, g := range sortedKeys(groups) {
			weigh("g:"+t.Key+sep+g, g, t, groups[g])
		}
	}
	for _, r := range rates {
		sort.Slice(r, func(i, j int) bool { return r[i] < r[j] })
	}
	moving := map[string]bool{}
	for _, s := range out.Swaps {
		moving[s.Row] = true
	}
	for _, b := range all {
		if moving[b.Row] {
			continue
		}
		r := rates[tier(b.Res)]
		if len(r) < 5 { // too few to say what is usual
			continue
		}
		secs := b.Saves
		b.Usual = r[len(r)/2]
		b.Saves = b.Size - int64(float64(b.Usual)*float64(secs)/3600)
		if b.Hourly > b.Usual*17/10 {
			out.Bulky = append(out.Bulky, b)
		}
	}
	sort.Slice(out.Bulky, func(i, j int) bool { return out.Bulky[i].Saves > out.Bulky[j].Saves })
	if len(out.Bulky) > 60 {
		out.Bulky = out.Bulky[:60]
	}
	sort.Slice(out.Twice, func(i, j int) bool { return out.Twice[i].Files[1].Size > out.Twice[j].Files[1].Size })
	return out
}
