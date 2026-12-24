package core

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // a rented machine is seldom where its people are

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
	"github.com/ispacecase/outtakarr/internal/store"
)

// A drive is full of evenings: some are over, some have not happened yet. The programs around it know about files.
// This remembers the evenings, and goes on remembering them after the files are gone.

// Work is something people watch, listen to or read, kept apart from any file or program, so it outlives them.
type Work struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Form   string            `json:"form,omitempty"` // of a book: audiobook or comic
	Name   string            `json:"name"`
	Year   int               `json:"year,omitempty"`
	IDs    map[string]string `json:"ids,omitempty"`
	Key    string            `json:"key,omitempty"` // its title in the library, when last seen there
	Art    string            `json:"art,omitempty"` // which saved cover is its
	Motifs []string          `json:"motifs,omitempty"`
	Ties   []string          `json:"ties,omitempty"`
	Left   *time.Time        `json:"left,omitempty"` // when it was first noticed that no file was left
}

// Night is one person with one thing on one evening.
type Night struct {
	ID       string     `json:"id"`
	K        string     `json:"k"` // account, work and part, unreadable, so a forgotten evening is recognized without keeping what it was
	Acct     string     `json:"acct,omitempty"`
	Work     string     `json:"work,omitempty"`
	Unit     string     `json:"unit,omitempty"`
	UnitName string     `json:"unitName,omitempty"`
	Start    *time.Time `json:"start,omitempty"` // only when somebody saw it start
	End      time.Time  `json:"end"`
	Percent  *float64   `json:"percent,omitempty"`
	Runtime  float64    `json:"runtime,omitempty"`
	Line     string     `json:"line,omitempty"`
	Private  bool       `json:"private,omitempty"` // shown to nobody else, whatever else is shared
	Gone     bool       `json:"gone,omitempty"`    // taken out by the person whose it was
	Hush     string     `json:"hush,omitempty"`    // then the rest of the app keeps quiet about it too; unreadable, like K
}

func (n *Night) done() bool { return n.Percent == nil || *n.Percent >= 85 }

type memory struct {
	sync.Mutex
	loaded bool
	works  map[string]*Work
	nights map[string]*Night
	byK    map[string][]*Night
	name   map[string]string // any name a work goes by -> its id
	dares  map[string]*Dare
	tries  map[string][]time.Time
	on     map[string]time.Time // what is playing, by account and title, and since when
}

func (e *Engine) recall() *memory { // call with nothing locked; the caller unlocks
	m := &e.mem
	m.Lock()
	if m.loaded {
		return m
	}
	m.loaded, m.works, m.nights, m.byK, m.name = true, map[string]*Work{}, map[string]*Night{}, map[string][]*Night{}, map[string]string{}
	ws, _ := store.All[*Work](e.DB, "work")
	for _, w := range ws {
		m.works[w.ID] = w
		m.index(w)
	}
	ns, _ := store.All[*Night](e.DB, "night")
	for _, n := range ns {
		m.nights[n.ID] = n
		m.byK[n.K] = append(m.byK[n.K], n)
	}
	return m
}

func (m *memory) index(w *Work) {
	for _, k := range names(w.Kind, w.Name, w.Year, w.IDs, w.Key) {
		m.name[k] = w.ID
	}
}

func names(kind, name string, year int, ids map[string]string, key string) (out []string) {
	for _, s := range sortedKeys(ids) {
		out = append(out, kind+":"+s+":"+ids[s])
	}
	if key != "" {
		out = append(out, "key:"+key)
	}
	n := kind + "|" + strings.ToLower(name)
	if year > 0 {
		return append(out, fmt.Sprint(n, "|", year))
	}
	return append(out, n)
}

// loose finds the one show or artist of this name, when one side does not say from which year. Histories often do not.
// Two of the same name, or two that disagree on anything, are left apart.
func (m *memory) loose(w Work) (one *Work) {
	if w.Kind != model.Show && w.Kind != model.Music {
		return nil
	}
	for _, x := range m.works {
		if x.Kind != w.Kind || !strings.EqualFold(x.Name, w.Name) {
			continue
		}
		if one != nil || x.Year != 0 && w.Year != 0 || x.Key != "" && w.Key != "" && x.Key != w.Key {
			return nil
		}
		for s, id := range w.IDs {
			if x.IDs[s] != "" && x.IDs[s] != id {
				return nil
			}
		}
		one = x
	}
	return one
}

// work finds what somebody played among everything remembered, or writes it down.
func (e *Engine) work(m *memory, w Work) *Work {
	var have *Work
	for _, k := range names(w.Kind, w.Name, w.Year, w.IDs, w.Key) {
		if id := m.name[k]; id != "" {
			have = m.works[id]
			break
		}
	}
	if have == nil {
		have = m.loose(w)
	}
	if have == nil {
		w.ID = artID(w.Kind + "|" + strings.ToLower(w.Name) + "|" + fmt.Sprint(w.Year, w.IDs))
		have = &w
		m.works[w.ID] = have
		e.DB.Put("work", w.ID, have)
	} else if w.Key != "" && (have.Key != w.Key || have.Left != nil || !slices.Equal(have.Motifs, w.Motifs) || !slices.Equal(have.Ties, w.Ties) || have.Name != w.Name) {
		have.Key, have.Left, have.Motifs, have.Ties, have.Name = w.Key, nil, w.Motifs, w.Ties, w.Name
		for s, id := range w.IDs {
			if have.IDs == nil {
				have.IDs = map[string]string{}
			}
			have.IDs[s] = id
		}
		e.DB.Put("work", have.ID, have)
	}
	m.index(have)
	return have
}

func nightKey(acct, work, unit string) string { return artID(acct + "\x00" + work + "\x00" + unit) }

const oneSitting = 10 * time.Hour

// note writes an evening down, or adds to the one it already knows. Several programs may tell of the same evening.
func (e *Engine) note(m *memory, n Night) *Night {
	n.K = nightKey(n.Acct, n.Work, n.Unit)
	from := n.End
	if n.Start != nil {
		from = *n.Start
	}
	for _, x := range m.byK[n.K] {
		if from.After(x.End.Add(oneSitting)) || n.End.Before(x.End.Add(-oneSitting)) {
			continue
		}
		if x.Gone {
			return x
		}
		old := *x
		if n.Start != nil && (x.Start == nil || n.Start.Before(*x.Start)) {
			x.Start = n.Start
		}
		if n.End.After(x.End) {
			x.End = n.End
		}
		if n.Percent != nil && (x.Percent == nil || *n.Percent > *x.Percent) {
			x.Percent = n.Percent
		}
		x.Runtime = max(x.Runtime, n.Runtime)
		if x.UnitName == "" {
			x.UnitName = n.UnitName
		}
		if old != *x {
			e.DB.Put("night", x.ID, x)
		}
		return x
	}
	n.ID = artID(n.K + n.End.UTC().Format(time.RFC3339Nano))
	m.nights[n.ID] = &n
	m.byK[n.K] = append(m.byK[n.K], &n)
	e.DB.Put("night", n.ID, &n)
	return &n
}

// about gathers the motifs of a title from everyone who describes it. One heavy description is enough to leave it out.
func (t *T) about() (out []string) {
	for _, r := range t.Refs {
		out = append(out, r.Motifs...)
	}
	for _, i := range t.Items {
		out = append(out, i.Motifs...)
	}
	if out = model.Uniq(out); slices.Contains(out, motif.Heavy) {
		return nil
	}
	return out
}

func (t *T) ties() (out []string) {
	for _, r := range t.Refs {
		out = append(out, r.Ties...)
	}
	for _, i := range t.Items {
		out = append(out, i.Ties...)
	}
	if out = model.Uniq(out); len(out) == 0 {
		return nil
	}
	return out
}

func (t *T) work() Work {
	ids := map[string]string{}
	for _, r := range t.Refs {
		for s, id := range r.IDs {
			ids[s] = id
		}
	}
	for _, i := range t.Items {
		from := i.IDs
		if i.ShowID != "" && i.Kind == model.Show {
			from = i.ShowIDs
		}
		for s, id := range from {
			ids[s] = id
		}
	}
	return Work{Kind: t.Kind, Form: t.form(), Name: t.Name, Year: t.Year, IDs: ids, Key: t.Key, Motifs: t.about(), Ties: t.ties()}
}

// part is what an evening with one item is about: an episode, an album, or the whole thing.
func part(i *model.Item) (unit, name string) {
	switch i.Kind {
	case model.Show:
		return i.UnitKey, i.Name
	case model.Music:
		return i.Group, i.Group
	}
	return "", ""
}

// Remember writes down every evening the programs can still tell about.
func (e *Engine) Remember() {
	l := e.Lib()
	m := e.recall()
	defer m.Unlock()
	owner, machine, hidden := map[string]*T{}, map[string]string{}, false
	item := map[string]*model.Item{}
	for _, t := range l.Ts {
		hidden = hidden || t.Priv
		for _, i := range t.Items {
			owner[i.Conn+"|"+i.ID], item[i.Conn+"|"+i.ID] = t, i
		}
	}
	for _, s := range l.players(true) {
		if s.Snap.Machine != "" {
			machine[s.Snap.Machine] = s.ID
		}
	}
	for _, t := range l.Ts {
		if t.Priv {
			continue
		}
		var ns []Night
		var w *Work
		ticked := map[string]int{}
		for _, i := range t.Items {
			for u, x := range i.Watch {
				if x.Last == nil || !(x.Played != nil && *x.Played || x.Percent != nil && *x.Percent >= 3) {
					continue
				}
				n := Night{Acct: i.Conn + "|" + u, End: *x.Last, Percent: x.Percent, Runtime: i.Runtime}
				n.Unit, n.UnitName = part(i)
				if i.Kind == model.Music { // an evening with an album is not over at its first song
					n.Percent, n.Runtime = nil, 0
				}
				ns = append(ns, n)
				ticked[n.Acct+n.End.Format("2006-01-02 15:04")]++
			}
		}
		for _, n := range ns {
			if t.Kind == model.Show && ticked[n.Acct+n.End.Format("2006-01-02 15:04")] > 3 {
				continue // a season marked as seen in one go is not an evening
			}
			if w == nil {
				w = e.work(m, t.work())
			}
			n.Work = w.ID
			e.note(m, n)
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil {
			continue
		}
		for _, p := range append(slices.Clone(s.Snap.Plays), s.Snap.Past...) {
			conn := machine[p.Server]
			if conn == "" || p.User == "" {
				continue
			}
			n := Night{Acct: conn + "|" + p.User, End: p.At, Start: p.Start, Percent: p.Percent, Unit: p.Unit, UnitName: p.UnitName}
			t, i := owner[conn+"|"+p.ItemID], item[conn+"|"+p.ItemID]
			var w Work
			switch {
			case t != nil && t.Priv:
				continue
			case t != nil:
				w = t.work()
				n.Unit, n.UnitName = part(i)
				if n.Runtime = i.Runtime; i.Kind == model.Music {
					n.Percent, n.Runtime = nil, 0
				} else if p.Percent == nil && p.Secs > 0 && i.Runtime > 0 {
					n.Percent = model.P(min(100, 100*p.Secs/i.Runtime))
				}
			case p.Title == "" || hidden: // it may have been something from a private library
				continue
			default:
				w = Work{Kind: p.Kind, Name: p.Title, Year: p.Year}
				if w.Motifs = motif.Of(p.Title, ""); slices.Contains(w.Motifs, motif.Heavy) {
					w.Motifs = nil
				}
			}
			if n.Percent != nil && *n.Percent < 3 || p.Secs > 0 && p.Secs < 120 {
				continue // put on by mistake
			}
			n.Work = e.work(m, w).ID
			e.note(m, n)
		}
	}
	now := e.Clock()
	for _, w := range m.works { // what has left, and which cover to keep showing
		old := *w
		t := l.byKey[w.Key]
		switch here := t != nil && len(t.Objs) > 0; {
		case here:
			w.Left = nil
		case w.Left == nil && w.Key != "" && l.whole():
			w.Left = &now
		}
		if w.Key != "" && e.Hue(w.Key) != "" {
			w.Art = artID(w.Key)
		}
		if old.Left != w.Left || old.Art != w.Art {
			e.DB.Put("work", w.ID, w)
		}
	}
}

// whole says that everything answered, so what is missing is really gone.
func (l *Library) whole() bool {
	for _, s := range l.W.Sources {
		if s.Trouble != "" || s.Snap == nil {
			return false
		}
	}
	for _, r := range l.W.Roots {
		if !r.OK {
			return false
		}
	}
	return len(l.W.Roots) > 0
}

// Listen watches what is being played right now, so tonight's window lights up while it happens.
func (e *Engine) Listen(ctx context.Context) {
	if !e.Demo {
		e.liveStreams(ctx)
	}
	l, now := e.Lib(), e.Clock()
	e.mu.RLock()
	var ss []model.Stream
	for _, x := range e.streams {
		ss = append(ss, x...)
	}
	e.mu.RUnlock()
	owner, item := map[string]*T{}, map[string]*model.Item{}
	for _, s := range ss {
		owner[s.Conn+"|"+s.ItemID] = nil
	}
	for _, t := range l.Ts {
		if len(ss) == 0 {
			break
		}
		for _, i := range t.Items {
			if _, ok := owner[i.Conn+"|"+i.ID]; ok {
				owner[i.Conn+"|"+i.ID], item[i.Conn+"|"+i.ID] = t, i
			}
		}
	}
	m := e.recall()
	was := m.on
	m.on = map[string]time.Time{}
	for _, s := range ss {
		if t := owner[s.Conn+"|"+s.ItemID]; t != nil {
			k := s.Conn + "|" + s.UserID + "|" + t.Key
			if m.on[k] = was[k]; was[k].IsZero() {
				m.on[k] = now
			}
		}
	}
	m.Unlock()
	changed := false
	for _, s := range ss {
		t, i := owner[s.Conn+"|"+s.ItemID], item[s.Conn+"|"+s.ItemID]
		if t == nil || s.UserID == "" {
			continue
		}
		e.dared(s, t)
		if t.Priv {
			continue
		}
		m := e.recall()
		n := Night{Acct: s.Conn + "|" + s.UserID, Start: &now, End: now, Runtime: i.Runtime, Work: e.work(m, t.work()).ID}
		n.Unit, n.UnitName = part(i)
		if s.Percent > 0 && i.Kind != model.Music {
			n.Percent = model.P(s.Percent)
		}
		was := len(m.nights)
		e.note(m, n)
		changed = changed || was != len(m.nights)
		m.Unlock()
	}
	if changed {
		e.Ver.Add(1)
	}
}

// Dare is how somebody shows that an account is theirs: by playing one particular title that nobody would happen to
// put on. Whoever runs the house can make sign-ins, but cannot press play on somebody else's television.
type Dare struct {
	Key   string    `json:"-"`
	Acct  string    `json:"-"`
	Who   string    `json:"who"`
	Name  string    `json:"name"`
	Year  int       `json:"year,omitempty"`
	Kind  string    `json:"kind"`
	Form  string    `json:"form,omitempty"` // of a book: audiobook or comic
	Row   string    `json:"row"`
	In    string    `json:"in"`
	From  time.Time `json:"-"`
	Until time.Time `json:"until"`
}

const dareFor = 10 * time.Minute

// Unlit lists the accounts on the media servers here that are nobody's yet.
func (e *Engine) Unlit() []model.User {
	lit := map[string]bool{}
	for _, l := range e.Lights() {
		for _, a := range l.Accts {
			lit[a] = true
		}
	}
	out := []model.User{}
	for _, s := range e.Lib().players(true) {
		for _, u := range s.Snap.Users {
			if !lit[u.Key()] {
				out = append(out, u)
			}
		}
	}
	return out
}

const daresAnHour = 6

func (e *Engine) Dare(login, acct string) (*Dare, error) {
	login = strings.ToLower(login)
	if e.LightOf(login).Given {
		return nil, fmt.Errorf("choose a password of your own first, in Settings; somebody else set the one you have")
	}
	l, now := e.Lib(), e.Clock()
	us := e.Unlit()
	at := slices.IndexFunc(us, func(u model.User) bool { return u.Key() == acct })
	if at < 0 {
		return nil, fmt.Errorf("choose which account is yours")
	}
	m := e.recall()
	if m.tries == nil {
		m.tries = map[string][]time.Time{}
	}
	m.tries[acct] = slices.DeleteFunc(m.tries[acct], func(t time.Time) bool { return now.Sub(t) > time.Hour })
	if len(m.tries[acct]) >= daresAnHour { // by account, whoever asks, so nobody keeps asking until something fits
		m.Unlock()
		return nil, fmt.Errorf("that was asked often enough for now; try again in an hour")
	}
	m.tries[acct] = append(m.tries[acct], now)
	last := map[string]time.Time{} // what they are into right now is no proof of anything
	for _, n := range m.nights {
		if w := m.works[n.Work]; w != nil && n.Acct == acct && n.End.After(last[w.Key]) {
			last[w.Key] = n.End
		}
	}
	if m.dares == nil {
		m.dares = map[string]*Dare{}
	}
	taken := map[string]bool{}
	for _, d := range m.dares {
		taken[d.Key] = true
	}
	m.Unlock()
	var ts []*T
	for _, t := range l.Ts {
		if t.Priv || now.Sub(last[t.Key]) < 7*24*time.Hour || taken[t.Key] || len(t.Objs) == 0 {
			continue
		}
		for _, i := range t.Items {
			if i.Conn == us[at].Conn {
				if _, seen := i.Watch[us[at].ID]; t.Kind == model.Book && !seen {
					break // that program only says what the owner of its key is reading, so this could never be noticed
				}
				ts = append(ts, t)
				break
			}
		}
	}
	if len(ts) == 0 {
		return nil, fmt.Errorf("there is nothing on %s to put on yet", l.W.name(us[at].Conn))
	}
	slices.SortStableFunc(ts, func(a, b *T) int { return last[a.Key].Compare(last[b.Key]) })
	n := 0
	for n < len(ts) && now.Sub(last[ts[n].Key]) > 90*24*time.Hour {
		n++
	}
	t := ts[rand.IntN(max(1, n))]
	d := &Dare{Key: t.Key, Name: t.Name, Year: t.Year, Kind: t.Kind, Form: t.form(), Row: "t:" + t.Key, Acct: acct, Who: us[at].Name, In: l.W.name(us[at].Conn), From: now, Until: now.Add(dareFor)}
	m.Lock()
	m.dares[login] = d
	m.Unlock()
	return d, nil
}

// Dared is what somebody was asked to put on, while that still counts.
func (e *Engine) Dared(login string) *Dare {
	m := e.recall()
	defer m.Unlock()
	if d := m.dares[strings.ToLower(login)]; d != nil && e.Clock().Before(d.Until) {
		return d
	}
	return nil
}

func (e *Engine) dared(s model.Stream, t *T) {
	m := e.recall()
	who, a := "", s.Conn+"|"+s.UserID
	since := m.on[a+"|"+t.Key]
	for login, d := range m.dares { // that account, that title, and started after it was asked for
		if d.Key == t.Key && d.Acct == a && since.After(d.From) && e.Clock().Before(d.Until) {
			who = login
			delete(m.dares, login)
		}
	}
	m.Unlock()
	if who == "" {
		return
	}
	for _, l := range e.Lights() {
		if slices.Contains(l.Accts, a) {
			return // it is somebody's already
		}
	}
	if l := e.LightOf(who); !l.Given {
		e.lit(l, a)
	}
}

// Proof is what Plex says about somebody who just signed in there: a server they may use, and who they are on it.
type Proof struct {
	Machine, Acct string
	Owner         bool
}

// Proven gives somebody the Plex accounts Plex itself says are theirs, and says how many are new.
func (e *Engine) Proven(login string, ps []Proof) (n int, err error) {
	login = strings.ToLower(login)
	if e.LightOf(login).Given {
		return 0, fmt.Errorf("choose a password of your own first, in Settings; somebody else set the one you have")
	}
	free := map[string]bool{}
	for _, u := range e.Unlit() {
		free[u.Key()] = true
	}
	known, taken := false, false
	for _, s := range e.Lib().players(true) {
		if s.Kind != "plex" || s.Snap.Machine == "" {
			continue
		}
		for _, p := range ps {
			id := p.Acct
			if p.Owner {
				id = "1" // what a server calls the one it belongs to
			}
			if p.Machine != s.Snap.Machine || !slices.ContainsFunc(s.Snap.Users, func(u model.User) bool { return u.ID == id }) {
				continue
			}
			known = true
			if a := s.ID + "|" + id; free[a] {
				e.lit(e.LightOf(login), a)
				n++
			} else if !slices.Contains(e.LightOf(login).Accts, a) {
				taken = true
			}
		}
	}
	switch {
	case n > 0:
		return n, nil
	case taken:
		return 0, fmt.Errorf("that Plex account already belongs to somebody else here")
	case !known:
		return 0, fmt.Errorf("that Plex account has nothing to do with the Plex server here")
	}
	return 0, nil
}

// Night changes one evening of somebody's own.
func (e *Engine) Night(login, id string, f func(*Night)) error {
	own := e.Eyes(login).Own
	m := e.recall()
	n := m.nights[id]
	if n == nil || n.Gone || !own[n.Acct] {
		m.Unlock()
		return fmt.Errorf("that evening is not yours, or it is not here any more")
	}
	was, acct := n.Private, n.Acct
	f(n)
	if n.Gone { // keep only what is needed to recognize it, should a program tell about it again
		work := n.Work
		*n = Night{ID: n.ID, K: n.K, End: n.End, Gone: true, Hush: n.Hush}
		if w := m.works[work]; w != nil && w.Key != "" {
			n.Hush = hush(acct, w.Key)
		}
		used := false
		for _, x := range m.nights {
			used = used || x.Work == work
		}
		if w := m.works[work]; w != nil && !used {
			for k, v := range m.name {
				if v == work {
					delete(m.name, k)
				}
			}
			delete(m.works, work)
			e.DB.Del("work", work)
		}
	}
	err := e.DB.Put("night", n.ID, n)
	m.Unlock()
	if was != n.Private || n.Gone {
		e.Rebuild()
	}
	return err
}

// hushed lists the titles somebody keeps to themselves, so the rest of the app keeps quiet about them as well.
func (e *Engine) hushed() map[string]bool {
	m := e.recall()
	defer m.Unlock()
	out := map[string]bool{}
	for _, n := range m.nights {
		if n.Hush != "" {
			out[n.Hush] = true
		} else if w := m.works[n.Work]; n.Private && w != nil {
			out[hush(n.Acct, w.Key)] = true
		}
	}
	return out
}

// comes says how a title comes back: every December, or simply again and again. Empty when it does not.
func comes(ns []*Night, now time.Time) string {
	years, apart, last := map[int]time.Time{}, 0, time.Time{}
	ns = slices.Clone(ns)
	slices.SortFunc(ns, func(a, b *Night) int { return a.End.Compare(b.End) })
	for _, n := range ns {
		if !n.done() {
			continue
		}
		if last.IsZero() || n.End.Sub(last) > 45*24*time.Hour {
			apart++
		}
		last = n.End
		years[n.End.AddDate(0, 0, 10).Year()] = n.End // the days after Christmas still belong to it
	}
	if len(years) >= 2 {
		var ref time.Time
		same := true
		for _, y := range sortedInts(years) {
			if ref.IsZero() {
				ref = years[y]
				continue
			}
			d := years[y].YearDay() - ref.YearDay()
			if d = max(d, -d); min(d, 365-d) > 24 {
				same = false
			}
		}
		if same && now.Sub(last) < 500*24*time.Hour {
			return "every " + last.Format("January")
		}
	}
	if apart >= 3 {
		return "again and again"
	}
	return ""
}

func sortedInts(m map[int]time.Time) (out []int) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return
}

// returns lists the titles that come back, by title and account.
func (e *Engine) returns() map[string]map[string]string {
	m := e.recall()
	defer m.Unlock()
	by := map[string]map[string][]*Night{}
	for _, n := range m.nights {
		if w := m.works[n.Work]; w != nil && w.Key != "" && w.Kind != model.Show && w.Kind != model.Music {
			if by[w.Key] == nil {
				by[w.Key] = map[string][]*Night{}
			}
			by[w.Key][n.Acct] = append(by[w.Key][n.Acct], n)
		}
	}
	out := map[string]map[string]string{}
	for k, as := range by {
		for a, ns := range as {
			if how := comes(ns, e.Clock()); how != "" {
				if out[k] == nil {
					out[k] = map[string]string{}
				}
				out[k][a] = how
			}
		}
	}
	return out
}

func seed(parts ...any) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprint(h, parts...)
	return rand.New(rand.NewPCG(h.Sum64(), 7))
}
