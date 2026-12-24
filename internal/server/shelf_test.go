package server

import (
	"encoding/json"
	"strings"
	"testing"
)

// What somebody leaves out of their town is nowhere in it, and the rest of the house notices nothing.
func TestEachChoosesTheirOwnTown(t *testing.T) {
	r := open(t)
	get := func(as, what string) string {
		w := r.do(as, "GET", what, nil)
		if w.Code != 200 {
			t.Fatal(what, w.Code, w.Body)
		}
		return w.Body.String()
	}
	before := get("admin", "town?zone=UTC")
	var s struct {
		Places []struct {
			ID, Name string
			N        int
		}
		N, All int
	}
	json.Unmarshal([]byte(get("viewer", "town/shelf")), &s)
	if len(s.Places) < 4 || s.N != s.All {
		t.Fatal("everything is in until somebody says otherwise", s)
	}
	for _, p := range s.Places {
		if strings.Contains(p.Name, "/") {
			t.Error("tells a viewer where on the machine things are:", p.Name)
		}
	}
	var town struct {
		Town struct{ Pier struct{ Key, Title string } }
	}
	json.Unmarshal([]byte(get("viewer", "town?zone=UTC")), &town)
	out := town.Town.Pier
	if w := r.do("viewer", "POST", "town/shelf", map[string]any{"out": []string{out.Key}, "off": []string{"kind:show"}}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	b := get("viewer", "town?zone=UTC")
	if strings.Contains(b, out.Title) || strings.Contains(b, `"kind":"show"`) {
		t.Error("still in their town")
	}
	if get("admin", "town?zone=UTC") != before {
		t.Error("it changed somebody else's town")
	}
	r.do("viewer", "POST", "game", map[string]any{"line": ""})
	w := r.do("viewer", "POST", "game", map[string]any{"line": "look at " + out.Title})
	if strings.Contains(w.Body.String(), "lives in room") {
		t.Error("the game still knows it")
	}
}
