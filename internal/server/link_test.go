package server

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/demo"
	"github.com/ispacecase/outtakarr/internal/store"
)

// pair is a house next to its files, and a computer somewhere else. Only the computer calls.
type pair struct {
	home, away *rig
	w          *demo.World
	off        atomic.Bool // home is out of reach
	at         *httptest.Server
}

func (p *pair) meet() {
	p.away.Helper()
	p.away.s.copies.down = time.Time{}
	if w := p.away.do("admin", "POST", "link/now", nil); w.Code != 200 {
		p.away.Fatal(w.Code, w.Body)
	}
}

func fresh(t *testing.T, name string) *rig {
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e, err := core.NewEngine(db)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{E: e, Web: fstest.MapFS{}, Version: "test", Code: "code-1234"}
	s.Belong()
	if err := e.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := &rig{t, s, s.Handler(), map[string]*http.Cookie{}}
	w := r.do("", "POST", "first", map[string]any{"Code": "code-1234", "Name": name, "Password": pass})
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	r.c["admin"] = w.Result().Cookies()[0]
	return r
}

func two(t *testing.T) *pair {
	p := &pair{}
	p.home, p.w = openWorld(t)
	p.at = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.off.Load() {
			http.Error(w, "nobody home", 502)
			return
		}
		p.home.h.ServeHTTP(w, r)
	}))
	t.Cleanup(p.at.Close)
	p.home.s.E.SaveLight(core.Light{ID: "ann", Accts: []string{"plex-demo|u1"}, To: []string{}})
	p.home.s.E.SaveLight(core.Light{ID: "ben", Accts: []string{"plex-demo|u2"}, To: []string{}})
	p.away = fresh(t, "cody")
	p.away.s.E.Clock = p.home.s.E.Clock
	p.join()
	return p
}

func (p *pair) join() {
	p.away.Helper()
	w := p.home.do("admin", "POST", "link/code", map[string]any{"URL": p.at.URL})
	var x struct{ Code string }
	json.Unmarshal(w.Body.Bytes(), &x)
	if w.Code != 200 || !strings.HasPrefix(x.Code, p.at.URL+"#") {
		p.away.Fatal(w.Code, w.Body)
	}
	if w := p.away.do("admin", "POST", "link/join", map[string]any{"Code": x.Code, "Name": "laptop"}); w.Code != 200 {
		p.away.Fatal(w.Code, w.Body)
	}
	if w := p.away.do("admin", "POST", "link/join", map[string]any{"Code": x.Code}); w.Code == 200 {
		p.away.Fatal("a code worked twice")
	}
}

func (r *rig) get(path string, v any) {
	r.Helper()
	w := r.do("admin", "GET", path, nil)
	if w.Code != 200 {
		r.Fatal(path, w.Code, w.Body)
	}
	json.Unmarshal(w.Body.Bytes(), v)
}

func (r *rig) must(path string, body any) {
	r.Helper()
	if w := r.do("admin", "POST", path, body); w.Code != 200 {
		r.Fatal(path, w.Code, w.Body)
	}
}

// The other copy shows the same things, also when home is off, and knows nothing about anybody else.
func TestTheSamePlace(t *testing.T) {
	p := two(t)
	rows := func(r *rig) (out []string) {
		w := r.do("admin", "POST", "rows", map[string]any{"level": "title", "limit": 50})
		var x struct{ Rows []struct{ Title string } }
		json.Unmarshal(w.Body.Bytes(), &x)
		for _, y := range x.Rows {
			out = append(out, y.Title)
		}
		return
	}
	want := strings.Join(rows(p.home), ",")
	if got := strings.Join(rows(p.away), ","); got != want || want == "" {
		t.Fatal(got, want)
	}
	p.off.Store(true)
	w := p.away.do("admin", "POST", "rows", map[string]any{"level": "title", "limit": 50})
	if got := strings.Join(rows(p.away), ","); got != want || w.Header().Get("X-Outtakarr-As-Of") == "" {
		t.Fatal("not the same without home:", got, want)
	}
	for _, q := range []string{"town?zone=UTC", "street?zone=UTC", "game", "home"} {
		if w := p.away.do("admin", "GET", q, nil); w.Code != 200 {
			t.Error(q, w.Code, w.Body)
		}
	}
	// nothing about Ben, who shares with nobody, and nothing that opens a door
	for _, k := range []string{"conn", "snap", "night", "light", "work", "op", "settings"} {
		ds, _ := p.away.s.E.DB.Raw(k)
		for id, d := range ds {
			if b := string(d.Body); strings.Contains(b, `"u2"`) || strings.Contains(b, "Ben") || strings.Contains(b, "|u2") || strings.Contains(b, `"url":"http`) || strings.Contains(b, "sealed") {
				t.Errorf("%s %s says too much: %.300s", k, id, b)
			}
		}
	}
	if e := p.away.s.E; e.FS("local") != nil || e.Adapter("plex-demo") != nil {
		t.Fatal("the copy that is away has hands")
	}
	if _, err := p.away.s.E.Run(t.Context(), "cody", "x"); err != core.ErrAway {
		t.Fatal(err)
	}
}

// Both write while they cannot hear each other. Nothing of either is lost, and both end up the same.
func TestBothChanged(t *testing.T) {
	p := two(t)
	h, a := p.home, p.away
	say := func(r *rig, line string) { r.Helper(); r.must("game", map[string]any{"Line": line, "Zone": "UTC"}) }
	say(h, "look")
	p.meet()
	var trail core.Trail
	w := h.do("admin", "POST", "trail", map[string]any{"who": "Nora", "steps": []map[string]any{{"name": "A tape", "look": "cassette"}}})
	json.Unmarshal(w.Body.Bytes(), &trail)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	p.meet()
	p.off.Store(true)
	say(h, "inventory")
	say(a, "look")
	say(a, "wait")
	put := func(r *rig, name string) {
		t := trail
		t.Steps = append(append([]core.Stone{}, trail.Steps...), core.Stone{Name: name, Look: "record"})
		r.must("trail", t)
	}
	put(h, "From home")
	put(a, "From away")
	h.must("town/flat", map[string]any{"ID": "h1", "Put": map[string]any{"what": "lamp", "x": 10, "y": 10}})
	a.must("town/flat", map[string]any{"ID": "a1", "Put": map[string]any{"what": "chair", "x": 50, "y": 10}})
	p.off.Store(false)
	p.meet()
	p.meet()
	for _, k := range core.Theirs {
		x, _ := h.s.E.Mine("ann", k)
		y, _ := a.s.E.Mine("cody", k)
		if digest(sums(x)) != digest(sums(y)) {
			t.Errorf("%s is not the same on both: %v / %v", k, sums(x), sums(y))
		}
	}
	x, _ := h.s.E.Mine("ann", "trail")
	if b := string(x[trail.ID].Body); !strings.Contains(b, "From home") || !strings.Contains(b, "From away") || strings.Count(b, "A tape") != 1 {
		t.Error("a trail lost something:", b)
	}
	y, _ := h.s.E.Mine("ann", "flat")
	if b := string(y[core.Me].Body); !strings.Contains(b, "h1") || !strings.Contains(b, "a1") {
		t.Error("the flat lost something:", b)
	}
	z, _ := h.s.E.Mine("ann", "game")
	var g struct{ Log []struct{ In string } }
	json.Unmarshal(z[core.Me].Body, &g)
	in := ""
	for _, l := range g.Log {
		in += l.In + " "
	}
	if !strings.Contains(in, "inventory") || !strings.Contains(in, "wait") {
		t.Error("the game lost something:", in)
	}
	// taken out here, untouched there: gone on both
	a.must("trail", map[string]any{"id": trail.ID, "out": true})
	p.meet()
	if x, _ = h.s.E.Mine("ann", "trail"); len(x) != 0 {
		t.Error("it came back")
	}
}

// Something chosen while home is off happens there, once, and only if it is still what was chosen.
func TestWish(t *testing.T) {
	p := two(t)
	row, title := "", ""
	for _, r := range p.home.s.E.Lib().Rows("title") {
		if q := p.home.s.E.Lib().Plan(core.Choice{Rows: []string{r.Key}, How: p.home.s.E.Settings().How}); len(q.Blocks) == 0 && len(q.Steps) > 0 {
			row, title = r.Key, r.Title
			break
		}
	}
	if row == "" {
		t.Fatal("nothing in the sample may go")
	}
	b, _ := json.Marshal(p.home.s.E.Settings().How)
	ch := map[string]any{}
	json.Unmarshal(b, &ch)
	ch["rows"] = []string{row}
	p.off.Store(true)
	p.away.s.copies.down = time.Time{}
	w := p.away.do("admin", "POST", "preview", ch)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"asOf"`) || !strings.Contains(w.Body.String(), title) {
		t.Fatal(w.Code, w.Body)
	}
	if w := p.away.do("admin", "POST", "run", map[string]any{"plan": "later"}); w.Code == 200 {
		t.Fatal("something ran without home")
	}
	p.away.must("wish", ch)
	if len(p.home.s.E.Ops()) != 0 {
		t.Fatal("something happened already")
	}
	kept, _ := p.away.s.E.DB.Raw("wished")
	p.off.Store(false)
	p.meet()
	for range 100 {
		if os := p.home.s.E.Ops(); len(os) == 1 && os[0].State != "running" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	os := p.home.s.E.Ops()
	if len(os) != 1 || os[0].State != "done" {
		ws, _ := store.All[core.Wish](p.home.s.E.DB, "wish")
		t.Fatalf("%+v %+v", os, ws)
	}
	for id, d := range kept { // it arrives again, because the answer got lost
		p.away.s.E.DB.Put("wished", id, d.Body)
	}
	p.meet()
	if len(p.home.s.E.Ops()) != 1 {
		t.Fatal("it happened twice")
	}
	// and one that is not true any more by the time it arrives
	row = ""
	for _, r := range p.home.s.E.Lib().Rows("title") {
		if q := p.home.s.E.Lib().Plan(core.Choice{Rows: []string{r.Key}, How: p.home.s.E.Settings().How}); len(q.Blocks) == 0 && len(q.Steps) > 0 {
			row = r.Key
			break
		}
	}
	ch["rows"] = []string{row}
	p.meet()
	p.off.Store(true)
	p.away.must("wish", ch)
	for id := range map[string]bool{row: true} {
		p.home.must("mark", map[string]any{"kind": "keep", "row": id})
	}
	p.off.Store(false)
	p.meet()
	var ws []core.Wish
	p.away.get("wishes", &ws)
	n := 0
	for _, w := range ws {
		if w.State == "waiting" && w.Why != "" {
			n++
			p.away.must("wish/no", map[string]any{"id": w.ID})
		}
	}
	if n != 1 || len(p.home.s.E.Ops()) != 1 {
		t.Fatal("it did not wait for a yes", ws)
	}
	if p.away.get("wishes", &ws); len(ws) != 1 {
		t.Fatal(ws)
	}
}

// What another copy may not do, and what ends it.
func TestCopyKnowsItsPlace(t *testing.T) {
	p := two(t)
	b := p.away.s.bond()
	sec, _ := p.away.s.E.DB.Unseal(b.Secret["sealed"])
	as := func(method, path, body string) (int, string) {
		q, _ := http.NewRequest(method, p.at.URL+"/api/"+path, strings.NewReader(body))
		q.Header.Set("Authorization", "Copy "+sec["key"])
		x, err := http.DefaultClient.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		defer x.Body.Close()
		o, _ := io.ReadAll(x.Body)
		return x.StatusCode, string(o)
	}
	for _, k := range []string{"GET users", "POST user", "POST user/drop", "GET tokens", "POST token", "POST password", "GET conns", "POST conn", "POST conn/drop", "POST conn/test", "GET hosts", "POST host", "POST folders", "POST place", "POST find", "POST teller", "GET here", "POST here", "GET game", "POST game", "POST link/code", "POST link/join", "GET link", "POST notice/test", "POST share"} {
		m, path, _ := strings.Cut(k, " ")
		if c, o := as(m, path, "{}"); c != 403 {
			t.Error(k, c, o)
		}
	}
	// a folder cannot be let in from there
	was := len(p.home.s.E.Settings().Roots)
	s := p.home.settings()
	s.Roots = append(s.Roots, s.Roots[0])
	s.Roots[len(s.Roots)-1].Path = "/"
	j, _ := json.Marshal(s)
	if c, o := as("POST", "settings", string(j)); c != 200 || len(p.home.s.E.Settings().Roots) != was {
		t.Fatal(c, o, p.home.s.E.Settings().Roots)
	}
	// somebody else's things cannot be written over
	p.home.s.E.DB.Put("trail", "bens", core.Trail{ID: "bens", Acct: "plex-demo|u2", Who: "Mia"})
	if c, o := as("POST", "link/give", `{"k":"trail","id":"bens","b":{"id":"bens","acct":"plex-demo|u1","who":"x"}}`); c == 200 {
		t.Fatal("wrote over somebody else's trail", o)
	}
	if c, o := as("POST", "link/give", `{"k":"light","id":"me","b":{"id":"ann","accts":["plex-demo|u2"]}}`); c == 200 {
		t.Fatal("took somebody's window", o)
	}
	// only looking
	var l struct{ Copies []Session }
	p.home.get("link", &l)
	if len(l.Copies) != 1 || l.Copies[0].Name != "laptop" || l.Copies[0].Seen.IsZero() {
		t.Fatal(l)
	}
	p.home.must("link/copy", map[string]any{"id": l.Copies[0].ID, "look": true})
	for k := range forCopies {
		if looks[k] {
			continue
		}
		m, path, _ := strings.Cut(k, " ")
		if c, o := as(m, path, "{}"); c != 403 {
			t.Error("only looking, and still:", k, c, o)
		}
	}
	for _, k := range []string{"POST stop", "POST mark", "POST unmark", "POST preview", "POST run", "POST link/wish", "POST settings", "POST views"} {
		if looks[k] {
			t.Error("a copy that only looks may", k)
		}
	}
	if w := p.home.do("operator", "POST", "link/code", map[string]any{"URL": p.at.URL}); w.Code != 403 {
		t.Error("somebody other than the owner made a copy of everything", w.Code)
	}
	// it only counts as its own person, and not on a page
	if c, _ := as("GET", "home", ""); c != 200 {
		t.Fatal(c)
	}
	p.home.must("link/copy", map[string]any{"id": l.Copies[0].ID, "out": true})
	if c, _ := as("GET", "home", ""); c != 401 {
		t.Fatal("it still gets in", c)
	}
	p.away.s.copies.down = time.Time{}
	p.away.do("admin", "POST", "link/now", nil)
	if b := p.away.s.bond(); !b.Gone {
		t.Fatal("it does not notice")
	}
	if w := p.away.do("admin", "GET", "town?zone=UTC", nil); w.Code != 200 {
		t.Fatal("it does not work on its own", w.Body)
	}
	p.join() // again
	p.meet()
	// and apart: what was made stays, what was home's goes
	p.away.must("game", map[string]any{"Line": "look"})
	p.away.must("link/leave", nil)
	for _, k := range []string{"conn", "snap", "op", "work", "inv", "roots"} {
		if ds, _ := p.away.s.E.DB.Raw(k); len(ds) != 0 {
			t.Error("left behind:", k, len(ds))
		}
	}
	if g, _ := p.away.s.E.Mine("cody", "game"); len(g) != 1 || p.away.s.E.IsAway() || p.away.s.E.FS("local") == nil {
		t.Fatal("not itself again")
	}
}

func TestSafeHome(t *testing.T) {
	for _, x := range []string{"https://a.example/x", "http://127.0.0.1:1", "http://localhost:8", "http://192.168.1.4:8787", "http://100.80.1.2", "http://[::1]:9"} {
		if _, err := safeHome(x); err != nil {
			t.Error(x, err)
		}
	}
	for _, x := range []string{"http://a.example", "http://8.8.8.8", "ftp://127.0.0.1", "", "x", "https://u:p@a.example", "http://127.0.0.1.example.com", "javascript:alert(1)"} {
		if _, err := safeHome(x); err == nil {
			t.Error(x)
		}
	}
}
