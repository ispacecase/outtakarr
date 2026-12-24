package core

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Trail is what grew out of something somebody once put you onto. Who that was, and that one thing led to another, is
// for the person to say. The app knows when things came and what they share, and proposes; it never states a cause.
type Trail struct {
	ID    string    `json:"id"`
	Acct  string    `json:"acct,omitempty"` // whose it is; see Light
	Who   string    `json:"who"`            // Nora. Just a name. Empty for one that only has a title
	Name  string    `json:"name,omitempty"`
	Steps []Stone   `json:"steps"`
	End   string    `json:"end,omitempty"` // the last words
	Photo string    `json:"photo,omitempty"`
	Said  string    `json:"said,omitempty"` // what they wrote back, pasted in by the person whose trail it is
	No    []string  `json:"no,omitempty"`   // works that have nothing to do with it, and that is that
	At    time.Time `json:"at"`
}

// Stone is one thing on a trail. It need not be on the drive, and need never have been.
type Stone struct {
	Work  string `json:"work,omitempty"`
	Name  string `json:"name"`
	Year  int    `json:"year,omitempty"`
	Kind  string `json:"kind,omitempty"`
	Form  string `json:"form,omitempty"`  // of a book: audiobook or comic
	Look  string `json:"look,omitempty"`  // what to draw for something without a cover: cassette, record, book, ticket…
	When  string `json:"when,omitempty"`  // in their words: summer of 1987
	Note  string `json:"note,omitempty"`  // in their words
	Day   string `json:"day,omitempty"`   // when it first came into their evenings, if that is known
	Color string `json:"color,omitempty"` // of its cover, when it has one
	Row   string `json:"row,omitempty"`   // still here
}

// Perhaps is something that might belong on a trail, with the facts that made the app think so.
type Perhaps struct {
	Stone
	Why  string `json:"why"`
	rank float64
}

// Grown is what somebody put on lately that shares something with one of their trails.
type Grown struct {
	Trail string  `json:"trail"`
	Who   string  `json:"who"`
	Next  Perhaps `json:"next"`
}

var looks = []string{"cassette", "record", "tape", "book", "ticket", "letter", "radio", "television", "lamp"}

// Trails are somebody's own, and nobody else's to see, not even of those who may see their evenings.
func (e *Engine) Trails(login string) []Trail {
	own := e.Eyes(login).Own
	ts, _ := store.All[Trail](e.DB, "trail")
	l, arts := e.Lib(), e.arts()
	m := e.recall()
	defer m.Unlock()
	first := m.first(own)
	out := []Trail{}
	for _, t := range ts {
		if !own[t.Acct] {
			continue
		}
		t.Acct = ""
		for i := range t.Steps {
			s := &t.Steps[i]
			if w := m.works[s.Work]; w != nil {
				s.Color, s.Row = arts[w.Art], ""
				if x := l.byKey[w.Key]; x != nil && len(x.Objs) > 0 {
					s.Row = "t:" + w.Key
				}
				if s.Day == "" && !first[s.Work].IsZero() {
					s.Day = evening(first[s.Work], time.Local)
				}
			}
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b Trail) int { return a.At.Compare(b.At) })
	return out
}

func (m *memory) first(own map[string]bool) map[string]time.Time {
	out := map[string]time.Time{}
	for _, n := range m.nights {
		if own[n.Acct] && !n.Gone && (out[n.Work].IsZero() || n.End.Before(out[n.Work])) {
			out[n.Work] = n.End
		}
	}
	return out
}

func (e *Engine) mine(login, id string) (t Trail, err error) {
	if e.DB.Get("trail", id, &t) != nil || !e.Eyes(login).Own[t.Acct] {
		return t, errors.New("that trail is not yours, or it is not here any more")
	}
	return t, nil
}

// SaveTrail keeps a trail as its owner laid it out.
func (e *Engine) SaveTrail(login string, x Trail) (*Trail, error) {
	light := e.LightOf(login)
	if light.Given || len(light.Accts) == 0 {
		return nil, errors.New("light your first window before you lay a trail")
	}
	t := Trail{ID: NewID(), Acct: light.Accts[0], At: e.Clock()}
	if x.ID != "" {
		var err error
		if t, err = e.mine(login, x.ID); err != nil {
			return nil, err
		}
	}
	x.Who, x.Name = strings.TrimSpace(x.Who), strings.TrimSpace(x.Name)
	if x.Who == "" && x.Name == "" {
		return nil, errors.New("give it a name, of a person or of its own")
	}
	if len(x.Who) > 80 || len(x.Name) > 120 || len(x.End) > 600 || len(x.Said) > 2000 || len(x.Steps) > 200 {
		return nil, errors.New("that is more than fits on a trail")
	}
	seen := map[string]bool{}
	steps := []Stone{}
	for _, s := range x.Steps {
		if len(s.Name) > 300 || len(s.When) > 120 || len(s.Note) > 600 {
			return nil, errors.New("one of those lines is too long")
		}
		if s.Work != "" {
			if seen[s.Work] {
				continue
			}
			seen[s.Work] = true
			w := e.keep(login, s.Work)
			if w == nil {
				return nil, errors.New("one of those is not here to be put on a trail")
			}
			s.Work, s.Name, s.Year, s.Kind, s.Form, s.Look = w.ID, w.Name, w.Year, w.Kind, w.Form, ""
			seen[w.ID] = true
		} else if s.Name = strings.TrimSpace(s.Name); s.Name == "" && s.Note == "" {
			continue
		} else if !slices.Contains(looks, s.Look) {
			s.Look = "lamp"
		}
		s.Color, s.Row, s.Day = "", "", ""
		steps = append(steps, s)
	}
	if len(steps) == 0 {
		return nil, errors.New("a trail needs something to begin with")
	}
	t.Who, t.Name, t.Steps, t.End, t.Said = x.Who, x.Name, steps, strings.TrimSpace(x.End), strings.TrimSpace(x.Said)
	t.No = slices.DeleteFunc(t.No, func(w string) bool { return seen[w] })
	if err := e.DB.Put("trail", t.ID, t); err != nil {
		return nil, err
	}
	e.Ver.Add(1)
	for _, y := range e.Trails(login) {
		if y.ID == t.ID {
			return &y, nil
		}
	}
	return &t, nil
}

// keep finds a work by its own id, or by its row in the library, and makes sure it is remembered from now on.
func (e *Engine) keep(login, id string) *Work {
	y, l := e.Eyes(login), e.Lib()
	m := e.recall()
	defer m.Unlock()
	if k, ok := strings.CutPrefix(id, "t:"); ok {
		t := l.byKey[k]
		if t == nil || t.Priv {
			return nil
		}
		w := e.work(m, t.work())
		return e.framed(w, t.Key)
	}
	w := m.works[id]
	if w == nil {
		return nil
	}
	for _, n := range m.nights {
		if n.Work == id && y.Own[n.Acct] {
			return w
		}
	}
	if l.byKey[w.Key] != nil {
		return w
	}
	ts, _ := store.All[Trail](e.DB, "trail")
	for _, t := range ts { // it left the drive, and was only ever on a trail
		if y.Own[t.Acct] && slices.ContainsFunc(t.Steps, func(s Stone) bool { return s.Work == id }) {
			return w
		}
	}
	return nil
}

func (e *Engine) DropTrail(login, id string) error {
	t, err := e.mine(login, id)
	if err != nil {
		return err
	}
	if t.Photo != "" {
		e.DB.Del("photo", t.Photo)
	}
	e.Ver.Add(1)
	return e.DB.Del("trail", t.ID)
}

// NotOnTrail is a complete answer. It is not asked again, however good the next reason.
func (e *Engine) NotOnTrail(login, id, work string) error {
	t, err := e.mine(login, id)
	if err != nil {
		return err
	}
	w := e.keep(login, work)
	if w == nil {
		return errors.New("that is not here")
	}
	t.No = model.Uniq(append(t.No, w.ID))
	e.Ver.Add(1)
	return e.DB.Put("trail", t.ID, t)
}

// lore is what is known about one work, for telling what two of them share.
type lore struct {
	Stone
	ties []string
	at   time.Time
	id   string
}

func (e *Engine) lore(login string) map[string]lore {
	own, l := e.Eyes(login).Own, e.Lib()
	added := map[string]*time.Time{}
	for _, r := range l.Rows("title") {
		added[r.Key] = r.Added
	}
	arts := e.arts()
	m := e.recall()
	defer m.Unlock()
	first := m.first(own)
	out := map[string]lore{}
	have := map[string]bool{}
	for _, w := range m.works {
		if t := l.byKey[w.Key]; t != nil && len(t.Objs) > 0 && !t.Priv {
			have[w.Key] = true
		} else if first[w.ID].IsZero() {
			continue // somebody else's evening, and nothing on the drive: not for these eyes
		}
		x := lore{Stone: Stone{Work: w.ID, Name: w.Name, Year: w.Year, Kind: w.Kind, Form: w.Form, Color: arts[w.Art]}, ties: w.ties(), at: first[w.ID]}
		if x.id = w.ID; first[w.ID].IsZero() {
			x.Work = "t:" + w.Key // or it would say that somebody else played it
		}
		if have[w.Key] {
			x.Row = "t:" + w.Key
			if a := added["t:"+w.Key]; a != nil && (x.at.IsZero() || a.Before(x.at)) {
				x.at = *a
			}
		}
		if d := first[w.ID]; !d.IsZero() {
			x.Day = evening(d, time.Local)
		}
		out[x.Work] = x
	}
	for _, t := range l.Ts {
		if have[t.Key] || t.Priv || len(t.Objs) == 0 {
			continue
		}
		w := t.work()
		x := lore{Stone: Stone{Work: "t:" + t.Key, Name: t.Name, Year: t.Year, Kind: t.Kind, Form: t.form(), Row: "t:" + t.Key, Color: arts[artID(t.Key)]}, ties: w.ties()}
		if a := added["t:"+t.Key]; a != nil {
			x.at = *a
		}
		out[x.Work] = x
	}
	return out
}

func (w *Work) ties() []string {
	out := slices.Clone(w.Ties)
	for _, k := range w.Motifs {
		out = append(out, "motif:"+k)
	}
	return append(out, "name:"+strings.ToLower(w.Name))
}

// shares puts in words what two works have in common, best reason first. Rare things count, common ones do not.
func shares(a, b lore, per map[string]int, all int) (string, float64) {
	best, why := 0.0, ""
	for _, t := range a.ties {
		if !slices.Contains(b.ties, t) || strings.HasPrefix(t, "name:") {
			continue
		}
		kind, v, _ := strings.Cut(t, ":")
		say, worth := "", 0.0
		switch kind {
		case "set":
			say, worth = "It belongs to the same series, "+v+".", 9
		case "by":
			say, worth = "Also by "+v+".", 8
		case "with":
			say, worth = v+" is in both.", 6
		case "genre":
			if n := per[t]; n > 40 || float64(n) > .08*float64(all) {
				continue // drama says nothing
			}
			say, worth = "Also "+v+".", 4
		case "motif":
			if n := per[t]; n > 12 && float64(n) > .1*float64(all) {
				continue
			}
			say, worth = "It has "+motif.Name(v)+" in it too.", 2.5
		}
		worth += 1 / float64(1+per[t])
		if worth > best {
			best, why = worth, say
		}
	}
	return why, best
}

func (e *Engine) next(t *Trail, all map[string]lore) []Perhaps {
	per := map[string]int{}
	for _, x := range all {
		for _, k := range x.ties {
			per[k]++
		}
	}
	on := map[string]bool{}
	var from []lore
	for _, s := range t.Steps {
		for _, x := range all {
			if s.Work != "" && (x.id == s.Work || x.Work == s.Work) {
				on[x.Work] = true
				from = append(from, x)
			}
		}
	}
	slices.SortFunc(from, func(a, b lore) int { return strings.Compare(a.Work, b.Work) })
	for _, w := range t.No {
		on[w] = true
	}
	var out []Perhaps
	for _, id := range sortedKeys(all) {
		x := all[id]
		if on[id] || on[x.id] && x.id != "" {
			continue
		}
		p := Perhaps{Stone: x.Stone}
		for _, f := range from {
			why, n := shares(f, x, per, len(all))
			if n == 0 {
				continue
			}
			if !x.at.IsZero() && !f.at.IsZero() && x.at.After(f.at) {
				n += 1.5 // it came later, as something it led to would have
			}
			if x.Day != "" {
				n++
			}
			if n > p.rank {
				p.rank = n
				if p.Why = why; len(from) > 1 {
					p.Why = strings.TrimSuffix(why, ".") + ", like " + f.Name + "."
				}
			}
		}
		if p.rank > 0 {
			out = append(out, p)
		}
	}
	slices.SortStableFunc(out, func(a, b Perhaps) int {
		if a.rank > b.rank {
			return -1
		} else if a.rank < b.rank {
			return 1
		}
		return 0
	})
	return out
}

// NextOnTrail proposes what else might belong there. Only the person can say whether it does.
func (e *Engine) NextOnTrail(login, id string, n int) ([]Perhaps, error) {
	t, err := e.mine(login, id)
	if err != nil {
		return nil, err
	}
	out := e.next(&t, e.lore(login))
	return append([]Perhaps{}, out[:min(n, len(out))]...), nil
}

// grew looks at the last few evenings for something that shares a real fact with a trail: a maker, a face, a series.
// One at a time, and never a mere word from a description.
func (e *Engine) grew(login string, s *Street, now time.Time) *Grown {
	if len(s.Trails) == 0 {
		return nil
	}
	late := map[string]bool{}
	for _, p := range s.Panes {
		if p.By == "" && now.Sub(p.End) < 4*24*time.Hour {
			late[p.Work] = true
		}
	}
	if len(late) == 0 {
		return nil
	}
	all := e.lore(login)
	var best *Grown
	top := 0.0
	for _, t := range s.Trails {
		for _, p := range e.next(&t, all) {
			if late[p.Work] && p.rank >= 4 && p.rank > top {
				top = p.rank
				best = &Grown{Trail: t.ID, Who: t.Who, Next: p}
			}
		}
	}
	return best
}

// FindWork looks among what is here and what this person has put on.
func (e *Engine) FindWork(login, q string) []Stone {
	out := []Stone{}
	ws := strings.Fields(strings.ToLower(q))
	if len(ws) == 0 {
		return out
	}
	all := e.lore(login)
	for _, k := range sortedKeys(all) {
		n, ok := strings.ToLower(all[k].Name), true
		for _, w := range ws {
			ok = ok && strings.Contains(n, w)
		}
		if ok {
			out = append(out, all[k].Stone)
		}
	}
	slices.SortStableFunc(out, func(a, b Stone) int { return len(a.Name) - len(b.Name) })
	return out[:min(len(out), 12)]
}

const photoSide = 1600

// SavePhoto takes a picture in and makes a new one of it, so nothing hidden in the file, such as where it was taken,
// is kept or goes along when the trail is shown to somebody. No picture takes the old one away.
func (e *Engine) SavePhoto(login, id string, b []byte) error {
	t, err := e.mine(login, id)
	if err != nil {
		return err
	}
	old := t.Photo
	t.Photo = ""
	if len(b) > 0 {
		c, _, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || c.Width < 20 || c.Height < 20 || c.Width*c.Height > 60e6 {
			return errors.New("that is not a picture this can use; try a JPEG or a PNG")
		}
		src, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			return errors.New("that picture could not be read")
		}
		var w bytes.Buffer
		if err := jpeg.Encode(&w, scale(src, photoSide), &jpeg.Options{Quality: 88}); err != nil {
			return err
		}
		t.Photo = NewID()
		if err := e.DB.Put("photo", t.Photo, w.Bytes()); err != nil {
			return err
		}
	}
	if err := e.DB.Put("trail", t.ID, t); err != nil {
		return err
	}
	if old != "" {
		e.DB.Del("photo", old)
	}
	e.Ver.Add(1)
	return nil
}

func (e *Engine) Photo(login, id string) []byte {
	t, err := e.mine(login, id)
	if err != nil || t.Photo == "" {
		return nil
	}
	var b []byte
	e.DB.Get("photo", t.Photo, &b)
	return b
}

// framed gives a remembered title the cover that is saved for its row.
func (e *Engine) framed(w *Work, key string) *Work {
	if w.Art == "" && e.Hue(key) != "" {
		w.Art = artID(key)
		e.DB.Put("work", w.ID, w)
	}
	return w
}

// scale averages a picture down until its longer side is no more than n. It never makes one bigger.
func scale(src image.Image, n int) image.Image {
	b := src.Bounds()
	f := math.Min(1, float64(n)/float64(max(b.Dx(), b.Dy())))
	w, h := max(1, int(float64(b.Dx())*f)), max(1, int(float64(b.Dy())*f))
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		y0 := y * b.Dy() / h
		y1 := max(y0+1, (y+1)*b.Dy()/h)
		for x := range w {
			x0 := x * b.Dx() / w
			x1 := max(x0+1, (x+1)*b.Dx()/w)
			var r, g, bl, k uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					a, c, d, _ := src.At(b.Min.X+sx, b.Min.Y+sy).RGBA()
					r, g, bl, k = r+a>>8, g+c>>8, bl+d>>8, k+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / k), uint8(g / k), uint8(bl / k), 255})
		}
	}
	return out
}
