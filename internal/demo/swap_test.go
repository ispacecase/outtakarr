package demo

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/model"
)

// pickSmaller starts replacing a title with the first smaller version on offer and returns the plan.
func (r *rig) pickSmaller(row string) *core.Plan {
	r.Helper()
	o, err := r.e.Smaller(bg, row)
	if err != nil {
		r.Fatal(err)
	}
	if len(o.Releases) != 2 || o.Bigger != 1 {
		r.Fatalf("offers: %+v", o)
	}
	p, err := r.e.PreviewSwap(bg, "me", "replace", core.Choice{Rows: []string{row}, Get: o.Releases[1].ID})
	if err != nil {
		r.Fatal(err)
	}
	return p
}

// follow lets time pass until the swap is no longer on its way.
func (r *rig) follow() core.Swap {
	r.Helper()
	for i := 0; i < 12; i++ {
		s := r.e.Swaps()[0]
		if s.State != "fetching" && s.State != "placing" && s.State != "checking" {
			return s
		}
		r.w.Now = r.w.Now.Add(time.Minute)
		r.e.Follow(bg)
	}
	return r.e.Swaps()[0]
}

func swappable(r *rig) *core.Row {
	for _, x := range r.e.Lib().Rows("title") {
		if o, err := r.e.Smaller(bg, x.Key); err == nil && len(o.Have) == 1 && len(o.Releases) == 2 {
			keep := false
			for _, q := range x.Reasons {
				keep = keep || q.Code == "keep" || q.Code == "playing"
			}
			if !keep {
				return x
			}
		}
	}
	r.Fatal("nothing can be swapped")
	return nil
}

func TestSwapForSmaller(t *testing.T) {
	r := newRig(t)
	r.w.Now = r.e.Clock()
	r.e.Clock = func() time.Time { return r.w.Now }
	row := swappable(r)
	before := r.w.Shown()
	p := r.pickSmaller(row.Key)
	if len(p.Blocks) > 0 || p.Steps[0].Kind != "hold" || p.Steps[len(p.Steps)-1].Kind != "grab" {
		t.Fatalf("plan: %+v", p)
	}
	if o := r.wait(r.e.Run(bg, "me", p.ID)); o.State != "done" {
		t.Fatalf("%+v", o)
	}
	if r.w.Shown() != before {
		t.Fatal("fetching changed the files")
	}
	// while it is on its way, neither the title nor its safety copy can be removed
	if p := r.plan(with(full, row.Key)); len(p.Blocks) == 0 {
		t.Fatal("a cleanup was allowed in the middle of a replacement")
	}
	held := r.e.Swaps()[0].Old[0].Bin
	if p, _ := r.e.PreviewBin(bg, "me", "empty", core.Choice{Rows: []string{held}}); len(p.Blocks) == 0 {
		t.Fatal("the safety copy could be emptied")
	}
	s := r.follow()
	if s.State != "ready" || len(s.New) != 1 {
		t.Fatalf("%+v", s)
	}
	if strings.Contains(r.w.Shown(), s.Old[0].Here+" ") {
		t.Fatal("the old file is still in the library")
	}
	t.Log(s.Note)
	// and all the way back
	b, err := r.e.PreviewSwap(bg, "me", "unreplace", core.Choice{Rows: []string{s.ID}})
	if err != nil || len(b.Blocks) > 0 {
		t.Fatal(err, b)
	}
	if o := r.wait(r.e.Run(bg, "me", b.ID)); o.State != "done" {
		t.Fatalf("%+v", o)
	}
	if r.w.Shown() != before {
		t.Fatalf("not as it was:\n%s\n---\n%s", before, r.w.Shown())
	}
	for _, x := range r.w.TitlesL {
		if x.Name == row.Title && x.Monitored != nil && !*x.Monitored {
			t.Fatal("the manager no longer watches for it")
		}
	}
	if r.e.Swaps()[0].State != "over" {
		t.Fatal(r.e.Swaps()[0])
	}
}

func TestSwapThatLosesALanguage(t *testing.T) {
	r := newRig(t)
	r.w.Now = r.e.Clock()
	r.e.Clock = func() time.Time { return r.w.Now }
	row := swappable(r)
	for i := range r.w.TitlesL {
		for f := range r.w.TitlesL[i].Files {
			r.w.TitlesL[i].Files[f].Audio = []string{"eng", "spa"}
		}
	}
	r.e.SyncAll(bg)
	r.w.Poor = true
	p := r.pickSmaller(row.Key)
	r.wait(r.e.Run(bg, "me", p.ID))
	s := r.follow()
	if s.State != "worse" || !strings.Contains(s.Note, "Spanish") {
		t.Fatalf("%+v", s)
	}
	r.w.Now = r.w.Now.Add(400 * 24 * time.Hour)
	r.e.Expire(bg)
	for _, b := range r.e.Bin() {
		if b.ID == s.Old[0].Bin {
			return
		}
	}
	t.Fatal("the only copy with Spanish expired from the bin")
}

func TestSwapOffersStayWhereTheyBelong(t *testing.T) {
	r := newRig(t)
	row := swappable(r)
	o, _ := r.e.Smaller(bg, row.Key)
	for _, x := range r.e.Lib().Rows("title") {
		if x.Key == row.Key {
			continue
		}
		if _, err := r.e.PreviewSwap(bg, "me", "replace", core.Choice{Rows: []string{x.Key}, Get: o.Releases[0].ID}); err == nil {
			t.Fatal("an offer for one title was taken for", x.Title)
		}
	}
	r.e.DB.Put("mark", "k1", core.Mark{ID: "k1", Kind: "keep", Row: row.Key})
	r.e.Rebuild()
	if p, err := r.e.PreviewSwap(bg, "me", "replace", core.Choice{Rows: []string{row.Key}, Get: o.Releases[0].ID}); err == nil && len(p.Blocks) == 0 {
		t.Fatal("a kept title could be replaced")
	}
}

func TestSwapCalledOff(t *testing.T) {
	r := newRig(t)
	row := swappable(r)
	before := r.w.Shown()
	r.wait(r.e.Run(bg, "me", r.pickSmaller(row.Key).ID))
	b, err := r.e.PreviewSwap(bg, "me", "unreplace", core.Choice{Rows: []string{r.e.Swaps()[0].ID}})
	if err != nil || len(b.Blocks) > 0 {
		t.Fatal(err, b)
	}
	if o := r.wait(r.e.Run(bg, "me", b.ID)); o.State != "done" || r.w.Shown() != before || len(r.e.Bin()) != 0 {
		t.Fatalf("%+v %d", o, len(r.e.Bin()))
	}
}

func TestSwapFetchRefused(t *testing.T) {
	r := newRig(t)
	row := swappable(r)
	before := r.w.Shown()
	p := r.pickSmaller(row.Key)
	r.w.Fail["grab"] = errors.New("no")
	r.wait(r.e.Run(bg, "me", p.ID))
	if s := r.e.Swaps()[0]; s.State != "stuck" || r.w.Shown() != before {
		t.Fatalf("%+v", s)
	}
}

// A release that is already here, seeding on from an earlier swap, is used as it is instead of fetched again.
func TestSwapWithWhatIsAlreadyHere(t *testing.T) {
	r := newRig(t)
	r.w.Now = r.e.Clock()
	r.e.Clock = func() time.Time { return r.w.Now }
	row := swappable(r)
	o, _ := r.e.Smaller(bg, row.Key)
	pick := o.Releases[1]
	r.w.mu.Lock()
	var like model.Job
	for _, j := range r.w.JobsL {
		if j.Complete && !j.Busy {
			like = j
			break
		}
	}
	title := ""
	for _, x := range r.w.TitlesL {
		if x.Name == row.Title && len(x.Files) > 0 {
			title = x.ID
		}
	}
	like.ID, like.Name, like.Size = "dlb"+title, pick.Title, pick.Size
	r.w.JobsL = append(r.w.JobsL, like)
	r.w.Offers[like.ID] = pick
	r.w.mu.Unlock()
	r.e.SyncAll(bg)
	p, err := r.e.PreviewSwap(bg, "me", "replace", core.Choice{Rows: []string{row.Key}, Get: pick.ID})
	if err != nil || len(p.Blocks) > 0 {
		t.Fatal(err, p)
	}
	if s := p.Steps[len(p.Steps)-1].Text; !strings.Contains(s, "already") {
		t.Fatal(s)
	}
	if x := r.wait(r.e.Run(bg, "me", p.ID)); x.State != "done" {
		t.Fatalf("%+v", x)
	}
	if len(r.w.Coming) > 0 {
		t.Fatal("it was fetched again")
	}
	if s := r.follow(); s.State != "ready" {
		t.Fatalf("%+v", s)
	}
}

// A manager that imported this very download before leaves it out of its queue when it is fetched again.
func TestSwapTheManagerDoesNotList(t *testing.T) {
	for _, theirs := range []bool{false, true} {
		r := newRig(t)
		r.w.Now = r.e.Clock()
		r.e.Clock = func() time.Time { return r.w.Now }
		row := swappable(r)
		o, _ := r.e.Smaller(bg, row.Key)
		pick := o.Releases[1]
		p, err := r.e.PreviewSwap(bg, "me", "replace", core.Choice{Rows: []string{row.Key}, Get: pick.ID})
		if err != nil || len(p.Blocks) > 0 {
			t.Fatal(err, p)
		}
		if x := r.wait(r.e.Run(bg, "me", p.ID)); x.State != "done" {
			t.Fatalf("%+v", x)
		}
		r.w.Lock(func() {
			r.w.Coming = nil
			like := r.w.JobsL[slices.IndexFunc(r.w.JobsL, func(j model.Job) bool { return j.Complete && !j.Busy })]
			like.ID, like.Name, like.Size = "dl"+pick.ID, pick.Title, pick.Size
			r.w.JobsL = append(r.w.JobsL, like)
			r.w.Offers[like.ID] = pick
			for i := range r.w.TitlesL { // the manager went ahead and swapped the file itself
				if f := r.w.TitlesL[i].Files; theirs && len(f) > 0 && r.w.TitlesL[i].Name == row.Title {
					r.w.TitlesL[i].Files = slices.Clone(f)
					r.w.TitlesL[i].Files[0].ID = "other"
				}
			}
		})
		want := "ready"
		if theirs {
			want = "stuck"
		}
		if s := r.follow(); s.State != want {
			t.Fatalf("want %s: %+v", want, s)
		}
	}
}
