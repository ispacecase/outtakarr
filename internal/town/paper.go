package town

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Paper comes out when there is news. It prints what is known about the house, and nothing about who watched what;
// the reader's own column is worked out for the reader alone and is never kept.
type Paper struct {
	ID    string   `json:"id"`
	No    int      `json:"no"`
	Day   string   `json:"day"`
	Items []Item   `json:"items"`
	Poem  []Poster `json:"poem,omitempty"`
	Tide  int      `json:"tide"`
	Old   bool     `json:"old,omitempty"` // yesterday's, still in the rack
	Yours []Item   `json:"yours,omitempty"`
	Back  []string `json:"back,omitempty"` // earlier issues
	Seen  Seen     `json:"seen"`           // how the town stood at the time, to notice what changes
}

type Item struct {
	Head string `json:"head"`
	Text string `json:"text"`
	Row  string `json:"row,omitempty"`
	big  int
}

type Seen struct {
	Pier     string   `json:"pier"`
	Planks   int      `json:"planks"`
	Level    int      `json:"level"`
	Trees    int      `json:"trees"`
	Titles   []string `json:"titles"`
	Marquee  string   `json:"marquee"`
	Thirteen string   `json:"thirteen"`
	Festival string   `json:"festival"`
	Big      string   `json:"big"`
}

func (h *House) paper(t *Town) *Paper {
	if len(h.Here) == 0 {
		return nil
	}
	all, _ := store.All[Paper](h.E.DB, "paper")
	slices.SortFunc(all, func(a, b Paper) int { return strings.Compare(b.Day, a.Day) })
	now := Seen{Pier: t.Pier.Title, Planks: t.Pier.Planks, Level: t.Tide.Level, Trees: t.Trees, Marquee: t.Marquee, Thirteen: t.Thirteen}
	for _, x := range h.Here {
		now.Titles = append(now.Titles, x.Key)
	}
	big := slices.MaxFunc(h.Here, func(a, b core.Thing) int { return int((a.Size - b.Size) >> 20) })
	now.Big = big.Key
	if t.Festival != nil {
		now.Festival = t.Festival.ID
	}
	var p *Paper
	if len(all) > 0 {
		p = &all[0]
	}
	if p == nil || p.Day < h.day() && h.Now.Hour() >= 5 {
		var was *Seen
		no := 1
		if p != nil {
			was, no = &p.Seen, p.No+1
		}
		items := h.news(t, was, &now, big, no)
		quiet := p != nil && gap(p.Day, h.day()) >= 6
		if len(items) == 0 && quiet {
			items = []Item{{Head: "Nothing of consequence", Text: "Further details as they become available."}}
		}
		if len(items) > 0 {
			p = &Paper{ID: h.day(), No: no, Day: h.day(), Items: items, Poem: h.poem(), Tide: t.Tide.Level, Seen: now}
			h.E.DB.Put("paper", p.ID, p)
			all = append([]Paper{*p}, all...)
			if len(all) > 60 {
				h.E.DB.Del("paper", all[60].ID)
			}
		}
	}
	if p == nil {
		return nil
	}
	q := *p
	q.Old, q.Seen, q.Yours = q.Day != h.day(), Seen{}, h.yours(t)
	for _, x := range all[1:min(len(all), 15)] {
		q.Back = append(q.Back, x.ID)
	}
	return &q
}

// Issue is an earlier paper.
func (h *House) Issue(id string) *Paper {
	var p Paper
	if h.E.DB.Get("paper", id, &p) != nil {
		return nil
	}
	p.Old, p.Seen = true, Seen{}
	return h.censor(&p)
}

func gap(a, b string) int {
	x, _ := time.Parse(day, a)
	y, _ := time.Parse(day, b)
	return int(y.Sub(x).Hours() / 24)
}

func (h *House) news(t *Town, was, now *Seen, big core.Thing, no int) (out []Item) {
	add := func(big int, row, head, text string, a ...any) {
		out = append(out, Item{Head: head, Text: fmt.Sprintf(text, a...), Row: row, big: big})
	}
	name := map[string]core.Thing{}
	for _, x := range h.Here {
		name[x.Key] = x
	}
	if was == nil {
		var says []string
		for _, c := range t.Counts {
			says = append(says, fmt.Sprintf("%d %s", c.N, map[bool]string{true: one1(c.Kind), false: plural(c.Kind)}[c.N == 1]))
		}
		add(9, "", "Town discovered", "It appears to have been here for some time. It contains %s. The sea stands at %d of a hundred.", list(says), t.Tide.Level)
		add(5, "t:"+t.Pier.Key, fmt.Sprintf("Pier measured at %d planks", t.Pier.Planks), "By an old rule it has one plank for every character of the longest title in town. At present that is %s.", quote(t.Pier.Title))
		add(3, row(big), "Largest resident named", "%s, at %s. A very large room has been found for it at the museum.", quote(big.Name), Size(big.Size))
		return out
	}
	if t.Pier.Title != was.Pier {
		if n := t.Pier.Planks - was.Planks; n > 0 {
			add(8, "t:"+t.Pier.Key, fmt.Sprintf("West Pier extended by %s", planks(n)), "This follows the arrival of %s. The fortune machine is now slightly less convenient.", quote(t.Pier.Title))
		} else if n < 0 {
			add(8, "t:"+t.Pier.Key, fmt.Sprintf("West Pier shortened by %s", planks(-n)), "%s is no longer in town. The pier now ends where %s does. Fishing was briefly interrupted.", quote(was.Pier), quote(t.Pier.Title))
		}
	}
	had := map[string]bool{}
	for _, k := range was.Titles {
		had[k] = true
	}
	var come []core.Thing
	for _, x := range h.Here {
		if !had[x.Key] {
			come = append(come, x)
		}
	}
	gone := 0
	for _, k := range was.Titles {
		if _, ok := name[k]; !ok {
			gone++
		}
	}
	switch n := len(come); {
	case n == 1:
		add(6, row(come[0]), quote(come[0].Name)+" arrives", "It came in by the usual line and was met by nobody in particular.%s", old(come[0], h.Now.Year()))
	case n > 1 && n <= 4:
		add(6, row(come[0]), fmt.Sprintf("%d arrive on one train", n), "%s. The platform coped.", list(names(come)))
	case n > 4:
		add(7, row(come[0]), fmt.Sprintf("Station busy as %d arrive", n), "Among them %s. The porter has asked for a second trolley.", list(names(come[:3])))
	}
	if gone > 0 {
		add(6, "", "Tide out after "+map[bool]string{true: "a departure", false: fmt.Sprintf("%d departures", gone)}[gone == 1], "The sea now stands at %d of a hundred. Evenings already spent are not affected.", t.Tide.Level)
	}
	switch d := t.Tide.Level - was.Level; {
	case d >= 3:
		add(5, "", "Water higher by "+fmt.Sprint(d), "It is now at %d of a hundred, and very good for reflections.", t.Tide.Level)
	case d <= -3 && gone == 0:
		add(5, "", "Low water", "The sea has gone out to %d of a hundred. The rock pools are open to the public.", t.Tide.Level)
	}
	if t.Tide.Known && t.Tide.Level >= 97 && was.Level < 97 {
		add(9, "", "Very little room left", "Of %s, %s is still free. This newspaper does not usually give advice.", Size(t.Tide.Total), Size(t.Tide.Total-t.Tide.Used))
	}
	if t.Trees != was.Trees {
		if t.Trees > was.Trees {
			add(4, "", "Tree planted on the hill", "There is one for each hundred titles, so there are now %d.", t.Trees)
		} else {
			add(4, "", "Tree removed from the hill", "There is one for each hundred titles, so there are now %d. It has been made into a bench.", t.Trees)
		}
	}
	if t.Marquee != was.Marquee && was.Marquee != "" && t.Marquee != "" {
		add(3, "", "Letter "+was.Marquee+" returned to marquee", "It has been replaced on the pavement by %s, which begins the fewest titles in town.", t.Marquee)
	}
	if t.Thirteen != "" && was.Thirteen == "" {
		add(4, "", "Clock strikes thirteen", "%s The clock does this when it happens, and will not discuss it.", t.Thirteen)
	}
	if big.Key != was.Big {
		add(3, row(big), "New largest resident", "%s, at %s. The very large room is being rearranged.", quote(big.Name), Size(big.Size))
	}
	if f := t.Festival; f != nil {
		if f.ID != was.Festival && f.From <= h.day() || f.From == h.day() {
			add(7, "", "The "+ordinal(f.Nth)+" "+f.Name+" opens", "It runs until Sunday. %s There are %d to choose from, and every seat is good.", f.Say, len(f.Films))
		}
	}
	if len(t.Programmes) > 0 && h.Now.Add(-5*time.Hour).Weekday() == time.Monday {
		if f := t.Programmes[0]; gap(f.To, h.day()) <= 1 {
			add(5, "", f.Name+" closes", "%d were available. This newspaper does not know who went, and has not asked. Programmes can still be had at the cinema.", len(f.Films))
		}
	}
	slices.SortStableFunc(out, func(a, b Item) int { return b.big - a.big })
	return out[:min(len(out), 5)]
}

func one1(kind string) string { return strings.TrimSuffix(plural(kind), "s") }

func planks(n int) string {
	if n == 1 {
		return "one plank"
	}
	return fmt.Sprint(n, " planks")
}

func old(x core.Thing, now int) string {
	if x.Year > 0 && now-x.Year >= 40 {
		return fmt.Sprintf(" It is %d years old and travels light.", now-x.Year)
	}
	return ""
}

func names(xs []core.Thing) (out []string) {
	for _, x := range xs {
		out = append(out, quote(x.Name))
	}
	return out
}

func quote(s string) string { return "“" + s + "”" }

func list(xs []string) string {
	switch len(xs) {
	case 0:
		return "nothing"
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

// yours is the column only the reader gets to see, about nobody but the reader.
func (h *House) yours(t *Town) (out []Item) {
	r := Dice("yours", h.Login, h.day())
	var ps []Item
	for _, x := range h.Things {
		if x.Heavy {
			continue
		}
		if x.Stopped > 0 && x.Last != nil {
			d := int(h.Now.Sub(*x.Last).Hours() / 24)
			if d > 20 {
				ps = append(ps, Item{Head: "No change in minute " + fmt.Sprint(x.Stopped), Text: fmt.Sprintf("%s has been where you left it for %d days. An inquiry is not expected.", quote(x.Name), d), Row: row(x)})
			}
		}
		if x.Nights >= 5 && x.Kind == model.Movie {
			ps = append(ps, Item{Head: quote(x.Name) + " again", Text: fmt.Sprintf("You have now spent %d evenings with it. It has not changed. You may have.", x.Nights), Row: row(x)})
		}
		if x.Last != nil && x.Nights > 0 {
			if y := h.Now.Year() - x.Last.In(h.Zone).Year(); y > 0 && x.Last.In(h.Zone).Add(-5*time.Hour).Format("01-02") == h.Now.Add(-5*time.Hour).Format("01-02") {
				ps = append(ps, Item{Head: map[bool]string{true: "One year ago tonight", false: fmt.Sprintf("%d years ago tonight", y)}[y == 1], Text: fmt.Sprintf("You put on %s, and have not since.", quote(x.Name)), Row: row(x)})
			}
		}
	}
	if len(ps) > 0 {
		out = append(out, ps[r.IntN(len(ps))])
	}
	return out
}

// poem is a haiku that has only titles in it. The syllables are counted by a machine, which has read little poetry.
func (h *House) poem() []Poster {
	r := Dice("poem", h.day())
	by := map[int][]core.Thing{}
	for _, x := range h.Here {
		if n := syllables(x.Name); !x.Heavy && n > 0 && n <= 7 && len(x.Name) < 40 {
			by[n] = append(by[n], x)
		}
	}
	used := map[string]bool{}
	take := func(n int) *core.Thing {
		for range 12 {
			if len(by[n]) == 0 {
				return nil
			}
			if x := by[n][r.IntN(len(by[n]))]; !used[x.Name] {
				used[x.Name] = true
				return &x
			}
		}
		return nil
	}
	var out []Poster
	for i, n := range []int{5, 7, 5} {
		x := take(n)
		if x == nil { // two short ones make a line
			a, b := take(n/2), take(n-n/2)
			if a == nil || b == nil {
				return nil
			}
			p := poster(*a)
			p.Name, p.Row, p.Work = a.Name+", "+lower(b.Name), "", ""
			out = append(out, p)
			continue
		}
		p := poster(*x)
		if i == 2 {
			p.Name += "."
		}
		out = append(out, p)
	}
	return out
}

func lower(s string) string {
	for _, a := range []string{"The ", "A ", "An "} {
		if strings.HasPrefix(s, a) {
			return strings.ToLower(a) + s[len(a):]
		}
	}
	return s
}

func syllables(s string) (n int) {
	for _, w := range word.FindAllString(strings.ToLower(s), -1) {
		if strings.ContainsFunc(w, unicode.IsDigit) {
			return 0
		}
		w = strings.TrimSuffix(w, "'s")
		k, was := 0, false
		for _, c := range w {
			v := strings.ContainsRune("aeiouyäöüéèêáàâíóôúù", c)
			if v && !was {
				k++
			}
			was = v
		}
		if k > 1 && strings.HasSuffix(w, "e") && !strings.HasSuffix(w, "le") || k > 1 && strings.HasSuffix(w, "es") && !strings.HasSuffix(w, "ses") || k > 1 && strings.HasSuffix(w, "ed") && !strings.HasSuffix(w, "ted") && !strings.HasSuffix(w, "ded") {
			k--
		}
		if utf8.RuneCountInString(w) > 0 {
			n += max(k, 1)
		}
	}
	return n
}
