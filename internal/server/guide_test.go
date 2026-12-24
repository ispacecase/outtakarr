package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/store"
)

func blocks(t *testing.T, file, lang string) (out []string) {
	b, err := os.ReadFile("../../docs/" + file)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile("(?s)```"+lang+"\n(.*?)```").FindAllStringSubmatch(string(b), -1) {
		out = append(out, m[1])
	}
	return
}

// TestTheGuidesAreTrue follows docs/adding-a-service.md and docs/api.md to the letter: the guide's own bridge, the
// guide's own table and the guide's own calls, on real files.
func TestTheGuidesAreTrue(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	film, dl := top+"/media/movies/Nosferatu (1922)/Nosferatu.mkv", top+"/media/downloads/Nosferatu.1922.1080p/Nosferatu.mkv"
	for _, p := range []string{film, dl} {
		os.MkdirAll(filepath.Dir(p), 0o755)
	}
	os.WriteFile(dl, make([]byte, 300_000), 0o644)
	if err := os.Link(dl, film); err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(strings.ReplaceAll(blocks(t, "adding-a-service.md", "json")[0], "/media/", top+"/media/"), "23800000", "300000")
	doc = strings.Replace(doc, `"fav": ["u1"]`, `"fav": []`, 1) // or it would, rightly, be kept
	var asked []string
	gone := false
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer sesame" {
			w.WriteHeader(401)
			return
		}
		x := map[string]any{}
		json.Unmarshal([]byte(doc), &x)
		if r.Method == "POST" {
			body, _ := io.ReadAll(r.Body)
			asked = append(asked, r.URL.Path+" "+strings.TrimSpace(string(body)))
			gone = r.URL.Path == "/remove"
			return
		}
		if gone {
			x["jobs"] = []any{}
		}
		json.NewEncoder(w).Encode(x)
	}))
	defer b.Close()

	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	e, err := core.NewEngine(db)
	if err != nil {
		t.Fatal(err)
	}
	e.Seek = []string{top}
	if err := e.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	bg := context.Background()
	if err := e.SaveConn(adapter.Conn{ID: "mine", Kind: "bridge", Host: "local", Name: "My downloader", URL: b.URL, Secret: map[string]string{"apiKey": "sesame"}}); err != nil {
		t.Fatal(err)
	}
	if err := e.SaveConn(adapter.Conn{ID: "list", Kind: "file", Name: "A list", Secret: map[string]string{"file": blocks(t, "adding-a-service.md", "csv")[0]}}); err != nil {
		t.Fatal(err)
	}
	e.SyncAll(bg)
	for _, p := range e.Places() { // the folders the bridge talks about
		if err := e.Take(bg, p.Path); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Change(func(s *core.Settings) error { s.Seeding = []core.SeedRule{{None: true}}; return nil }); err != nil {
		t.Fatal(err)
	}
	e.SyncAll(bg)

	s := &Server{E: e, Web: os.DirFS(".."), Code: "abcd"}
	h := s.Handler()
	call := func(auth, path, body string) (int, map[string]any) {
		m := "POST"
		if body == "" {
			m = "GET"
		}
		q := httptest.NewRequest(m, "http://box.test"+path, strings.NewReader(body))
		if auth != "" {
			q.Header.Set("Authorization", "Bearer "+auth)
		} else {
			q.Header.Set("X-Reclaimarr", "1")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		x := map[string]any{}
		json.Unmarshal(w.Body.Bytes(), &x)
		if c := w.Result().Cookies(); len(c) > 0 {
			x["cookie"] = c[0]
		}
		return w.Code, x
	}
	c, first := call("", "/api/first", `{"Code":"abcd","Name":"owner","Password":"made-up-for-this-test"}`)
	if c != 200 {
		t.Fatal(c, first)
	}
	q := httptest.NewRequest("POST", "http://box.test/api/token", strings.NewReader(`{"Name":"guide","Role":"operator"}`))
	q.Header.Set("X-Reclaimarr", "1")
	q.AddCookie(first["cookie"].(*http.Cookie))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	var tok struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &tok)
	if !strings.HasPrefix(tok.Token, "rcl_") {
		t.Fatal(w.Body)
	}

	// every call in the guide, as it is written there
	calls := map[string]string{}
	for _, b := range blocks(t, "api.md", "sh") {
		for _, m := range regexp.MustCompile(`(?s)8787(/api/\S+).*?-d '(.*?)'`).FindAllStringSubmatch(b, -1) {
			calls[m[1]] = m[2]
		}
	}
	c, x := call(tok.Token, "/api/rows", calls["/api/rows"])
	rows, _ := x["rows"].([]any)
	if c != 200 || len(rows) != 1 {
		t.Fatal(c, x)
	}
	if v, _ := json.Marshal(rows[0]); !strings.Contains(string(v), `"id":"list|ada","last":"2026-11-02T00:00:00Z","name":"ada","watched":true`) {
		t.Errorf("the table did not reach its title: %s", v)
	}
	key := rows[0].(map[string]any)["key"].(string)
	c, x = call(tok.Token, "/api/preview", strings.Replace(calls["/api/preview"], `"..."`, `"`+key+`"`, 1))
	if bl, _ := x["blocks"].([]any); c != 200 || len(bl) > 0 || x["totals"].(map[string]any)["later"].(float64) < 300_000 {
		t.Fatal(c, x)
	}
	for _, k := range []string{"id", "totals", "pools", "steps", "blocks"} {
		if _, ok := x[k]; !ok {
			t.Error("the preview has no", k)
		}
	}
	c, x = call(tok.Token, "/api/run", strings.Replace(calls["/api/run"], `"..."`, `"`+x["id"].(string)+`"`, 1))
	if c != 200 {
		t.Fatal(c, x)
	}
	op := x["id"].(string)
	wait := func(id string) {
		for i := 0; i < 400; i++ {
			if _, x = call(tok.Token, "/api/op?id="+id, ""); x["state"] == "done" {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal(x)
	}
	wait(op)
	if _, err := os.Stat(film); err == nil {
		t.Fatal("it is still there")
	}
	if len(asked) != 1 || asked[0] != `/remove {"files":false,"id":"d1"}` {
		t.Fatal("the bridge was asked", asked)
	}
	c, x = call(tok.Token, "/api/preview/bin", `{"kind": "restore", "op": "`+op+`"}`)
	if c != 200 {
		t.Fatal(c, x)
	}
	_, x = call(tok.Token, "/api/run", `{"plan":"`+x["id"].(string)+`"}`)
	wait(x["id"].(string))
	if _, err := os.Stat(film); err != nil {
		t.Fatal("it did not come back")
	}
	for _, p := range []string{"home", "fields", "trouble", "trends", "ops", "bin", "detail?row=" + key} {
		if c, x := call(tok.Token, "/api/"+p, ""); c != 200 {
			t.Error(p, c, x)
		}
	}
	if c, _ := call("", "/healthz", ""); c != 200 {
		t.Error("healthz", c)
	}
}

// A page that asks for a list gets a list, also when there is nothing in it.
func TestNothingFoundIsAnEmptyList(t *testing.T) {
	for _, v := range []any{[]core.Place(nil), []string{}} {
		w := httptest.NewRecorder()
		send(w, 200, v)
		if got := strings.TrimSpace(w.Body.String()); got != "[]" {
			t.Errorf("%T is sent as %s", v, got)
		}
	}
}
