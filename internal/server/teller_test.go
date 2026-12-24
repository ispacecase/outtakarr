package server

import (
	"testing"

	"github.com/ispacecase/outtakarr/internal/tale"
)

// Somebody's own key and game are for them, and not for whoever has their name or their password next.
func TestAKeyDoesNotOutliveItsOwner(t *testing.T) {
	r := open(t)
	db := r.s.E.DB
	give := func() {
		db.Put("teller", "vic", storyteller{ID: "vic", Company: "made-up"})
		g := tale.New("vic")
		g.F["mine"] = "1"
		db.Put("game", "vic", g)
	}
	there := func(kind string) bool {
		var m map[string]any
		db.Get(kind, "vic", &m)
		return m != nil
	}
	role := map[string]any{"name": "Vic", "role": "viewer", "password": "another-made-up-one"}

	give()
	if w := r.do("admin", "POST", "user", role); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if there("teller") || there("game") {
		t.Error("an admin who sets a password gets what was theirs")
	}
	w := r.do("", "POST", "login", map[string]any{"Name": "vic", "Password": "another-made-up-one"})
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	r.c["viewer"] = w.Result().Cookies()[0]
	if w := r.do("viewer", "POST", "password", map[string]any{"Old": "another-made-up-one", "New": "their-own-made-up"}); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if there("game") || there("teller") {
		t.Error("whoever set the password could sign in and set another, and get what was theirs")
	}
	r.s.E.Alight("vic", "plex:somebody") // they played the title they were asked to
	if !there("game") || there("teller") || there("gamewas") {
		t.Error("once it is them, the game comes back and the key does not")
	}

	give()
	if err := r.s.Reset("vic", "from-the-command-line"); err != nil {
		t.Fatal(err)
	}
	if there("teller") || there("game") {
		t.Error("the command line leaves it behind")
	}

	give()
	if w := r.do("admin", "POST", "user/drop", map[string]any{"Name": "Vic"}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if there("teller") || there("game") || there("gamewas") {
		t.Error("something is left of somebody who is gone")
	}
	if w := r.do("admin", "POST", "user", role); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if there("teller") || there("game") {
		t.Error("a new person with an old name found something")
	}
}
