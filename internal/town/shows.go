package town

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Festival runs from Friday to Sunday whether anybody comes or not.
type Festival struct {
	ID    string   `json:"id"`
	Theme string   `json:"theme"`
	Name  string   `json:"name"`
	Nth   int      `json:"nth"`
	Say   string   `json:"say"`
	From  string   `json:"from"`
	To    string   `json:"to"`
	Films []Poster `json:"films"`
	Slip  []Poster `json:"slip,omitempty"` // arrived after the programmes had been printed
	Open  bool     `json:"open"`
	Went  []string `json:"went,omitempty"` // which of them the reader put on
}

type Poster struct {
	Row   string `json:"row,omitempty"`
	Work  string `json:"work,omitempty"`
	Name  string `json:"name"`
	Year  int    `json:"year,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Form  string `json:"form,omitempty"` // of a book: audiobook or comic
	Color string `json:"color,omitempty"`
	Note  string `json:"note,omitempty"`
}

func poster(x core.Thing) Poster {
	return Poster{Row: row(x), Work: x.Work, Name: x.Name, Year: x.Year, Kind: x.Kind, Form: x.Form, Color: x.Color}
}

type theme struct {
	key, name, say string
	films          []core.Thing
}

var word = regexp.MustCompile(`[\p{L}\p{N}']+`)

// themes are all the festivals this house could hold. Some of them are dreadful.
func (h *House) themes() (out []theme) {
	by := map[string]*theme{}
	add := func(x core.Thing, key, name, say string) {
		if by[key] == nil {
			by[key] = &theme{key: key, name: name, say: say}
		}
		by[key].films = append(by[key].films, x)
	}
	small := map[string]bool{"the": true, "and": true, "for": true, "with": true, "from": true, "into": true, "part": true, "that": true, "this": true}
	for _, x := range h.Here {
		if x.Heavy || x.Kind != model.Movie && x.Kind != model.Show {
			continue
		}
		for _, m := range x.Motifs {
			n := motif.Name(m)
			add(x, "motif:"+m, "Festival of "+upper(strings.TrimPrefix(n, "the ")), "Every film has "+n+" in it somewhere.")
		}
		if x.Kind == model.Movie && x.Minutes > 0 {
			add(x, fmt.Sprint("long:", x.Minutes), fmt.Sprintf("Films Exactly %d Minutes Long", x.Minutes), "The organisers have checked. There will be no variety in this respect.")
		}
		ws := word.FindAllString(x.Name, -1)
		had := map[string]bool{}
		for i, w := range ws {
			k := strings.ToLower(w)
			if len(k) > 3 && !small[k] && !had[k] {
				had[k] = true
				add(x, "word:"+k, "The “"+upper(k)+"” Weekend", "The films have nothing in common but one word.")
			}
			if i == 0 && len(ws) > 1 && len(k) > 3 && !small[k] {
				add(x, "first:"+k, "Everything That Begins With “"+upper(k)+"”", "Alphabetisation is a form of curation.")
			}
		}
		if len(ws) == 1 {
			add(x, "one", "Festival of the Single Word", "Titles that knew when to stop.")
		}
		if n := utf8.RuneCountInString(x.Name); n >= 26 {
			add(x, "long", "Festival of Titles That Would Not Fit", "The marquee is not up to this. Neither is the programme.")
		}
		if strings.Contains(x.Name, "?") {
			add(x, "ask", "Festival of Unanswered Questions", "Answers may be provided on screen.")
		}
		if strings.ContainsFunc(x.Name, unicode.IsDigit) {
			add(x, "digit", "Numerals: A Celebration", "Every title contains at least one digit.")
		}
		if x.Year > 0 && x.Kind == model.Movie {
			add(x, fmt.Sprint("year:", x.Year), fmt.Sprintf("%d, As It Never Was", x.Year), fmt.Sprintf("Everything here from %d, which was a year.", x.Year))
		}
	}
	for _, k := range keys(by) {
		if t := by[k]; len(t.films) >= 3 {
			slices.SortStableFunc(t.films, func(a, b core.Thing) int { return a.Year - b.Year })
			out = append(out, *t)
		}
	}
	return out
}

func keys[V any](m map[string]V) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

var lesser = map[string]bool{"in": true, "of": true, "the": true, "and": true, "a": true, "with": true, "to": true, "their": true, "its": true, "it": true, "who": true, "one": true, "each": true}

func upper(s string) string {
	ws := strings.Fields(s)
	for i, w := range ws {
		if i == 0 || !lesser[w] {
			r, n := utf8.DecodeRuneInString(w)
			ws[i] = string(unicode.ToUpper(r)) + w[n:]
		}
	}
	return strings.Join(ws, " ")
}

const day = "2006-01-02"

// festivals keeps the programme of each weekend, and opens the next.
func (h *House) festivals() (*Festival, []Festival) {
	all, _ := store.All[Festival](h.E.DB, "festival")
	slices.SortFunc(all, func(a, b Festival) int { return strings.Compare(b.From, a.From) })
	now := h.Now.Add(-5 * time.Hour)
	fri := now.AddDate(0, 0, -((int(now.Weekday())+6)%7)).AddDate(0, 0, 4) // the Friday of this week
	from, to := fri.Format(day), fri.AddDate(0, 0, 2).Format(day)
	var cur *Festival
	for i := range all {
		if all[i].From == from {
			cur = &all[i]
		}
	}
	ts := h.themes()
	if cur == nil && len(ts) > 0 {
		r := Dice("festival", from)
		late := map[string]bool{}
		for _, f := range all[:min(len(all), 12)] {
			late[f.Theme] = true
		}
		var fresh []theme
		for _, t := range ts {
			if !late[t.key] {
				fresh = append(fresh, t)
			}
		}
		if len(fresh) == 0 {
			fresh = ts
		}
		// first the sort of festival, then which one, or the hundred possible years would crowd out the fog
		sorts := map[string][]theme{}
		for _, t := range fresh {
			s, _, _ := strings.Cut(t.key, ":")
			sorts[s] = append(sorts[s], t)
			if s == "motif" {
				sorts[s+"2"], sorts[s+"3"] = sorts[s], sorts[s]
			}
		}
		ks := keys(sorts)
		s := sorts[ks[r.IntN(len(ks))]]
		t := s[r.IntN(len(s))]
		cur = &Festival{ID: from, Theme: t.key, Name: t.name, Say: t.say, From: from, To: to, Nth: 1}
		for _, f := range all {
			if f.Theme == t.key {
				cur.Nth++
			}
		}
		for _, x := range t.films[:min(len(t.films), 9)] {
			cur.Films = append(cur.Films, poster(x))
		}
		h.E.DB.Put("festival", cur.ID, cur)
	}
	if cur != nil {
		cur.Open = cur.From <= h.day() && h.day() <= cur.To
		for _, t := range ts { // a train may have brought one more
			if t.key == cur.Theme && len(cur.Films) < 9 {
				for _, x := range t.films {
					if !slices.ContainsFunc(cur.Films, func(p Poster) bool { return p.Name == x.Name && p.Year == x.Year }) && len(cur.Slip) < 3 {
						cur.Slip = append(cur.Slip, poster(x))
					}
				}
			}
		}
	}
	over := []Festival{}
	for i := range all {
		if f := all[i]; f.To < h.day() {
			f.Went = h.went(&f)
			over = append(over, f)
		}
	}
	if cur != nil {
		cur.Went = h.went(cur)
	}
	return cur, over[:min(len(over), 24)]
}

func (h *House) went(f *Festival) (out []string) {
	for _, p := range f.Films {
		if x := h.Find(p.Row, p.Work); x != nil && x.Last != nil {
			if d := x.Last.In(h.Zone).Add(-5 * time.Hour).Format(day); d >= f.From && d <= f.To {
				out = append(out, x.Name)
			}
		}
	}
	return out
}

func ordinal(n int) string {
	if n <= 10 {
		return []string{"", "First", "Second", "Third", "Fourth", "Fifth", "Sixth", "Seventh", "Eighth", "Ninth", "Tenth"}[n]
	}
	end := "th"
	if n%100 < 11 || n%100 > 13 {
		end = map[int]string{1: "st", 2: "nd", 3: "rd"}[n%10] + map[bool]string{true: "th"}[n%10 == 0 || n%10 > 3]
	}
	return fmt.Sprint(n, end)
}

// Room is one exhibition in the Municipal Museum of Extremely Specific Things.
type Room struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Label string   `json:"label"`
	Items []Poster `json:"items"`
	Big   bool     `json:"big,omitempty"` // a very large room for one thing
}

func (h *House) museum() []Room {
	var rooms []Room
	add := func(id, name, label string, least int, xs []core.Thing, note func(core.Thing) string) {
		if len(xs) < least {
			return
		}
		r := Room{ID: id, Name: name, Label: label, Items: []Poster{}}
		for _, x := range xs[:min(len(xs), 12)] {
			p := poster(x)
			if note != nil {
				p.Note = note(x)
			}
			r.Items = append(r.Items, p)
		}
		rooms = append(rooms, r)
	}
	pick := func(from []core.Thing, ok func(core.Thing) bool) (out []core.Thing) {
		for _, x := range from {
			if ok(x) {
				out = append(out, x)
			}
		}
		return out
	}
	none := func(core.Thing) string { return "" }
	add("ask", "Titles That Are Questions", "None has been answered by the museum.", 2, pick(h.Here, func(x core.Thing) bool { return strings.Contains(x.Name, "?") }), none)
	same := map[string][]core.Thing{}
	for _, x := range h.Here {
		same[strings.ToLower(x.Name)] = append(same[strings.ToLower(x.Name)], x)
	}
	var twins []core.Thing
	for _, k := range keys(same) {
		if len(same[k]) > 1 {
			twins = append(twins, same[k]...)
		}
	}
	add("same", "Different Things With Precisely the Same Name", "Visitors are asked to say which one they mean.", 2, twins, func(x core.Thing) string { return one(x) })
	add("pal", "Titles That Read the Same Backwards", "Please leave by the entrance.", 1, pick(h.Here, func(x core.Thing) bool { return palindrome(x.Name) }), none)
	add("copies", "The Wing of Second Copies", "Objects of which this house owns more than one, for reasons not recorded.", 2, pick(h.Here, func(x core.Thing) bool { return x.Copies > 1 }), func(x core.Thing) string { return fmt.Sprintf("%d copies", x.Copies) })
	add("tomato", "Food in Titles", "Do not feed the exhibits.", 2, pick(h.Here, func(x core.Thing) bool { return eats.MatchString(x.Name) }), none)
	add("time", "Titles That Mention a Time of Day", "Arranged by the museum clock, which is slow.", 3, pick(h.Here, func(x core.Thing) bool { return hours.MatchString(x.Name) }), none)
	add("body", "Parts of the Body", "On loan.", 2, pick(h.Here, func(x core.Thing) bool { return limbs.MatchString(x.Name) }), none)
	add("jobs", "People Known Only by Their Profession", "The museum does not know if they enjoy it.", 3, pick(h.Here, func(x core.Thing) bool { return jobs.MatchString(x.Name) }), none)
	add("old", "The Three Oldest Things in Town", "Still working.", 3, oldest(h.Here), func(x core.Thing) string { return fmt.Sprintf("From %d", x.Year) })
	y, w := h.week()
	r := Dice("museum", y, w)
	r.Shuffle(len(rooms), func(i, j int) { rooms[i], rooms[j] = rooms[j], rooms[i] })
	rooms = rooms[:min(len(rooms), 3)]
	if len(h.Here) > 0 { // these two never close
		big := slices.MaxFunc(h.Here, func(a, b core.Thing) int { return int((a.Size - b.Size) >> 20) })
		rooms = append(rooms, Room{ID: "big", Name: "The Single Largest Object in the House", Label: "Exhibited alone, in a very large room.", Items: []Poster{poster(big)}, Big: true})
		rooms[len(rooms)-1].Items[0].Note = Size(big.Size)
	}
	left := pick(h.Things, func(x core.Thing) bool { return x.Stopped > 0 && !x.Heavy })
	slices.SortStableFunc(left, func(a, b core.Thing) int { return a.Last.Compare(or(b.Last)) })
	add("left", "Unfinished, With the Exact Minute", "Condition: excellent up to the point shown.", 1, left, func(x core.Thing) string {
		if x.Minutes > 0 {
			return fmt.Sprintf("Stopped at minute %d of %d", x.Stopped, x.Minutes)
		}
		return fmt.Sprintf("Stopped at minute %d", x.Stopped)
	})
	return rooms
}

func or(t *time.Time) time.Time {
	if t == nil {
		return time.Time{}
	}
	return *t
}

func one(x core.Thing) string {
	s := map[string]string{model.Movie: "A film", model.Show: "A show", model.Music: "Music", model.Book: "A book", model.Audiobook: "Read aloud", model.Comic: "A comic"}[cmp.Or(x.Form, x.Kind)]
	if x.Year > 0 {
		s += fmt.Sprintf(", %d", x.Year)
	}
	return s
}

var (
	eats  = regexp.MustCompile(`(?i)\b(tomato\w*|bread|baker\w*|honey|cake|pie|apples?|oranges?|lemons?|chocolate|cheese|eggs?|butter|coffee|tea|wine|sugar|salt|soup|noodles?|rice|peach\w*|cherry|cherries|banana|pudding|breakfast|lunch|dinner|supper|marmalade|onions?|garlic|pickles?|bacon|chicken|beans?)\b`)
	hours = regexp.MustCompile(`(?i)\b(dawn|sunrise|morning|noon|afternoon|matinee|dusk|sunset|evening|night|midnight|twilight|sundown|hour|o'clock|tonight)\b`)
	limbs = regexp.MustCompile(`(?i)\b(hands?|eyes?|head|hearts?|feet|foot|face|teeth|tooth|skin|bones?|blood|brains?|fingers?|knees?|shoulders?|ears?|nose|mouth|tongue|legs?|arms?|spine|hair)\b`)
	jobs  = regexp.MustCompile(`(?i)^(?:the )?(\w+ )?(\w+(?:keeper|maker|blower|man|smith|wright)|gardener|forger|tailor|interpreter|doctor|teacher|detective|driver|professor|lawyer|captain|sailor|king|queen|emperor|admiral|archivist|projectionist|butler|chef|pianist|accountant|mechanic|librarian|magician|judge|soldier|general|thief|nurse|butcher|painter|astronaut|fisherman|runner-up|understudy|cartographer|diplomat|assistant|president|barber|poet|swimmer|bakers?)(?:'s\b.*)?$`)
)

func oldest(xs []core.Thing) (out []core.Thing) {
	for _, x := range xs {
		if x.Year > 1000 {
			out = append(out, x)
		}
	}
	slices.SortStableFunc(out, func(a, b core.Thing) int { return a.Year - b.Year })
	return out[:min(3, len(out))]
}

func palindrome(s string) bool {
	var rs []rune
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			rs = append(rs, r)
		}
	}
	for i := range len(rs) / 2 {
		if rs[i] != rs[len(rs)-1-i] {
			return false
		}
	}
	return len(rs) > 2
}

func Size(n int64) string {
	f, u := float64(n), 0
	for f >= 1000 && u < 5 {
		f, u = f/1000, u+1
	}
	if f < 10 && u > 0 {
		return fmt.Sprintf("%.1f %s", f, []string{"bytes", "kB", "MB", "GB", "TB", "PB"}[u])
	}
	return fmt.Sprintf("%.0f %s", f, []string{"bytes", "kB", "MB", "GB", "TB", "PB"}[u])
}

// Bill is a way to spend exactly the time somebody has.
type Bill struct {
	Films   []Poster `json:"films"`
	Minutes int      `json:"minutes"`
	Say     string   `json:"say"`
}

// Fit answers "How long have you got?".
func (h *House) Fit(have int, with *core.Thing) []Bill {
	out := []Bill{}
	r := Dice("fit", h.day(), have, with)
	var films, shows []core.Thing
	for _, x := range h.Here {
		if x.Minutes <= 0 || with != nil && x.Key == with.Key {
			continue
		}
		switch x.Kind {
		case model.Movie:
			films = append(films, x)
		case model.Show:
			shows = append(shows, x)
		}
	}
	r.Shuffle(len(films), func(i, j int) { films[i], films[j] = films[j], films[i] })
	r.Shuffle(len(shows), func(i, j int) { shows[i], shows[j] = shows[j], shows[i] })
	slices.SortStableFunc(films, func(a, b core.Thing) int { return rank(a) - rank(b) })
	slices.SortStableFunc(shows, func(a, b core.Thing) int { return rank(a) - rank(b) })
	used := map[string]bool{}
	put := func(say string, total int, xs ...core.Thing) {
		b := Bill{Say: say, Minutes: total}
		for _, x := range xs {
			if used[x.Key] {
				return
			}
		}
		for _, x := range xs {
			used[x.Key] = true
			b.Films = append(b.Films, poster(x))
		}
		out = append(out, b)
	}
	if with != nil { // a double bill with whatever they carried in
		best := slices.Clone(films)
		slices.SortStableFunc(best, func(a, b core.Thing) int { return common(b, *with) - common(a, *with) })
		for _, x := range best {
			if c, why := common(x, *with), shared(x, *with); c > 0 && with.Minutes+x.Minutes <= have+10 && len(out) < 3 {
				put(why, with.Minutes+x.Minutes, *with, x)
				used[with.Key] = false
			}
		}
	}
	for _, x := range h.Here { // finish what is started
		if left := x.Minutes - x.Stopped; x.Kind == model.Movie && x.Stopped > 0 && left > 0 && left <= have && left > have/3 && len(out) < 2 {
			put(fmt.Sprintf("You left this at minute %d. The rest takes %d.", x.Stopped, left), left, x)
		}
	}
	n := 0
	for _, x := range films {
		if x.Minutes <= have && x.Minutes > have-10 && n < 3 {
			n++
			if x.Minutes == have {
				put("Exactly.", x.Minutes, x)
			} else {
				put(fmt.Sprintf("%d minutes to spare. Enough for tea.", have-x.Minutes), x.Minutes, x)
			}
		}
	}
	for _, f := range films {
		if n >= 5 || len(out) >= 6 {
			break
		}
		for _, s := range shows {
			if left := have - f.Minutes - s.Minutes; left >= 0 && left < 8 && !used[f.Key] && !used[s.Key] {
				n++
				put("One episode first, as a curtain raiser.", f.Minutes+s.Minutes, s, f)
				break
			}
		}
	}
	for _, s := range shows {
		if k := have / s.Minutes; k >= 1 && k <= 6 && have-k*s.Minutes < 12 && len(out) < 7 {
			say := "One episode, and the discipline to stop."
			if k > 1 {
				say = fmt.Sprintf("%d episodes, back to back.", k)
			}
			put(say, k*s.Minutes, s)
		}
	}
	slices.SortStableFunc(out, func(a, b Bill) int {
		return int(math.Abs(float64(have-a.Minutes)) - math.Abs(float64(have-b.Minutes)))
	})
	return out
}

func rank(x core.Thing) int {
	switch {
	case x.Heavy:
		return 3
	case x.Done:
		return 2
	case x.Last != nil:
		return 1
	}
	return 0
}

func common(a, b core.Thing) (n int) {
	for _, t := range a.Ties {
		if slices.Contains(b.Ties, t) {
			n += map[string]int{"by": 6, "set": 6, "with": 4, "genre": 1}[strings.SplitN(t, ":", 2)[0]]
		}
	}
	for _, m := range a.Motifs {
		if slices.Contains(b.Motifs, m) {
			n += 3
		}
	}
	return n
}

func shared(a, b core.Thing) string {
	for _, t := range a.Ties {
		if k, v, _ := strings.Cut(t, ":"); slices.Contains(b.Ties, t) {
			switch k {
			case "by":
				return "Both by " + v + "."
			case "with":
				return v + " is in both."
			case "set":
				return "Both belong to " + v + "."
			}
		}
	}
	for _, m := range a.Motifs {
		if slices.Contains(b.Motifs, m) {
			return "Both have " + motif.Name(m) + " in them."
		}
	}
	return "They would get along."
}

// Fortune is what the machine at the end of the pier says. It only knows titles.
type Fortune struct {
	Poster
	Lucky int `json:"lucky"`
}

func (h *House) Fortune(q string, fed *core.Thing) *Fortune {
	q = strings.Join(strings.Fields(strings.ToLower(q)), " ")
	xs := h.Here
	if fed != nil { // it was given something to chew on
		var near []core.Thing
		for _, x := range h.Here {
			if x.Key != fed.Key && common(x, *fed) > 0 {
				near = append(near, x)
			}
		}
		if len(near) > 0 {
			xs = near
		}
	}
	var ok []core.Thing
	for _, x := range xs {
		if !x.Heavy {
			ok = append(ok, x)
		}
	}
	if len(ok) == 0 {
		return nil
	}
	r := Dice("fortune", h.Login, h.day(), q, fed)
	x := ok[r.IntN(len(ok))]
	return &Fortune{poster(x), x.Minutes}
}
