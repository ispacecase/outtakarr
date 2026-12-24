package core

import (
	"sort"
)

// Goal is how much to free, and where.
type Goal struct {
	Pool    string   `json:"pool"`
	Bytes   int64    `json:"bytes,omitempty"`
	Percent float64  `json:"percent,omitempty"` // free space wanted, of the whole pool
	Filter  *Filter  `json:"filter,omitempty"`
	Picked  []string `json:"picked,omitempty"` // already chosen by hand
	Skip    []string `json:"skip,omitempty"`
	Max     int      `json:"max,omitempty"`
	MaxB    int64    `json:"maxBytes,omitempty"`
}

type Pick struct {
	Rows  []string `json:"rows"` // more than one when they only free space together
	Names []string `json:"names"`
	Bytes int64    `json:"bytes"`
	Score float64  `json:"score"`
	Why   []Reason `json:"why,omitempty"`
	Hand  bool     `json:"hand,omitempty"`
}

type Suggestion struct {
	Need    int64  `json:"need"`
	Got     int64  `json:"got"`
	Short   int64  `json:"short"`
	Waiting int64  `json:"waiting"` // already in the recycle bin on this pool
	Free    int64  `json:"free"`
	Total   int64  `json:"total"`
	Picks   []Pick `json:"picks"`
	Left    []Pick `json:"left"`    // other safe choices, best first
	Skipped int    `json:"skipped"` // titles that are protected or cannot be proven safe
}

// cluster is a set of titles tied together by a shared file or a shared download.
func (l *Library) clusters() [][]*T {
	parent := map[*T]*T{}
	var root func(t *T) *T
	root = func(t *T) *T {
		if parent[t] == nil || parent[t] == t {
			return t
		}
		parent[t] = root(parent[t])
		return parent[t]
	}
	join := func(ts []*T) {
		for i := 1; i < len(ts); i++ {
			if a, b := root(ts[0]), root(ts[i]); a != b {
				parent[b] = a
			}
		}
	}
	for _, o := range l.Objs {
		join(o.Ts)
	}
	for _, j := range l.Jobs {
		join(j.Ts)
	}
	idx := map[*T]int{}
	var out [][]*T
	for _, t := range l.Ts {
		r := root(t)
		i, ok := idx[r]
		if !ok {
			i = len(out)
			idx[r] = i
			out = append(out, nil)
		}
		out[i] = append(out[i], t)
	}
	return out
}

// CleanAll is the choice suggestions are measured with.
func CleanAll() Choice {
	return Choice{How: How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Manager: "unmonitor", Refresh: true}}
}

// Suggest finds safe things to remove until the goal is met. Protections are never relaxed to reach it.
func (e *Engine) Suggest(g Goal) *Suggestion { return e.SuggestTo(e.Lib(), g) }

func (e *Engine) SuggestTo(l *Library, g Goal) *Suggestion { return l.Suggest(g, e.binWaiting(g.Pool)) }

func (e *Engine) binWaiting(pool string) (n int64) {
	w := &World{Roots: e.oldRoots()}
	seen := map[[2]uint64]bool{}
	for _, b := range e.Bin() {
		k := [2]uint64{b.Want.Dev, b.Want.Ino}
		if r := rootFor(w, b.Host, b.Path); b.State == "here" && r != nil && b.Host+"/"+r.Pool == pool && !seen[k] {
			seen[k] = true
			n += b.Alloc
		}
	}
	return
}

func (l *Library) Suggest(g Goal, waiting int64) *Suggestion {
	s := &Suggestion{Waiting: waiting, Picks: []Pick{}, Left: []Pick{}}
	for _, r := range l.W.Roots {
		if r.Host+"/"+r.Pool == g.Pool {
			s.Free, s.Total = r.Free, r.Total
		}
	}
	s.Need = g.Bytes
	if g.Percent > 0 {
		s.Need = max(0, int64(g.Percent/100*float64(s.Total))-s.Free)
	}
	skip, hand := map[string]bool{}, map[string]bool{}
	for _, k := range g.Skip {
		skip[k] = true
	}
	for _, k := range g.Picked {
		hand[k] = true
	}
	rows := map[string]*Row{}
	for _, r := range l.Rows("title") {
		rows[r.Key] = r
	}
	var all []Pick
	for _, c := range l.clusters() {
		p := Pick{}
		ok, chosen := true, false
		for _, t := range c {
			r := rows["t:"+t.Key]
			if r == nil {
				ok = false
				break
			}
			if skip[r.Key] || len(r.Reasons) > 0 || r.Ready == nil || !*r.Ready || g.Filter.Test(r) != Yes {
				ok = false
			}
			chosen = chosen || hand[r.Key]
			p.Rows, p.Names = append(p.Rows, r.Key), append(p.Names, r.Title)
			p.Score += r.Score / float64(len(c))
			p.Why = append(p.Why, r.ScoreWhy...)
		}
		if !ok && !chosen {
			s.Skipped++
			continue
		}
		ch := CleanAll()
		ch.Rows, ch.Forever = p.Rows, true
		plan := l.Plan(ch)
		for _, x := range plan.Pools {
			if x.Pool == g.Pool {
				p.Bytes = x.Now
			}
		}
		if len(plan.Blocks) > 0 || len(plan.Auto) > 0 || p.Bytes == 0 {
			s.Skipped++
			continue
		}
		p.Hand = chosen
		all = append(all, p)
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Hand != all[j].Hand {
			return all[i].Hand
		}
		if all[i].Score != all[j].Score {
			return all[i].Score > all[j].Score
		}
		return all[i].Rows[0] < all[j].Rows[0]
	})
	n := 0
	for _, p := range all {
		full := s.Got >= s.Need || g.Max > 0 && n+len(p.Rows) > g.Max || g.MaxB > 0 && s.Got+p.Bytes > g.MaxB
		if full && !p.Hand {
			s.Left = append(s.Left, p)
			continue
		}
		s.Picks, s.Got, n = append(s.Picks, p), s.Got+p.Bytes, n+len(p.Rows)
	}
	// drop anything the later, larger picks made unnecessary
	for i := len(s.Picks) - 1; i >= 0; i-- {
		if p := s.Picks[i]; !p.Hand && s.Got-p.Bytes >= s.Need {
			s.Got -= p.Bytes
			s.Left = append([]Pick{p}, s.Left...)
			s.Picks = append(s.Picks[:i], s.Picks[i+1:]...)
		}
	}
	s.Short = max(0, s.Need-s.Got)
	return s
}
