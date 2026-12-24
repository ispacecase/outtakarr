package core

import (
	"testing"

	"github.com/ispacecase/reclaimarr/internal/store"
)

// After a restart the saved views are the saved ones, without pieces of the views that come with the program.
func TestSavedViewsComeBackAsTheyWere(t *testing.T) {
	db, _ := store.Open("")
	e, _ := NewEngine(db)
	if len(e.Settings().Views) == 0 {
		t.Fatal("a new program has no views")
	}
	s := e.Settings()
	s.Views = []View{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}}
	if err := e.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	e, _ = NewEngine(db)
	if v := e.Settings().Views; len(v) != 2 || v[1].Filter != nil || v[1].Sort != "" {
		t.Errorf("%+v", v)
	}
}
