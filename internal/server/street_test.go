package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/demo"
	"github.com/ispacecase/outtakarr/internal/model"
)

type seen struct {
	Street core.Street
	Unlit  []struct{ Key, Name string }
}

func (r *rig) street(as string) (s seen) {
	r.Helper()
	w := r.do(as, "GET", "street?zone=UTC", nil)
	if w.Code != 200 {
		r.Fatal(w.Code, w.Body)
	}
	json.Unmarshal(w.Body.Bytes(), &s)
	return
}

// secretive is a house where nobody has said yes to anything.
func secretive(t *testing.T) (*rig, *demo.World) {
	r, w := openWorld(t)
	for _, l := range r.s.E.Lights() {
		r.s.E.DB.Del("light", l.ID)
	}
	r.s.E.Rebuild()
	return r, w
}

// Nobody, the owner included, learns from any screen what somebody watches who has not said yes.
func TestNobodyTells(t *testing.T) {
	r, _ := secretive(t)
	row := r.s.E.Lib().Rows("title")[0].Key
	for _, as := range []string{"admin", "operator", "viewer"} {
		for _, q := range [][2]string{{"POST", "rows"}, {"GET", "home"}, {"GET", "detail?row=" + row}, {"GET", "street?zone=UTC"}} {
			w := r.do(as, q[0], q[1], map[string]any{"level": "title"})
			b := w.Body.String()
			if w.Code != 200 {
				t.Fatal(as, q, w.Code, b)
			}
			if q[1] != "street?zone=UTC" && (strings.Contains(b, "Ada") || strings.Contains(b, "Ben")) || strings.Contains(b, "part way through") || strings.Contains(b, `"viewers"`) || strings.Contains(b, `"watchedAll":true`) || strings.Contains(b, `"watchedAny":true`) || strings.Contains(b, "have seen it") || strings.Contains(b, "has seen it") {
				t.Errorf("%s learns from %s what somebody watched: %s", as, q[1], b)
			}
		}
		if s := r.street(as).Street; s.Lit || len(s.Panes) > 0 || len(s.Strings) > 0 {
			t.Errorf("%s sees evenings without a light", as)
		}
	}
	// a question whose answer would tell is not answered either
	w := r.do("admin", "POST", "rows", map[string]any{"level": "title", "filter": map[string]any{"field": "watchedAny", "op": "is", "value": true}})
	var x struct{ Total int }
	json.Unmarshal(w.Body.Bytes(), &x)
	if w.Code != 200 || x.Total != 0 {
		t.Fatal("the filter gives it away:", w.Body)
	}
}

// Only the one who can press play on that account can light its window, and only with what was asked for.
func TestFirstLight(t *testing.T) {
	r, w := secretive(t)
	ctx, e := context.Background(), r.s.E
	play := func(user, item string) {
		w.Lock(func() {
			w.StreamsL = []model.Stream{{Conn: "plex-demo", ItemID: item, UserID: user, Percent: 5}}
			w.Now = w.Now.Add(30 * time.Second)
		})
		e.SyncAll(ctx)
		e.Listen(ctx)
	}
	ask := func(as string) core.Dare {
		q := r.do(as, "POST", "street/dare", map[string]any{"account": "plex-demo|u2"})
		var d core.Dare
		if json.Unmarshal(q.Body.Bytes(), &d); q.Code != 200 {
			t.Fatal(q.Body)
		}
		return d
	}
	itemOf := func(name string) (id string) {
		w.Lock(func() {
			for _, i := range w.ItemsL {
				if i.Name == name {
					id = i.ID
				}
			}
		})
		return
	}
	other := func(name string) (id string) {
		w.Lock(func() {
			for _, i := range w.ItemsL {
				if i.Name != name {
					id = i.ID
				}
			}
		})
		return
	}
	d := ask("admin")
	play("u2", other(d.Name))
	if r.street("admin").Street.Lit {
		t.Fatal("the owner took somebody's evenings by waiting for them to play anything")
	}
	play("u1", itemOf(d.Name))
	if r.street("admin").Street.Lit {
		t.Fatal("another account's playing counted")
	}
	d = ask("viewer")
	play("u2", itemOf(d.Name))
	s := r.street("viewer").Street
	if !s.Lit || len(s.Panes) == 0 {
		t.Fatal("the right one did not light up", s.Lit, len(s.Panes))
	}
	for _, u := range r.street("admin").Unlit {
		if u.Key == "plex-demo|u2" {
			t.Fatal("it can still be claimed by somebody else")
		}
	}
	if q := r.do("admin", "POST", "street/dare", map[string]any{"account": "plex-demo|u2"}); q.Code == 200 {
		t.Fatal("somebody else's account can be asked for")
	}
	if len(r.street("admin").Street.Panes) > 0 {
		t.Fatal("the owner sees them without being let in")
	}

	// sharing is a yes to one person, and can be taken back
	if q := r.do("viewer", "POST", "street/share", map[string]any{"to": []string{"ole"}}); q.Code != 200 {
		t.Fatal(q.Body)
	}
	if n := len(r.street("operator").Street.Panes); n == 0 {
		t.Fatal("ole was let in and sees nothing")
	}
	if len(r.street("admin").Street.Panes) > 0 {
		t.Fatal("the owner was not let in")
	}
	p := s.Panes[len(s.Panes)-1]
	yes := true
	r.do("viewer", "POST", "street/evening", map[string]any{"id": p.ID, "private": yes})
	for _, x := range r.street("operator").Street.Panes {
		if x.Work == p.Work && x.Day == p.Day {
			t.Fatal("an evening kept to oneself is shown")
		}
	}
	if q := r.do("operator", "POST", "street/evening", map[string]any{"id": p.ID, "out": true}); q.Code == 200 {
		t.Fatal("somebody else took an evening out")
	}
	if q := r.do("viewer", "POST", "street/evening", map[string]any{"id": p.ID, "out": true}); q.Code != 200 {
		t.Fatal(q.Body)
	}
	e.SyncAll(ctx)
	for _, x := range r.street("viewer").Street.Panes {
		if x.Work == p.Work && x.Day == p.Day {
			t.Fatal("an evening that was taken out came back")
		}
	}
	for _, x := range e.Lib().See(e.Eyes("ole")).Rows("title") {
		if x.Title == p.Name && len(x.Viewers) > 0 {
			t.Fatal("the library still tells about an evening that was taken out")
		}
	}

	// a new password from somebody else puts the light out
	if q := r.do("admin", "POST", "user", map[string]any{"name": "vic", "role": "viewer", "password": pass + "2"}); q.Code != 200 {
		t.Fatal(q.Body)
	}
	if l := e.LightOf("vic"); len(l.Accts) > 0 || l.Lost == nil || len(r.street("operator").Street.Panes) > 0 {
		t.Fatal("whoever set the password could now look", l)
	}
	for i := 0; i < 10; i++ {
		if q := r.do("operator", "POST", "street/dare", map[string]any{"account": "plex-demo|u1"}); q.Code != 200 {
			return
		}
	}
	t.Fatal("it may be asked for without end, until something fits")
}

// A tool with a token never gets anybody's evenings.
func TestNoEveningsForTools(t *testing.T) {
	r, _ := openWorld(t)
	w := r.do("admin", "POST", "token", map[string]any{"name": "script", "role": "admin"})
	var x struct{ Token string }
	json.Unmarshal(w.Body.Bytes(), &x)
	q := r.req("", "GET", "street", nil)
	q.Header.Set("Authorization", "Bearer "+x.Token)
	if a := r.send(q); x.Token == "" || a.Code != 403 {
		t.Fatal(a.Code, a.Body, w.Body)
	}
}
