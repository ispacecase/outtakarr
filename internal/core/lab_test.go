package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/model"
	"github.com/ispacecase/reclaimarr/internal/store"
)

type labT struct {
	*testing.T
	e     *Engine
	media string
}

// newLabT connects the real engine to the named real apps of the running lab.
func newLabT(t *testing.T, names ...string) *labT {
	if os.Getenv("LAB") == "" {
		t.Skip("lab not requested")
	}
	b, err := os.ReadFile("../../lab/.data/lab.json")
	if err != nil {
		t.Skip("no lab")
	}
	var raw map[string]struct {
		Kind, URL, Username, Password, APIKey string
		Mappings                              []model.Mapping
	}
	json.Unmarshal(b, &raw)
	db, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	e, err := NewEngine(db)
	if err != nil {
		t.Fatal(err)
	}
	x := &labT{T: t, e: e}
	x.media, _ = filepath.Abs("../../lab/.data/media")
	s := Defaults()
	s.Roots = []fsx.Root{{ID: "dl", Host: "local", Label: "Downloads", Path: x.media + "/downloads", Purpose: "downloads"}, {ID: "lib", Host: "local", Label: "Library", Path: x.media + "/library", Purpose: "library"}, {ID: "cl", Host: "local", Label: "Clients", Path: x.media + "/clients", Purpose: "downloads"}, {ID: "nzb", Host: "local", Label: "Usenet", Path: x.media + "/usenet", Purpose: "downloads"}}
	l := &fsx.Local{Roots: func() []fsx.Root { return s.Roots }}
	is, _ := l.Info(context.Background())
	for i := range s.Roots {
		s.Roots[i].Ident = is[i].Now
	}
	s.Seeding = []SeedRule{{None: true}}
	if err := e.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := e.SaveSettings(s); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		c := raw[n]
		if c.URL == "" {
			t.Skip("not in the lab: " + n)
		}
		if err := e.SaveConn(adapter.Conn{ID: n, Kind: c.Kind, Name: n, URL: c.URL, Host: "local", User: c.Username, Mappings: c.Mappings, Secret: map[string]string{"password": c.Password, "apiKey": c.APIKey}}); err != nil {
			t.Fatal(err)
		}
	}
	x.sync()
	return x
}

func (x *labT) sync() {
	x.Helper()
	x.e.SyncAll(context.Background())
	for _, s := range x.e.Lib().W.Sources {
		if s.Trouble != "" {
			x.Fatal(s.Name, s.Trouble)
		}
	}
}

func (x *labT) find(name string) *Row {
	x.Helper()
	for _, r := range x.e.Lib().Rows("title") {
		if r.Title == name {
			return r
		}
	}
	return nil
}

func (x *labT) must(name string) *Row {
	x.Helper()
	r := x.find(name)
	if r == nil {
		var ns []string
		for _, r := range x.e.Lib().Rows("title") {
			ns = append(ns, r.Title)
		}
		x.Fatal(name, "is not in the library:", ns)
	}
	return r
}

func (x *labT) wait(o *Op, err error) *Op {
	x.Helper()
	if err != nil {
		x.Fatal(err)
	}
	for end := time.Now().Add(3 * time.Minute); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		o, _ = x.e.Op(o.ID)
		if o.State != "running" {
			for _, s := range o.Steps {
				x.Logf("  %-8s %s %s", s.State, s.Text, s.Note)
			}
			g := int64(-1)
			if o.Gained != nil {
				g = *o.Gained
			}
			n, l, _, _ := o.Plan.Totals()
			x.Logf("  %s: promised now %s, later %s; measured %s", o.State, Bytes(n), Bytes(l), Bytes(g))
			return o
		}
	}
	x.Fatal("took too long")
	return nil
}

func (x *labT) do(c Choice) *Op {
	x.Helper()
	p, err := x.e.Preview(context.Background(), "cody", c)
	if err != nil {
		x.Fatal(err)
	}
	for _, b := range p.Blocks {
		x.Error("blocked:", b.Code, b.Text)
	}
	return x.wait(x.e.Run(context.Background(), "cody", p.ID))
}

func (x *labT) doBin(kind string, c Choice) *Op {
	x.Helper()
	p, err := x.e.PreviewBin(context.Background(), "cody", kind, c)
	if err != nil {
		x.Fatal(err)
	}
	for _, b := range p.Blocks {
		x.Error("blocked:", b.Code, b.Text)
	}
	return x.wait(x.e.Run(context.Background(), "cody", p.ID))
}

func files(dir, has string) (out []string) {
	filepath.Walk(dir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && strings.Contains(p, has) && !strings.Contains(p, fsx.BinDir) {
			out = append(out, p)
		}
		return nil
	})
	return
}

var everything = Choice{How: How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Manager: "remove", Block: true, Refresh: true}}

func (c Choice) of(rows ...string) Choice { c.Rows = rows; return c }

func TestLabFirstPath(t *testing.T) {
	x := newLabT(t, "qbittorrent", "radarr", "jellyfin")
	bg := context.Background()
	for _, r := range x.e.Lib().Rows("title") {
		b := int64(-1)
		if r.Back != nil {
			b = *r.Back
		}
		all := "unknown"
		if r.All != nil {
			all = map[bool]string{true: "yes", false: "no"}[*r.All]
		}
		links := "unknown"
		if r.Links != nil {
			links = fmt.Sprint(*r.Links)
		}
		t.Logf("%-26s size %-9s back %-9s everyone watched: %-7s held by %v links %s copies %d %s %v", r.Title, Bytes(r.Size), Bytes(b), all, r.Held, links, r.Copies, r.Status, r.Reasons)
	}
	// one side only: nothing comes back
	r := x.must("His Girl Friday")
	p, _ := x.e.Preview(bg, "cody", Choice{Rows: []string{r.Key}, How: How{Jobs: "remove", Copies: []string{"download"}, Manager: "leave"}})
	if n, l, _, _ := p.Totals(); n != 0 || l != 0 || len(p.Stays) == 0 {
		t.Fatalf("one of two links must give 0: %+v", p)
	}
	t.Log("== delete everything, for good")
	c := everything.of(r.Key)
	c.Forever = true
	op := x.do(c)
	if op.State != "done" || *op.Gained < *r.Back*8/10 {
		t.Fatal("not done, or the space did not come back")
	}
	if f := files(x.media+"/downloads", "Girl.Friday"); len(f) > 0 {
		t.Fatal(f)
	}
	if f := files(x.media+"/library", "Girl"); len(f) > 0 {
		t.Fatal(f)
	}
	x.sync()
	if x.find("His Girl Friday") != nil {
		t.Fatal("still listed somewhere")
	}
	t.Log("== recycle bin, then put it back with everything around it")
	g := x.must("The General")
	was := g.Status
	op = x.do(everything.of(g.Key))
	if r := x.find("The General"); op.State != "done" || r != nil {
		t.Logf("%+v keys %v items %v", r, r.s.T.Keys, r.s.T.Items)
		t.Fatal("not gone")
	}
	var ids []string
	for _, b := range x.e.Bin() {
		ids = append(ids, b.ID)
	}
	if len(ids) != 2 {
		t.Fatal("two links should wait in the bin", len(ids))
	}
	op = x.doBin("restore", Choice{Rows: ids, How: How{Jobs: "remove", Manager: "remove"}})
	if op.State != "done" {
		t.Fatal(op.State)
	}
	time.Sleep(4 * time.Second)
	x.sync()
	g = x.must("The General")
	if g.Status != was || len(g.Clients) != 1 || *g.Links != 2 {
		t.Fatalf("not fully back: %+v", g)
	}
	t.Log("== the same plan cannot run twice, late, or for someone else")
	p, _ = x.e.Preview(bg, "cody", Choice{Rows: []string{g.Key}, How: How{Manager: "unmonitor"}})
	if _, err := x.e.Run(bg, "mallory", p.ID); err == nil {
		t.Fatal("wrong user")
	}
	x.wait(x.e.Run(bg, "cody", p.ID))
	if _, err := x.e.Run(bg, "cody", p.ID); err == nil {
		t.Fatal("ran twice")
	}
	p, _ = x.e.Preview(bg, "cody", Choice{Rows: []string{g.Key}, How: How{Manager: "unmonitor"}})
	x.e.Clock = func() time.Time { return time.Now().UTC().Add(time.Hour) }
	if _, err := x.e.Run(bg, "cody", p.ID); err == nil {
		t.Fatal("ran late")
	}
	x.e.Clock = func() time.Time { return time.Now().UTC() }
	t.Log("== a hard link that appears after the preview stops it")
	d := x.must("Detour")
	p, _ = x.e.Preview(bg, "cody", everything.of(d.Key))
	src := files(x.media+"/downloads", "Detour")[0]
	extra := x.media + "/downloads/surprise.mkv"
	os.Link(src, extra)
	defer os.Remove(extra)
	_, err := x.e.Run(bg, "cody", p.ID)
	var ch Changed
	if !errors.As(err, &ch) {
		t.Fatal("should have noticed", err)
	}
	if len(files(x.media+"/library", "Detour")) == 0 {
		t.Fatal("something was deleted")
	}
}

// Only a torrent program, and one that will not say what it does when a download is removed. A real rTorrent is
// told to delete the files too; the files must come back.
func TestLabRTorrentThatDeletesFiles(t *testing.T) {
	x := newLabT(t, "rtorrent")
	say := func(method string, args ...string) {
		b := "<?xml version='1.0'?><methodCall><methodName>" + method + "</methodName><params>"
		for _, a := range args {
			b += "<param><value><string>" + a + "</string></value></param>"
		}
		r, err := http.Post("http://127.0.0.1:19000/RPC2", "text/xml", strings.NewReader(b+"</params></methodCall>"))
		if err != nil {
			t.Fatal(err)
		}
		out, _ := io.ReadAll(r.Body)
		if strings.Contains(string(out), "fault") {
			t.Fatal(string(out))
		}
	}
	dir := x.media + "/clients/rtorrent"
	count := func() int { return len(files(dir, "SMALL.mkv")) }
	var row *Row
	for _, r := range x.e.Lib().Rows("title") {
		x.Logf("%s | %v", r.Title, r.Reasons)
		if strings.HasPrefix(r.Title, "Night") {
			row = r
		}
	}
	if row == nil || count() != 1 {
		t.Fatal("the lab needs: lab.py setup rtorrent", count())
	}
	c := Choice{Rows: []string{row.Key}, How: How{Jobs: "remove", Manager: "leave"}}
	// this door answers everything except what it does on removal, as new ruTorrent versions do
	door := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), "method.get") {
			io.WriteString(w, `<methodResponse><fault><value><struct><member><name>faultString</name><value><string>rejected by this server</string></value></member></struct></value></fault></methodResponse>`)
			return
		}
		a, err := http.Post("http://127.0.0.1:19000/RPC2", "text/xml", bytes.NewReader(b))
		if err == nil {
			io.Copy(w, a.Body)
		}
	}))
	defer door.Close()
	k, _ := x.e.Conn("rtorrent")
	k.URL = door.URL
	x.e.SaveConn(k)
	x.sync()
	say("method.set_key", "", "event.download.erased", "!!lab_eats", "execute.nothrow={rm,-rf,--,$d.directory=}")
	defer say("method.set_key", "", "event.download.erased", "!!lab_eats")
	o := x.do(c)
	if o.State == "done" || count() != 1 || len(x.e.Bin()) != 1 {
		t.Fatal(o.State, count(), len(x.e.Bin()))
	}
	st, _ := os.Stat(files(dir, "SMALL.mkv")[0])
	x.Logf("the server deleted it; it is back: %d bytes", st.Size())
}

// TestLabCovers takes covers from the real programs, the way the shelf does.
func TestLabCovers(t *testing.T) {
	x := newLabT(t, "radarr", "jellyfin")
	x.e.Covers = t.TempDir()
	got := 0
	for _, y := range x.e.Lib().Ts {
		b, err := x.e.Cover(context.Background(), y.Key)
		from := []string{}
		for _, r := range y.Refs {
			from = append(from, r.Conn)
		}
		t.Logf("%-40s known to %v: %d bytes, color %q, %v", y.Name, from, len(b), x.e.Hue(y.Key), err)
		if err == nil && x.e.Hue(y.Key) != "" {
			got++
		}
	}
	if got == 0 {
		t.Fatal("no cover came from any real program")
	}
}

// Every media server, request service and history keeper at once, all talking about the same files.
func TestLabEverybody(t *testing.T) {
	players := []string{"jellyfin", "plex", "emby"}
	x := newLabT(t, append([]string{"qbittorrent", "radarr", "sonarr", "seerr", "jellyseerr", "overseerr", "tautulli", "jellystat"}, players...)...)
	for _, r := range x.e.Lib().Rows("title") {
		var vs []string
		for _, v := range r.Viewers {
			w := "unknown"
			if v.Watched != nil {
				w = map[bool]string{true: "seen", false: "not seen"}[*v.Watched]
			}
			vs = append(vs, v.Name+" "+w)
		}
		t.Logf("%-26s on %d servers, asked for by %v, %s", r.Title, len(r.s.Objs[0].Paths), r.Requester, strings.Join(vs, ", "))
		for _, i := range r.s.T.Items {
			t.Log("      ", i.Conn, i.IDs, i.ShowIDs, i.Watch)
			break
		}
	}
	name := os.Getenv("TITLE")
	if name == "" {
		return
	}
	r := x.must(name)
	on := map[string]string{}
	for _, i := range r.s.T.Items {
		on[i.Conn] = i.ID
	}
	if len(on) != len(players) {
		t.Fatal("not joined on every server:", on)
	}
	c := everything.of(r.Key)
	c.Forever = true
	if op := x.do(c); op.State != "done" {
		t.Fatal(op.State)
	}
	for n, id := range on {
		gone := false
		for end := time.Now().Add(2 * time.Minute); !gone && time.Now().Before(end); time.Sleep(2 * time.Second) {
			is, err := x.e.Adapter(n).(adapter.Player).Recheck(context.Background(), []string{id})
			if err != nil {
				t.Fatal(n, err)
			}
			gone = len(is) == 0
		}
		t.Log(n, "no longer lists it:", gone)
		if !gone {
			t.Error(n, "still lists it")
		}
	}
	x.sync()
	if x.find(name) != nil {
		t.Fatal("still listed somewhere")
	}
}

// TestLabSwap replaces big files with smaller ones through real managers, real downloads and a real media server,
// then puts one of them back.
func TestLabSwap(t *testing.T) {
	x := newLabT(t, "qbittorrent", "sabnzbd", "radarr", "sonarr", "jellyfin")
	ctx := context.Background()
	for _, c := range []struct{ name, part, get string }{
		{"Night of the Living Dead", "", "SMALL"},
		{"The Lucy Show", "Season 1", "SMALL"},
		{"The Lucy Show", "Season 2", "LAB"}, // over a news server: python3 lab/bigger.py first
	} {
		row := x.find(c.name).Key
		if c.part != "" {
			row = "g:" + row[2:] + sep + c.part
		}
		if s := x.e.Lib().Scope(row); s == nil {
			t.Fatal("no scope", row)
		}
		before := x.names()
		o, err := x.e.Smaller(ctx, row)
		if err != nil {
			t.Fatal(err)
		}
		var pick *model.Release
		for i := range o.Releases {
			if strings.Contains(o.Releases[i].Title, c.get) {
				pick = &o.Releases[i]
			}
		}
		if pick == nil {
			t.Fatalf("no smaller one: %+v", o)
		}
		t.Logf("%s: has %s in %d files, %s offers %s (%s)", c.name, Bytes(o.Size), len(o.Have), o.In, pick.Title, Bytes(pick.Size))
		run := func(kind string, ch Choice) *Op {
			p, err := x.e.PreviewSwap(ctx, "me", kind, ch)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Blocks) > 0 {
				t.Fatalf("%+v", p.Blocks)
			}
			for _, s := range p.Steps {
				t.Log("  ", s.Text)
			}
			op, err := x.e.Run(ctx, "me", p.ID)
			if err != nil {
				t.Fatal(err)
			}
			x.e.idle()
			got, _ := x.e.Op(op.ID)
			if got.State != "done" {
				for _, s := range got.Steps {
					t.Log(s.State, s.Text, "|", s.Note)
				}
				t.Fatal(got.State, got.Note)
			}
			return got
		}
		run("replace", Choice{Rows: []string{row}, Get: pick.ID})
		start := time.Now()
		var s Swap
		for s = x.e.Swaps()[0]; s.busy() && time.Since(start) < 5*time.Minute; s = x.e.Swaps()[0] {
			time.Sleep(3 * time.Second)
			s.Looked = time.Time{}
			x.e.DB.Put("swap", s.ID, s)
			x.e.Follow(ctx)
		}
		t.Logf("after %s: %s. %s", time.Since(start).Round(time.Second), s.State, s.Note)
		if s.State != "ready" {
			t.Fatal("not ready")
		}
		for _, f := range s.New {
			if !strings.Contains(f.Path, c.get) {
				t.Fatal(f)
			}
		}
		run("unreplace", Choice{Rows: []string{s.ID}})
		x.sync()
		if now := x.names(); now != before {
			t.Fatalf("not as it was:\n%s\n---\n%s", before, now)
		}
		if ref := x.e.Lib().Scope(row).T.Refs[0]; len(ref.Files) == 0 || slices.ContainsFunc(ref.Files, func(f model.MFile) bool { return strings.Contains(f.Path, "SMALL") }) {
			t.Fatalf("the manager does not have the old file again: %+v", ref.Files)
		}
	}
}

// names lists every file in the library folder.
func (x *labT) names() string {
	var out []string
	filepath.Walk(x.media+"/library", func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() && !strings.Contains(p, fsx.BinDir) && strings.HasSuffix(p, ".mkv") {
			out = append(out, p+" "+Bytes(i.Size()))
		}
		return nil
	})
	return strings.Join(out, "\n")
}

// TestLabFavorites marks a film as a favorite in the media server itself, and expects it to be protected until it no longer is one.
func TestLabFavorites(t *testing.T) {
	for _, n := range []string{"jellyfin", "emby"} {
		t.Run(n, func(t *testing.T) {
			x := newLabT(t, n)
			c, _ := x.e.Conn(n)
			x.sync()
			key := x.e.Lib().W.source(n).Snap
			it, user := key.Items[slices.IndexFunc(key.Items, func(i model.Item) bool { return i.Kind == model.Movie })], key.Users[0]
			kept := func() bool {
				x.sync()
				l := x.e.Lib()
				for _, r := range l.Rows("title") {
					for _, y := range r.Reasons {
						if y.Code == "favorite" && r.Title == it.Name {
							return true
						}
					}
				}
				return false
			}
			set := func(method string) {
				q, _ := http.NewRequest(method, c.URL+"/Users/"+user.ID+"/FavoriteItems/"+it.ID, nil)
				q.Header.Set("X-Emby-Token", c.Secret["apiKey"])
				q.Header.Set("Authorization", `MediaBrowser Token="`+c.Secret["apiKey"]+`"`)
				a, err := http.DefaultClient.Do(q)
				if err != nil || a.StatusCode > 299 {
					t.Fatal(a, err)
				}
				a.Body.Close()
			}
			was := len(it.Fav) > 0
			set("POST")
			yes := kept()
			set("DELETE")
			no := kept()
			if was {
				set("POST")
			}
			t.Logf("%s, a favorite of %s: protected %v; no longer one: protected %v", it.Name, user.Name, yes, no)
			if !yes || no {
				for _, r := range x.e.Lib().Rows("title") {
					t.Log(r.Title, r.Reasons)
				}
				t.Fail()
			}
		})
	}
}

// TestLabFreeleech: the made-up indexer calls Nosferatu freeleech, Detour half, and says nothing about the others.
func TestLabFreeleech(t *testing.T) {
	x := newLabT(t, "qbittorrent", "radarr", "sonarr")
	for name, want := range map[string]string{"Nosferatu": "yes", "Detour": "no", "Charade": "unknown", "One Step Beyond": "yes"} {
		r, got := x.find(name), "unknown"
		if r == nil {
			t.Error("not there:", name)
			continue
		}
		if r.Free != nil {
			got = map[bool]string{true: "yes", false: "no"}[*r.Free]
		}
		t.Logf("%s: freeleech %s", name, got)
		if got != want {
			t.Errorf("%s should be %s", name, want)
		}
	}
}
