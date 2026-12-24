package demo

import (
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/core"
)

func (r *rig) free(gib int64) {
	r.w.Lock(func() { r.w.Disk.Free["A"] = gib * GiB })
	r.e.SyncAll(bg)
}

func TestTheOldestCanGoEarly(t *testing.T) {
	r := newRig(t)
	var told []string
	r.e.Tell = func(_, title, text, _ string, _ bool) { told = append(told, title+": "+text) }
	glass, north := r.row("Glass Harbor").Key, r.row("Northbound").Key
	r.run(r.plan(bin(glass)))
	r.w.Lock(func() { r.w.Now = r.w.Now.Add(2 * 24 * time.Hour) })
	r.run(r.plan(bin(north)))
	total := int64(0)
	for _, s := range r.e.Shelves() {
		if s.Pool == "demo/A" {
			total = s.Total / GiB
		}
	}
	told = nil
	r.free(total / 2)
	if r.e.TellEarly(bg); r.e.Early(bg, "demo/A") != nil || told != nil {
		t.Fatal("there is plenty of room", told)
	}
	r.free(total*20/100 - 5) // five short of fine, but not nearly full
	if r.e.Early(bg, "demo/A") != nil && 100*(total*20/100-5) >= 15*total {
		t.Fatal("offered too soon")
	}
	r.free(total * 14 / 100)
	x := r.e.Early(bg, "demo/A")
	if x == nil || x.Of != 2 {
		t.Fatalf("%+v", x)
	}
	need := total*20/100 - total*14/100
	if want := map[bool]int{true: 1, false: 2}[need <= 12]; x.Titles != want || x.Bytes < 12*GiB {
		t.Fatalf("total %d need %d: %+v", total, need, x)
	}
	first := r.e.Bin()
	for _, b := range first {
		if b.ID == x.Rows[0] && b.Title != "Glass Harbor" {
			t.Fatal("not the oldest first")
		}
	}
	r.e.TellEarly(bg)
	r.e.TellEarly(bg)
	if len(told) != 1 || !strings.Contains(told[0], "nearly full") {
		t.Fatal("say it once", told)
	}
	if len(r.e.Bin()) != len(first) {
		t.Fatal("it emptied something by itself")
	}
	p, err := r.e.PreviewBin(bg, "me", "empty", core.Choice{Rows: x.Rows})
	if err != nil {
		t.Fatal(err)
	}
	r.clean(p)
	r.totals(p, x.Bytes/GiB, 0)
	if o := r.run(p); o.State != "done" || o.Gained == nil || *o.Gained != x.Bytes {
		t.Fatal(o.State)
	}
}

// Space that would not come back is never offered: one of the names still stands somewhere else.
func TestEarlyOnlyCountsWhatComesBack(t *testing.T) {
	r := newRig(t)
	c := bin(r.row("Northbound").Key)
	c.Copies = []string{"library"}
	c.Jobs = "keep"
	r.run(r.plan(c))
	r.free(1)
	if x := r.e.Early(bg, "demo/A"); x != nil {
		t.Fatalf("%+v", x)
	}
}
