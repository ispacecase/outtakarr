package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/demo"
)

const pass = "made-up-password"

type rig struct {
	*testing.T
	s *Server
	h http.Handler
	c map[string]*http.Cookie
}

func open(t *testing.T) *rig { r, _ := openWorld(t); return r }

func openWorld(t *testing.T) (*rig, *demo.World) {
	t.Helper()
	e, world, err := demo.New(demo.Sample)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{E: e, Web: fstest.MapFS{"index.html": {Data: []byte("page")}, "web.go": {Data: []byte("code")}}, Version: "test", Code: "code-1234"}
	r := &rig{t, s, s.Handler(), map[string]*http.Cookie{}}
	if w := r.do("", "POST", "first", map[string]any{"Code": "wrong-code", "Name": "ann", "Password": pass}); w.Code < 400 {
		t.Fatal("a wrong setup code made an account")
	}
	w := r.do("", "POST", "first", map[string]any{"Code": "code-1234", "Name": "ann", "Password": pass})
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	r.c["admin"] = w.Result().Cookies()[0]
	for _, u := range [][2]string{{"ole", "operator"}, {"vic", "viewer"}} {
		if w := r.do("admin", "POST", "user", map[string]any{"name": u[0], "role": u[1], "password": pass}); w.Code != 200 {
			t.Fatal(w.Body)
		}
		w := r.do("", "POST", "login", map[string]any{"Name": u[0], "Password": pass})
		if w.Code != 200 {
			t.Fatal(w.Body)
		}
		r.c[u[1]] = w.Result().Cookies()[0]
	}
	return r, world
}

func (r *rig) req(as, method, path string, body any) *http.Request {
	b, _ := json.Marshal(body)
	q := httptest.NewRequest(method, "http://box.test/api/"+path, strings.NewReader(string(b)))
	q.Header.Set("X-Outtakarr", "1")
	if c := r.c[as]; c != nil {
		q.AddCookie(c)
	}
	return q
}

func (r *rig) send(q *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.h.ServeHTTP(w, q)
	return w
}

func (r *rig) do(as, method, path string, body any) *httptest.ResponseRecorder {
	return r.send(r.req(as, method, path, body))
}

// Every address, tried by everybody who may not use it.
func TestEveryDoorIsGuarded(t *testing.T) {
	r := open(t)
	level, n := map[string]int{"": 0, "viewer": Viewer, "operator": Operator, "admin": Admin}, 0
	open := map[string]bool{"GET me": true, "POST first": true, "POST login": true, "POST logout": true, "POST link/open": true}
	for k, x := range r.s.routes() {
		if x.min == 0 && !open[k] {
			t.Errorf("%s is open to anybody", k)
		}
		m, p, _ := strings.Cut(k, " ")
		for as, l := range level {
			if l >= x.min {
				continue
			}
			want := 403
			if as == "" {
				want = 401
			}
			if w := r.do(as, m, p, map[string]any{}); w.Code != want {
				t.Errorf("%s as %q: %d, want %d", k, as, w.Code, want)
			}
			n++
		}
		if m != "GET" { // another site, using the browser's cookie
			q := r.req("admin", m, p, map[string]any{})
			q.Header.Del("X-Outtakarr")
			if w := r.send(q); w.Code != 403 {
				t.Errorf("%s without our header: %d", k, w.Code)
			}
			q = r.req("admin", m, p, map[string]any{})
			q.Header.Set("Origin", "http://evil.test")
			if w := r.send(q); w.Code != 403 {
				t.Errorf("%s from another site: %d", k, w.Code)
			}
			n += 2
		}
	}
	t.Logf("%d refusals over %d addresses", n, len(r.s.routes()))
}

func TestGuessing(t *testing.T) {
	r := open(t)
	for i := 0; i < 40; i++ {
		r.do("", "POST", "login", map[string]any{"Name": "ann", "Password": "wrong-password"})
	}
	if w := r.do("", "POST", "login", map[string]any{"Name": "ann", "Password": pass}); w.Code < 400 { // even the right one has to wait
		t.Error("guessing was never slowed down")
	} else {
		t.Log(w.Body.String())
	}
	if r.do("", "POST", "first", map[string]any{"Code": "code-1234", "Name": "eve", "Password": pass}).Code < 400 {
		t.Error("the setup code worked twice")
	}
}

func TestTokens(t *testing.T) {
	r := open(t)
	w := r.do("admin", "POST", "token", map[string]any{"Name": "script", "Role": "viewer"})
	var x struct{ Token, ID string }
	json.Unmarshal(w.Body.Bytes(), &x)
	use := func(m, p string) int {
		q := httptest.NewRequest(m, "http://box.test/api/"+p, strings.NewReader("{}"))
		q.Header.Set("Authorization", "Bearer "+x.Token)
		return r.send(q).Code
	}
	if c := use("GET", "home"); c != 200 {
		t.Error("the key does not work:", c)
	}
	if c := use("GET", "settings"); c != 403 {
		t.Error("a key that may only look read the settings:", c)
	}
	r.do("admin", "POST", "token/drop", map[string]any{"ID": print(x.Token)})
	if c := use("GET", "home"); c != 401 {
		t.Error("a key that was taken back still works:", c)
	}
}

func (r *rig) settings() core.Settings {
	var x struct{ Settings core.Settings }
	if err := json.Unmarshal(r.do("admin", "GET", "settings", nil).Body.Bytes(), &x); err != nil {
		r.Fatal(err)
	}
	return x.Settings
}

// A settings page that was left open must never undo what happened since, least of all the emergency stop.
func TestOldPageCannotUndo(t *testing.T) {
	r := open(t)
	old := r.settings()
	old.Rev = 0 // as a page that was opened before anything had ever been saved
	if w := r.do("operator", "POST", "stop", map[string]any{"On": true}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := r.do("admin", "POST", "settings", old); w.Code != 409 {
		t.Error("old settings were accepted:", w.Code)
	}
	now := r.settings()
	now.Automatic.Stop = false // even a fresh page does not carry the stop button
	if w := r.do("admin", "POST", "settings", now); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if !r.s.E.Settings().Automatic.Stop {
		t.Error("saving settings let go of the emergency stop")
	}
	if w := r.do("operator", "POST", "stop", map[string]any{"On": false}); w.Code != 403 {
		t.Error("an operator started it again:", w.Code)
	}
}

func TestSharedSetupOnlyAddsCare(t *testing.T) {
	r := open(t)
	before := r.settings()
	x := map[string]any{"outtakarr": 1, "protect": core.Protect{RareSeeders: 9}, "binDays": 0, "seeding": []core.SeedRule{{None: true}, {MinRatio: new(float64)}}, "automatic": []core.AutoRule{{Name: "theirs", Pool: "x"}}}
	if w := r.do("admin", "POST", "share", x); w.Code != 200 {
		t.Fatal(w.Body)
	}
	x["protect"] = core.Protect{WatchingDays: 1 << 60}
	if w := r.do("admin", "POST", "share", x); w.Code < 400 {
		t.Error("a number too big to count with was accepted")
	}
	now := r.settings()
	p, q := before.Protect, now.Protect
	if q.Favorites != p.Favorites || q.Watching != p.Watching || q.Requests != p.Requests || q.WatchingDays != p.WatchingDays || now.BinDays != before.BinDays || len(now.Seeding) != len(before.Seeding) {
		t.Errorf("a shared file weakened protection: %+v to %+v", before, now)
	}
	if q.RareSeeders != 9 {
		t.Error("the more careful part was not taken")
	}
	if rs := now.Automatic.Rules; len(rs) != len(before.Automatic.Rules)+1 || !rs[len(rs)-1].Off || rs[len(rs)-1].Pool != "" {
		t.Error("a shared automatic rule did not arrive switched off", rs)
	}
}

// Notices leave the server, so names stay out of them unless the owner said otherwise.
func TestNoticeKeepsNamesHome(t *testing.T) {
	r := open(t)
	s := r.settings()
	s.Notify = []core.Destination{{ID: "a", Kind: "webhook", Name: "quiet", Events: []string{"ask"}, Off: false}, {ID: "b", Kind: "webhook", Name: "full", Events: []string{"ask"}, People: true}}
	r.s.E.SaveSettings(s)
	row := r.s.E.Lib().Rows("title")[0].Key
	if w := r.do("viewer", "POST", "mark", map[string]any{"kind": "ask", "row": row, "why": "grandma loves it"}); w.Code != 200 {
		t.Fatal(w.Body)
	}
	for _, l := range r.s.E.Letters() {
		named := strings.Contains(l.Msg.Text, "vic") || strings.Contains(l.Msg.Text, "grandma")
		if named != (l.To == "b") {
			t.Errorf("to %s: %q", l.To, l.Msg.Text)
		}
	}
	if len(r.s.E.Letters()) != 2 {
		t.Error("letters:", len(r.s.E.Letters()))
	}
}

func TestSecretsNeverComeBack(t *testing.T) {
	r := open(t)
	k := map[string]any{"kind": "radarr", "name": "R", "url": "http://127.0.0.1:1", "secret": map[string]string{"apiKey": "very-secret"}}
	w := r.do("admin", "POST", "conn", k)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	var c struct{ ID string }
	json.Unmarshal(w.Body.Bytes(), &c)
	for _, p := range []string{"conns", "settings", "home", "users", "tokens", "share"} {
		if b := r.do("admin", "GET", p, nil).Body.String(); strings.Contains(b, "very-secret") || strings.Contains(b, "$2a$") {
			t.Error(p, "gives a secret away")
		}
	}
	// pointing a saved key at another address would hand it over
	if w := r.do("admin", "POST", "conn/test", map[string]any{"id": c.ID, "kind": "radarr", "name": "R", "url": "http://evil.test", "secret": map[string]string{"apiKey": "•••"}}); w.Code < 400 || !strings.Contains(w.Body.String(), "again") {
		t.Error("a saved key could follow a new address:", w.Code, w.Body)
	}
}

func TestPages(t *testing.T) {
	r := open(t)
	for p, want := range map[string]int{"/": 200, "/index.html": 200, "/web.go": 404, "/../server.go": 404, "/%2e%2e/secret.key": 404, "/api/nothing": 404} {
		q := httptest.NewRequest("GET", "http://box.test"+p, nil)
		w := r.send(q)
		if w.Code != want && w.Code != 307 && w.Code != 301 {
			t.Error(p, w.Code)
		}
		if w.Header().Get("Content-Security-Policy") == "" {
			t.Error(p, "has no content policy")
		}
	}
	var _ fs.FS = r.s.Web
}

func TestGuess(t *testing.T) {
	for _, x := range [][3]string{
		{"radarr", "localhost:7878", "http://localhost:7878"},
		{"radarr", "192.168.1.4:7878/radarr", "http://192.168.1.4:7878/radarr"},
		{"radarr", "box.example.com/radarr", "https://box.example.com/radarr"},
		{"rtorrent", "127.0.0.1:5000", "scgi://127.0.0.1:5000"},
		{"radarr", "8.8.8.8:7878", "https://8.8.8.8:7878"},
		{"radarr", "[::1]:7878", "http://[::1]:7878"},
		{"radarr", "[2001:db8::1]:7878", "https://[2001:db8::1]:7878"},
		{"rtorrent", "localhost/RPC2", "http://localhost/RPC2"},
		{"rutorrent", "me.seedbox.example/rutorrent", "https://me.seedbox.example/rutorrent"},
	} {
		if got := guess(x[0], x[1]); got != x[2] {
			t.Errorf("%s: got %s, want %s", x[1], got, x[2])
		}
	}
}

// A list that is saved is exactly the list that was sent, whatever stood in its place before.
func TestNothingOfAnOldListStaysBehind(t *testing.T) {
	r := open(t)
	save := func(v any) core.Settings {
		t.Helper()
		if w := r.do("admin", "POST", "settings", v); w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
		return r.settings()
	}
	type m = map[string]any
	save(m{"seeding": []m{{"tracker": "", "none": true}}, "roots": []m{{"host": "demo", "path": "/demo/downloads", "purpose": "downloads", "protected": []string{"family"}, "lookOnly": true}}})
	was := r.settings()
	if was.Roots[0].Ident == "" {
		t.Error("the first folder is not approved")
	}
	now := save(m{"seeding": []m{{"tracker": "", "minRatio": 2}}, "roots": []m{{"host": "demo", "path": "/demo/library", "purpose": "library"}}})
	if s := now.Seeding[0]; s.None || s.MinRatio == nil || *s.MinRatio != 2 {
		t.Errorf("a rule still says there is no rule: %+v", s)
	}
	if q := now.Roots[0]; q.ID == was.Roots[0].ID || q.LookOnly || len(q.Protected) > 0 || q.Ident == "" {
		t.Errorf("the new folder carries pieces of the old one, or was never approved: %+v", q)
	}
	if now.BinDays != was.BinDays || now.Protect != was.Protect || len(now.Weights) != len(was.Weights) {
		t.Error("parts that were not sent changed")
	}
	if now = save(m{"protect": m{"rareSeeders": 3}}); now.Protect.Favorites != was.Protect.Favorites || len(now.Roots) != 1 {
		t.Error("the rest of a part that was sent changed")
	}
}

// Listening to more than this machine must not open the page to the internet over plain http, whatever a request says about itself.
func TestGuard(t *testing.T) {
	r := open(t)
	r.s.Guard, r.s.Address, r.s.Proof = true, "https://box.example.org/outtakarr/", "secret"
	var let string
	r.s.Asking, r.s.Through = func(n string) bool { return n == "the question" }, func(a netip.Addr) { let = a.String() }
	get := func(from, path string) int {
		q := httptest.NewRequest("GET", path, nil)
		q.RemoteAddr, q.Host = from+":999", "box.example.org"
		q.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		r.h.ServeHTTP(w, q)
		return w.Code
	}
	for from, want := range map[string]int{"127.0.0.1": 200, "192.168.1.9": 200, "100.70.1.2": 200, "198.51.100.7": 403} {
		if got := get(from, "/"); got != want {
			t.Errorf("%s got %d", from, got)
		}
	}
	if get("198.51.100.7", "/healthz?try=another+question") != 403 || get("198.51.100.7", "/") != 403 {
		t.Error("a stranger introduced itself")
	}
	if get("198.51.100.7", "/healthz?try=the+question") != 200 || let != "198.51.100.7" || get("198.51.100.7", "/") != 200 {
		t.Error("the web server in front was not let in")
	}
	if get("198.51.100.8", "/") != 403 {
		t.Error("letting one in let everybody in")
	}
}
