// Package town works out what the town looks like today. Everything in it follows from what the house has. It reads,
// and writes nothing but its own diary: which festivals ran, what the paper said, and what people left lying about.
package town

import (
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

type Town struct {
	Tide       Tide       `json:"tide"`
	Pier       Pier       `json:"pier"`
	Trees      int        `json:"trees"`
	Marquee    string     `json:"marquee,omitempty"` // the letter that keeps falling off
	Thirteen   string     `json:"thirteen,omitempty"`
	Cat        Cat        `json:"cat"`
	Festival   *Festival  `json:"festival,omitempty"`
	Programmes []Festival `json:"programmes"` // of festivals that are over
	Museum     []Room     `json:"museum"`
	Paper      *Paper     `json:"paper,omitempty"`
	Arrivals   []Train    `json:"arrivals"`
	Departures []Train    `json:"departures"`
	Post       []Letter   `json:"post"`
	Flat       Flat       `json:"flat"`
	Counts     []Count    `json:"counts"`
	Folk       []Folk     `json:"folk"`
	Songs      int        `json:"songs"`
}

// Tide is the drive. More than one drive share one sea, the way they do.
type Tide struct {
	Used  int64  `json:"used"`
	Total int64  `json:"total"`
	Level int    `json:"level"` // of a hundred
	Pools []Pool `json:"pools"`
	Known bool   `json:"known"`
}

type Pool struct {
	Name  string `json:"name"`
	Free  int64  `json:"free"`
	Total int64  `json:"total"`
}

type Pier struct {
	Key    string `json:"key"`
	Title  string `json:"title"`
	Planks int    `json:"planks"`
}

type Count struct {
	Kind string `json:"kind"`
	N    int    `json:"n"`
}

type Train struct {
	Row   string     `json:"row,omitempty"`
	Name  string     `json:"name"`
	Kind  string     `json:"kind,omitempty"`
	Form  string     `json:"form,omitempty"` // of a book: audiobook or comic
	Color string     `json:"color,omitempty"`
	At    *time.Time `json:"at,omitempty"`
	State string     `json:"state"`
	Why   string     `json:"why,omitempty"`
	ID    string     `json:"id,omitempty"`
}

// Folk are the unfinished: whoever is still sitting in the minute somebody stopped at.
type Folk struct {
	Work   string `json:"work,omitempty"`
	Row    string `json:"row,omitempty"`
	Name   string `json:"name"`
	Minute int    `json:"minute"`
	Of     int    `json:"of,omitempty"`
}

// House is everything one visit needs.
type House struct {
	E      *core.Engine
	Login  string
	Zone   *time.Location
	Now    time.Time
	Things []core.Thing
	Here   []core.Thing // what is on the drive
	All    []core.Thing // before they chose what is in their town
	Pick   Pick
	not    map[string]bool                  // names they left out
	Save   func(kind string, doc any) error // keeps something of this person's own
}

func Visit(e *core.Engine, login string, z *time.Location) *House {
	h := &House{E: e, Login: strings.ToLower(login), Zone: z, Now: e.Clock().In(z), All: e.Things(login)}
	h.Save = func(kind string, doc any) error { return e.DB.Put(kind, h.Login, doc) }
	h.choose()
	return h
}

func (h *House) day() string { return h.Now.Add(-5 * time.Hour).Format("2006-01-02") }

func (h *House) week() (int, int) { return h.Now.Add(-5 * time.Hour).ISOWeek() }

// Dice falls the same way for the same words, so a day is the same day however often somebody looks.
func Dice(words ...any) *rand.Rand {
	f := fnv.New64a()
	fmt.Fprintln(f, words...)
	return rand.New(rand.NewPCG(f.Sum64(), 1))
}

func (h *House) Town() *Town {
	if len(h.not) == 0 {
		t := h.facts()
		h.shared(t)
		return t
	}
	// The cat, the festivals and the paper are the whole house's, so they are worked out from all of it.
	all := *h
	all.Things, all.Here, all.not = h.All, here(h.All), nil
	ft, t := all.facts(), h.facts()
	all.shared(ft)
	t.Cat, t.Festival, t.Programmes, t.Paper = ft.Cat, ft.Festival, ft.Programmes, ft.Paper
	h.prune(t)
	return t
}

// shared is what the town keeps in its diary, the same for everybody.
func (h *House) shared(t *Town) {
	t.Cat = h.cat()
	t.Festival, t.Programmes = h.festivals()
	t.Paper = h.paper(t)
}

// facts only looks.
func (h *House) facts() *Town {
	t := &Town{Tide: h.tide(), Arrivals: []Train{}, Departures: []Train{}, Folk: []Folk{}, Programmes: []Festival{}}
	count := map[string]int{}
	letters := map[rune]int{}
	for _, x := range h.Here {
		count[x.Kind]++
		if n := utf8.RuneCountInString(x.Name); n > t.Pier.Planks {
			t.Pier = Pier{x.Key, x.Name, n}
		}
		for _, r := range strings.ToUpper(x.Name) {
			if r >= 'A' && r <= 'Z' {
				letters[r]++
				break
			}
		}
	}
	for _, k := range []string{model.Movie, model.Show, model.Music, model.Book} {
		if count[k] > 0 {
			t.Counts = append(t.Counts, Count{k, count[k]})
		}
	}
	for i, a := range t.Counts {
		for _, b := range t.Counts[i+1:] {
			if a.N == b.N && t.Thirteen == "" {
				t.Thirteen = fmt.Sprintf("There are exactly as many %s as %s.", plural(a.Kind), plural(b.Kind))
			}
		}
	}
	t.Trees = len(h.Here) / 100
	few := math.MaxInt
	for r := 'A'; r <= 'Z'; r++ {
		if n := letters[r]; n > 0 && n < few {
			few, t.Marquee = n, string(r)
		}
	}
	h.station(t)
	t.Museum = h.museum()
	t.Post = h.post()
	t.Flat = h.flat()
	for _, x := range h.Things {
		if x.Stopped > 0 && !x.Heavy {
			t.Folk = append(t.Folk, Folk{x.Work, row(x), x.Name, x.Stopped, x.Minutes})
		}
		if x.Kind == model.Music && x.Key != "" {
			t.Songs++
		}
	}
	return t
}

func row(x core.Thing) string {
	if x.Key == "" {
		return ""
	}
	return "t:" + x.Key
}

func plural(kind string) string {
	switch kind {
	case model.Movie:
		return "films"
	case model.Show:
		return "shows"
	case model.Music:
		return "artists"
	case model.Book:
		return "books"
	}
	return "things"
}

func (h *House) tide() Tide {
	s := Tide{Pools: []Pool{}}
	had := map[string]bool{}
	for _, r := range h.E.Lib().W.Roots {
		if !r.OK || r.Total <= 0 || had[r.Pool] {
			continue
		}
		had[r.Pool] = true
		s.Pools = append(s.Pools, Pool{h.E.Lib().PoolName(r.Pool), r.Free, r.Total})
		s.Used, s.Total, s.Known = s.Used+r.Total-r.Free, s.Total+r.Total, true
	}
	if s.Known {
		s.Level = int(100 * s.Used / s.Total)
	}
	return s
}

func (h *House) station(t *Town) {
	rows := map[string]core.Thing{}
	for _, x := range h.Here {
		rows["t:"+x.Key] = x
		if x.Added != nil && h.Now.Sub(*x.Added) < 4*24*time.Hour && h.Now.After(*x.Added) {
			t.Arrivals = append(t.Arrivals, Train{Row: row(x), Name: x.Name, Kind: x.Kind, Form: x.Form, Color: x.Color, At: x.Added, State: "arrived"})
		}
	}
	slices.SortFunc(t.Arrivals, func(a, b Train) int { return b.At.Compare(*a.At) })
	t.Arrivals = t.Arrivals[:min(len(t.Arrivals), 8)]
	for _, x := range h.E.Coming() {
		t.Arrivals = append([]Train{{Row: x.Row, Name: x.Name, State: x.State, Why: x.Why, At: x.Since}}, t.Arrivals...)
	}
	for _, p := range h.E.Proposals() {
		if p.State != "waiting" {
			continue
		}
		for _, r := range p.Rows() {
			if x, ok := rows[r]; ok {
				at := p.RunAt
				t.Departures = append(t.Departures, Train{Row: r, Name: x.Name, Kind: x.Kind, Form: x.Form, Color: x.Color, At: &at, State: "leaving", ID: p.ID})
			}
		}
	}
}

// Cat sleeps on one title a week, until somebody picks it up.
type Cat struct {
	Row   string `json:"row,omitempty"`
	Name  string `json:"name,omitempty"`
	Place string `json:"place"`
	Week  string `json:"week"`
	Held  bool   `json:"held,omitempty"`
}

var spots = []string{"cinema", "station", "books", "records", "post", "museum", "paper", "laundrette", "flat", "bench", "harbour", "fortune"}

func (h *House) cat() Cat {
	y, w := h.week()
	k := fmt.Sprintf("%d-%02d", y, w)
	var c Cat
	h.E.DB.Get("cat", "cat", &c)
	if c.Week == k && (c.Row == "" || slices.ContainsFunc(h.Here, func(x core.Thing) bool { return row(x) == c.Row })) {
		return c
	}
	r := Dice("cat", k)
	c = Cat{Place: spots[r.IntN(len(spots))], Week: k}
	if h.tide().Level >= 92 {
		c.Place = "flat" // it does not care for wet feet
	}
	if len(h.Here) > 0 {
		x := h.Here[r.IntN(len(h.Here))]
		c.Row, c.Name = row(x), x.Name
	}
	h.E.DB.Put("cat", "cat", c)
	return c
}

// PutCat puts the cat down somewhere else. It is asleep on nothing until next week.
func (h *House) PutCat(place string) error {
	if !slices.Contains(spots, place) {
		return fmt.Errorf("the cat does not want to go there")
	}
	c := h.cat()
	c.Row, c.Name, c.Place = "", "", place
	return h.E.DB.Put("cat", "cat", c)
}

// Flat is somebody's own room. Nothing in it ever moves by itself.
type Flat struct {
	ID    string           `json:"id"`
	Over  string           `json:"over"` // which building it is above
	Paint string           `json:"paint,omitempty"`
	Lamp  bool             `json:"lamp"`
	Stuff map[string]Stuff `json:"stuff"`
}

type Stuff struct {
	Kind  string  `json:"kind"` // cover, programme, paper, strip, washed, note, found
	Work  string  `json:"work,omitempty"`
	Row   string  `json:"row,omitempty"`
	Of    string  `json:"of,omitempty"` // of a cover: what it is on
	Name  string  `json:"name"`
	Text  string  `json:"text,omitempty"`
	Pic   string  `json:"pic,omitempty"` // of something washed
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
	Turn  float64 `json:"turn"`
	Big   float64 `json:"big"`
	Since string  `json:"since,omitempty"`
}

func (h *House) flat() Flat {
	f := Flat{ID: h.Login, Over: "cinema", Lamp: true}
	h.E.DB.Get("flat", h.Login, &f)
	if f.Stuff == nil {
		f.Stuff = map[string]Stuff{}
	}
	return f
}

var paint = func(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return s == ""
	}
	return strings.Trim(s[1:], "0123456789abcdefABCDEF") == ""
}

// Put leaves something in the flat, or moves it, or takes it out again when there is nothing.
func (h *House) Put(id string, x *Stuff) error {
	f := h.flat()
	if x == nil {
		delete(f.Stuff, id)
		return h.Save("flat", f)
	}
	if id == "" || len(id) > 40 || len(x.Name) > 300 || len(x.Text) > 4000 || len(x.Pic) > 120_000 {
		return fmt.Errorf("that does not fit through the door")
	}
	if x.Pic != "" && !strings.HasPrefix(x.Pic, "data:image/jpeg;base64,") {
		return fmt.Errorf("that is not a picture")
	}
	if _, had := f.Stuff[id]; !had && len(f.Stuff) >= 80 {
		return fmt.Errorf("the flat is full, and nobody tidies it but you")
	}
	x.X, x.Y = clamp(x.X, 0, 100), clamp(x.Y, 0, 100)
	x.Turn, x.Big = clamp(x.Turn, -180, 180), clamp(x.Big, .4, 3)
	f.Stuff[id] = *x
	return h.Save("flat", f)
}

func (h *House) Decorate(over, color string, lamp *bool) error {
	f := h.flat()
	if over != "" {
		if !slices.Contains([]string{"cinema", "station", "books", "records", "harbour"}, over) {
			return fmt.Errorf("there is no flat above that")
		}
		f.Over = over
	}
	if color != "" {
		if !paint(color) {
			return fmt.Errorf("that is not a paint")
		}
		f.Paint = color
	}
	if lamp != nil {
		f.Lamp = *lamp
	}
	return h.Save("flat", f)
}

func clamp(x, a, b float64) float64 {
	if math.IsNaN(x) {
		return a
	}
	return math.Max(a, math.Min(b, x))
}

// Letter waits for somebody, for a day, or for whoever puts something on next.
type Letter struct {
	ID    string     `json:"id"`
	From  string     `json:"from"`
	To    string     `json:"to"` // a sign-in, or empty for whoever is next
	Work  string     `json:"work,omitempty"`
	Row   string     `json:"row,omitempty"`
	Name  string     `json:"name,omitempty"` // of the title it lies in
	Text  string     `json:"text,omitempty"`
	Open  string     `json:"open,omitempty"` // the day it may be opened
	At    time.Time  `json:"at"`
	Got   string     `json:"got,omitempty"` // who it reached
	When  *time.Time `json:"when,omitempty"`
	Mine  bool       `json:"mine,omitempty"`
	Shut  bool       `json:"shut,omitempty"`
	Aside []string   `json:"aside,omitempty"` // who put it away
}

func (h *House) post() []Letter {
	ls, _ := store.All[Letter](h.E.DB, "letter")
	out := []Letter{}
	last := map[string]time.Time{}
	for _, x := range h.Things {
		if x.Last != nil {
			last[x.Work] = *x.Last
			last[row(x)] = *x.Last
		}
	}
	for _, l := range ls {
		mine := l.From == h.Login
		forMe := l.To == h.Login || l.To == "" && (l.Got == "" && !mine || l.Got == h.Login)
		if l.Open == "" && (l.Work != "" || l.Row != "") && l.Got == "" && forMe {
			at := last[l.Row]
			if at.IsZero() {
				at = last[l.Work]
			}
			if at.After(l.At) {
				l.Got, l.When = h.Login, &at
				h.E.DB.Put("letter", l.ID, l)
			} else {
				forMe = false
			}
		}
		if l.Open != "" && forMe {
			l.Shut = l.Open > h.day()
		}
		if !mine && !forMe || slices.Contains(l.Aside, h.Login) {
			continue
		}
		if l.Shut {
			l.Text = "" // sealed for the sender as well
		}
		if l.Aside = nil; mine {
			if l.To != h.Login {
				l.Got, l.When = "", nil // whether it was found is for the finder to tell
			}
			l.Mine = true
		}
		l.From, _, _ = strings.Cut(l.From, "|")
		l.To, _, _ = strings.Cut(l.To, "|")
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b Letter) int { return b.At.Compare(a.At) })
	return out
}

func (h *House) Send(l Letter, house map[string]string) error {
	l.Text = strings.TrimSpace(l.Text)
	if l.Text == "" || len(l.Text) > 4000 {
		return fmt.Errorf("a letter needs something in it, and has to fit in an envelope")
	}
	if l.To != "" && l.To != h.Login && house[l.To] == "" {
		return fmt.Errorf("there is nobody here by that name")
	}
	if l.Open != "" {
		if d, err := time.Parse("2006-01-02", l.Open); err != nil || !d.After(h.Now.AddDate(0, 0, -1)) || d.After(h.Now.AddDate(80, 0, 0)) {
			return fmt.Errorf("pick a day that is still to come")
		}
	}
	n := Letter{ID: core.NewID(), From: h.Login, To: l.To, Text: l.Text, Open: l.Open, At: h.Now.UTC()}
	if l.Row != "" || l.Work != "" {
		x := h.Find(l.Row, l.Work)
		if x == nil {
			return fmt.Errorf("that title is not here")
		}
		n.Row, n.Work, n.Name = row(*x), x.Work, x.Name
	} else if l.Open == "" {
		return fmt.Errorf("say which title it lies in, or until which day it is sealed")
	}
	return h.E.DB.Put("letter", n.ID, n)
}

// Aside puts a letter away for one person. The sender can take back what nobody has found yet.
func (h *House) Aside(id string) error {
	var l Letter
	if h.E.DB.Get("letter", id, &l) != nil || l.From != h.Login && l.To != h.Login && l.Got != h.Login {
		return fmt.Errorf("that letter is not here")
	}
	if l.From == h.Login && l.Got == "" {
		return h.E.DB.Del("letter", id)
	}
	l.Aside = model.Uniq(append(l.Aside, h.Login))
	return h.E.DB.Put("letter", id, l)
}

func (h *House) Find(row, work string) *core.Thing {
	for i, x := range h.Things {
		if row != "" && "t:"+x.Key == row || work != "" && x.Work == work {
			return &h.Things[i]
		}
	}
	return nil
}
