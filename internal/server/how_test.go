package server

import (
	"encoding/json"
	"testing"

	"github.com/ispacecase/reclaimarr/internal/core"
)

func TestWhatACleanupStartsFrom(t *testing.T) {
	r := open(t)
	me := func(as string) (x struct {
		How     *core.How
		BinDays int
	}) {
		json.Unmarshal(r.do(as, "GET", "me", nil).Body.Bytes(), &x)
		return
	}
	if h := me("operator").How; h == nil || h.Forever || h.Jobs != "remove" || h.Manager != "unmonitor" || h.Block || len(h.Copies) != 3 || me("operator").BinDays != 14 {
		t.Fatalf("%+v", h)
	}
	if me("viewer").How != nil {
		t.Fatal("a viewer cannot clean up, so there is nothing to tell them")
	}
	mine := core.How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Forever: true, Manager: "remove", Block: true}
	if w := r.do("operator", "POST", "how", mine); w.Code != 403 {
		t.Fatal(w.Code)
	}
	for _, bad := range []core.How{{}, {Jobs: "keep", Manager: "leave"}, {Jobs: "shred"}, {Jobs: "remove", Copies: []string{"everything"}}} {
		if w := r.do("admin", "POST", "how", bad); w.Code != 400 {
			t.Fatal(bad, w.Code, w.Body)
		}
	}
	if w := r.do("admin", "POST", "how", mine); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if h := me("operator").How; !h.Forever || h.Manager != "remove" || !h.Block {
		t.Fatalf("%+v", h)
	}
	// it is only where the page starts: a cleanup does what it is told, never what is usual
	row := r.s.E.Lib().Rows("title")[0].Key
	p, err := r.s.E.Preview(t.Context(), "ann", core.Choice{Rows: []string{row}, How: core.How{Copies: []string{"download", "library"}, Jobs: "remove"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Steps {
		if s.Kind == "delete" || s.Kind == "forget" || s.Kind == "exclude" {
			t.Fatal("the usual choices were added to one that did not ask:", s.Text)
		}
	}
}
