package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Two copies of the app can belong together. The one next to the files is home, and only that one ever touches
// anything. The other is away: it knows what its person knows at home, and has nothing to touch anything with.

// ErrAway is what every attempt to change a file or a program ends in on a copy that is away.
var ErrAway = errors.New("that happens at home, next to the files, and never here")

// Leaf is one document on its way between two copies.
type Leaf struct {
	Kind string          `json:"k"`
	ID   string          `json:"id"`
	At   time.Time       `json:"at"`
	Body json.RawMessage `json:"b,omitempty"` // nothing: it was thrown away
	Was  string          `json:"was,omitempty"`
}

// Sum recognizes what is in a document, however it is written down.
func Sum(b []byte) string {
	if b == nil {
		return ""
	}
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return ""
	}
	b, _ = json.Marshal(v)
	return artID(string(b))
}

// Me stands for the person's sign-in name, which may be another one on each side.
const Me = "me"

// Shown is what a copy that is away may know of home: what this person sees there and not more. The same documents go
// into the other copy as they are, except those of the engine itself.
var Shown = []string{"conn", "snap", "inv", "roots", "settings", "trouble", "art", "work", "evening", "light", "mark", "end", "dismiss", "proposal", "bin", "op", "swap", "shrink", "vanish", "elsewhere", "paper", "festival", "cat", "post", "wish"}

// Theirs is what this person makes, on either side.
var Theirs = []string{"game", "flat", "shelf", "down", "trail", "photo", "night"}

func raw(v any) json.RawMessage { b, _ := json.Marshal(v); return b }

// Show gathers one kind of what somebody may know, by id.
func (e *Engine) Show(login, kind string) (map[string]Leaf, error) {
	login = strings.ToLower(login)
	y, out := e.Eyes(login), map[string]Leaf{}
	put := func(id string, v any) { out[id] = Leaf{Kind: kind, ID: id, Body: raw(v)} }
	switch kind {
	case "conn":
		for _, c := range e.Conns() { // that it is there and what it is called, not where it is or how to get in
			put(c.ID, adapter.Conn{ID: c.ID, Kind: c.Kind, Name: c.Name, Host: c.Host, Mappings: c.Mappings, Off: c.Off})
		}
	case "snap":
		for _, c := range e.Conns() {
			e.mu.RLock()
			s, doubt := e.snaps[c.ID], e.unsure[c.ID]
			e.mu.RUnlock()
			if s != nil {
				put(c.ID, e.shown(s, y, doubt))
			}
		}
	case "inv":
		e.mu.RLock()
		defer e.mu.RUnlock()
		for id, es := range e.inv {
			put(id, listing{e.invAt[id], es})
		}
	case "roots":
		for _, r := range e.oldRoots() {
			put(r.ID, r)
		}
	case "settings":
		s := e.Settings()
		s.Notify, s.Automatic, s.People, s.Rev = nil, Automation{Mode: "manual"}, nil, 0
		put("main", s)
	case "trouble":
		e.mu.RLock()
		defer e.mu.RUnlock()
		for id, t := range e.trouble {
			put(id, t)
		}
	case "light":
		for _, l := range e.Lights() {
			l.Was, l.Lost = nil, nil
			if l.ID == login {
				l.ID = Me
			} else {
				l.Accts, l.To = slices.DeleteFunc(l.Accts, func(a string) bool { return y.See[a] != l.ID }), []string{Me}
				if l.Given = false; len(l.Accts) == 0 {
					continue
				}
			}
			put(l.ID, l)
		}
	case "work": // only what is in an evening they may see
		m := e.recall()
		defer m.Unlock()
		for _, n := range m.nights {
			if w := m.works[n.Work]; w != nil && e.mayKnow(y, n, w) {
				put(w.ID, w)
			}
		}
		ts, _ := store.All[Trail](e.DB, "trail")
		for _, t := range ts {
			for _, s := range t.Steps {
				if w := m.works[s.Work]; w != nil && y.Own[t.Acct] {
					put(w.ID, w)
				}
			}
		}
	case "evening": // of somebody else, who shares them
		m := e.recall()
		defer m.Unlock()
		for _, n := range m.nights {
			if w := m.works[n.Work]; w != nil && !y.Own[n.Acct] && e.mayKnow(y, n, w) {
				put(n.ID, n)
			}
		}
	case "post":
		ls, _ := store.All[map[string]any](e.DB, "post")
		day := e.Clock().Format("2006-01-02")
		for _, l := range ls {
			id, _ := l["id"].(string)
			from, to, got, open := fmt.Sprint(l["from"]), fmt.Sprint(l["to"]), l["got"], fmt.Sprint(l["open"])
			lost := l["to"] == nil || to == ""
			if from != login && to != login && got != any(login) && !(lost && got == nil) {
				continue
			}
			if l["open"] != nil && open > day || from != login && got == nil && l["open"] == nil {
				l["text"] = "" // nobody has opened it yet
			}
			if from == login && to != login {
				delete(l, "got") // whether it was found is for the finder to tell
				delete(l, "when")
			}
			delete(l, "aside")
			for _, k := range []string{"from", "to", "got"} {
				if l[k] == any(login) {
					l[k] = Me
				}
			}
			put(id, l)
		}
	default:
		if !slices.Contains(Shown, kind) {
			return nil, fmt.Errorf("there is no such drawer")
		}
		ds, err := e.DB.Raw(kind)
		if err != nil {
			return nil, err
		}
		for id, d := range ds {
			if kind == "wish" {
				var w Wish
				if json.Unmarshal(d.Body, &w); w.By != login {
					continue
				}
			}
			out[id] = Leaf{Kind: kind, ID: id, At: d.At, Body: d.Body}
		}
	}
	return out, nil
}

func (e *Engine) mayKnow(y Eyes, n *Night, w *Work) bool {
	return !n.Gone && (y.Own[n.Acct] || !n.Private && y.sees(n.Acct, w.Key))
}

type listing struct {
	At time.Time   `json:"at"`
	Es []fsx.Entry `json:"es"`
}

// shown leaves out everybody whose evenings these eyes may not see.
func (e *Engine) shown(s *model.Snapshot, y Eyes, doubt bool) *model.Snapshot {
	n := *s
	n.Users, n.Plays, n.Past, n.Items = nil, nil, nil, slices.Clone(s.Items)
	ok := func(u string) bool { _, see := y.See[s.Conn+"|"+u]; return see && !doubt }
	keys := map[string]string{}
	if l := e.Lib(); l != nil {
		for _, t := range l.Ts {
			for _, i := range t.Items {
				if i.Conn == s.Conn {
					keys[i.ID] = t.Key
				}
			}
		}
	}
	for _, u := range s.Users {
		if ok(u.ID) {
			u.Links = nil
			n.Users = append(n.Users, u)
		}
	}
	for i := range n.Items {
		x := &n.Items[i]
		w := map[string]model.Watch{}
		for u, v := range x.Watch {
			if ok(u) && y.sees(s.Conn+"|"+u, keys[x.ID]) {
				w[u] = v
			}
		}
		x.Watch = w
		x.Fav = slices.DeleteFunc(slices.Clone(x.Fav), func(u string) bool { return !ok(u) || !y.sees(s.Conn+"|"+u, keys[x.ID]) })
	}
	return &n
}

// Hold turns this copy into one that is away, or back into one of its own. A copy that is away has no programs, no
// folders and no hands: whatever is asked of it, there is nothing there to do it with.
func (e *Engine) Hold(away bool) {
	e.away.Store(away)
	if away {
		e.mu.Lock()
		e.ads, e.hosts = map[string]adapter.Adapter{}, map[string]fsx.FS{}
		e.mu.Unlock()
	}
}

func (e *Engine) IsAway() bool { return e.away.Load() }

// TakeIn puts what home showed in the place of what it showed before. have is everything of that kind that home has.
func (e *Engine) TakeIn(login, kind string, have map[string]string, ls []Leaf) error {
	if !e.IsAway() {
		return errors.New("this copy has programs of its own")
	}
	login = strings.ToLower(login)
	if !slices.Contains(Shown, kind) {
		return errors.New("there is no such drawer")
	}
	m := e.recall()
	defer m.Unlock()
	m.loaded = false // read again
	drawer := kind
	if kind == "evening" {
		drawer = "night"
	}
	old, err := e.DB.Raw("shown-" + kind)
	if err != nil {
		return err
	}
	for id := range old {
		if _, still := have[id]; !still {
			at := id
			if at == Me {
				at = login
			}
			if err := errors.Join(e.DB.Del(drawer, at), e.DB.Del("shown-"+kind, id)); err != nil {
				return err
			}
		}
	}
	for _, l := range ls {
		if l.Kind != kind || l.Body == nil {
			continue
		}
		id, body := l.ID, any(l.Body)
		if kind == "light" || kind == "post" {
			var d map[string]any
			if err := json.Unmarshal(l.Body, &d); err != nil {
				return err
			}
			if id == Me {
				id = login
			}
			for k, v := range d {
				if v == any(Me) {
					d[k] = login
				} else if xs, is := v.([]any); is {
					for i := range xs {
						if xs[i] == any(Me) {
							xs[i] = login
						}
					}
				}
			}
			body = d
		}
		if err := errors.Join(e.DB.Put(drawer, id, body), e.DB.Put("shown-"+kind, l.ID, Sum(l.Body))); err != nil {
			return err
		}
	}
	return nil
}

// HaveShown is what is here of one kind, to compare with home.
func (e *Engine) HaveShown(kind string) map[string]string {
	ds, _ := e.DB.Raw("shown-" + kind)
	out := map[string]string{}
	for id, d := range ds {
		var s string
		json.Unmarshal(d.Body, &s)
		out[id] = s
	}
	return out
}

// LookAgain puts what was taken in to use.
func (e *Engine) LookAgain() error {
	cs, err := store.All[adapter.Conn](e.DB, "conn")
	if err != nil {
		return err
	}
	rs, err := store.All[fsx.RootInfo](e.DB, "roots")
	if err != nil {
		return err
	}
	set := Defaults()
	if err := e.DB.Get("settings", "main", &set); err != nil && !errors.Is(err, store.ErrNone) {
		return err
	}
	set.Notify, set.Automatic, set.SetupDone = nil, Automation{Mode: "manual"}, true
	snaps, inv, at, trouble := map[string]*model.Snapshot{}, map[string][]fsx.Entry{}, map[string]time.Time{}, map[string]string{}
	for _, c := range cs {
		var s model.Snapshot
		if e.DB.Get("snap", c.ID, &s) == nil {
			snaps[c.ID] = &s
		}
		t := ""
		if e.DB.Get("trouble", c.ID, &t) == nil && t != "" {
			trouble[c.ID] = t
		}
	}
	for _, r := range rs {
		var l listing
		if e.DB.Get("inv", r.ID, &l) == nil {
			inv[r.ID], at[r.ID] = l.Es, l.At
		}
	}
	e.mu.Lock()
	e.conns, e.roots, e.set, e.snaps, e.inv, e.invAt, e.trouble = cs, rs, set, snaps, inv, at, trouble
	e.ads, e.hosts, e.streams = map[string]adapter.Adapter{}, map[string]fsx.FS{}, map[string][]model.Stream{}
	e.mu.Unlock()
	e.rebuild()
	return nil
}

// LetGo forgets everything home showed. What the person made stays.
func (e *Engine) LetGo() error {
	m := e.recall()
	for _, k := range Shown {
		drawer := k
		if k == "evening" {
			drawer = "night"
		}
		for id := range e.HaveShown(k) {
			if id == Me { // their own window stays theirs
				e.DB.Del("shown-"+k, id)
				continue
			}
			if err := errors.Join(e.DB.Del(drawer, id), e.DB.Del("shown-"+k, id)); err != nil {
				m.Unlock()
				return err
			}
		}
	}
	m.loaded = false
	m.Unlock()
	return e.LookAgain()
}

// Mine gathers one kind of what somebody made, by id.
func (e *Engine) Mine(login, kind string) (map[string]Leaf, error) {
	login = strings.ToLower(login)
	out, own := map[string]Leaf{}, e.Eyes(login).Own
	if slices.Contains(personal, kind) {
		d, err := e.DB.One(kind, login)
		if err != nil || d.Body == nil {
			return out, err
		}
		b, err := rename(d.Body, Me)
		out[Me] = Leaf{Kind: kind, ID: Me, At: d.At, Body: b}
		return out, err
	}
	all, err := e.DB.Raw(map[string]string{"trail": "trail", "photo": "trail", "night": "night"}[kind])
	if err != nil {
		return nil, err
	}
	mine := map[string]bool{}
	for a := range own {
		mine[artID(a)] = true
	}
	for id, d := range all {
		var x struct{ Acct, By, Photo string }
		if json.Unmarshal(d.Body, &x) != nil || !own[x.Acct] && !(x.By != "" && mine[x.By]) {
			continue
		}
		if kind != "photo" {
			out[id] = Leaf{Kind: kind, ID: id, At: d.At, Body: d.Body}
		} else if x.Photo != "" {
			if p, err := e.DB.One("photo", x.Photo); err == nil && p.Body != nil {
				out[x.Photo] = Leaf{Kind: kind, ID: x.Photo, At: p.At, Body: p.Body}
			}
		}
	}
	return out, nil
}

func rename(b json.RawMessage, id string) (json.RawMessage, error) {
	var d map[string]json.RawMessage
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	d["id"] = raw(id)
	return json.Marshal(d)
}

// Keep writes down something this person made on the other copy, if it is still what the other copy thinks it is.
// Whatever is somebody else's stays as it is, whatever the other copy says.
func (e *Engine) Keep(login string, l Leaf) (done bool, err error) {
	login = strings.ToLower(login)
	if len(l.Body) > 8<<20 || !slices.Contains(Theirs, l.Kind) || l.ID == "" || len(l.ID) > 64 {
		return false, errors.New("that cannot be kept")
	}
	have, err := e.Mine(login, l.Kind)
	if err != nil {
		return false, err
	}
	is, had := have[l.ID]
	if Sum(is.Body) != l.Was {
		return false, nil
	}
	own := e.Eyes(login).Own
	if slices.Contains(personal, l.Kind) {
		if l.ID != Me {
			return false, errors.New("that cannot be kept")
		}
		if l.Body == nil {
			return true, e.DB.Del(l.Kind, login)
		}
		b, err := rename(l.Body, login)
		if err != nil {
			return false, err
		}
		return true, e.DB.PutAt(l.Kind, login, b, l.At)
	}
	drawer := l.Kind
	if d, err := e.DB.One(drawer, l.ID); err != nil || d.Body != nil && !had {
		return false, errors.Join(err, errors.New("that belongs to somebody else"))
	}
	switch l.Kind {
	case "trail":
		if l.Body == nil {
			return true, e.DB.Del("trail", l.ID)
		}
		var t Trail
		if err := json.Unmarshal(l.Body, &t); err != nil || t.ID != l.ID || !own[t.Acct] || len(t.Steps) > 400 {
			return false, errors.Join(err, errors.New("that trail cannot be kept"))
		}
		if d, err := e.DB.One("photo", t.Photo); t.Photo != "" && err == nil && d.Body != nil {
			if ps, _ := e.Mine(login, "photo"); ps[t.Photo].Body == nil {
				return false, errors.New("that photo belongs to somebody else")
			}
		}
		m := e.recall()
		for i := range t.Steps { // by name, because home may know the same thing under another number
			if s := &t.Steps[i]; s.Work != "" && m.works[s.Work] == nil {
				s.Work = e.work(m, Work{Kind: s.Kind, Form: s.Form, Name: s.Name, Year: s.Year}).ID
			}
		}
		m.Unlock()
		return true, e.DB.PutAt("trail", l.ID, t, l.At)
	case "photo":
		if had || l.Body == nil {
			return true, nil // a photo never changes; it goes when its trail does
		}
		ts, _ := e.Mine(login, "trail")
		for _, t := range ts {
			var x Trail
			if json.Unmarshal(t.Body, &x) == nil && x.Photo == l.ID {
				var b []byte
				if json.Unmarshal(l.Body, &b) != nil || !bytes.HasPrefix(b, []byte("\xff\xd8")) {
					return false, errors.New("that is not a photo")
				}
				return true, e.DB.PutAt("photo", l.ID, l.Body, l.At)
			}
		}
		return false, nil // its trail has not arrived yet
	case "night": // an evening happened or it did not; what the person adds to it is all that can change
		var n, x Night
		if !had || l.Body == nil {
			return had && l.Body == nil, nil
		}
		if err := errors.Join(json.Unmarshal(l.Body, &n), json.Unmarshal(is.Body, &x)); err != nil {
			return false, err
		}
		if x.Gone {
			return true, nil
		}
		if len(n.Line) > 900 {
			return false, errors.New("that is more than a few lines")
		}
		return true, e.Night(login, l.ID, func(x *Night) { x.Line, x.Private, x.Gone = n.Line, n.Private, n.Gone })
	}
	return false, nil
}

// Agree writes down on the copy that is away what came of bringing both together, if nobody changed it meanwhile.
func (e *Engine) Agree(login string, l Leaf) (bool, error) {
	login = strings.ToLower(login)
	have, err := e.Mine(login, l.Kind)
	if err != nil {
		return false, err
	}
	if Sum(have[l.ID].Body) != l.Was {
		return false, nil
	}
	id, body := l.ID, l.Body
	if slices.Contains(personal, l.Kind) {
		id = login
		if body != nil {
			if body, err = rename(body, login); err != nil {
				return false, err
			}
		}
	}
	m := e.recall()
	defer m.Unlock()
	m.loaded = m.loaded && l.Kind != "night"
	if body == nil {
		return true, e.DB.Del(l.Kind, id)
	}
	return true, e.DB.PutAt(l.Kind, id, body, l.At)
}

// Wish is a cleanup somebody chose while home was out of reach.
type Wish struct {
	ID     string    `json:"id"`
	By     string    `json:"by"`
	Name   string    `json:"name"`
	At     time.Time `json:"at"`
	Choice Choice    `json:"choice"`
	Titles []string  `json:"titles"`
	Gist   string    `json:"gist"`  // of the plan they said yes to
	Knew   []string  `json:"knew"`  // what they were told about it
	State  string    `json:"state"` // kept (not home yet), waiting (for a yes), done, no
	Why    string    `json:"why,omitempty"`
	Op     string    `json:"op,omitempty"`
}

const wishFor = 7 * 24 * time.Hour

// Gist is everything a plan would do, to the last file. Two plans with the same gist do the same.
func (p *Plan) Gist() string {
	out := []string{}
	for _, s := range p.Steps {
		out = append(out, string(raw([]any{s.Kind, s.Conn, s.Target, s.Title, s.Host, s.Path, s.Paths, s.Want, s.Data, s.Block, s.NoUndo, s.Units, s.Dest})))
	}
	slices.Sort(out)
	return artID(strings.Join(out, "\n"))
}

func (p *Plan) told() (out []string) {
	for _, b := range p.Auto {
		out = append(out, b.Text)
	}
	return append(out, p.Warn...)
}

// WishFor writes down what somebody chose on a copy that is away. Nothing happens yet.
func (e *Engine) WishFor(login, name string, c Choice) (*Wish, error) {
	p := e.Lib().Plan(c)
	if len(p.Blocks) > 0 {
		return nil, errors.New("this cannot run: " + p.Blocks[0].Text)
	}
	if len(p.Steps) == 0 {
		return nil, errors.New("there is nothing to do")
	}
	w := &Wish{ID: NewID(), By: strings.ToLower(login), Name: name, At: e.Clock(), Choice: c, Titles: p.Names, Gist: p.Gist(), Knew: p.told(), State: "kept"}
	return w, e.DB.Put("wished", w.ID, w)
}

// Grant looks at a wish at home, with a fresh look at every file. If that comes to exactly what the person saw, it
// happens. If not, it waits for them to look again. However often it is asked, it happens once.
func (e *Engine) Grant(run func() (*Plan, func() (*Op, error), error), w Wish) (*Wish, error) {
	e.wishing.Lock()
	defer e.wishing.Unlock()
	var old Wish
	if e.DB.Get("wish", w.ID, &old) == nil {
		if old.By != w.By {
			return nil, errors.New("that wish is somebody else's")
		}
		return &old, nil
	}
	w.State, w.Op, w.Why = "waiting", "", "It is not known whether this happened. Look at it once more."
	if err := e.DB.Put("wish", w.ID, w); err != nil { // before anything happens, so it can never happen twice
		return nil, err
	}
	p, do, err := run()
	switch {
	case err != nil:
		w.Why = err.Error()
	case len(p.Blocks) > 0:
		w.Why = p.Blocks[0].Text
	case e.Clock().Sub(w.At) > wishFor || w.At.After(e.Clock().Add(time.Hour)):
		w.Why = "It was chosen a while ago, so please look at it once more."
	case p.Gist() != w.Gist || slices.ContainsFunc(p.told(), func(s string) bool { return !slices.Contains(w.Knew, s) }):
		w.Why = "Something changed since you chose this, so nothing was done."
	default:
		var o *Op
		if o, err = do(); err != nil {
			w.Why = err.Error()
		} else {
			w.State, w.Why, w.Op = "done", "", o.ID
		}
	}
	return &w, e.DB.Put("wish", w.ID, w)
}

// ArtFile is where the cover of a title is, or would be.
func (e *Engine) ArtFile(key string) string { return e.artFile(artID(key)) }

func (e *Engine) ArtID(key string) string { return artID(key) }

// Paint keeps a cover that home sent.
func (e *Engine) Paint(id string, b []byte) error {
	if len(id) != 24 || strings.Trim(id, "0123456789abcdef") != "" {
		return errors.New("that is no cover")
	}
	small, _, err := shrink(b)
	if err != nil {
		return err
	}
	os.MkdirAll(e.Covers, 0o700)
	return os.WriteFile(e.artFile(id), small, 0o600)
}
