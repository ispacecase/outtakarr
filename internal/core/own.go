package core

import (
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/store"
)

// Whatever belongs to one person is written under their sign-in name. Names and passwords change hands, so all of it
// is listed here, and put away, given back or thrown out together.
var personal = []string{"game", "flat", "shelf", "down"}

// held is where things wait for whoever watches with this account. A password proves nothing, as whoever set it can
// sign in and set another, and proving an account of one's own proves nothing about somebody else's things. No sign-in
// name can have that line in it, and what waits is in a drawer of its own, where nobody's name leads.
const waiting = "waiting-"

func held(login, acct string) string { return login + "|" + artID("held\x00"+acct) }

// PutAway takes somebody's things out of reach, because somebody else can sign in under that name from now on. What
// they were in the middle of waits for them. A key to a company's AI does not: it is somebody's money.
func (e *Engine) PutAway(login string, accts []string) {
	acct := ""
	if len(accts) > 0 {
		acct = accts[0]
	}
	e.DB.Del("teller", login)
	for _, k := range personal {
		e.move(k, waiting+k, login, held(login, acct))
	}
	e.letters(login, held(login, acct))
}

// GiveBack is for when it is certain that they are who they were.
func (e *Engine) GiveBack(login, acct string) {
	for _, k := range personal {
		e.move(waiting+k, k, held(login, acct), login)
	}
	e.letters(held(login, acct), login)
}

// Forget removes everything of somebody who is taken off this copy. Letters they sent and that were found stay with
// whoever found them, without a name.
func (e *Engine) Forget(login string) {
	login = strings.ToLower(login)
	e.DB.Del("teller", login)
	theirs := func(v any) bool {
		s, _ := v.(string)
		s, _, _ = strings.Cut(s, "|")
		return s == login
	}
	for _, k := range personal {
		e.DB.Del(k, login)
		ds, _ := store.All[map[string]any](e.DB, waiting+k)
		for _, d := range ds {
			if id, _ := d["id"].(string); theirs(id) {
				e.DB.Del(waiting+k, id)
			}
		}
	}
	ls, _ := store.All[map[string]any](e.DB, "letter")
	for _, l := range ls {
		id, _ := l["id"].(string)
		got, _ := l["got"].(string)
		switch {
		case theirs(l["to"]) || theirs(got), theirs(l["from"]) && got == "":
			e.DB.Del("letter", id)
		case theirs(l["from"]):
			l["from"] = ""
			e.DB.Put("letter", id, l)
		}
	}
	e.DB.Del("light", login)
}

// move leaves the fuller of two where there are two, so nothing long is ever replaced by something just begun.
func (e *Engine) move(was, is, from, to string) {
	var x, y map[string]any
	if e.DB.Get(was, from, &x) != nil || x == nil {
		return
	}
	e.DB.Get(is, to, &y)
	size := func(m map[string]any) (n int) {
		for _, v := range m {
			switch v := v.(type) {
			case map[string]any:
				n += len(v)
			case []any:
				n += len(v)
			}
		}
		return n
	}
	if y == nil || size(x) >= size(y) {
		x["id"] = to
		if e.DB.Put(is, to, x) != nil {
			return
		}
	}
	e.DB.Del(was, from)
}

func (e *Engine) letters(from, to string) {
	ls, _ := store.All[map[string]any](e.DB, "letter")
	for _, l := range ls {
		hit := false
		for _, k := range []string{"from", "to", "got"} {
			if l[k] == from {
				l[k], hit = to, true
			}
		}
		if xs, ok := l["aside"].([]any); ok {
			if i := slices.Index(xs, any(from)); i >= 0 {
				xs[i], hit = to, true
			}
		}
		if id, _ := l["id"].(string); hit && id != "" {
			e.DB.Put("letter", id, l)
		}
	}
}
