package demo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
)

var bg = context.Background()

type rig struct {
	*testing.T
	e *core.Engine
	w *World
}

func newRig(t *testing.T) *rig {
	e, w, err := New(Sample)
	if err != nil {
		t.Fatal(err)
	}
	return &rig{t, e, w}
}

func (r *rig) row(name string) *core.Row {
	r.Helper()
	for _, x := range r.e.Lib().Rows("title") {
		if x.Title == name {
			return x
		}
	}
	r.Fatal("no", name)
	return nil
}

var full = core.Choice{How: core.How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Manager: "unmonitor", Forever: true, Refresh: true}}

func with(c core.Choice, rows ...string) core.Choice { c.Rows = rows; return c }

func (r *rig) plan(c core.Choice) *core.Plan {
	r.Helper()
	p, err := r.e.Preview(bg, "me", c)
	if err != nil {
		r.Fatal(err)
	}
	return p
}

func (r *rig) wait(o *core.Op, err error) *core.Op {
	r.Helper()
	if err != nil {
		r.Fatal(err)
	}
	for i := 0; i < 3000; i++ {
		x, _ := r.e.Op(o.ID)
		if x.State != "running" {
			return x
		}
		time.Sleep(10 * time.Millisecond)
	}
	r.Fatal("never finished")
	return nil
}

func (r *rig) run(p *core.Plan) *core.Op { r.Helper(); return r.wait(r.e.Run(bg, "me", p.ID)) }

func codes(bs []core.Block) string {
	var out []string
	for _, b := range bs {
		out = append(out, b.Code)
	}
	return strings.Join(model.Uniq(out), ",")
}

func (r *rig) totals(p *core.Plan, now, later int64) {
	r.Helper()
	n, l, _, _ := p.Totals()
	if n != now*GiB || l != later*GiB {
		r.Fatalf("space: now %s later %s, want %d and %d GiB", core.Bytes(n), core.Bytes(l), now, later)
	}
}

func (r *rig) clean(p *core.Plan) {
	r.Helper()
	if len(p.Blocks) > 0 {
		r.Fatalf("blocked: %+v", p.Blocks)
	}
}

func (r *rig) match(view string) (rows []string, names []string, bytes int64) {
	for _, v := range r.e.Settings().Views {
		if v.ID == view {
			for _, x := range r.e.Lib().Rows("title") {
				if v.Filter.Test(x) == core.Yes {
					rows, names, bytes = append(rows, x.Key), append(names, x.Title), bytes+*x.Back
				}
			}
		}
	}
	return
}

func TestA01_WatchedAndSeeded(t *testing.T) {
	r := newRig(t)
	_, names, _ := r.match("watched")
	if strings.Join(model.Uniq(names), ",") != "Glass Harbor,Northbound" {
		t.Fatal(names)
	}
}

func TestA02_OnePathGivesNothing(t *testing.T) {
	r := newRig(t)
	k := r.row("Northbound").Key
	p := r.plan(core.Choice{Rows: []string{k}, How: core.How{Jobs: "remove"}})
	r.clean(p)
	r.totals(p, 0, 0)
	paths := 0
	for _, s := range p.Stays {
		if s.What == "file" {
			paths++
		}
	}
	if paths != 2 {
		t.Fatal("detach only must show both surviving paths", p.Stays)
	}
	for _, side := range []string{"download", "library"} {
		p := r.plan(core.Choice{Rows: []string{k}, How: core.How{Jobs: "remove", Copies: []string{side}, Forever: true, Manager: "unmonitor"}})
		r.clean(p)
		r.totals(p, 0, 0)
		n := 0
		for _, s := range p.Stays {
			if s.What == "file" {
				n++
			}
		}
		if n != 1 {
			t.Fatal("must show the one survivor", p.Stays)
		}
	}
}

func TestA03_FullPlanCountsOnce(t *testing.T) {
	r := newRig(t)
	k := r.row("Northbound").Key
	p := r.plan(with(full, k))
	r.clean(p)
	r.totals(p, 8, 0)
	if p.Pools[0].Logical != 8*GiB {
		t.Fatal("never 16")
	}
	c := with(full, k)
	c.Forever = false
	r.totals(r.plan(c), 0, 8)
	o := r.run(p)
	if o.State != "done" || *o.Gained != 8*GiB {
		t.Fatalf("%s %v", o.State, *o.Gained)
	}
	if strings.Join(kinds(o), " ") != "unmonitor remove delete delete tidy rescan refresh" {
		t.Fatal("order:", kinds(o))
	}
}

func kinds(o *core.Op) (out []string) {
	for _, s := range o.Steps {
		out = append(out, s.Kind)
	}
	return
}

func TestA04_SharedDownloadRefused(t *testing.T) {
	r := newRig(t)
	k := r.row("Low Tide").Key
	p := r.plan(core.Choice{Rows: []string{k}, How: core.How{Jobs: "remove", Copies: []string{"download"}, Forever: true}})
	if !strings.Contains(codes(p.Blocks), "seeding") {
		t.Fatal(p.Blocks)
	}
	p = r.plan(core.Choice{Rows: []string{"j:rtorrent-demo|LT1"}, How: core.How{Jobs: "remove", Copies: []string{"download"}, Forever: true}})
	if codes(p.Blocks) != "shared" {
		t.Fatal("LT2 still needs the path", p.Blocks)
	}
	if _, err := r.e.Run(bg, "me", p.ID); err == nil {
		t.Fatal("a blocked plan ran")
	}
}

func TestA05_IndependentCopies(t *testing.T) {
	r := newRig(t)
	k := r.row("Glass Harbor").Key
	r.totals(r.plan(with(full, k)), 12, 0)
	p, err := r.e.PreviewJoin(bg, "me", "demo|/demo/downloads/GH.mkv", "demo|/demo/library/Glass Harbor/Glass Harbor.mkv")
	if err != nil {
		t.Fatal(err)
	}
	r.clean(p)
	o := r.run(p)
	if o.State != "done" {
		t.Fatal(o.State)
	}
	if x := r.row("Glass Harbor"); *x.Links != 2 || x.Size != 6*GiB {
		t.Fatal("not one file now", *x.Links, x.Size)
	}
}

func TestA06_TargetShortfall(t *testing.T) {
	r := newRig(t)
	rows, _, _ := r.match("watched")
	r.totals(r.plan(with(full, rows...)), 20, 0)
	s := r.e.Suggest(core.Goal{Pool: "demo/A", Bytes: 21 * GiB, Filter: viewFilter(r, "watched")})
	if s.Got != 20*GiB || s.Short != GiB || len(s.Picks) != 2 {
		t.Fatalf("%+v", s)
	}
}

func viewFilter(r *rig, id string) *core.Filter {
	for _, v := range r.e.Settings().Views {
		if v.ID == id {
			return v.Filter
		}
	}
	return nil
}

func TestA07_UnknownStaysUnknown(t *testing.T) {
	r := newRig(t)
	x := r.row("Signal Hill")
	if x.All != nil {
		t.Fatal("must be unknown, got", *x.All)
	}
	for _, f := range []core.Filter{{Field: "watchedAll", Op: "is", Value: true}, {Field: "watchedAll", Op: "is", Value: false}, {Field: "watchedAll", Op: "not", Value: true}} {
		if f.Test(x) == core.Yes {
			t.Fatal("unknown matched", f)
		}
	}
	if (&core.Filter{Field: "watchedAll", Op: "unknown"}).Test(x) != core.Yes {
		t.Fatal("cannot be found as unknown")
	}
}

func TestA08_UnlocatedLink(t *testing.T) {
	r := newRig(t)
	k := r.row("Last Ferry").Key
	s := r.e.Settings()
	s.Seeding = []core.SeedRule{{None: true}}
	r.e.SaveSettings(s)
	p := r.plan(with(full, k))
	r.clean(p)
	r.totals(p, 0, 0)
	if codes(p.Auto) != "unseen" {
		t.Fatal("unattended removal must be blocked", p.Auto)
	}
}

func TestA09_PlayingNow(t *testing.T) {
	r := newRig(t)
	p := r.plan(with(full, r.row("Dawn Patrol").Key))
	if !strings.Contains(codes(p.Blocks), "playing") {
		t.Fatal(p.Blocks)
	}
}

func TestA10_DuplicateRows(t *testing.T) {
	r := newRig(t)
	k := r.row("Northbound").Key
	var f string
	for _, x := range r.e.Lib().Rows("file") {
		if x.Title == "Northbound" {
			f = x.Key
		}
	}
	p := r.plan(with(full, k, k, f, "j:rtorrent-demo|NB1"))
	r.clean(p)
	r.totals(p, 8, 0)
	// the same folder seen through a second mount is not a second link
	w := *r.e.Lib().W
	inv := append([]fsx.Entry{}, w.Inv["dl"]...)
	for _, e := range w.Inv["dl"] {
		if strings.HasSuffix(e.Path, "NB.mkv") {
			e.Path = strings.Replace(e.Path, "/demo/downloads", "/demo/alias", 1)
			inv = append(inv, e)
		}
	}
	w.Inv = map[string][]fsx.Entry{"dl": inv} // the library link is hidden, the alias is added
	l := core.Build(&w)
	for _, x := range l.Rows("title") {
		if x.Title == "Northbound" && x.Back != nil && *x.Back != 0 {
			t.Fatal("an alias was counted as the missing link", x.Back)
		}
	}
}

// Anything that changes between preview and run stops it before the first change.
func TestChangeBetweenPreviewAndRun(t *testing.T) {
	cases := map[string]func(r *rig){
		"path replaced": func(r *rig) {
			r.w.Lock(func() {
				delete(r.w.Disk.Files, "/demo/downloads/NB.mkv")
				r.w.Disk.Add("/demo/downloads/NB.mkv", "new", 8*GiB)
			})
		},
		"monitoring changed": func(r *rig) {
			r.w.Lock(func() { r.w.TitlesL[0].Monitored = model.P(false) })
		},
		"playback started": func(r *rig) {
			r.w.Lock(func() {
				r.w.StreamsL = append(r.w.StreamsL, model.Stream{Conn: "plex-demo", ItemID: "NB", User: "Ada"})
			})
		},
		"cross-seed added": func(r *rig) {
			r.w.Lock(func() { j := r.w.JobsL[0]; j.ID, j.Name = "NBX", "cross"; r.w.JobsL = append(r.w.JobsL, j) })
		},
		"policy changed": func(r *rig) {
			s := r.e.Settings()
			s.Protect.RareSeeders = 3
			r.e.SaveSettings(s)
		},
		"became a favorite": func(r *rig) { r.w.Lock(func() { r.w.ItemsL[0].Fav = []string{"u1"} }) },
		"kept by the owner": func(r *rig) {
			r.e.DB.Put("mark", "k1", core.Mark{ID: "k1", Kind: "keep", Row: r.row("Northbound").Key, By: "me"})
		},
		"media server went away":               func(r *rig) { r.w.Lock(func() { r.w.Down["plex-demo"] = errors.New("down") }) },
		"files cannot be asked about any more": func(r *rig) { r.e.SetFS("demo", mute{r.w.Disk, true}) },
		"one file cannot be checked":           func(r *rig) { r.e.SetFS("demo", mute{r.w.Disk, false}) },
		"disk not mounted":                     func(r *rig) { r.w.Lock(func() { r.w.Disk.Gone = true }) },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			p := r.plan(with(full, r.row("Northbound").Key))
			r.clean(p)
			change(r)
			_, err := r.e.Run(bg, "me", p.ID)
			var c core.Changed
			if !errors.As(err, &c) {
				t.Fatal("ran anyway:", err)
			}
			if n := r.w.Did("remove") + r.w.Did("discard") + r.w.Did("monitor"); n != 0 {
				t.Fatal("something was touched", r.w.Calls)
			}
		})
	}
}

// Every step fails once, clearly; then every step works but its answer is lost.
func TestEachStepFailing(t *testing.T) {
	c := full
	c.Manager, c.Block = "remove", true
	for _, k := range []string{"monitor", "exclude", "remove", "discard", "forget"} {
		t.Run(k+" fails", func(t *testing.T) {
			r := newRig(t)
			p := r.plan(with(c, r.row("Northbound").Key))
			r.clean(p)
			r.w.Lock(func() { r.w.Fail[k] = errors.New("refused") })
			o := r.run(p)
			if k == "monitor" && o.State != "failed" || k != "monitor" && o.State != "partial" {
				t.Fatal(o.State)
			}
			if (k == "monitor" || k == "exclude") && r.w.Did("discard")+r.w.Did("remove") > 0 {
				t.Fatal("deleted although it could not stop the title coming back")
			}
			if k == "remove" && r.w.Did("discard") > 0 {
				t.Fatal("deleted under a download that is still there")
			}
			if n := r.w.Did(k); n != 1 {
				t.Fatal("tried", n, "times")
			}
			r.w.Lock(func() { delete(r.w.Fail, k) })
			p = r.plan(with(c, p.Choice.Rows...))
			r.clean(p) // nothing stays locked after a clear failure
		})
		t.Run(k+" answer lost", func(t *testing.T) {
			r := newRig(t)
			p := r.plan(with(c, r.row("Northbound").Key))
			r.w.Lock(func() { r.w.After[k] = adapter.Unsure{Err: errors.New("timeout")} })
			o := r.run(p)
			if o.State != "done" {
				t.Fatal("checking should have shown it worked:", o.State, o.Steps)
			}
			want := 1
			if k == "discard" {
				want = 2
			}
			if n := r.w.Did(k); n != want {
				t.Fatal("repeated an uncertain action", n)
			}
		})
	}
}

// The answer is lost and checking is impossible: overlapping work is blocked, and there is a way out.
func TestUnclearThenSettled(t *testing.T) {
	r := newRig(t)
	k := r.row("Northbound").Key
	p := r.plan(with(full, k))
	r.e.Hook = func(point string, s *core.Step) error {
		if s.Kind == "remove" {
			r.w.Lock(func() {
				r.w.Fail["remove"] = adapter.Unsure{Err: errors.New("timeout")}
				if point == "effect" {
					r.w.Down["rtorrent-demo"] = errors.New("not answering")
				}
			})
		}
		return nil
	}
	o := r.run(p)
	if o.State != "unsure" || r.w.Did("discard") != 0 {
		t.Fatal(o.State)
	}
	r.w.Lock(func() { delete(r.w.Down, "rtorrent-demo"); delete(r.w.Fail, "remove") })
	p = r.plan(with(full, k))
	if !strings.Contains(codes(p.Blocks), "locked") {
		t.Fatal("overlapping cleanup was allowed", p.Blocks)
	}
	r.clean(r.plan(with(full, r.row("Glass Harbor").Key))) // unrelated work is not held up
	if x, err := r.e.Settle(bg, o.ID, "me", false); err != nil || x.State != "partial" {
		t.Fatal(x, err)
	}
	r.clean(r.plan(with(full, k)))
	if r.w.Did("remove") != 1 {
		t.Fatal("repeated by itself")
	}
}

// Stopped right after writing the intent, and again right after the outside change.
func TestCrash(t *testing.T) {
	for _, at := range []string{"intent", "effect"} {
		for _, kind := range []string{"unmonitor", "remove", "delete"} {
			t.Run(at+" "+kind, func(t *testing.T) {
				r := newRig(t)
				p := r.plan(with(full, r.row("Northbound").Key))
				done := make(chan bool, 1)
				hit := false
				r.e.Hook = func(point string, s *core.Step) error {
					if point == at && s.Kind == kind && !hit {
						hit = true
						done <- true
						return errors.New("power cut")
					}
					return nil
				}
				o, err := r.e.Run(bg, "me", p.ID)
				if err != nil {
					t.Fatal(err)
				}
				<-done
				time.Sleep(50 * time.Millisecond)
				before := len(r.w.Calls)
				r.e.Hook = nil
				if err := r.e.Start(bg); err != nil { // what a restart does
					t.Fatal(err)
				}
				o, _ = r.e.Op(o.ID)
				if o.State != "interrupted" {
					t.Fatal(o.State)
				}
				for _, c := range r.w.Calls[before:] {
					if !strings.HasPrefix(c, "refresh") && !strings.HasPrefix(c, "rescan") {
						t.Fatal("restart changed something:", c)
					}
				}
				for _, s := range o.Steps {
					if s.Kind == kind {
						want := map[string]string{"intent": "failed", "effect": "done"}[at]
						if s.State != want {
							t.Fatal(s.Kind, s.State, s.Note)
						}
						break
					}
				}
				r.e.SyncAll(bg)
				p = r.plan(with(full, r.row("Northbound").Key))
				r.clean(p) // the rest can be planned again
			})
		}
	}
}

func TestVanishedOutside(t *testing.T) {
	r := newRig(t)
	r.w.Lock(func() { // someone deletes the torrent and its data in the client itself
		r.w.JobsL = r.w.JobsL[1:]
		r.w.Disk.drop("/demo/downloads/NB.mkv")
	})
	r.e.SyncAll(bg)
	if r.w.Did("discard")+r.w.Did("monitor") > 0 {
		t.Fatal("acted without being asked")
	}
	var f *core.Finding
	for _, x := range r.e.Trouble() {
		if x.Kind == "vanished" {
			f = &x
		}
	}
	if f == nil || f.Title != "Northbound" {
		t.Fatalf("not noticed: %+v", r.e.Trouble())
	}
	p := r.plan(*f.Finish)
	r.clean(p)
	r.totals(p, 0, 8) // the bin is the default, even here
	if o := r.run(p); o.State != "done" || !r.w.Blocked["radarr-demoNorthbound"] {
		t.Fatal(o.State)
	}
}

func TestCameBackReason(t *testing.T) {
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	ev := func(h int, typ, why string) model.Event {
		return model.Event{Type: typ, Reason: why, At: at.Add(time.Duration(h) * time.Hour)}
	}
	for want, es := range map[string][]model.Event{
		"missing": {ev(1, "deleted", "MissingFromDisk"), ev(2, "grabbed", ""), ev(3, "imported", "")},
		"upgrade": {ev(2, "grabbed", ""), ev(3, "deleted", "Upgrade"), ev(3, "imported", "")},
		"unknown": {ev(2, "grabbed", "")},
		"":        {ev(-5, "grabbed", "")},
	} {
		if got := core.WhyBack(at, es); got != want {
			t.Fatalf("want %q got %q", want, got)
		}
	}
}

func TestSuddenlyEmpty(t *testing.T) {
	r := newRig(t)
	var keep []model.Job
	r.w.Lock(func() { keep, r.w.JobsL = r.w.JobsL, nil })
	r.e.SyncAll(bg)
	if len(r.e.Lib().Jobs) != 7 {
		t.Fatal("last good information was thrown away", len(r.e.Lib().Jobs))
	}
	for _, f := range r.e.Trouble() {
		if f.Kind == "vanished" {
			t.Fatal("an empty answer was taken as proof")
		}
	}
	p := r.plan(with(full, r.row("Northbound").Key))
	if !strings.Contains(codes(p.Blocks), "stale") {
		t.Fatal(p.Blocks)
	}
	if err := r.e.Believe("rtorrent-demo"); err != nil {
		t.Fatal(err)
	}
	if len(r.e.Lib().Jobs) != 0 {
		t.Fatal("the owner's word was not taken")
	}
	_ = keep
}

func TestRestoreCases(t *testing.T) {
	r := newRig(t)
	c := with(full, r.row("Northbound").Key)
	c.Forever = false
	if o := r.run(r.plan(c)); o.State != "done" {
		t.Fatal(o.State)
	}
	var ids []string
	for _, b := range r.e.Bin() {
		ids = append(ids, b.ID)
	}
	r.w.Lock(func() { r.w.Disk.Add("/demo/downloads/NB.mkv", "someone else", GiB) })
	p, _ := r.e.PreviewBin(bg, "me", "restore", core.Choice{Rows: ids})
	if codes(p.Blocks) != "occupied" {
		t.Fatal(p.Blocks)
	}
	// one of the two can still go back, and the other stays listed
	for _, b := range r.e.Bin() {
		if strings.Contains(b.Path, "library") {
			p, _ = r.e.PreviewBin(bg, "me", "restore", core.Choice{Rows: []string{b.ID}})
		}
	}
	r.clean(p)
	r.run(p)
	if len(r.e.Bin()) != 1 {
		t.Fatal("partial restore lost track")
	}
	r.w.Lock(func() { // removed from the bin folder by hand
		for f := range r.w.Disk.Files {
			if strings.Contains(f, fsx.BinDir) {
				delete(r.w.Disk.Files, f)
			}
		}
	})
	p, _ = r.e.PreviewBin(bg, "me", "restore", core.Choice{Rows: []string{r.e.Bin()[0].ID}})
	if codes(p.Blocks) != "lost,occupied" && codes(p.Blocks) != "lost" {
		t.Fatal("a permanent loss must stay visible", p.Blocks)
	}
}

func TestBinExpires(t *testing.T) {
	r := newRig(t)
	c := with(full, r.row("Northbound").Key)
	c.Forever = false
	r.run(r.plan(c))
	r.e.Expire(bg)
	if len(r.e.Bin()) != 2 {
		t.Fatal("too early")
	}
	r.w.Lock(func() { r.w.Now = r.w.Now.Add(15 * 24 * time.Hour) })
	free := r.w.Disk.Free["A"]
	r.e.Expire(bg)
	for i := 0; i < 200 && len(r.e.Bin()) > 0; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if len(r.e.Bin()) != 0 || r.w.Disk.Free["A"]-free != 8*GiB {
		t.Fatal("not emptied", len(r.e.Bin()))
	}
}

func TestViewerCombinations(t *testing.T) {
	r := newRig(t)
	set := func(ps ...core.Person) *core.Row {
		s := r.e.Settings()
		s.People = ps
		r.e.SaveSettings(s)
		return r.row("Signal Hill") // u1 yes, u2 unknown
	}
	a, b := core.Person{ID: "a", Name: "Ada", Accounts: []string{"plex-demo|u1"}, Counts: true}, core.Person{ID: "b", Name: "Ben", Accounts: []string{"plex-demo|u2"}, Counts: true}
	if x := set(a, b); x.All != nil || x.Any == nil || !*x.Any {
		t.Fatal("yes and unknown: all unknown, any yes")
	}
	b.Counts = false
	if x := set(a, b); x.All == nil || !*x.All {
		t.Fatal("only Ada counts")
	}
	a.Counts = false
	if x := set(a, b); x.All != nil || x.Any != nil {
		t.Fatal("an empty group must be unknown, not everyone")
	}
}

func TestSeedingEvidence(t *testing.T) {
	r := newRig(t)
	try := func(change func(j *model.Job), rules ...core.SeedRule) string {
		r := newRig(t)
		r.w.Lock(func() { change(&r.w.JobsL[0]) })
		s := r.e.Settings()
		s.Seeding = rules
		r.e.SaveSettings(s)
		r.e.SyncAll(bg)
		return codes(r.plan(with(full, r.row("Northbound").Key)).Blocks)
	}
	two, hrs := 2.0, 10000.0
	no := func(*model.Job) {}
	if c := try(no, core.SeedRule{MinRatio: &two}); c != "" {
		t.Fatal(c)
	}
	if c := try(no); c != "seeding" {
		t.Fatal("no rule set must not count as allowed:", c)
	}
	if c := try(func(j *model.Job) { j.Ratio = nil }, core.SeedRule{MinRatio: &two}); c != "seeding" {
		t.Fatal("an unknown ratio passed:", c)
	}
	if c := try(no, core.SeedRule{MinRatio: &two, MinHours: &hrs}); c != "" {
		t.Fatal("either is enough:", c)
	}
	if c := try(no, core.SeedRule{MinRatio: &two, MinHours: &hrs, Both: true}); c != "seeding" {
		t.Fatal("both are needed:", c)
	}
	if c := try(func(j *model.Job) { j.SeedSecs = nil }, core.SeedRule{MinHours: &two}); c != "seeding" {
		t.Fatal("90 days since completion was taken as seeding time:", c)
	}
	if c := try(func(j *model.Job) { j.Trackers = []string{"a.example", "b.example"} }, core.SeedRule{MinRatio: &two}, core.SeedRule{Tracker: "b.example", MinHours: &hrs}); c != "seeding" {
		t.Fatal("each tracker has its own say:", c)
	}
	_ = r
}

func TestSecretsStayOut(t *testing.T) {
	r := newRig(t)
	b, _ := json.Marshal(r.e.Lib().Rows("title"))
	if strings.Contains(string(b), "/demo/") {
		t.Fatal("full paths leak into the list")
	}
	p := r.plan(with(full, r.row("Northbound").Key))
	for _, s := range p.Steps {
		if strings.Contains(s.Text, "/demo/") {
			t.Fatal("full path in", s.Text)
		}
	}
	for in, bad := range map[string]string{
		"http://u:pw@host:80/x?apikey=abc123def":                                    "abc123def",
		"tracker http://t.example/0123456789abcdef0123456789abcdef/announce failed": "0123456789abcdef0123456789abcdef",
		`{"token":"sekrit"}`:    "sekrit",
		"password=hunter2 rest": "hunter2",
	} {
		if out := adapter.Redact(in); strings.Contains(out, bad) || strings.Contains(out, "pw@") {
			t.Fatal("leaked:", out)
		}
	}
}

func TestFolderRulesWithoutDiskAccess(t *testing.T) {
	r := newRig(t)
	s := r.e.Settings()
	s.Roots = append([]fsx.Root{}, s.Roots...)
	s.Roots[1].Host, s.Roots[1].LookOnly = "elsewhere", true // a machine that is not connected
	r.e.SaveSettings(s)
	c, _ := r.e.Conn("radarr-demo")
	c.Host = "elsewhere"
	r.e.SaveConn(c)
	r.e.SyncAll(bg)
	for _, x := range r.e.Lib().Rows("file") {
		if x.Title == "Northbound" && strings.Contains(x.Key, "elsewhere") {
			p := r.plan(with(full, x.Key))
			if !strings.Contains(codes(p.Blocks), "folder") {
				t.Fatal("a look-only folder was not respected", p.Blocks)
			}
			return
		}
	}
	t.Fatal("setup is wrong")
}

// A server that cannot promise to leave the files alone: they are held meanwhile, and put back if it deletes them.
func ownFolder(w *World) { // Northbound's download, in a folder of its own
	w.Disk.Move("/demo/downloads/NB.mkv", "/demo/downloads/NB/NB.mkv")
	for i := range w.JobsL {
		if j := &w.JobsL[i]; j.ID == "NB1" {
			j.Dir, j.Files[0].Path = "/demo/downloads/NB", "/demo/downloads/NB/NB.mkv"
		}
	}
}

func TestHeldWhileRemoved(t *testing.T) {
	core.PinWatch = 300 * time.Millisecond
	for _, eats := range []bool{false, true} {
		t.Run(map[bool]string{false: "keeps", true: "deletes"}[eats], func(t *testing.T) {
			r := newRig(t)
			r.w.Lock(func() { r.w.Unproven = "it will not say"; r.w.Eats = eats; ownFolder(r.w) })
			r.e.SyncAll(bg)
			k := r.row("Northbound").Key
			p := r.plan(core.Choice{Rows: []string{k}, How: core.How{Jobs: "remove", Copies: nil, Manager: "leave"}})
			r.clean(p)
			if len(p.Steps) == 0 || !p.Steps[0].Pin {
				t.Fatal("no hold planned", p.Steps)
			}
			before := r.w.Shown()
			o := r.run(p)
			if got := r.w.Shown(); got != before {
				t.Fatalf("files differ:\n%s\n---\n%s", before, got)
			}
			if n := len(r.e.Bin()); n == 0 {
				t.Fatal("let go too early")
			}
			victim := ""
			r.w.Lock(func() { // and something else deletes it an hour later
				for f := range r.w.Disk.Files {
					if strings.Contains(f, "downloads/NB") {
						victim = f
					}
				}
				r.w.Disk.Drop(victim)
			})
			for i := 0; i < 50 && r.w.Shown() != before; i++ { // a round is skipped while the last cleanup is still closing
				r.e.Expire(bg)
				time.Sleep(10 * time.Millisecond)
			}
			if got := r.w.Shown(); victim == "" || got != before {
				t.Fatalf("a late deletion was not undone (%s):\n%s\n---\n%s", victim, before, got)
			}
			r.w.Lock(func() { r.w.Now = r.w.Now.Add(25 * time.Hour) })
			r.e.Expire(bg)
			if n := len(r.e.Bin()); n != 0 {
				t.Fatal("never let go", n)
			}
			if got := r.w.Shown(); got != before {
				t.Fatal("letting go changed something")
			}
			if eats && (o.State == "done" || !strings.Contains(o.Steps[0].Note, "put straight back")) || !eats && o.State != "done" {
				t.Fatal(o.State, o.Steps[0].Note)
			}
			if eats {
				return
			}
			r2 := newRig(t) // and the whole cleanup still gives back what it promised
			r2.w.Lock(func() { r2.w.Unproven = "it will not say"; ownFolder(r2.w) })
			r2.e.SyncAll(bg)
			p = r2.plan(with(full, r2.row("Northbound").Key))
			r2.clean(p)
			free := r2.w.Disk.Free["A"]
			if o := r2.run(p); o.State != "done" || len(r2.e.Bin()) != 0 || r2.w.Disk.Free["A"] != free+8*GiB {
				t.Fatal(o.State, o.Steps, len(r2.e.Bin()), r2.w.Disk.Free["A"]-free)
			}
		})
	}
}

// A held download only covers its own files, so sharing a folder with others, or a known delete command, refuses.
func TestHoldRefused(t *testing.T) {
	r := newRig(t)
	r.w.Lock(func() { r.w.Unproven = "it will not say" })
	r.e.SyncAll(bg)
	c := core.Choice{Rows: []string{r.row("Northbound").Key}, How: core.How{Jobs: "remove", Manager: "leave"}}
	if p := r.plan(c); !strings.Contains(codes(p.Blocks), "unproven") {
		t.Fatal("a shared folder was accepted", p.Blocks)
	}
	r = newRig(t)
	r.w.Lock(func() { r.w.Unproven = "it runs rm"; r.w.Refuses = true })
	r.e.SyncAll(bg)
	if p := r.plan(c); !strings.Contains(codes(p.Blocks), "unproven") {
		t.Fatal("a known delete command was accepted", p.Blocks)
	}
}

// mute is a machine that still says which folders it has, and nothing about the files in them.
type mute struct {
	*Disk
	all bool
}

func (m mute) Stat(ctx context.Context, ps []string) ([]fsx.Stat, error) {
	if m.all {
		return nil, errors.New("that machine is not answering")
	}
	ss, err := m.Disk.Stat(ctx, ps)
	ss[0] = fsx.Stat{Entry: fsx.Entry{Path: ps[0]}, Err: "a folder on the way there is a link"}
	return ss, err
}

func TestRareTorrentIsKept(t *testing.T) {
	r := newRig(t)
	job := func(f func(*model.Job)) { r.w.Lock(func() { f(&r.w.JobsL[0]) }) } // Northbound
	rare := func() bool {
		r.e.SyncAll(bg)
		p := r.plan(with(full, r.row("Northbound").Key))
		return slices.ContainsFunc(p.Blocks, func(b core.Block) bool { return strings.Contains(b.Text, "share this torrent") })
	}
	s := r.e.Settings()
	s.Protect.RareSeeders = 3
	r.e.SaveSettings(s)
	job(func(j *model.Job) { j.Seeders = model.P(3) })
	if !rare() {
		t.Fatal("three others left, and not protected")
	}
	job(func(j *model.Job) { j.Seeders = model.P(4) })
	if rare() {
		t.Fatal("four others left, and still protected")
	}
}

func TestLooseEndsAreFound(t *testing.T) {
	r := newRig(t)
	r.w.Now = r.e.Clock()
	r.e.Clock = func() time.Time { return r.w.Now }
	r.w.Lock(func() {
		r.w.Disk.Add("/demo/downloads/nobody.mkv", "nobody", 3*GiB)
		j := r.w.JobsL[0]
		j.ID, j.Name, j.Complete, j.State, j.Files, j.ActiveAt = "idle", "Half a film", false, "downloading", nil, model.P(r.w.Now.Add(-8*24*time.Hour))
		r.w.JobsL = append(r.w.JobsL, j)
		j.ID, j.Name, j.ActiveAt = "slow", "Still coming", model.P(r.w.Now.Add(-2*24*time.Hour))
		r.w.JobsL = append(r.w.JobsL, j)
	})
	r.e.SyncAll(bg)
	find := func(kind, title string) *core.Finding {
		for _, f := range r.e.Trouble() {
			if f.Kind == kind && strings.Contains(f.Title, title) {
				return &f
			}
		}
		return nil
	}
	if find("stuck", "Half a film") == nil || find("stuck", "Still coming") != nil {
		t.Fatal("abandoned downloads are told apart wrongly")
	}
	f := find("orphan", "nobody")
	if f == nil {
		t.Fatalf("a file nothing knows was not found: %+v", r.e.Trouble())
	}
	p := r.plan(*f.Finish)
	if !p.Hidden || !slices.Contains(p.Titles, "nobody.mkv") {
		t.Fatalf("it needs a name here, and none in a message: %v %v", p.Hidden, p.Titles)
	}
	r.clean(p)
	if o := r.run(p); o.State != "done" || r.w.Disk.Files["/demo/downloads/nobody.mkv"] != nil {
		t.Fatalf("%+v", o)
	}
	r.e.SyncAll(bg)
	if find("orphan", "nobody") != nil {
		t.Fatal("still listed")
	}
}

func TestOldPreviewIsRefused(t *testing.T) {
	r := newRig(t)
	p := r.plan(with(full, r.row("Northbound").Key))
	was := r.e.Clock
	r.e.Clock = func() time.Time { return was().Add(16 * time.Minute) }
	if _, err := r.e.Run(bg, "me", p.ID); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Fatal(err)
	}
	if r.w.Did("monitor")+r.w.Did("discard")+r.w.Did("remove") > 0 {
		t.Fatal("something was touched")
	}
}

func TestMoreThanOneVersion(t *testing.T) {
	r := newRig(t)
	if n := len(r.e.Slim().Twice); n != 0 {
		t.Log("already there:", n)
	}
	r.w.Lock(func() {
		r.w.Disk.Add("/demo/library/Northbound/Northbound.Directors.Cut.mkv", "cut", 6*GiB)
		x := r.w.TitlesL[0]
		f := x.Files[0]
		f.ID, f.Path, f.Size, f.Edition, f.Audio, f.Resolution = "cut", "/demo/library/Northbound/Northbound.Directors.Cut.mkv", 6*GiB, "Director's Cut", []string{"eng", "spa"}, 720
		r.w.TitlesL[0].Files = append(slices.Clone(x.Files), f)
	})
	r.e.SyncAll(bg)
	for _, x := range r.e.Slim().Twice {
		if x.Title == "Northbound" {
			if len(x.Files) != 2 || x.Files[1].Edition != "Director's Cut" || x.Files[1].Res != 720 || !slices.Contains(x.Files[1].Audio, "spa") {
				t.Fatalf("the versions are not told apart: %+v", x)
			}
			return
		}
	}
	t.Fatalf("not listed: %+v", r.e.Slim().Twice)
}

func TestAnExtraThatIsDownBlocksNothing(t *testing.T) {
	r := newRig(t)
	for _, k := range []string{"tautulli", "jellystat"} {
		if err := r.e.SaveConn(adapter.Conn{ID: k, Kind: k, Name: k, URL: "http://127.0.0.1:9", Host: "demo", Secret: map[string]string{"apiKey": "k", "password": "p"}}); err != nil {
			t.Fatal(err)
		}
		if r.e.Sync(bg, k) == nil {
			t.Fatal(k, "answered?")
		}
	}
	r.e.SyncAll(bg)
	p := r.plan(with(full, r.row("Northbound").Key))
	r.clean(p)
	if o := r.run(p); o.State != "done" {
		t.Fatalf("%+v", o)
	}
}

func TestFreeleechByEvidenceOrMark(t *testing.T) {
	r := newRig(t)
	var id string
	r.w.Lock(func() { id = r.w.JobsL[0].ID }) // Northbound
	is := func() string {
		return fmt.Sprint(r.row("Northbound").Free != nil && *r.row("Northbound").Free, r.row("Northbound").Free == nil)
	}
	if is() != "false true" {
		t.Fatal("nobody said anything, so it must be unknown:", is())
	}
	say := func(free bool, at time.Time) {
		r.w.Lock(func() {
			r.w.EventsL = append(r.w.EventsL, model.Event{Conn: "radarr-demo", ID: fmt.Sprint(at), TitleID: "1", Type: "grabbed", DownloadID: strings.ToUpper(id), At: at, Free: &free})
		})
		r.e.SyncAll(bg)
	}
	now := r.e.Clock()
	say(true, now)
	if is() != "true false" {
		t.Fatal("the tracker said it was free:", is())
	}
	if say(false, now.Add(-time.Hour)); is() != "true false" {
		t.Fatal("an older fetch overruled the last one:", is())
	}
	key := ""
	for _, x := range r.e.Lib().Rows("job") {
		if strings.HasSuffix(x.Key, id) {
			key = x.Key
		}
	}
	r.e.DB.Put("mark", "f", core.Mark{ID: "f", Kind: "notfree", Row: key, By: "me", At: now})
	if r.e.SyncAll(bg); is() != "false false" {
		t.Fatal("the owner's word must count more:", is())
	}
}

func TestScoreExplainsItselfAndNeverOverrules(t *testing.T) {
	r := newRig(t)
	why := func(x *core.Row) (total float64, has map[string]bool) {
		has = map[string]bool{}
		for _, y := range x.ScoreWhy {
			var n float64
			fmt.Sscanf(y.Text, "+%f", &n)
			total += n
			has[y.Code] = true
		}
		return
	}
	n := r.row("Northbound")
	if total, has := why(n); n.Score <= 0 || !has["watched"] || total < n.Score-3 || total > n.Score+3 {
		t.Fatalf("the reasons do not add up to %v: %+v", n.Score, n.ScoreWhy)
	}
	if x := r.row("Signal Hill"); x.All != nil || !strings.Contains(fmt.Sprint(x.ScoreWhy), "some have seen it") {
		t.Fatalf("one of two is known to have watched it: %+v", x.ScoreWhy)
	}
	r.w.Lock(func() {
		for i := range r.w.ItemsL {
			for u := range r.w.ItemsL[i].Watch {
				r.w.ItemsL[i].Watch[u] = model.Watch{}
			}
		}
	})
	r.e.SyncAll(bg)
	if _, has := why(r.row("Signal Hill")); has["watched"] {
		t.Fatal("nobody knows who watched it, and it earned points for that")
	}
	s := r.e.Settings()
	s.Weights = map[string]float64{"size": 1000}
	r.e.SaveSettings(s)
	d := r.row("Dawn Patrol") // playing now
	if _, has := why(d); d.Score < 100 || has["watched"] || len(has) != 1 {
		t.Fatalf("the owner's weights are not used: %v %+v", d.Score, d.ScoreWhy)
	}
	if p := r.plan(with(full, d.Key)); len(p.Blocks) == 0 {
		t.Fatal("a high score opened a protected title")
	}
}

func TestKeepsEndAndHalfWatchedStays(t *testing.T) {
	r := newRig(t)
	key, at := r.row("Northbound").Key, r.e.Clock()
	r.e.Clock = func() time.Time { return at }
	kept := func() string {
		r.e.SyncAll(bg)
		return codes(r.plan(with(full, key)).Blocks)
	}
	if c := kept(); c != "" {
		t.Fatal(c)
	}
	end := at.Add(48 * time.Hour)
	r.e.DB.Put("mark", "k", core.Mark{ID: "k", Kind: "keep", Row: key, By: "me", At: at, Until: &end})
	if c := kept(); c == "" {
		t.Fatal("not kept")
	}
	at = at.Add(49 * time.Hour)
	if c := kept(); c != "" {
		t.Fatal("the keep never ended:", c)
	}
	r.w.Lock(func() {
		for u, w := range r.w.ItemsL[0].Watch {
			w.Played, w.Percent, w.Last = model.P(false), model.P(40.0), model.P(at.Add(-time.Hour))
			r.w.ItemsL[0].Watch[u] = w
			break
		}
	})
	if c := kept(); c == "" {
		t.Fatal("somebody is in the middle of it")
	}
}

func TestRequestWithAnEndDate(t *testing.T) {
	r := newRig(t)
	at := r.e.Clock()
	r.e.Clock = func() time.Time { return at }
	r.e.SaveConn(adapter.Conn{ID: "seerr-demo", Kind: "seerr", Name: "Seerr", Host: "demo", URL: "http://demo.invalid"})
	r.w.Lock(func() {
		r.w.TitlesL[0].IDs = map[string]string{"tmdb": "7"}
		r.w.AskedL = []model.Request{{Conn: "seerr-demo", ID: "q1", Kind: "movie", IDs: map[string]string{"tmdb": "7"}, Title: "Northbound", User: "x", Name: "Mina", Status: "available"}}
	})
	r.e.SyncAll(bg)
	x := r.row("Northbound")
	if !slices.Contains(x.Requester, "Mina") {
		t.Fatal("not tied to the film:", x.Requester)
	}
	ended := func() bool {
		return slices.ContainsFunc(r.e.Trouble(), func(f core.Finding) bool { return f.Kind == "ended" && f.Title == "Northbound" })
	}
	r.e.DB.Put("end", "seerr-demo|q1", core.EndDate{Request: "seerr-demo|q1", At: at.Add(24 * time.Hour)})
	if r.e.SyncAll(bg); ended() {
		t.Fatal("suggested before its date")
	}
	at = at.Add(25 * time.Hour)
	if r.e.SyncAll(bg); !ended() {
		t.Fatalf("its date passed and nobody was told: %+v", r.e.Trouble())
	}
	if r.w.Did("discard")+r.w.Did("remove") > 0 {
		t.Fatal("it is suggested, not done")
	}
}

func TestSongsWithoutAnArtistAreNotOneThing(t *testing.T) {
	r := newRig(t)
	r.w.Lock(func() {
		for i, x := range [][3]string{{"", "", ""}, {"", "", ""}, {"Unknown Artist", "Side one", "u"}, {"Unknown Artist", "Side one", "u"}, {"Unknown Artist", "Side two", "u"}} {
			p := fmt.Sprintf("/demo/library/songs/%d.mp3", i)
			r.w.Disk.Add(p, p, 1<<20)
			r.w.ItemsL = append(r.w.ItemsL, model.Item{Conn: "plex-demo", ID: fmt.Sprint("song", i), Kind: model.Music, Name: fmt.Sprint("Song ", i), Show: x[0], Group: x[1], ShowID: x[2], Paths: []string{p}, Sizes: []int64{1 << 20}, Watch: map[string]model.Watch{}})
		}
		for i := range 3 {
			r.w.Disk.Add(fmt.Sprintf("/demo/library/A long book/%d.mp3", i), fmt.Sprint("chapter", i), int64(i+1)<<20)
		}
	})
	r.e.SyncAll(bg)
	got := map[string]int{}
	for _, x := range r.e.Lib().Ts {
		if x.Kind == model.Music && (strings.HasPrefix(x.Name, "Song") || strings.HasPrefix(x.Name, "Side") || x.Name == "" || x.Name == "Unknown Artist") {
			got[x.Name]++
		}
	}
	if want := map[string]int{"Song 0": 1, "Song 1": 1, "Side one": 1, "Side two": 1}; !maps.Equal(got, want) {
		t.Fatalf("songs that share only a missing name: %v", got)
	}
	heaps := map[string]int{}
	for _, f := range r.e.Trouble() {
		if f.Kind == "orphan" {
			heaps[f.Heap()]++
		}
	}
	if len(heaps) != 1 {
		t.Fatalf("the chapters of one book are one loose end: %v", heaps)
	}
}
