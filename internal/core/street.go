package core

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Pane is one lit window: an evening somebody spent with something, as one person may see it.
type Pane struct {
	ID      string     `json:"id"`
	Day     string     `json:"day"` // the evening it belongs to; past midnight still counts as the evening before
	Work    string     `json:"work"`
	Name    string     `json:"name"`
	Year    int        `json:"year,omitempty"`
	Kind    string     `json:"kind"`
	Color   string     `json:"color,omitempty"`
	Parts   []string   `json:"parts,omitempty"` // episodes or albums
	Start   *time.Time `json:"start,omitempty"`
	End     time.Time  `json:"end"`
	Percent *float64   `json:"percent,omitempty"`
	Left    int        `json:"left,omitempty"` // minutes that were still to go, when it was not finished
	Nth     int        `json:"nth,omitempty"`  // the how manyeth evening with it
	Before  string     `json:"before,omitempty"`
	With    []string   `json:"with,omitempty"` // others here who put on the same that evening, and share it
	By      string     `json:"by,omitempty"`   // whose, when it is not one's own
	Line    string     `json:"line,omitempty"`
	Private bool       `json:"private,omitempty"`
	Row     string     `json:"row,omitempty"` // still in the library
	Bytes   int64      `json:"bytes,omitempty"`
	Gone    *time.Time `json:"gone,omitempty"`
}

// Ahead is something on the drive whose evening has not come yet.
type Ahead struct {
	Row   string `json:"row"`
	Name  string `json:"name"`
	Year  int    `json:"year,omitempty"`
	Kind  string `json:"kind"`
	Color string `json:"color,omitempty"`
	Why   string `json:"why,omitempty"`
	code  string
	rank  float64
}

// String is a line of small lights between evenings that have something in common, and it ends in a dark window.
type String struct {
	ID    string `json:"id"`
	Name  string `json:"name"` // the sea
	With  string `json:"with,omitempty"`
	Panes []Pane `json:"panes"`
	Next  *Ahead `json:"next,omitempty"`
	score float64
}

type Street struct {
	Lit     bool       `json:"lit"` // this person has a light here
	Dare    *Dare      `json:"dare,omitempty"`
	Lost    *time.Time `json:"lost,omitempty"`
	Today   string     `json:"today"`
	Panes   []Pane     `json:"panes"`
	Playing []Ahead    `json:"playing"`
	Tonight []Ahead    `json:"tonight"`
	Ahead   []Ahead    `json:"ahead"`
	More    int        `json:"more"` // still to come, beyond those
	Pace    float64    `json:"pace"` // evenings a month
	Strings []String   `json:"strings"`
	Cards   []Card     `json:"cards"`
	Done    Room       `json:"done"`
	To      []string   `json:"to"`   // who may see these evenings
	From    []string   `json:"from"` // whose evenings are shown here
}

// Room is what has had its evening: nobody still needs it, and it does not come back.
type Room struct {
	Rows  []string `json:"rows"`
	Bytes int64    `json:"bytes"`
}

func evening(t time.Time, z *time.Location) string {
	return t.In(z).Add(-5 * time.Hour).Format("2006-01-02")
}

// Zone is a person's own time zone, or this machine's when it does not exist.
func Zone(name string) *time.Location {
	if z, err := time.LoadLocation(name); err == nil && name != "" {
		return z
	}
	return time.Local
}

func (e *Engine) Street(login string, z *time.Location) *Street {
	login = strings.ToLower(login)
	y, now, light := e.Eyes(login), e.Clock(), e.LightOf(login)
	l := e.Lib().See(y)
	s := &Street{Lit: len(light.Accts) > 0, Lost: light.Lost, Dare: e.Dared(login), Today: evening(now, z), Panes: []Pane{}, Playing: []Ahead{}, Tonight: []Ahead{}, Ahead: []Ahead{}, Strings: []String{}, Cards: e.CardsOf(login), To: light.To, From: []string{}, Done: Room{Rows: []string{}}}
	for _, x := range e.Lights() {
		if x.ID != login && len(x.Accts) > 0 && x.shows(login) {
			s.From = append(s.From, x.ID)
		}
	}
	rows, arts := map[string]*Row{}, e.arts()
	for _, r := range l.Rows("title") {
		rows[r.Key] = r
	}
	m := e.recall()
	s.Panes = m.panes(y, z, rows, l, arts)
	works := map[string]*Work{} // by title key
	for _, w := range m.works {
		if w.Key != "" {
			works[w.Key] = w
		}
	}
	m.Unlock()
	if !s.Lit {
		return s
	}
	mine := map[string][]Pane{}
	from := now.AddDate(0, 0, -90)
	recent := map[string]bool{}
	for _, p := range s.Panes {
		if p.By == "" {
			mine[p.Work] = append(mine[p.Work], p)
			if p.End.After(from) {
				recent[p.Day] = true
			}
		}
	}
	s.Pace = math.Max(3, float64(len(recent))/3)
	fresh := e.ahead(l, y, rows, works, mine, arts, now)
	s.Strings = e.strings(login, l, s, works, fresh, now)
	s.Tonight = e.tonight(login, l, y, s, rows, works, mine, fresh, arts, now, z)
	most := min(len(fresh), 260)
	s.Ahead, s.More = fresh[:most], len(fresh)-most
	s.Done = done(rows, l, y)
	for conn, ss := range l.W.Streams {
		for _, x := range ss {
			if y.Own[conn+"|"+x.UserID] {
				for _, t := range l.Ts {
					for _, i := range t.Items {
						if i.Conn == conn && i.ID == x.ItemID {
							s.Playing = append(s.Playing, Ahead{Row: "t:" + t.Key, Name: t.Name, Year: t.Year, Kind: t.Kind, Color: arts[artID(t.Key)]})
						}
					}
				}
			}
		}
	}
	return s
}

func (m *memory) panes(y Eyes, z *time.Location, rows map[string]*Row, l *Library, arts map[string]string) []Pane {
	type at struct{ who, work, day string }
	got, units := map[at]*Pane{}, map[at][]*Night{}
	for _, n := range m.nights {
		w := m.works[n.Work]
		if n.Gone || w == nil || !y.sees(n.Acct, w.Key) || n.Private && !y.Own[n.Acct] {
			continue
		}
		who := y.See[n.Acct]
		if y.Own[n.Acct] {
			who = ""
		}
		k := at{who, n.Work, evening(n.End, z)}
		if n.Start != nil {
			k.day = evening(*n.Start, z)
		}
		units[k] = append(units[k], n)
	}
	for k, ns := range units {
		slices.SortFunc(ns, func(a, b *Night) int { return a.End.Compare(b.End) })
		w, last := m.works[k.work], ns[len(ns)-1]
		p := &Pane{ID: last.ID, Day: k.day, Work: w.ID, Name: w.Name, Year: w.Year, Kind: w.Kind, By: k.who, Start: ns[0].Start, End: last.End, Percent: last.Percent, Gone: w.Left}
		p.Color = arts[w.Art]
		for _, n := range ns {
			if n.Unit != "" && !slices.Contains(p.Parts, n.Unit) {
				p.Parts = append(p.Parts, n.Unit)
			}
			if n.Line != "" {
				p.Line, p.ID = n.Line, n.ID
			}
			p.Private = p.Private || n.Private
		}
		if last.Percent != nil && *last.Percent < 85 && last.Runtime > 0 {
			p.Left = max(1, int(math.Round(last.Runtime*(100-*last.Percent)/6000)))
		}
		if r := rows["t:"+w.Key]; w.Key != "" && r != nil && r.Size > 0 {
			p.Row, p.Bytes, p.Gone = r.Key, r.Size, nil
		}
		got[k] = p
	}
	out := make([]Pane, 0, len(got))
	days := map[string][]*Pane{}
	for _, p := range got {
		days[p.By+"|"+p.Work] = append(days[p.By+"|"+p.Work], p)
	}
	for _, ps := range days {
		slices.SortFunc(ps, func(a, b *Pane) int { return strings.Compare(a.Day, b.Day) })
		for i, p := range ps {
			if p.Nth = i + 1; i > 0 {
				p.Before = ps[i-1].Day
			}
		}
	}
	for k, p := range got {
		for o := range got {
			if o.work == k.work && o.day == k.day && o.who != k.who {
				p.With = append(p.With, o.who)
			}
		}
		slices.Sort(p.With)
	}
	for _, p := range got {
		out = append(out, *p)
	}
	slices.SortFunc(out, func(a, b Pane) int {
		if c := strings.Compare(a.Day, b.Day); c != 0 {
			return c
		}
		return a.End.Compare(b.End)
	})
	return out
}

func (y Eyes) own(v *Viewer) bool {
	return slices.ContainsFunc(v.accts, func(a string) bool { return y.Own[a] })
}

// ahead is everything on the drive this person has not put on yet, in an order that stays the same for a while.
func (e *Engine) ahead(l *Library, y Eyes, rows map[string]*Row, works map[string]*Work, mine map[string][]Pane, arts map[string]string, now time.Time) []Ahead {
	out := []Ahead{}
	for _, t := range l.Ts {
		r := rows["t:"+t.Key]
		if t.Priv || r == nil || r.Size == 0 || len(t.Items) == 0 || t.Kind == model.Other {
			continue
		}
		if w := works[t.Key]; w != nil && len(mine[w.ID]) > 0 {
			continue
		}
		seen := false
		for _, v := range r.full {
			seen = seen || y.own(&v) && v.some == Yes
		}
		if seen {
			continue
		}
		a := Ahead{Row: r.Key, Name: t.Name, Year: t.Year, Kind: t.Kind, Color: arts[artID(t.Key)]}
		a.rank = seed("ahead", t.Key, now.Format("2006-01")).Float64()
		if r.Added != nil && now.Sub(*r.Added) < 60*24*time.Hour { // what came in lately is usually wanted soon
			a.rank /= 3
		}
		out = append(out, a)
	}
	slices.SortFunc(out, func(a, b Ahead) int {
		if a.rank < b.rank {
			return -1
		}
		return 1
	})
	return out
}

func done(rows map[string]*Row, l *Library, y Eyes) Room {
	out := Room{Rows: []string{}}
	for _, k := range sortedKeys(rows) {
		r := rows[k]
		if r.Ready == nil || !*r.Ready || len(r.Viewers) == 0 || r.Size == 0 {
			continue
		}
		over := true // for everyone these eyes may see; what others still need is already a reason to stay
		for _, v := range r.Viewers {
			over = over && v.Watched != nil && *v.Watched
		}
		if t := r.s.T; over && t != nil && len(l.W.Back[t.Key]) == 0 {
			out.Rows, out.Bytes = append(out.Rows, k), out.Bytes+r.Size
		}
	}
	return out
}

func span(d time.Duration) string {
	switch n := int(d.Hours() / 24); {
	case n >= 700:
		return fmt.Sprintf("%d years", int(math.Round(float64(n)/365)))
	case n >= 60:
		return fmt.Sprintf("%d months", n/30)
	default:
		return fmt.Sprintf("%d days", n)
	}
}

// tonight looks for reasons, not for scores: every suggestion says why it is there, and the reason is this house's own.
func (e *Engine) tonight(login string, l *Library, y Eyes, s *Street, rows map[string]*Row, works map[string]*Work, mine map[string][]Pane, fresh []Ahead, arts map[string]string, now time.Time, z *time.Location) []Ahead {
	var out []Ahead
	today, _ := time.Parse("2006-01-02", s.Today)
	put := func(t *T, code string, rank float64, why string) {
		out = append(out, Ahead{Row: "t:" + t.Key, Name: t.Name, Year: t.Year, Kind: t.Kind, Color: arts[artID(t.Key)], Why: why, code: code, rank: rank + seed(code, t.Key, s.Today).Float64()})
	}
	for _, t := range l.Ts {
		r, w := rows["t:"+t.Key], works[t.Key]
		if t.Priv || r == nil || r.Size == 0 || w == nil {
			continue
		}
		ps := mine[w.ID]
		if len(ps) == 0 {
			continue
		}
		last := ps[len(ps)-1]
		ago := now.Sub(last.End)
		if last.Day == s.Today {
			continue
		}
		if last.Left > 0 && t.Kind != model.Show && ago < 120*24*time.Hour {
			put(t, "left", 9, fmt.Sprintf("You left with %s to go on %s.", many(last.Left, "minute"), day(last.End, now, z)))
			continue
		}
		if t.Kind == model.Show && ago < 60*24*time.Hour {
			if u := e.nextPart(t, y); u != "" {
				put(t, "next", 8, "Next is "+u+". The last one was "+day(last.End, now, z)+".")
			}
			continue
		}
		var ns []*Night
		for i := range ps {
			ns = append(ns, &Night{End: ps[i].End, Percent: ps[i].Percent})
		}
		if how := comes(ns, now); strings.HasPrefix(how, "every ") && ago > 90*24*time.Hour {
			d := today.YearDay() - last.End.YearDay()
			if d = max(d, -d); min(d, 365-d) <= 24 {
				put(t, "ritual", 10, "You put this on "+how+".")
				continue
			}
		}
		for _, p := range ps {
			d, _ := time.Parse("2006-01-02", p.Day)
			if n := today.Year() - d.Year(); n > 0 && p.done() {
				off := today.Sub(d.AddDate(n, 0, 0)).Hours() / 24
				if off == 0 {
					put(t, "anniversary", 7, strings.ToUpper(years(n)[:1])+years(n)[1:]+" ago tonight.")
					break
				}
			}
		}
	}
	for _, x := range s.Strings {
		if x.Next != nil {
			if t := l.byKey[x.Next.Row[2:]]; t != nil {
				who := "You keep"
				if x.With != "" {
					who = "You and " + capital(x.With) + " keep"
				}
				put(t, "string", 6, who+" finding "+x.Name+". This one you have not seen.")
			}
		}
	}
	leaving := map[string]time.Time{}
	for _, p := range e.Proposals() {
		if p.State == "waiting" && p.Auto {
			for _, k := range p.Picks {
				for _, r := range k.Rows {
					leaving[r] = p.RunAt
				}
			}
		}
	}
	accts := map[string]bool{}
	for _, p := range l.people {
		if slices.ContainsFunc(p.Accounts, func(a string) bool { return y.Own[a] }) {
			for _, a := range p.Accounts {
				accts[a] = true
			}
		}
	}
	for _, a := range fresh {
		t := l.byKey[a.Row[2:]]
		if at, ok := leaving[a.Row]; ok {
			put(t, "leaves", 8, "Last chance: it leaves "+at.In(z).Format("on 2 January")+".")
			continue
		}
		asked := false
		for _, q := range t.Reqs {
			if accts[q.Conn+"|"+q.User] && q.At != nil && q.Status == "available" {
				put(t, "asked", 6, "You asked for this in "+q.At.In(z).Format("January")+".")
				asked = true
				break
			}
		}
		if r := rows[a.Row]; !asked && r.Added != nil && now.Sub(*r.Added) > 200*24*time.Hour {
			put(t, "waited", 3, "It has waited "+span(now.Sub(*r.Added))+" for its evening.")
		} else if !asked && r.Added != nil && now.Sub(*r.Added) < 21*24*time.Hour {
			put(t, "new", 5, "It came "+day(*r.Added, now, z)+".")
		}
	}
	slices.SortFunc(out, func(a, b Ahead) int {
		if a.rank > b.rank {
			return -1
		}
		return 1
	})
	picked, n, have := []Ahead{}, map[string]int{}, map[string]bool{}
	for round := 1; round <= 4; round++ { // a mix of reasons, rather than three of the same
		for _, a := range out {
			if !have[a.Row] && n[a.code] < round && len(picked) < 12 {
				n[a.code]++
				have[a.Row] = true
				picked = append(picked, a)
			}
		}
	}
	return picked
}

func (p *Pane) done() bool { return p.Left == 0 }

func many(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprint(n, " ", one, "s")
}

func years(n int) string {
	if n == 1 {
		return "a year"
	}
	return fmt.Sprint(n, " years")
}

func capital(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func day(t, now time.Time, z *time.Location) string {
	a, _ := time.Parse("2006-01-02", evening(t, z))
	b, _ := time.Parse("2006-01-02", evening(now, z))
	switch n := int(b.Sub(a).Hours() / 24); {
	case n <= 0:
		return "today"
	case n == 1:
		return "yesterday"
	case n < 7:
		return a.Format("Monday")
	case a.Year() == b.Year():
		return a.Format("2 January")
	}
	return a.Format("2 January 2006")
}

// nextPart is the first episode after the last one this person played, if it is here.
func (e *Engine) nextPart(t *T, y Eyes) string {
	last := ""
	for _, i := range t.Items {
		for u, w := range i.Watch {
			if y.Own[i.Conn+"|"+u] && w.Played != nil && *w.Played {
				last = max(last, i.UnitKey)
			}
		}
	}
	next := ""
	for _, u := range t.Units {
		if u.Key > last && last != "" && len(u.Objs) > 0 && (next == "" || u.Key < next) {
			next = u.Key
		}
	}
	var a, b int
	if n, _ := fmt.Sscanf(next, "S%dE%d", &a, &b); n == 2 {
		return fmt.Sprintf("season %d, episode %d", a, b)
	}
	return ""
}

// strings looks for what evenings have in common. It only ever looks at evenings these eyes may see, so that not
// even the existence of a string says anything about an evening somebody keeps to themselves.
func (e *Engine) strings(login string, l *Library, s *Street, works map[string]*Work, fresh []Ahead, now time.Time) []String {
	down := e.down(login)
	per, all := map[string]int{}, 0
	about := map[string][]string{} // work -> motifs
	for _, t := range l.Ts {
		if t.Priv {
			continue
		}
		all++
		for _, k := range t.about() {
			per[k]++
		}
	}
	m := e.recall()
	for _, w := range m.works {
		about[w.ID] = w.Motifs
	}
	m.Unlock()
	by := map[string]map[string][]Pane{} // motif -> work -> evenings
	for _, p := range s.Panes {
		for _, k := range about[p.Work] {
			if k == motif.Heavy || down[k] {
				continue
			}
			if by[k] == nil {
				by[k] = map[string][]Pane{}
			}
			by[k][p.Work] = append(by[k][p.Work], p)
		}
	}
	var out []String
	for _, k := range sortedKeys(by) {
		ws := by[k]
		if n := per[k]; n > 12 && float64(n) > .12*float64(all) { // so common here that it says nothing
			continue
		}
		people, kinds := map[string]bool{}, map[string]bool{}
		var ps []Pane
		for _, id := range sortedKeys(ws) {
			x := ws[id]
			var mine, other *Pane // one evening for each person with each thing
			for i := range x {
				if x[i].By == "" && mine == nil {
					mine = &x[i]
				} else if x[i].By != "" && other == nil {
					other = &x[i]
				}
			}
			if mine != nil {
				ps = append(ps, *mine)
			} else {
				ps = append(ps, *other)
			}
			people[ps[len(ps)-1].By], kinds[ps[len(ps)-1].Kind] = true, true
		}
		if !people[""] || len(ps) < 3 && len(people) < 2 {
			continue
		}
		slices.SortFunc(ps, func(a, b Pane) int { return a.End.Compare(b.End) })
		x := String{ID: k, Name: motif.Name(k)}
		apart := ps[len(ps)-1].End.Sub(ps[0].End).Hours() / 24
		if apart < 45 {
			continue // that is a run of the same thing, and they know
		}
		for _, w := range sortedKeys(people) {
			if w != "" && x.With == "" {
				x.With = w
			}
		}
		x.Panes = spread(ps, x.With, 5)
		for _, a := range fresh {
			t := l.byKey[a.Row[2:]]
			if t == nil || !slices.Contains(t.about(), k) {
				continue
			}
			if w := works[t.Key]; w != nil && len(ws[w.ID]) > 0 { // the other one has seen it
				continue
			}
			x.Next = &a
			break
		}
		x.score = math.Log(float64(all+2)/float64(per[k]+1)) * (1 + math.Min(apart/365, 4)/2)
		if x.With != "" {
			x.score *= 1.7
		}
		if len(kinds) > 1 {
			x.score *= 1.4
		}
		if x.Next != nil {
			x.score *= 1.5
		}
		year, week := now.ISOWeek()
		x.score *= .6 + .8*seed(login, k, year, week).Float64() // others come round in another week
		out = append(out, x)
	}
	slices.SortFunc(out, func(a, b String) int {
		if a.score > b.score {
			return -1
		}
		return 1
	})
	return append([]String{}, out[:min(len(out), 3)]...)
}

// spread keeps the first and the last, somebody else's if there is one, and what lies furthest between.
func spread(ps []Pane, with string, n int) []Pane {
	for len(ps) > n {
		drop, least := 1, math.Inf(1)
		others := 0
		for _, p := range ps {
			if p.By != "" {
				others++
			}
		}
		for i := 1; i < len(ps)-1; i++ {
			gap := ps[i+1].End.Sub(ps[i-1].End).Hours()
			if (ps[i].By != "") == (others <= 2 && with != "") {
				gap *= 100
			}
			if gap < least {
				drop, least = i, gap
			}
		}
		ps = append(ps[:drop:drop], ps[drop+1:]...)
	}
	return ps
}

type taken struct {
	ID  string          `json:"id"`
	Out map[string]bool `json:"out"`
}

func (e *Engine) down(login string) map[string]bool {
	var x taken
	e.DB.Get("down", login, &x)
	return x.Out
}

// TakeDown removes a string from one person's street for good. Nobody is told, and nobody is asked why.
func (e *Engine) TakeDown(login, id string) error {
	x := taken{ID: strings.ToLower(login), Out: map[string]bool{}}
	e.DB.Get("down", x.ID, &x)
	if motif.Name(id) == "" {
		return errors.New("there is no such string")
	}
	x.Out[id] = true
	return e.DB.Put("down", x.ID, x)
}

// Card is a string somebody handed to somebody else. It holds copies of the evenings its sender chose to show, and
// nothing about the one who gets it. Nothing answers for them, and the sender is not told when it is read.
type Card struct {
	ID    string    `json:"id"`
	From  string    `json:"from"`
	To    string    `json:"to"`
	Name  string    `json:"name,omitempty"` // the sea
	Line  string    `json:"line"`
	Panes []Pane    `json:"panes"`
	At    time.Time `json:"at"`
	Said  []Said    `json:"said,omitempty"`
	Away  []string  `json:"away,omitempty"` // who has put it away
}

type Said struct {
	By   string    `json:"by"`
	Line string    `json:"line"`
	At   time.Time `json:"at"`
}

func (e *Engine) CardsOf(login string) []Card {
	cs, _ := store.All[Card](e.DB, "card")
	out := []Card{}
	for _, c := range cs {
		if (c.From == login || c.To == login) && !slices.Contains(c.Away, login) {
			c.Away = nil
			out = append(out, c)
		}
	}
	slices.SortFunc(out, func(a, b Card) int { return b.At.Compare(a.At) })
	return out
}

const lineMax = 400

// Send hands over a card with some of the sender's own evenings. Somebody else's evening can never go along.
func (e *Engine) Send(login, to, name, line string, ids []string, z *time.Location) (*Card, error) {
	login, to = strings.ToLower(login), strings.ToLower(to)
	line = strings.TrimSpace(line)
	if line == "" || len(line) > lineMax || len(name) > 80 || to == login {
		return nil, errors.New("write one line to go with it, and choose who it is for")
	}
	c := Card{ID: NewID(), From: login, To: to, Name: name, Line: line, At: e.Clock()}
	for _, p := range e.Street(login, z).Panes {
		if p.By == "" && slices.Contains(ids, p.ID) {
			c.Panes = append(c.Panes, Pane{ID: p.ID, Day: p.Day, Work: p.Work, Name: p.Name, Year: p.Year, Kind: p.Kind, Color: p.Color, End: p.End, Line: p.Line})
		}
	}
	if len(c.Panes) == 0 || len(c.Panes) > 5 {
		return nil, errors.New("choose one to five of your own evenings to send")
	}
	e.Ver.Add(1)
	return &c, e.DB.Put("card", c.ID, c)
}

// Card answers one, or puts it away.
func (e *Engine) Card(login, id, line string, away bool) error {
	login = strings.ToLower(login)
	var c Card
	if e.DB.Get("card", id, &c) != nil || c.From != login && c.To != login {
		return errors.New("that card is not here")
	}
	defer e.Ver.Add(1)
	if away {
		if c.Away = model.Uniq(append(c.Away, login)); len(c.Away) > 1 {
			return e.DB.Del("card", id)
		}
		return e.DB.Put("card", id, c)
	}
	if line = strings.TrimSpace(line); line == "" || len(line) > lineMax || len(c.Said) >= 50 {
		return errors.New("write something first")
	}
	c.Said, c.Away = append(c.Said, Said{login, line, e.Clock()}), nil
	return e.DB.Put("card", id, c)
}

// WorkArt is the saved cover of something remembered, for whoever may see an evening with it or was sent one.
func (e *Engine) WorkArt(login, work string) string {
	y, ok := e.Eyes(login), false
	m := e.recall()
	w := m.works[work]
	if w != nil {
		for _, n := range m.nights {
			if n.Work == work && y.sees(n.Acct, w.Key) && (!n.Private || y.Own[n.Acct]) {
				ok = true
				break
			}
		}
	}
	m.Unlock()
	if w == nil {
		return ""
	}
	if !ok {
		for _, c := range e.CardsOf(strings.ToLower(login)) {
			ok = ok || slices.ContainsFunc(c.Panes, func(p Pane) bool { return p.Work == work })
		}
	}
	if !ok || w.Art == "" {
		return ""
	}
	return e.artFile(w.Art)
}

// Evening changes something about one evening of somebody's own: the line they wrote, whether others may see it, or
// that it was ever here. A pane may stand for several episodes, and all of them go along.
func (e *Engine) Evening(login, id string, line *string, private *bool, out bool) error {
	m := e.recall()
	n := m.nights[id]
	var same []string
	if n != nil {
		for _, x := range m.nights {
			if x.Acct == n.Acct && x.Work == n.Work && !x.Gone && x.End.Sub(n.End).Abs() < oneSitting {
				same = append(same, x.ID)
			}
		}
	}
	m.Unlock()
	if len(same) == 0 {
		same = []string{id}
	}
	for _, k := range same {
		if err := e.Night(login, k, func(x *Night) {
			if line != nil {
				if x.Line = ""; k == id {
					x.Line = strings.TrimSpace(*line)
				}
			}
			if private != nil {
				x.Private = *private
			}
			x.Gone = x.Gone || out
		}); err != nil {
			return err
		}
	}
	e.Ver.Add(1)
	return nil
}
