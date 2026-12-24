package core

import (
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Nobody finds out what somebody else has been watching unless that person said so. That holds for the owner too.
// The app itself knows, so that it never takes away what someone still needs, but it does not tell.

// Light ties somebody who signs in to the accounts they watch with. The owner of a house makes its sign-ins and says
// which person is who, so neither proves anything. Playing one particular title, named by the app, does.
type Light struct {
	ID    string     `json:"id"` // sign-in name, in small letters
	Accts []string   `json:"accts"`
	To    []string   `json:"to"`              // sign-in names that may see these evenings; "*" is everyone here
	Given bool       `json:"given,omitempty"` // somebody else chose their password, so nothing is shown under this name
	Lost  *time.Time `json:"lost,omitempty"`  // since when it is out
	Was   []string   `json:"was,omitempty"`   // what it was lit with until then
}

func (l *Light) shows(login string) bool {
	return slices.Contains(l.To, "*") || login != "" && slices.Contains(l.To, login)
}

func (e *Engine) Lights() []Light { ls, _ := store.All[Light](e.DB, "light"); return ls }

func (e *Engine) LightOf(login string) (l Light) {
	l.ID = strings.ToLower(login)
	e.DB.Get("light", l.ID, &l)
	return
}

func (e *Engine) SaveLight(l Light) error {
	defer e.Rebuild()
	return e.DB.Put("light", l.ID, l)
}

// Dim puts a light out, because somebody other than its owner can now sign in under that name. The evenings stay
// written down. Whoever let this person in has to do so again.
func (e *Engine) Dim(login string) {
	login = strings.ToLower(login)
	m := e.recall()
	delete(m.dares, login)
	m.Unlock()
	l := e.LightOf(login)
	l.Was = model.Uniq(append(l.Was, l.Accts...))
	l.Accts, l.To, l.Given, l.Lost = nil, nil, true, model.P(time.Now().UTC())
	e.DB.Put("light", l.ID, l)
	for _, x := range e.Lights() {
		if n := len(x.To); x.ID != login {
			if x.To = slices.DeleteFunc(x.To, func(t string) bool { return t == login }); len(x.To) != n {
				e.DB.Put("light", x.ID, x)
			}
		}
	}
	e.DB.Del("teller", login) // or somebody else would be spending their credit
	e.setAside("game", "gamewas", login)
	if e.snaps != nil { // the command line only has the database
		e.Rebuild()
	}
}

// Took notes that somebody chose a password of their own.
func (e *Engine) Took(login string) {
	if l := e.LightOf(login); l.Given {
		l.Given = false
		e.SaveLight(l)
	}
}

// lit gives an account to somebody. Evenings and trails belong to the account, so they come with it.
func (e *Engine) lit(l Light, acct string) {
	l.Accts, l.Was, l.Lost = model.Uniq(append(l.Accts, acct)), nil, nil
	e.SaveLight(l)
	if !l.Given {
		e.setAside("gamewas", "game", l.ID) // it is them again. A password proves nothing: whoever set it could sign in and set another
	}
}

// setAside moves a game out of reach, or back. Where there is one already, the one that got further stays.
func (e *Engine) setAside(from, to, login string) {
	var x, y map[string]any
	if e.DB.Get(from, login, &x) != nil || x == nil {
		return
	}
	e.DB.Get(to, login, &y)
	facts := func(g map[string]any) int { f, _ := g["f"].(map[string]any); return len(f) }
	if y == nil || facts(x) >= facts(y) {
		if e.DB.Put(to, login, x) != nil {
			return
		}
	}
	e.DB.Del(from, login)
}

// Forget removes what only one person had, when they are taken off this copy.
func (e *Engine) Forget(login string) {
	for _, k := range []string{"teller", "game", "gamewas", "shelf"} {
		e.DB.Del(k, strings.ToLower(login))
	}
}

// Alight gives the only person here the only account there is.
func (e *Engine) Alight(login, acct string) {
	l := e.LightOf(login)
	l.Given, l.Was = false, []string{acct}
	e.lit(l, acct)
}

// Eyes is what one person may see of what people here watch.
type Eyes struct {
	Own  map[string]bool   // accounts that are theirs
	See  map[string]string // accounts they may see, and whose they are
	Hush map[string]bool   // hush of evenings somebody keeps to themselves, or took out
}

func (y Eyes) sees(acct, title string) bool {
	_, ok := y.See[acct]
	return ok && (y.Own[acct] || !y.Hush[hush(acct, title)])
}

func hush(acct, title string) string { return artID("hush\x00" + acct + "\x00" + title) }

// Eyes of nobody in particular are those of the whole house: only what is shared with everyone. Everything that is
// written down once and read by several people goes by those.
func (e *Engine) Eyes(login string) Eyes {
	login = strings.ToLower(login)
	y := Eyes{Own: map[string]bool{}, See: map[string]string{}, Hush: e.hushed()}
	if login != "" && e.LightOf(login).Given {
		login = "" // whoever chose the password might be looking
	}
	for _, l := range e.Lights() {
		for _, a := range l.Accts {
			if l.ID == login {
				y.Own[a], y.See[a] = true, l.ID
			} else if l.shows(login) && y.See[a] == "" {
				y.See[a] = l.ID
			}
		}
	}
	return y
}

// Alone is the one account that watches here, if there is only one: then there is nobody to hide anything from.
func (e *Engine) Alone() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	out := ""
	for _, c := range e.conns {
		if s := e.snaps[c.ID]; s != nil && family(c.Kind) == "player" {
			for _, u := range s.Users {
				if out != "" {
					return ""
				}
				out = u.Key()
			}
		}
	}
	return out
}

// See looks at the library through somebody's eyes.
func (l *Library) See(y Eyes) *Library {
	c := *l
	c.eyes = &y
	return &c
}

// can says whether these eyes may know what a viewer did with a title.
func (y Eyes) can(v *Viewer, title string) bool {
	for _, a := range v.accts {
		if !y.sees(a, title) {
			return false
		}
	}
	return true
}

// look fills in what a row says about people, as far as these eyes may know it. What they may not know is unknown.
func (l *Library) look(r *Row, y Eyes) {
	t := ""
	if r.s != nil && r.s.T != nil {
		t = r.s.T.Key
	}
	r.Viewers, r.LastSeen, r.Percent = nil, nil, nil
	all, any := Yes, No
	for _, v := range r.full {
		if !y.can(&v, t) {
			all, any = min(all, Unknown), max(any, Unknown)
			continue
		}
		r.Viewers = append(r.Viewers, v)
		all, any = min(all, triP(v.Watched)), max(any, v.some)
		if v.Last != nil && (r.LastSeen == nil || v.Last.After(*r.LastSeen)) {
			r.LastSeen = v.Last
		}
		if v.Percent != nil && (r.Percent == nil || *v.Percent > *r.Percent) {
			r.Percent = v.Percent
		}
	}
	if len(r.full) == 0 || !r.played { // nobody to ask is not "everyone"
		all, any = Unknown, Unknown
	}
	r.All, r.Any = all.ptr(), any.ptr()
	l.reqs(r, r.s)
	r.Score, r.ScoreWhy = 0, nil
	l.score(r)
}

// through gives copies of rows as these eyes see them.
func (l *Library) through(rs []*Row, y Eyes) []*Row {
	out := make([]*Row, len(rs))
	for i, r := range rs {
		c := *r
		l.look(&c, y)
		out[i] = &c
	}
	return out
}
