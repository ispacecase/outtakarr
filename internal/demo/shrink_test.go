package demo

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
)

func pressRig(t *testing.T) *rig {
	r := newRig(t)
	r.w.Now = r.e.Clock()
	r.e.Clock = func() time.Time { return r.w.Now }
	r.w.StreamsL = nil
	r.e.SyncAll(bg)
	return r
}

func (r *rig) presses(level string, rows ...string) *core.Plan {
	r.Helper()
	p, err := r.e.PreviewPress(bg, "me", core.Choice{Rows: rows, Level: level})
	if err != nil {
		r.Fatal(err)
	}
	return p
}

// pressable finds a title that nothing stands in the way of; want filters by why it would have to wait.
func pressable(r *rig, later string) (string, *core.Plan) {
	r.Helper()
	for _, x := range r.e.Lib().Rows("title") {
		if p := r.presses("same", x.Key); len(p.Blocks) == 0 && (later == "" && len(p.Later) == 0 || later != "" && len(p.Later) > 0 && p.Later[0].Code == later) {
			return x.Key, p
		}
	}
	r.Fatal("nothing can be made smaller here")
	return "", nil
}

func (r *rig) begin(p *core.Plan) core.Shrink {
	r.Helper()
	ss, err := r.e.BeginPress(bg, "me", p.ID)
	if err != nil || len(ss) == 0 {
		r.Fatal(err, ss)
	}
	return ss[0]
}

func (r *rig) shrink(id string) core.Shrink {
	for _, s := range r.e.Shrinks() {
		if s.ID == id {
			return s
		}
	}
	return core.Shrink{}
}

// until lets time pass until it reaches one of these states.
func (r *rig) until(id string, states ...string) core.Shrink {
	r.Helper()
	for i := 0; i < 40; i++ {
		if s := r.shrink(id); slices.Contains(states, s.State) {
			return s
		}
		r.w.Now = r.w.Now.Add(time.Minute)
		r.e.Shrink(bg)
	}
	r.Fatalf("never got to %v: %+v", states, r.shrink(id))
	return core.Shrink{}
}

func TestMadeSmallerAndBack(t *testing.T) {
	r := pressRig(t)
	row, p := pressable(r, "")
	before := r.w.Shown()
	f := p.Press[0]
	if f.Likely <= 0 || f.Likely >= f.Alloc {
		t.Fatalf("%+v", f)
	}
	s := r.begin(p)
	if r.w.Shown() != before {
		t.Fatal("something changed before anything was made")
	}
	if q := r.plan(with(full, row)); len(q.Blocks) == 0 {
		t.Fatal("a cleanup was allowed while a smaller file is being made")
	}
	if q := r.presses("same", row); len(q.Blocks) == 0 {
		t.Fatal("it could be started twice")
	}
	s = r.until(s.ID, "ready", "worse", "stuck")
	if s.State != "ready" {
		t.Fatalf("%+v", s)
	}
	t.Log(s.Note)
	d := r.w.Disk.Files[f.Path]
	if d == nil || d.id != s.Files[0].New.ID {
		t.Fatal("the smaller file is not in place")
	}
	for _, j := range r.e.Lib().Scope(row).Jobs {
		t.Fatal("a download is still there: ", j.Name)
	}
	for _, x := range r.w.TitlesL {
		for _, y := range x.Files {
			if y.Path == f.Path && *x.Monitored {
				t.Fatal("the manager still watches for it and would fetch the big one again")
			}
		}
	}
	// the original waits in the bin, and comes back whole
	b, err := r.e.PreviewBin(bg, "me", "restore", core.Choice{Rows: binOf(r, s.Op)})
	if err != nil || len(b.Blocks) > 0 {
		t.Fatal(err, b)
	}
	if o := r.wait(r.e.Run(bg, "me", b.ID)); o.State != "done" {
		t.Fatalf("%+v", o)
	}
	if d := r.w.Disk.Files[f.Path]; d == nil || d.id != f.Want {
		t.Fatal("the original is not back")
	}
	if s = r.until(s.ID, "over"); s.State != "over" {
		t.Fatal(s)
	}
	found := false
	for _, x := range r.e.Bin() {
		found = found || x.Want == s.Files[0].New.ID && x.State == "here"
	}
	if !found {
		t.Fatal("nobody knows where the smaller one went")
	}
}

func binOf(r *rig, op string) (rows []string) {
	for _, b := range r.e.Bin() {
		if b.Op == op && b.State == "here" {
			rows = append(rows, b.ID)
		}
	}
	return
}

func TestSmallerWaitsForSeeding(t *testing.T) {
	r := pressRig(t)
	_, p := pressable(r, "seeding")
	if !strings.Contains(p.Press[0].Waits, "") || p.Press[0].Waits == "" {
		t.Fatalf("it does not say that it saves nothing yet: %+v", p.Press[0])
	}
	s := r.begin(p)
	for i := 0; i < 5; i++ {
		r.w.Now = r.w.Now.Add(6 * time.Minute)
		r.e.Shrink(bg)
	}
	if s = r.shrink(s.ID); s.State != "seeding" {
		t.Fatal(s.State)
	}
	if r.w.Did("press") > 0 {
		t.Fatal("it began to take up room while the original still has to stay")
	}
	for i := range r.w.JobsL {
		r.w.JobsL[i].Ratio, r.w.JobsL[i].SeedSecs = new(50.0), new(int64(900*86400))
	}
	r.e.SyncAll(bg)
	if s = r.until(s.ID, "ready", "worse", "stuck"); s.State != "ready" {
		t.Fatalf("%+v", s)
	}
}

func TestSmallerStopsWhenItShould(t *testing.T) {
	for name, c := range map[string]func(r *rig, s core.Shrink){
		"the original changed": func(r *rig, s core.Shrink) {
			n := *r.w.Disk.Files[s.Files[0].Path]
			n.id.Mtime, n.id.Ino = 99, 987654
			r.w.Disk.Files[s.Files[0].Path] = &n
		},
		"it would not be smaller":   func(r *rig, s core.Shrink) { r.w.Stubborn = true },
		"it did not come out right": func(r *rig, s core.Shrink) { r.w.Spoils = "a sound track is missing" },
	} {
		t.Run(name, func(t *testing.T) {
			r := pressRig(t)
			_, p := pressable(r, "")
			s := r.begin(p)
			c(r, s)
			before := r.w.Shown()
			if s = r.until(s.ID, "stuck", "ready", "worse"); s.State != "stuck" || s.Note == "" {
				t.Fatalf("%+v", s)
			}
			if r.w.Shown() != before {
				t.Fatalf("files changed:\n%s\n---\n%s", before, r.w.Shown())
			}
			t.Log(s.Note)
		})
	}
}

func TestSmallerPauseCancelRestart(t *testing.T) {
	r := pressRig(t)
	r.w.Takes = 150 * time.Millisecond
	_, p := pressable(r, "")
	before := r.w.Shown()
	s := r.begin(p)
	s = r.until(s.ID, "working")
	if err := r.e.PauseLine(bg, true); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	r.e.Shrink(bg)
	if s = r.shrink(s.ID); s.State != "working" || !s.Paused {
		t.Fatalf("not paused: %+v", s)
	}
	r.w.Disk.Forget() // the app is started again: it begins anew, still paused
	r.e.Shrink(bg)
	time.Sleep(300 * time.Millisecond)
	r.e.Shrink(bg)
	if s = r.shrink(s.ID); s.State != "working" || !s.Paused {
		t.Fatalf("a restart ended the pause: %+v", s)
	}
	r.e.PauseLine(bg, false)
	time.Sleep(200 * time.Millisecond)
	r.e.Shrink(bg)
	if s = r.shrink(s.ID); s.State != "made" {
		t.Fatalf("%+v", s)
	}
	if err := r.e.CallOff(bg, s.ID); err != nil { // finished, but not in place yet
		t.Fatal(err)
	}
	if r.w.Shown() != before {
		t.Fatalf("calling it off left something:\n%s\n---\n%s", before, r.w.Shown())
	}
	for p := range r.w.Disk.Files {
		if strings.Contains(p, "/press-") {
			t.Fatal("left behind: ", p)
		}
	}
	r.e.Shrink(bg)
	if s = r.shrink(s.ID); s.State != "over" {
		t.Fatal(s.State)
	}
}

func TestSmallerSwapGoesWrong(t *testing.T) {
	t.Run("refused", func(t *testing.T) {
		r := pressRig(t)
		_, p := pressable(r, "")
		s := r.until(r.begin(p).ID, "made")
		r.w.Fail["trade"] = errors.New("the disk is read-only")
		for i := 0; i < 30; i++ {
			r.w.Now = r.w.Now.Add(2 * time.Minute)
			r.e.Shrink(bg)
		}
		if s = r.shrink(s.ID); s.State != "made" || !strings.Contains(s.Note, "read-only") || r.w.Did("trade") != 3 {
			t.Fatalf("%d tries, %+v", r.w.Did("trade"), s)
		}
		if d := r.w.Disk.Files[p.Press[0].Path]; d.id != p.Press[0].Want {
			t.Fatal("the original is gone")
		}
		delete(r.w.Fail, "trade")
		q, err := r.e.PreviewShrink(bg, "me", s.ID)
		if err != nil || len(q.Blocks) > 0 {
			t.Fatal(err, q)
		}
		r.wait(r.e.Run(bg, "me", q.ID))
		if s = r.until(s.ID, "ready", "stuck", "worse"); s.State != "ready" {
			t.Fatalf("%+v", s)
		}
	})
	t.Run("the answer got lost", func(t *testing.T) {
		r := pressRig(t)
		_, p := pressable(r, "")
		r.w.After["trade"] = fsx.Unsure{Err: errors.New("the line went dead")}
		s := r.until(r.begin(p).ID, "ready", "stuck", "worse")
		if s.State != "ready" || len(binOf(r, s.Op)) == 0 {
			t.Fatalf("%+v", s)
		}
	})
}

func TestSmallerNotWhileItPlays(t *testing.T) {
	r := pressRig(t)
	row, p := pressable(r, "")
	s := r.until(r.begin(p).ID, "made")
	before := r.w.Shown()
	it := r.e.Lib().Scope(row).T.Items[0]
	r.w.StreamsL = append(r.w.StreamsL, stream(it.Conn, it.ID))
	for i := 0; i < 5; i++ {
		r.w.Now = r.w.Now.Add(2 * time.Minute)
		r.e.Shrink(bg)
	}
	if s = r.shrink(s.ID); s.State != "made" || !strings.Contains(s.Note, "play") {
		t.Fatalf("%+v", s)
	}
	if r.w.Shown() != before {
		t.Fatal("a file was swapped while somebody watches it")
	}
	r.w.StreamsL = nil
	if s = r.until(s.ID, "ready", "stuck", "worse"); s.State != "ready" {
		t.Fatalf("%+v", s)
	}
}

func TestSmallerAsksAgain(t *testing.T) { // what was agreed to is what happens, and nothing more
	r := pressRig(t)
	row, p := pressable(r, "")
	s := r.until(r.begin(p).ID, "made")
	sc := r.e.Lib().Scope(row)
	other := *sc.Jobs[0].Job
	other.ID, other.Name = "new-one", "added later"
	r.w.JobsL = append(r.w.JobsL, other)
	r.e.SyncAll(bg)
	before := r.w.Shown()
	for i := 0; i < 4; i++ {
		r.w.Now = r.w.Now.Add(2 * time.Minute)
		r.e.Shrink(bg)
	}
	if s = r.shrink(s.ID); s.State != "made" || r.w.Shown() != before {
		t.Fatalf("it went on with a download nobody was asked about: %+v", s)
	}
	t.Log(s.Note)
	q, err := r.e.PreviewShrink(bg, "me", s.ID)
	if err != nil || len(q.Blocks) > 0 || len(q.Warn) == 0 {
		t.Fatal(err, q)
	}
	if o := r.wait(r.e.Run(bg, "me", q.ID)); o.State != "done" {
		t.Fatalf("%+v", o)
	}
	if s = r.until(s.ID, "ready", "stuck", "worse"); s.State != "ready" {
		t.Fatalf("%+v", s)
	}
}

func TestSmallerOriginals(t *testing.T) {
	t.Run("kept until the new one has proven itself", func(t *testing.T) {
		r := pressRig(t)
		_, p := pressable(r, "")
		s := r.until(r.begin(p).ID, "settling")
		r.w.Now = r.w.Now.Add(400 * 24 * time.Hour)
		r.e.Expire(bg)
		if len(binOf(r, s.Op)) == 0 {
			t.Fatal("the original expired before the new file was known to work")
		}
		if q, _ := r.e.PreviewBin(bg, "me", "empty", core.Choice{Rows: binOf(r, s.Op)}); len(q.Blocks) == 0 {
			t.Fatal("the original could be emptied")
		}
	})
	t.Run("let go by itself if that was agreed", func(t *testing.T) {
		r := pressRig(t)
		row, _ := pressable(r, "")
		p, err := r.e.PreviewPress(bg, "me", core.Choice{Rows: []string{row}, Level: "same", How: core.How{Forever: true}})
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(p.Steps, func(s core.Step) bool { return s.NoUndo }) {
			t.Fatal("the review does not say so")
		}
		s := r.until(r.begin(p).ID, "over")
		if len(binOf(r, s.Op)) > 0 {
			t.Fatal("still there")
		}
		if d := r.w.Disk.Files[p.Press[0].Path]; d == nil || d.id != s.Files[0].New.ID {
			t.Fatal("the smaller file is gone too")
		}
	})
}

func TestSmallerPreview(t *testing.T) {
	r := pressRig(t)
	row, p := pressable(r, "")
	r.w.NoPress = "ffmpeg is not installed"
	if q := r.presses("same", row); !strings.Contains(codes(q.Blocks), "studio") {
		t.Fatal(codes(q.Blocks))
	}
	r.w.NoPress = ""
	if _, err := r.e.BeginPress(bg, "someone else", p.ID); err == nil {
		t.Fatal("somebody else's preview")
	}
	if _, err := r.e.Run(bg, "me", p.ID); err == nil {
		t.Fatal("it was run like a cleanup")
	}
	r.begin(p)
	if _, err := r.e.BeginPress(bg, "me", p.ID); err == nil {
		t.Fatal("used twice")
	}
	x := r.e.Lib().Rows("title")[0]
	r.keep(x.Key)
	if q := r.presses("same", x.Key); !strings.Contains(codes(q.Blocks), "keep") {
		t.Fatal(codes(q.Blocks))
	}
}

func stream(conn, item string) model.Stream {
	return model.Stream{Conn: conn, ItemID: item, User: "Ben"}
}

func TestSmallerObeysStop(t *testing.T) {
	r := pressRig(t)
	row, _ := pressable(r, "")
	p, _ := r.e.PreviewPress(bg, "me", core.Choice{Rows: []string{row}, Level: "same", How: core.How{Forever: true}})
	s := r.until(r.begin(p).ID, "made")
	before := r.w.Shown()
	r.e.Change(func(x *core.Settings) error { x.Automatic.Stop = true; return nil })
	for i := 0; i < 5; i++ {
		r.w.Now = r.w.Now.Add(2 * time.Minute)
		r.e.Shrink(bg)
	}
	if r.shrink(s.ID).State != "made" || r.w.Shown() != before {
		t.Fatal("it went on after everything was stopped")
	}
}

func TestSmallerPreviewGoesStale(t *testing.T) { // somebody presses play between looking and saying yes
	r := pressRig(t)
	row, p := pressable(r, "")
	s := r.until(r.begin(p).ID, "made")
	q, err := r.e.PreviewShrink(bg, "me", s.ID)
	if err != nil || len(q.Blocks) > 0 {
		t.Fatal(err, q)
	}
	it := r.e.Lib().Scope(row).T.Items[0]
	r.w.StreamsL = append(r.w.StreamsL, stream(it.Conn, it.ID))
	before := r.w.Shown()
	if _, err := r.e.Run(bg, "me", q.ID); err == nil || r.w.Shown() != before {
		t.Fatal("it was swapped while it plays:", err)
	}
}
