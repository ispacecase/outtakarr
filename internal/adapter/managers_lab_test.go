package adapter

import (
	"os"
	"testing"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// TestLabManagers exercises every real manager that is up: read, stop watching and watch again, block and
// unblock, and take a title off the list and put it back with its settings, without touching a single file.
func TestLabManagers(t *testing.T) {
	cs := labConns(t)
	for _, id := range []string{"radarr", "radarr4k", "sonarr", "lidarr", "readarr", "whisparr", "whisparr3"} {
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
			t.Logf("%s %s %v", p.Product, p.Version, p.Notes)
			s, err := a.Fetch(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			m := a.(Manager)
			var pick *model.Title
			for i := range s.Titles {
				x := &s.Titles[i]
				if len(x.Files) == 0 {
					continue
				}
				t.Logf("%s (%d) %s mon=%v units=%d files=%d profile=%d ids=%v", x.Name, x.Year, x.Kind, v(x.Monitored), len(x.Units), len(x.Files), x.ProfileID, x.IDs)
				for _, f := range x.Files {
					l, ok := model.Translate(c.Mappings, f.Path)
					if st, err := os.Stat(l); !ok || err != nil || st.Size() != f.Size {
						t.Error("file does not match the disk:", l, err)
					}
				}
				for _, u := range x.Units[:min(2, len(x.Units))] {
					t.Logf("   unit %+v", u)
				}
				pick = x
			}
			if pick == nil {
				t.Fatal("no title with files")
			}
			var units []string
			for _, u := range pick.Units {
				if u.GroupID == pick.Units[0].GroupID || pick.Kind == model.Show {
					units = append(units, u.ID)
				}
			}
			on := func() (bool, []bool) {
				x, err := m.Title(ctx, pick.ID)
				if err != nil || x == nil {
					t.Fatal(x, err)
				}
				var us []bool
				for _, u := range x.Units {
					us = append(us, u.Monitored != nil && *u.Monitored)
				}
				return x.Monitored != nil && *x.Monitored, us
			}
			for _, want := range []bool{false, true} {
				if err := m.SetMonitored(ctx, *pick, nil, want); err != nil {
					t.Fatal("watching:", want, err)
				}
				until(t, "watching set", func() bool { g, _ := on(); return g == want })
			}
			if len(units) > 1 && pick.Kind == model.Show {
				units = units[:1]
			}
			if len(pick.Units) > 1 {
				if err := m.SetMonitored(ctx, *pick, units, false); err != nil {
					t.Fatal("one part:", err)
				}
				until(t, "one part off", func() bool {
					_, us := on()
					off := 0
					for _, u := range us {
						if !u {
							off++
						}
					}
					return off >= 1
				})
				if err := m.SetMonitored(ctx, *pick, units, true); err != nil {
					t.Fatal(err)
				}
			}
			for _, want := range []bool{true, false} {
				if Find(c.Kind).BlocksOnlyRemoved {
					break
				}
				f := m.Exclude
				if !want {
					f = m.Unexclude
				}
				if err := f(ctx, *pick); err != nil {
					t.Fatal("blocking", want, err)
				}
				until(t, "block set", func() bool { g, err := m.Excluded(ctx, *pick); return err == nil && g == want })
			}
			raw, err := m.Raw(ctx, pick.ID)
			if err != nil {
				t.Fatal(err)
			}
			if err := m.RemoveTitle(ctx, pick.ID, Find(c.Kind).BlocksOnlyRemoved); err != nil {
				t.Fatal("take off:", err)
			}
			until(t, "off the list", func() bool { x, err := m.Title(ctx, pick.ID); return x == nil && err == nil })
			for _, f := range pick.Files {
				l, _ := model.Translate(c.Mappings, f.Path)
				if _, err := os.Stat(l); err != nil {
					t.Fatal("a file went too:", err)
				}
			}
			until(t, "blocked only if asked", func() bool {
				ex, err := m.Excluded(ctx, *pick)
				return err == nil && ex == Find(c.Kind).BlocksOnlyRemoved
			})
			if err := m.Unexclude(ctx, *pick); err != nil {
				t.Fatal(err)
			}
			if c.Kind[0] == 'w' {
				t.Log("putting back needs Whisparr's own catalogue, which does not know a made-up entry")
				return
			}
			nid, err := m.PutBack(ctx, raw)
			if err != nil {
				t.Fatal("put back:", err)
			}
			if err := m.Rescan(ctx, nid); err != nil {
				t.Fatal("rescan:", err)
			}
			until(t, "back with its files", func() bool {
				x, err := m.Title(ctx, nid)
				return err == nil && x != nil && len(x.Files) == len(pick.Files) && x.ProfileID == pick.ProfileID
			})
			t.Log("taken off and put back with its files")
		})
	}
}
