package merge

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

func TestDocs(t *testing.T) {
	for _, x := range []struct{ why, base, here, there, want string }{
		{"only here", `{"a":1}`, `{"a":2}`, `{"a":1}`, `{"a":2}`},
		{"only there", `{"a":1}`, `{"a":1}`, `{"a":3}`, `{"a":3}`},
		{"different fields", `{"a":1,"b":1}`, `{"a":2,"b":1}`, `{"a":1,"b":2}`, `{"a":2,"b":2}`},
		{"the same field, last wins", `{"a":1}`, `{"a":2}`, `{"a":3}`, `{"a":2}`},
		{"both wrote a line", `{"line":""}`, `{"line":"rain"}`, `{"line":"Nora laughed"}`, `{"line":"Nora laughed\nrain"}`},
		{"one wrote more", `{"line":"rain"}`, `{"line":"rain all night"}`, `{"line":"rain"}`, `{"line":"rain all night"}`},
		{"taken off here", `{"no":["x","y"]}`, `{"no":["y"]}`, `{"no":["x","y","z"]}`, `{"no":["y","z"]}`},
		{"steps on both", `{"steps":[{"name":"a"}]}`, `{"steps":[{"name":"a"},{"name":"b"}]}`, `{"steps":[{"name":"a","note":"hi"},{"name":"c"}]}`, `{"steps":[{"name":"a","note":"hi"},{"name":"b"},{"name":"c"}]}`},
		{"thrown away, not touched", `{"a":1}`, ``, `{"a":1}`, ``},
		{"thrown away here, changed there", `{"a":1}`, ``, `{"a":2}`, `{"a":2}`},
		{"new on both", ``, `{"f":{"x":"1"}}`, `{"f":{"y":"1"}}`, `{"f":{"x":"1","y":"1"}}`},
		{"big numbers stay whole", `{"n":1}`, `{"n":9007199254740993}`, `{"n":1}`, `{"n":9007199254740993}`},
	} {
		b := func(s string) []byte {
			if s == "" {
				return nil
			}
			return []byte(s)
		}
		got, err := Docs(b(x.base), b(x.here), b(x.there), true)
		if err != nil || string(got) != x.want {
			t.Errorf("%s: %s, want %s (%v)", x.why, got, x.want, err)
		}
	}
}

// Whatever two sides do, nothing that either added is missing, nothing that one threw away and the other left alone comes
// back, and both sides end up with the same.
func TestNothingIsLost(t *testing.T) {
	d := rand.New(rand.NewPCG(1, 2))
	type doc struct {
		F     map[string]string   `json:"f"`
		Steps []map[string]string `json:"steps"`
	}
	enc := func(x doc) []byte { b, _ := json.Marshal(x); return b }
	for round := range 3000 {
		mk := func() doc { return doc{map[string]string{}, []map[string]string{}} }
		base := mk()
		for i := range d.IntN(6) {
			base.F[fmt.Sprint("b", i)] = "0"
			base.Steps = append(base.Steps, map[string]string{"id": fmt.Sprint("b", i)})
		}
		side := func(n string) (x doc, added, dropped []string) {
			x = mk()
			for k, v := range base.F {
				x.F[k] = v
			}
			for _, s := range base.Steps {
				if d.IntN(4) == 0 {
					dropped = append(dropped, s["id"])
				} else {
					x.Steps = append(x.Steps, s)
				}
			}
			for i := range d.IntN(4) {
				k := fmt.Sprint(n, i)
				x.F[k] = n
				x.Steps = slices.Insert(x.Steps, d.IntN(len(x.Steps)+1), map[string]string{"id": k})
				added = append(added, k)
			}
			return
		}
		a, plusA, minusA := side("h")
		b, plusB, minusB := side("t")
		m, err := Docs(enc(base), enc(a), enc(b), true)
		n, _ := Docs(enc(base), enc(b), enc(a), false)
		if err != nil || string(m) != string(n) {
			t.Fatalf("%d: two sides, two answers: %s / %s", round, m, n)
		}
		var got doc
		json.Unmarshal(m, &got)
		ids := []string{}
		for _, s := range got.Steps {
			ids = append(ids, s["id"])
		}
		for _, k := range append(plusA, plusB...) {
			if got.F[k] == "" || !slices.Contains(ids, k) {
				t.Fatal("lost", k, ids)
			}
		}
		for _, k := range append(minusA, minusB...) {
			if slices.Contains(ids, k) {
				t.Fatal("came back", k)
			}
		}
		if u := slices.Compact(slices.Sorted(slices.Values(ids))); len(u) != len(ids) {
			t.Fatal("twice", ids)
		}
		again, _ := Docs(m, m, m, true)
		var x, y any
		json.Unmarshal(m, &x)
		json.Unmarshal(again, &y)
		if !reflect.DeepEqual(x, y) {
			t.Fatal("not settled")
		}
	}
}
