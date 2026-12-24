package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// TestLabClients runs the same exercise on every real download program that is up: read, stop, remove one
// download while keeping its files, repeat the removal, put it back where that is possible.
func TestLabClients(t *testing.T) {
	cs := labConns(t)
	for _, id := range []string{"transmission", "deluge", "rtorrent", "rutorrent", "utorrent", "biglybt", "sabnzbd", "nzbget"} {
		c, ok := cs[id]
		if !ok {
			continue
		}
		t.Run(id, func(t *testing.T) {
			a := Find(c.Kind).New(c)
			p, err := a.Probe(ctx)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s %s %v %v %v", p.Product, p.Version, p.Can, p.Notes, p.Sample)
			s, err := a.Fetch(ctx, nil)
			if err != nil || len(s.Jobs) == 0 {
				t.Fatal(err, len(s.Jobs))
			}
			raw, _ := json.Marshal(s)
			if strings.Contains(string(raw), "PASSKEY") {
				t.Fatal("a tracker passkey got through")
			}
			usenet := s.Jobs[0].Usenet
			var victim model.Job
			for _, j := range s.Jobs {
				t.Logf("%s | %s | %s done=%v size=%d ratio=%v up=%v seed=%v added=%v doneAt=%v cat=%q trk=%v seeders=%v files=%d", j.ID, j.Name, j.State, j.Complete, j.Size, v(j.Ratio), v(j.Uploaded), v(j.SeedSecs), j.AddedAt, j.DoneAt, j.Category, j.Trackers, v(j.Seeders), len(j.Files))
				if !j.Complete || j.Size == 0 {
					t.Error("should be complete with a size")
				}
				if !usenet {
					if len(j.Trackers) != 1 || j.Trackers[0] != "hub" {
						t.Error("tracker", j.Trackers)
					}
					for _, f := range j.Files {
						l, ok := model.Translate(c.Mappings, f.Path)
						if st, err := os.Stat(l); !ok || err != nil || st.Size() != f.Size {
							t.Error("file does not match the disk:", l, err)
						}
					}
				}
				victim = j
			}
			if !usenet && !victim.FilesKnown {
				t.Fatal("files are not known")
			}
			d := a.(Downloads)
			one, err := d.Job(ctx, victim.ID)
			if err != nil || one == nil || one.Name != victim.Name {
				t.Fatal("asking for one:", one, err)
			}
			if x, err := d.Job(ctx, strings.Repeat("0", 40)); x != nil || err != nil {
				t.Fatal("asking for a missing one:", x, err)
			}
			if err := d.RemoveJob(ctx, "", false); err == nil {
				t.Fatal("an empty id was accepted")
			}
			var meta []byte
			re, can := a.(Rejoin)
			if can && !usenet {
				if meta, err = re.ExportJob(ctx, victim.ID); err != nil {
					t.Log("cannot save the torrent file:", err)
				}
			}
			if !usenet {
				if err := d.StopJob(ctx, victim.ID); err != nil {
					t.Fatal("stop:", err)
				}
				until(t, "stopped", func() bool { j, _ := d.Job(ctx, victim.ID); return j != nil && j.State == "stopped" })
			}
			if os.Getenv("KEEP") != "" {
				return
			}
			if err := d.RemoveJob(ctx, victim.ID, false); err != nil {
				t.Fatal("remove:", err)
			}
			until(t, "gone", func() bool { j, err := d.Job(ctx, victim.ID); return j == nil && err == nil })
			time.Sleep(time.Second)
			look := victim.Files
			if usenet {
				look = []model.JobFile{{Path: victim.Dir}}
			}
			for _, f := range look {
				l, _ := model.Translate(c.Mappings, f.Path)
				if _, err := os.Stat(l); err != nil {
					t.Fatal("the file went too:", err)
				}
			}
			s2, err := a.Fetch(ctx, s)
			if err != nil || len(s2.Jobs) != len(s.Jobs)-1 {
				t.Fatal("others were touched", err, len(s2.Jobs))
			}
			_ = d.RemoveJob(ctx, victim.ID, false) // a repeat may complain but must not touch anything else
			if s2, err = a.Fetch(ctx, s); err != nil || len(s2.Jobs) != len(s.Jobs)-1 {
				t.Fatal("the repeat touched others", err)
			}
			if len(meta) > 0 {
				if err := re.AddJob(ctx, meta, victim); err != nil {
					t.Fatal("put back:", err)
				}
				until(t, "back and complete", func() bool {
					j, _ := d.Job(ctx, victim.ID)
					return j != nil && j.Complete && len(j.Files) > 0 && j.Files[0].Path == victim.Files[0].Path
				})
				t.Log("put back and complete")
			}
			// wrong sign-in
			w := c
			w.Secret = map[string]string{"password": "wrong", "apiKey": "wrong"}
			if len(c.Secret) > 0 && id != "rtorrent" && id != "rutorrent" && id != "biglybt" {
				if _, err := Find(c.Kind).New(w).Probe(ctx); !errors.Is(err, ErrAuth) {
					t.Error("a wrong password gave:", err)
				}
			}
		})
	}
}

var ctx = context.Background()

func v[T any](p *T) any {
	if p == nil {
		return "?"
	}
	return *p
}

func until(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 40; i++ {
		if f() {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatal("never became:", what)
}
