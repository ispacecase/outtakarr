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

	r.s.E.Took("vic")
	r.s.E.Alight("vic", "plex|vic")
	give()
	late := *r.s.who(r.req("viewer", "GET", "game", nil)) // is waiting for an answer from far away
	if w := r.do("admin", "POST", "user", role); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if r.s.own(&late, "teller", storyteller{ID: "vic"}) == nil || r.s.own(&late, "game", tale.New("vic")) == nil {
		t.Error("something of theirs was written after the name had gone to somebody else")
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
	proves := func(acct string) { r.s.E.Alight("vic", acct) } // plays the title they were asked to
	proves("plex|whoever took the name")
	if there("game") {
		t.Error("an account of their own opened somebody else's things")
	}
	db.Put("game", "vic", tale.New("vic"))
	r.do("admin", "POST", "user", role)
	r.s.E.Took("vic")
	proves("plex|whoever took the name")
	if g := r.s.game("vic"); g.F["mine"] != "" {
		t.Error("trying twice opened somebody else's things")
	}
	proves("plex|vic")
	if !there("game") || r.s.game("vic").F["mine"] == "" || there("teller") {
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
	if there("teller") || there("game") {
		t.Error("something is left of somebody who is gone")
	}
	if w := r.do("admin", "POST", "user", role); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if there("teller") || there("game") {
		t.Error("a new person with an old name found something")
	}
	if w := r.do("admin", "POST", "user/drop", map[string]any{"Name": " ann "}); w.Code == 200 {
		t.Error("a space got past the last admin")
	}
	if w := r.do("admin", "POST", "user", map[string]any{"name": "vic|x", "role": "viewer", "password": "another-made-up-one"}); w.Code == 200 {
		t.Error("a name could be made that leads into somebody's things")
	}
}
