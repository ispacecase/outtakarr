package adapter

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// LabConns reads the running lab's connections. Tests that need it are skipped when the lab is not up.
func labConns(t *testing.T) map[string]Conn {
	if os.Getenv("LAB") == "" {
		t.Skip("lab not requested")
	}
	b, err := os.ReadFile("../../lab/.data/lab.json")
	if err != nil {
		t.Skip("no lab")
	}
	var raw map[string]struct {
		Kind, URL, Username, Password, APIKey string
		Mappings                              []model.Mapping
		Options                               map[string]string
	}
	json.Unmarshal(b, &raw)
	out := map[string]Conn{}
	for n, c := range raw {
		out[n] = Conn{ID: n, Kind: c.Kind, Name: n, URL: c.URL, User: c.Username, Mappings: c.Mappings, Options: c.Options, Secret: map[string]string{"password": c.Password, "apiKey": c.APIKey}}
	}
	return out
}

func TestLabRead(t *testing.T) {
	only := os.Getenv("LAB")
	for n, c := range labConns(t) {
		if only != "all" && !strings.Contains(","+only+",", ","+n+",") {
			continue
		}
		t.Run(n, func(t *testing.T) {
			a, err := New(c)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			p, err := a.Probe(ctx)
			t.Logf("probe %+v %v", p, err)
			if err != nil {
				t.Fatal(err)
			}
			s, err := a.Fetch(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("jobs %d titles %d items %d users %d requests %d plays %d queue %d events %d", len(s.Jobs), len(s.Titles), len(s.Items), len(s.Users), len(s.Requests), len(s.Plays), len(s.Queue), len(s.Events))
			show := func(v any) {
				b, _ := json.Marshal(v)
				if len(b) > 1500 {
					b = b[:1500]
				}
				t.Log(string(b))
			}
			for i := range s.Jobs[:min(1, len(s.Jobs))] {
				show(s.Jobs[i])
			}
			for i := range s.Titles[:min(1, len(s.Titles))] {
				show(s.Titles[i])
			}
			for i := range s.Items[:min(1, len(s.Items))] {
				show(s.Items[i])
			}
			for i := range s.Requests[:min(1, len(s.Requests))] {
				show(s.Requests[i])
			}
			for i := range s.Plays[:min(1, len(s.Plays))] {
				show(s.Plays[i])
			}
			if b, _ := json.Marshal(s); strings.Contains(string(b), "PASSKEY") {
				t.Fatal("a tracker key leaked into the snapshot")
			}
		})
	}
}
