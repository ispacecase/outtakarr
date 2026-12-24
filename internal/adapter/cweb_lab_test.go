package adapter

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// app.db here was made by a real Calibre-Web that ran next to a real Calibre library.
func TestLabCalibreWeb(t *testing.T) {
	if os.Getenv("LAB") == "" {
		t.Skip("needs the lab")
	}
	at, _ := filepath.Abs("../../.cache")
	a := Find("calibre").New(Conn{ID: "c", Kind: "calibre", Options: map[string]string{"folder": at + "/calibre", "web": at + "/cweb/app.db"}})
	if _, err := a.Probe(context.Background()); err != nil {
		t.Fatal(err)
	}
	s, err := a.Fetch(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(s.Users)
	read, begun, not := 0, 0, 0
	for _, i := range s.Items {
		w := i.Watch["1"]
		switch {
		case w.Played != nil && *w.Played:
			read++
			t.Log("read", i.Name)
		case w.Percent == nil && w.Last != nil:
			begun++
			t.Log("begun", i.Name)
		default:
			not++
		}
	}
	if read != 1 || begun != 1 || not != len(s.Items)-2 {
		t.Fatal(read, begun, not)
	}
}
