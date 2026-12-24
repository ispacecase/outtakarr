package adapter

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
)

// Against the real programs that lab/books.py starts.
func TestLabReaders(t *testing.T) {
	if os.Getenv("LAB") == "" {
		t.Skip("set LAB=1 after lab/books.py up")
	}
	b, err := os.ReadFile("../../.cache/books.json")
	if err != nil {
		t.Skip(err)
	}
	var all map[string]struct{ URL, APIKey string }
	json.Unmarshal(b, &all)
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Minute)
	defer stop()
	for kind, x := range all {
		t.Run(kind, func(t *testing.T) {
			a := Find(kind).New(Conn{ID: kind, Kind: kind, URL: x.URL, Secret: map[string]string{"apiKey": x.APIKey}})
			p, err := a.Probe(ctx)
			t.Logf("%+v %v", p, err)
			if err != nil || p.Version == "" || len(p.Sample) == 0 {
				t.Fatal("it was not recognized")
			}
			s, err := a.Fetch(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			names, started, done, comics := []string{}, 0, 0, 0
			for _, i := range s.Items {
				if i.Name == "" || len(i.Paths) == 0 || len(i.Paths) != len(i.Sizes) || !strings.HasPrefix(i.Paths[0], "/data/") || i.Sizes[0] == 0 || len(i.Watch) == 0 {
					t.Errorf("unfinished: %+v", i)
				}
				for _, w := range i.Watch {
					if *w.Played {
						done++
					} else if *w.Percent > 0 {
						started++
					}
				}
				if i.Form == model.Comic {
					comics++
				}
				names = append(names, i.Form+"|"+i.Show+"|"+i.UnitKey+"|"+i.Name+"|"+strings.Join(i.Ties, ","))
			}
			sort.Strings(names)
			t.Logf("%d items, %d finished, %d begun, people %+v\n%s", len(s.Items), done, started, s.Users, strings.Join(names, "\n"))
			if done == 0 || started == 0 {
				t.Error("nobody has read anything")
			}
			pl := a.(Player)
			if ss, err := pl.Streams(ctx); err != nil {
				t.Error(err)
			} else {
				t.Logf("open now: %+v", ss)
			}
			if again, err := pl.Recheck(ctx, []string{s.Items[0].ID}); err != nil || len(again) != 1 || again[0].Paths[0] != s.Items[0].Paths[0] {
				t.Error(again, err)
			}
			if err := pl.Refresh(ctx, s.Items[0].Paths); err != nil {
				t.Error(err)
			}
			art := 0
			for _, i := range s.Items {
				if b, err := a.(Artist).Art(ctx, i.ID); err == nil && len(b) > 500 {
					art++
				} else if err != nil && !Missing(err) {
					t.Error(i.Name, err)
				}
			}
			t.Log("covers:", art)
			bad := Find(kind).New(Conn{ID: kind, URL: x.URL, Secret: map[string]string{"apiKey": "wrong"}})
			if _, err := bad.Probe(ctx); err == nil {
				t.Error("it let a wrong key in")
			} else {
				t.Log("wrong key:", err)
			}
		})
	}
}
