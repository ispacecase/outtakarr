package demo

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/model"
)

// one gives a single title in a batch its own choices.
func one(c core.Choice, row string, f func(*core.How)) core.Choice {
	h := c.How
	f(&h)
	own := map[string]core.How{row: h}
	for k, v := range c.Own {
		own[k] = v
	}
	c.Own = own
	return c
}

func bin(rows ...string) core.Choice {
	c := with(full, rows...)
	c.Forever = false
	return c
}

func (r *rig) item(p *core.Plan, row string) core.Item {
	r.Helper()
	for _, i := range p.Items {
		if i.Row == row {
			return i
		}
	}
	r.Fatal("not in the plan:", row)
	return core.Item{}
}

func TestOneTitleTreatedDifferently(t *testing.T) {
	r := newRig(t)
	north, glass := r.row("Northbound").Key, r.row("Glass Harbor").Key
	p := r.plan(one(bin(north, glass), glass, func(h *core.How) { h.Forever, h.Manager = true, "remove" }))
	r.clean(p)
	r.totals(p, 12, 8)
	if a, b := r.item(p, north), r.item(p, glass); a.Forever || a.Own || a.Later != 8*GiB || a.Now != 0 || !b.Forever || !b.Own || b.Now != 12*GiB || b.Later != 0 {
		t.Fatalf("%+v\n%+v", a, b)
	}
	for _, s := range p.Steps {
		if want := map[string]string{"Northbound": "bin", "Glass Harbor": "delete"}[s.Name]; (s.Kind == "bin" || s.Kind == "delete") && s.Kind != want {
			t.Fatal(s.Text)
		}
		if s.Kind == "forget" && s.Name != "Glass Harbor" {
			t.Fatal(s.Text)
		}
	}
	if o := r.run(p); o.State != "done" {
		t.Fatal(o.State, o.Steps)
	}
	if n := len(r.e.Bin()); n != 2 { // Northbound's two names, and nothing of the other
		t.Fatal(n, r.e.Bin())
	}
	for _, b := range r.e.Bin() {
		if b.Title != "Northbound" {
			t.Fatal(b)
		}
	}
}

// Where two titles share something, the more careful wish wins, whichever way round it is asked.
func TestSharedThingsGetTheCarefulChoice(t *testing.T) {
	for _, flip := range []bool{false, true} {
		r := newRig(t)
		show := []part{{"Season 1/S01E01.mkv", "Season 1", []string{"S01E01"}, 2, 1080}, {"Season 1/S01E02.mkv", "Season 1", []string{"S01E02"}, 2, 1080}}
		r.thing(model.Show, "radarr-demo", "900", "Harbor County", map[string]string{"tvdb": "1"}, show...)
		r.e.SyncAll(bg)
		a, b := r.subKey("Season 1", "S01E01"), r.subKey("Season 1", "S01E02")
		if flip {
			a, b = b, a
		}
		// one wants the pack gone, the other wants to go on sharing it: the pack stays, so the download copies cannot go
		p := r.plan(one(with(full, a, b), b, func(h *core.How) { h.Jobs = "keep" }))
		if codes(p.Blocks) != "shared" {
			t.Fatal(p.Blocks)
		}
		// each has its own word for the manager, though it is one show
		p = r.plan(one(with(full, a, b), b, func(h *core.How) { h.Manager = "leave" }))
		r.clean(p)
		var told [][]string
		for _, s := range p.Steps {
			if s.Kind == "unmonitor" {
				told = append(told, s.Units)
			}
		}
		if len(told) != 1 || len(told[0]) != 1 || !strings.Contains(a, strings.TrimPrefix(told[0][0], "900")) {
			t.Fatal(told, a)
		}
		// taking a show off the list takes all of it, so one part cannot decide that for another
		p = r.plan(one(with(full, a, b), b, func(h *core.How) { h.Manager = "remove" }))
		r.clean(p)
		for _, s := range p.Steps {
			if s.Kind == "forget" || s.Kind == "exclude" {
				t.Fatal(s.Text)
			}
		}
		// one for good, one through the bin: each its own file
		p = r.plan(one(with(full, a, b), b, func(h *core.How) { h.Forever = false }))
		r.clean(p)
		r.totals(p, 2, 2)
		if o := r.run(p); o.State != "done" {
			t.Fatal(o.State, o.Steps)
		}
	}
}

// A file that belongs to two picked things is deleted for good only if both say so.
func TestOneFileTwoWishes(t *testing.T) {
	r := newRig(t)
	r.thing(model.Show, "radarr-demo", "900", "Harbor County", map[string]string{"tvdb": "1"}, part{"Season 1/S01E03-E04.mkv", "Season 1", []string{"S01E03", "S01E04"}, 4, 1080})
	r.e.SyncAll(bg)
	a, b := r.subKey("Season 1", "S01E03"), r.subKey("Season 1", "S01E04")
	p := r.plan(one(with(full, a, b), b, func(h *core.How) { h.Forever = false }))
	r.clean(p)
	r.totals(p, 0, 4)
	if r.item(p, a).Forever || r.item(p, b).Forever {
		t.Fatal("said to be deleted for good, and is not")
	}
	p = r.plan(one(with(full, a, b), b, func(h *core.How) { h.Copies = []string{"download"} }))
	for _, s := range p.Steps {
		if s.Kind == "delete" && strings.Contains(s.Path, "/library/") {
			t.Fatal("a library file somebody wanted to keep would go:", s.Text)
		}
	}
}

func TestNothingToDoForOne(t *testing.T) {
	r := newRig(t)
	north, glass := r.row("Northbound").Key, r.row("Glass Harbor").Key
	idle := func(h *core.How) { *h = core.How{Jobs: "keep", Manager: "leave"} }
	p := r.plan(one(with(full, north, glass), glass, idle))
	if len(p.Blocks) != 1 || p.Blocks[0].Row != glass || p.Blocks[0].Code != "empty" {
		t.Fatal(p.Blocks)
	}
	if p := r.plan(one(with(full, north, glass), glass, func(h *core.How) { h.Jobs = "shred" })); codes(p.Blocks) != "unclear" || len(p.Steps) > 0 {
		t.Fatal(p.Blocks, p.Steps)
	}
	// choices for something that was not picked change nothing
	a, b := r.plan(with(full, north)), r.plan(one(with(full, north), glass, idle))
	if fmt.Sprint(a.Steps) != fmt.Sprint(b.Steps) || a.Digest != b.Digest {
		t.Fatal("something not picked had a say")
	}
}

// Files on a disk we cannot reach are deleted by the program that owns them, and that is always for good. Every title
// they belong to has to say so, or the page would not ask for the extra yes.
func TestDeletedByTheProgramItself(t *testing.T) {
	r := newRig(t)
	s := r.e.Settings()
	s.Roots = nil // no folders on the machine the programs run on
	r.e.SaveSettings(s)
	for _, id := range []string{"radarr-demo", "rtorrent-demo"} {
		c, _ := r.e.Conn(id)
		c.Host = "elsewhere"
		r.e.SaveConn(c)
	}
	r.e.SyncAll(bg)
	k := r.row("Glass Harbor").Key
	p := r.plan(with(full, k))
	data := false
	for _, s := range p.Steps {
		data = data || s.Data || s.Kind == "askfile"
	}
	if !data {
		t.Fatal("setup is wrong", p.Steps, p.Blocks)
	}
	if !r.item(p, k).Forever {
		t.Fatal("deleted for good, and the title does not say it")
	}
	if p := r.plan(bin(k)); !strings.Contains(codes(p.Blocks), "remote") {
		t.Fatal("a recycle bin was promised where there is none", p.Blocks)
	}
}
