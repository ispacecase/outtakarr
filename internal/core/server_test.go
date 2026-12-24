package core

import (
	"slices"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

// A connection that starts speaking to another server gives nobody there somebody else's evenings, and takes none away.
func TestAnotherServer(t *testing.T) {
	db, _ := store.Open("")
	e, err := NewEngine(db)
	if err != nil {
		t.Fatal(err)
	}
	c := adapter.Conn{ID: "p", Kind: "plex", URL: "http://a"}
	see := func(machine string) {
		if err := e.sameServer(c, &model.Snapshot{Machine: machine}); err != nil {
			t.Fatal(err)
		}
	}
	see("one")
	e.SaveLight(Light{ID: "ann", Accts: []string{"p|1", "q|1"}})
	m := e.recall()
	m.works["w"] = &Work{ID: "w", Key: "k", Name: "Film"}
	m.nights["n"] = &Night{ID: "n", Acct: "p|1", Work: "w", End: time.Now(), Hush: hush("p|1", "k")}
	m.dares = map[string]*Dare{"ben": {Acct: "p|2"}}
	m.Unlock()
	see("one") // nothing happens
	see("")    // it did not say; that is no reason to doubt it
	if !e.Eyes("ann").Own["p|1"] {
		t.Fatal("lost without a reason")
	}
	m.nights["gone"] = &Night{ID: "gone", K: nightKey("p|1", "w2", ""), By: artID("p|1"), Gone: true, Hush: hush("p|1", "k")}
	one := func(gone bool) *Night {
		for _, n := range m.nights {
			if n.Gone == gone {
				return n
			}
		}
		t.Fatal("an evening is missing")
		return nil
	}
	see("two")
	own := e.Eyes("ann").Own
	if own["p|1"] || !own["q|1"] || len(own) != 2 {
		t.Fatal(own)
	}
	n := one(false)
	if n.Acct == "p|1" || !own[n.Acct] || n.K != nightKey(n.Acct, "w", "") {
		t.Fatal("the evening did not stay with whose it was", n.Acct, own)
	}
	if y := e.Eyes("ann"); !y.Hush[hush(n.Acct, "k")] || y.Hush[hush("p|1", "k")] {
		t.Fatal("what was to be kept quiet is not")
	}
	if len(m.byK[nightKey("p|1", "w2", "")]) != 0 {
		t.Fatal("somebody else's evening would be taken for the forgotten one")
	}
	if !e.doubted("p") {
		t.Fatal("trusted before an answer was taken in")
	}
	see("one") // the address was a mistake, and is put right
	if !e.Eyes("ann").Own["p|1"] || one(false).Acct != "p|1" || one(true).K != nightKey("p|1", "w2", "") || one(true).Hush != hush("p|1", "k") {
		t.Fatal("not everything came back")
	}
	if len(m.dares) != 0 {
		t.Fatal("a question about the old server is still open")
	}
	// one that never says who it is, at another address
	c.ID = "x"
	see("")
	e.SaveLight(Light{ID: "cy", Accts: []string{"x|1"}})
	see("")
	if !slices.Contains(e.LightOf("cy").Accts, "x|1") {
		t.Fatal("the same address is the same server")
	}
	c.URL = "http://b"
	see("")
	if slices.Contains(e.LightOf("cy").Accts, "x|1") {
		t.Fatal("another address may be another server")
	}
}

// What was asked before a connection was changed is not an answer about the new one, and doubt outlives a restart.
func TestLateAnswer(t *testing.T) {
	db, _ := store.Open("")
	e, _ := NewEngine(db)
	c := adapter.Conn{ID: "p", Kind: "folder", Name: "p", Options: map[string]string{"folder": t.TempDir()}}
	if err := e.SaveConn(c); err != nil {
		t.Fatal(err)
	}
	was, _ := e.Conn("p")
	c.Name = "q"
	e.SaveConn(c)
	if err := e.accept(was, &model.Snapshot{Machine: "one"}, false); err != errStale || !e.doubted("p") || e.Machine("p") != "" {
		t.Fatal(err)
	}
	again, _ := NewEngine(db)
	again.Load(t.Context())
	if !again.doubted("p") {
		t.Fatal("the doubt was forgotten")
	}
	now, _ := e.Conn("p")
	if err := e.accept(now, &model.Snapshot{Machine: "one", Users: []model.User{{Conn: "p", ID: "1"}}, Items: make([]model.Item, 30)}, false); err != nil || e.doubted("p") {
		t.Fatal(err)
	}
	// another server, with so little in it that it has to wait for an answer
	if err := e.accept(now, &model.Snapshot{Machine: "two", Users: []model.User{{Conn: "p", ID: "1"}}}, false); err == nil || !e.doubted("p") || len(e.snaps["p"].Users) != 0 || len(e.snaps["p"].Items) != 30 {
		t.Fatal("the old people are still there, or the old files are not", err)
	}
	if err := e.Believe("p"); err != nil || e.doubted("p") || len(e.snaps["p"].Users) != 1 {
		t.Fatal(err)
	}
}
