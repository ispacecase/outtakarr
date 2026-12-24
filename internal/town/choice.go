package town

import (
	"path"
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

// Pick is what one person wants their town and their game to be made of. Without one it is everything they may see.
type Pick struct {
	ID     string   `json:"id"`
	Only   []string `json:"only"`   // nothing but what is in one of these places
	Off    []string `json:"off"`    // and nothing that is in one of these; "kind:book" is one too
	Played bool     `json:"played"` // only what they have played or read
	Out    []string `json:"out"`    // single titles, by key
}

// Place is somewhere titles come from: a program, one of its libraries, or a folder.
type Place struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	In   string `json:"in,omitempty"` // the program a library belongs to
	Of   string `json:"of,omitempty"` // what a folder mostly holds; two of them are often called the same
	N    int    `json:"n"`
}

func (p *Pick) has(x core.Thing) bool {
	in := func(l []string) bool {
		return slices.Contains(l, "kind:"+x.Kind) || slices.ContainsFunc(x.From, func(f string) bool { return slices.Contains(l, f) })
	}
	switch {
	case x.Key == "": // let go; it is only known from their own evenings, and those are not in any library now
		return !slices.Contains(p.Off, "kind:"+x.Kind) && !slices.Contains(p.Out, x.Work)
	case len(p.Only) > 0 && !in(p.Only), in(p.Off), slices.Contains(p.Out, x.Key):
		return false
	}
	return !p.Played || x.Last != nil || x.Done || x.Stopped > 0 || x.Nights > 0
}

func here(xs []core.Thing) (out []core.Thing) {
	for _, x := range xs {
		if x.Key != "" {
			out = append(out, x)
		}
	}
	return out
}

func (h *House) choose() {
	h.Pick = Pick{ID: h.Login}
	h.E.DB.Get("shelf", h.Login, &h.Pick)
	h.not, h.Things = map[string]bool{}, nil
	for _, x := range h.All {
		if h.Pick.has(x) {
			h.Things = append(h.Things, x)
		} else {
			h.not[x.Name] = true
		}
	}
	for _, x := range h.Things {
		delete(h.not, x.Name)
	}
	h.Here = here(h.Things)
}

// Hides says whether somebody left this title out of their town.
func (h *House) Hides(name string) bool { return h.not[name] }

func (h *House) mentions(s string) bool {
	for n := range h.not {
		if len(n) > 3 && strings.Contains(s, n) {
			return true
		}
	}
	return false
}

func (h *House) prune(t *Town) {
	if h.not[t.Cat.Name] {
		t.Cat.Name, t.Cat.Row = "", ""
	}
	keep := func(ps []Poster) (out []Poster) {
		for _, p := range ps {
			if !h.not[p.Name] {
				out = append(out, p)
			}
		}
		return out
	}
	show := func(f Festival) Festival { f.Films, f.Slip = keep(f.Films), keep(f.Slip); return f }
	if t.Festival != nil {
		if f := show(*t.Festival); len(f.Films)+len(f.Slip) > 0 {
			t.Festival = &f
		} else {
			t.Festival = nil
		}
	}
	ps := []Festival{}
	for _, f := range t.Programmes {
		if f = show(f); len(f.Films) > 0 {
			ps = append(ps, f)
		}
	}
	t.Programmes = ps
	t.Paper = h.censor(t.Paper)
}

// censor takes what somebody left out of their town out of their paper as well.
func (h *House) censor(p *Paper) *Paper {
	if p == nil || len(h.not) == 0 {
		return p
	}
	q := *p
	q.Items = slices.DeleteFunc(slices.Clone(p.Items), func(i Item) bool { return h.mentions(i.Head + "\n" + i.Text) })
	q.Yours = slices.DeleteFunc(slices.Clone(p.Yours), func(i Item) bool { return h.mentions(i.Head + "\n" + i.Text) })
	if slices.ContainsFunc(q.Poem, func(x Poster) bool { return h.not[x.Name] }) {
		q.Poem = nil
	}
	return &q
}

// Places lists where this person's titles come from.
func (h *House) Places() []Place {
	n := map[string]int{}
	for _, x := range h.All {
		if x.Key == "" {
			continue
		}
		n["kind:"+x.Kind]++
		for _, f := range x.From {
			n[f]++
			n[f+"|of|"+x.Kind]++
		}
	}
	out := []Place{}
	for _, k := range []string{model.Movie, model.Show, model.Music, model.Book} {
		if n["kind:"+k] > 0 {
			out = append(out, Place{ID: "kind:" + k, Name: upper(plural(k)), N: n["kind:"+k]})
		}
	}
	for _, s := range h.E.Lib().W.Sources {
		if s.Snap == nil || n[s.ID] == 0 {
			continue
		}
		out = append(out, Place{ID: s.ID, Name: s.Name, N: n[s.ID]})
		for _, x := range s.Snap.Sections {
			if k := s.ID + "|" + x.ID; n[k] > 0 {
				out = append(out, Place{ID: k, Name: x.Name, In: s.Name, N: n[k]})
			}
		}
	}
	for _, r := range h.E.Lib().W.Roots {
		if k := "root|" + r.ID; n[k] > 0 { // everybody may see this list, so not where on the machine it is
			out = append(out, Place{ID: k, Name: path.Base(r.Path), In: "folder", Of: plural(slices.MaxFunc([]string{model.Movie, model.Show, model.Music, model.Book}, func(a, b string) int { return n[k+"|of|"+a] - n[k+"|of|"+b] })), N: n[k]})
		}
	}
	return out
}

func (h *House) Choose(p Pick) error {
	p.ID = h.Login
	for _, l := range []*[]string{&p.Only, &p.Off, &p.Out} {
		if *l = model.Uniq(*l); len(*l) > 5000 {
			*l = (*l)[:5000]
		}
	}
	return h.Save("shelf", p)
}
