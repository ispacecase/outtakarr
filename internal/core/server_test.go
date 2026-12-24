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
	see("two")
	own := e.Eyes("ann").Own
	if own["p|1"] || !own["q|1"] || len(own) != 2 {
		t.Fatal(own)
	}
	n := m.nights["n"]
	if n.Acct == "p|1" || !own[n.Acct] || n.Hush != hush(n.Acct, "k") {
		t.Fatal("the evening did not stay with whose it was", n.Acct, own)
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
