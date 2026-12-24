package demo

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/notify"
)

// auto gives pool A, which is 14% free, a rule that starts below 15% and stops at 25%.
func auto(t *testing.T, mode string, change func(*core.AutoRule)) (*rig, *time.Time) {
	r := newRig(t)
	now := r.e.Clock()
	r.e.Clock = func() time.Time { return now }
	s := r.e.Settings()
	a := core.AutoRule{ID: "r", Name: "Make room", Pool: "local/A", LowPct: 15, TargetPct: 25, WaitHours: 24, CoolHours: 12, Manager: "unmonitor", Forever: true}
	for _, x := range r.e.Shelves() {
		if strings.HasSuffix(x.Pool, "/A") {
			a.Pool = x.Pool
		}
	}
	if change != nil {
		change(&a)
	}
	s.Automatic = core.Automation{Mode: mode, Rules: []core.AutoRule{a}}
	if err := r.e.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	return r, &now
}

func (r *rig) later(now *time.Time, d time.Duration) *core.Proposal {
	*now = now.Add(d)
	r.e.SyncAll(bg)
	r.e.Automate(bg)
	if ps := r.e.Proposals(); len(ps) > 0 {
		if ps[0].Op != "" {
			o, err := r.e.Op(ps[0].Op)
			r.wait(o, err)
		}
		return &ps[0]
	}
	return nil
}

func TestAutomaticTarget(t *testing.T) {
	r, now := auto(t, "auto", nil)
	free := r.w.Disk.Free["A"]
	p := r.later(now, 0)
	if p == nil || p.Need != 11*GiB || p.State != "waiting" {
		t.Fatalf("14%% free with a 25%% target needs exactly 11 GiB: %+v", p)
	}
	var got int64
	for _, x := range p.Picks {
		got += x.Bytes
	}
	t.Logf("needs 11 GiB, would remove %v for %d GiB", p.Picks[0].Names, got/GiB)
	if r.later(now, time.Hour); r.w.Disk.Free["A"] != free {
		t.Fatal("it did not wait")
	}
	if n := len(r.e.Proposals()); n != 1 {
		t.Fatal("asked twice for the same drive", n)
	}
	if p = r.later(now, 24*time.Hour); p.State != "done" || r.w.Disk.Free["A"] != free+got {
		t.Fatal(p.State, p.Why, r.w.Disk.Free["A"]-free)
	}
	r.w.Lock(func() { r.w.Disk.Free["A"] = free }) // full again at once
	if r.later(now, time.Hour); len(r.e.Proposals()) != 1 {
		t.Fatal("did not cool down")
	}
}

func TestAutomaticOtherPool(t *testing.T) {
	r, now := auto(t, "auto", func(a *core.AutoRule) { a.Pool = strings.TrimSuffix(a.Pool, "A") + "B" })
	if p := r.later(now, 0); p != nil {
		t.Fatal("pool B has room, but something was proposed", p)
	}
}

func TestAutomaticLimits(t *testing.T) {
	r, now := auto(t, "auto", func(a *core.AutoRule) { a.MaxItems = 1; a.MaxBytes = 8 * GiB })
	p := r.later(now, 0)
	if p == nil || len(p.Picks) != 1 || p.Picks[0].Bytes > 8*GiB {
		t.Fatalf("over the limit: %+v", p)
	}
}

func TestAutomaticModesAndStop(t *testing.T) {
	r, now := auto(t, "manual", nil)
	if p := r.later(now, 0); p != nil {
		t.Fatal("manual means nothing is even suggested")
	}
	r, now = auto(t, "suggest", nil)
	free := r.w.Disk.Free["A"]
	if p := r.later(now, 0); p == nil || p.Auto {
		t.Fatal("no suggestion")
	}
	if r.later(now, 100*time.Hour); r.w.Disk.Free["A"] != free {
		t.Fatal("a suggestion ran by itself")
	}
	r, now = auto(t, "auto", nil)
	r.later(now, 0)
	s := r.e.Settings()
	s.Automatic.Stop = true
	r.e.SaveSettings(s)
	if p := r.later(now, 48*time.Hour); p.State != "waiting" || r.w.Disk.Free["A"] != free || r.e.Doubt() == "" {
		t.Fatal("the emergency stop did not stop it", p.State)
	}
}

func TestAutomaticVeto(t *testing.T) {
	r, now := auto(t, "auto", nil)
	free := r.w.Disk.Free["A"]
	p := r.later(now, 0)
	if _, err := r.e.Answer(p.ID, nil, true, "Bo"); err != nil {
		t.Fatal(err)
	}
	if p = r.later(now, 11*time.Hour); p.State != "vetoed" || r.w.Disk.Free["A"] != free || len(r.e.Proposals()) != 1 {
		t.Fatal("a no was not respected", p.State, len(r.e.Proposals()))
	}
	// sparing one title removes only the rest
	r, now = auto(t, "auto", nil)
	p = r.later(now, 0)
	saved, all := p.Picks[0].Rows[0], len(p.Picks)
	r.e.Answer(p.ID, []string{saved}, false, "Bo")
	p = r.later(now, 25*time.Hour)
	if r.e.Lib().Scope(saved) == nil {
		t.Fatal("the spared title went")
	}
	t.Logf("%d proposed, one spared, ended %s %s", all, p.State, p.Why)
	// asking to keep it counts too, even if nobody answered yet
	r, now = auto(t, "auto", nil)
	p = r.later(now, 0)
	saved = p.Picks[0].Rows[0]
	r.e.DB.Put("mark", "m", core.Mark{ID: "m", Kind: "ask", Row: saved, By: "Bo", At: *now})
	r.e.Rebuild()
	if r.later(now, 25*time.Hour); r.e.Lib().Scope(saved) == nil {
		t.Fatal("somebody asked to keep it, and it went")
	}
}

func TestAutomaticDoubt(t *testing.T) {
	r, now := auto(t, "auto", nil)
	free := r.w.Disk.Free["A"]
	r.later(now, 0)
	*now = now.Add(25 * time.Hour) // nothing was refreshed since
	r.e.Automate(bg)
	if r.w.Disk.Free["A"] != free || !strings.Contains(r.e.Doubt(), "recently") {
		t.Fatal("ran on old information", r.e.Doubt())
	}
	for id := range map[string]int{r.e.Conns()[0].ID: 0} {
		r.w.Lock(func() { r.w.Down = map[string]error{id: io.ErrUnexpectedEOF} })
	}
	if r.later(now, 0); r.w.Disk.Free["A"] != free || !strings.Contains(r.e.Doubt(), "trouble") {
		t.Fatal("ran while a program was down", r.e.Doubt())
	}
	r, now = auto(t, "auto", nil)
	r.later(now, 0)
	r.w.Lock(func() { r.w.Disk.Total["A"] = 200 * GiB })
	if p := r.later(now, 25*time.Hour); p.State != "dropped" || !strings.Contains(p.Why, "size") {
		t.Fatal("the drive changed and it went on", p)
	}
}

func TestAutomaticNotice(t *testing.T) {
	r, now := auto(t, "auto", func(a *core.AutoRule) { a.Notice = true })
	free, up := r.w.Disk.Free["A"], false
	var got []string
	key := "made-up-signing-key"
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		if !up {
			w.WriteHeader(500)
			return
		}
		b, _ := io.ReadAll(q.Body)
		if q.Header.Get("X-Reclaimarr-Signature") != notify.Sign(key, q.Header.Get("X-Reclaimarr-Timestamp"), b) {
			t.Error("the signature does not match")
		}
		var m notify.Message
		json.Unmarshal(b, &m)
		got = append(got, m.Event+": "+m.Title+" / "+m.Text)
	}))
	defer hook.Close()
	s := r.e.Settings()
	s.Notify = []core.Destination{{ID: "d", Kind: "webhook", Name: "hook", Secret: map[string]string{"url": hook.URL, "key": key}, Events: []string{"notice", "done"}}}
	r.e.SaveSettings(s)
	r.e.Demo = false
	defer func() { r.e.Demo = true }()
	r.later(now, 0)
	r.e.Post(bg)
	if p := r.later(now, 25*time.Hour); p.State != "waiting" || r.w.Disk.Free["A"] != free || !strings.Contains(p.Why, "notice") {
		t.Fatal("the notice failed, and it ran anyway", p)
	}
	up = true
	r.e.Post(bg)
	r.e.Post(bg)
	if len(got) != 1 || !strings.Contains(got[0], "Leaving soon") {
		t.Fatal("wanted the notice exactly once", got)
	}
	if strings.Contains(got[0], "asked for") {
		t.Fatal("who asked for it was in the notice", got)
	}
	if p := r.later(now, 2*time.Hour); p.State != "done" {
		t.Fatal(p.State, p.Why)
	}
	r.e.Post(bg)
	t.Log(strings.Join(got, "\n"))
}
