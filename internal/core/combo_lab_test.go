package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/model"
)

// hand moves a seeding download from qBittorrent to another real program, over the same files.
func (x *labT) hand(row *Row, to string) {
	x.Helper()
	bg := context.Background()
	q, n := x.e.Adapter("qbittorrent"), 0
	for _, j := range x.e.Lib().Scope(row.Key).Jobs {
		if j.Conn != "qbittorrent" {
			continue
		}
		n++
		meta, err := q.(adapter.Rejoin).ExportJob(bg, j.ID)
		if err != nil {
			x.Fatal(err)
		}
		if err := q.(adapter.Downloads).RemoveJob(bg, j.ID, false); err != nil {
			x.Fatal(err)
		}
		job := *j.Job // each program has its own name for the same folder
		from, _ := x.e.Conn("qbittorrent")
		dest, _ := x.e.Conn(to)
		here, _ := model.Translate(from.Mappings, job.Dir)
		for _, m := range dest.Mappings {
			if model.Under(here, m.Local) {
				job.Dir = m.Remote + strings.TrimPrefix(here, m.Local)
			}
		}
		if fs := j.Files; to == "rtorrent" { // it counts the torrent's own folder as part of the place
			at, _ := model.Translate(from.Mappings, fs[0].Path)
			job.Dir += strings.TrimPrefix(path.Dir(at), here)
		}
		if a, ok := x.e.Adapter(to).(adapter.Rejoin); ok {
			err = a.AddJob(bg, meta, job)
		} else {
			err = delugeAdd(dest, meta, job)
		}
		if err != nil {
			x.Fatal(to, err)
		}
	}
	if n == 0 {
		x.Fatal("the lab needs: python3 refill.py")
	}
}

func delugeAdd(c adapter.Conn, meta []byte, j model.Job) error {
	jar, _ := cookiejar.New(nil)
	h := &http.Client{Jar: jar}
	say := func(method string, args ...any) error {
		b, _ := json.Marshal(map[string]any{"id": 1, "method": method, "params": args})
		r, err := h.Post(c.URL+"/json", "application/json", bytes.NewReader(b))
		if err != nil {
			return err
		}
		defer r.Body.Close()
		var o struct{ Error any }
		if json.NewDecoder(r.Body).Decode(&o); o.Error != nil {
			return fmt.Errorf("%v", o.Error)
		}
		return nil
	}
	if err := say("auth.login", c.Secret["password"]); err != nil {
		return err
	}
	return say("core.add_torrent_file", "x.torrent", base64.StdEncoding.EncodeToString(meta), map[string]any{"download_location": j.Dir})
}

// settled waits until the program has checked the files it was handed.
func (x *labT) settled(name, conn string) *Row {
	x.Helper()
	for end := time.Now().Add(time.Minute); time.Now().Before(end); time.Sleep(time.Second) {
		x.sync()
		if r := x.find(name); r != nil {
			for _, j := range x.e.Lib().Scope(r.Key).Jobs {
				if j.Conn == conn && j.Complete && !j.Busy {
					return r
				}
			}
		}
	}
	x.Fatal(name, "never settled in", conn)
	return nil
}

func (x *labT) api(conn, method, path string, in, out any) {
	x.Helper()
	c, _ := x.e.Conn(conn)
	b, _ := json.Marshal(in)
	q, _ := http.NewRequest(method, strings.TrimRight(c.URL, "/")+path, bytes.NewReader(b))
	q.Header.Set("X-Api-Key", c.Secret["apiKey"])
	q.Header.Set("Content-Type", "application/json")
	r, err := http.DefaultClient.Do(q)
	if err != nil {
		x.Fatal(err)
	}
	defer r.Body.Close()
	a, _ := io.ReadAll(r.Body)
	if r.StatusCode > 299 {
		x.Fatal(path, r.StatusCode, string(a))
	}
	if out != nil {
		json.Unmarshal(a, out)
	}
}

// look has a manager search for everything it misses, and read the indexer's newest list.
func (x *labT) look(conn, search string) {
	x.Helper()
	for _, name := range []string{search, "RssSync"} {
		var c struct {
			ID     int
			Status string
		}
		x.api(conn, "POST", "/api/v3/command", map[string]any{"name": name}, &c)
		for i := 0; i < 90 && c.Status != "completed"; i++ {
			time.Sleep(time.Second)
			x.api(conn, "GET", fmt.Sprint("/api/v3/command/", c.ID), nil, &c)
		}
		x.Log(conn, name, c.Status)
	}
}

func (x *labT) gone(what string, players ...string) {
	x.Helper()
	left, from := 1, time.Now()
	for end := from.Add(4 * time.Minute); left > 0 && time.Now().Before(end); time.Sleep(2 * time.Second) {
		x.sync()
		left = 0
		for _, p := range players {
			for _, s := range x.e.Lib().W.Sources {
				if s.ID == p {
					for _, i := range s.Snap.Items {
						if i.Name == what || i.Show == what {
							left++
						}
					}
				}
			}
		}
	}
	if left > 0 {
		x.Error(what, "is still listed in", players)
	} else {
		x.Logf("%v no longer lists %s, %s later", players, what, time.Since(from).Round(time.Second))
	}
}

func TestLabRTorrentRadarrPlex(t *testing.T) {
	x := newLabT(t, "qbittorrent", "rtorrent", "radarr", "plex")
	const name = "Nosferatu"
	// this rTorrent has a common rule: what finishes is moved to complete/<label>. Off for now, back on at the end.
	rule := func(on string) {
		b := `<?xml version="1.0"?><methodCall><methodName>method.set_key</methodName><params>`
		for _, a := range []string{"", "event.download.finished", "move_complete", on} {
			b += "<param><value><string>" + a + "</string></value></param>"
		}
		r, err := http.Post("http://127.0.0.1:19000/RPC2", "text/xml", strings.NewReader(b+"</params></methodCall>"))
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
	}
	const move = "d.move_to_complete=$d.data_path=,$d.get_finished_dir="
	rule("")
	defer rule(move)
	x.hand(x.must(name), "rtorrent")
	r := x.settled(name, "rtorrent")
	t.Log("== into the recycle bin and back again")
	c := everything.of(r.Key)
	if o := x.do(c); o.State != "done" {
		t.Fatal(o.State)
	}
	if len(files(x.media+"/downloads", name)) != 0 || len(files(x.media+"/library/movies", name)) != 0 {
		t.Fatal("files are still where they were")
	}
	x.gone(name, "plex")
	var ids []string
	for _, b := range x.e.Bin() {
		ids = append(ids, b.ID)
	}
	if os.Getenv("RULE") != "" {
		rule(move)
	}
	if o := x.doBin("restore", Choice{Rows: ids, How: How{Jobs: "remove", Manager: "remove"}}); o.State != "done" {
		t.Fatal(o.State)
	}
	r = x.settled(name, "rtorrent")
	if *r.Links != 2 || r.Status != "monitored" {
		t.Fatalf("not as it was: %v links, %s", *r.Links, r.Status)
	}
	t.Log("== and then for good, but kept on the list, unwatched for")
	c = Choice{Rows: []string{r.Key}, How: How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Forever: true, Manager: "unmonitor", Refresh: true}}
	o := x.do(c)
	if o.State != "done" || o.Gained == nil || *o.Gained < *r.Back*8/10 {
		t.Fatal(o.State, "the space did not come back")
	}
	x.gone(name, "plex")

	t.Log("== the indexer still offers it; Radarr is told to look for everything it misses")
	movie := func() (m map[string]any) {
		var ms []map[string]any
		x.api("radarr", "GET", "/api/v3/movie", nil, &ms)
		for _, m := range ms {
			if m["title"] == name {
				return m
			}
		}
		t.Fatal("Radarr lost it")
		return
	}
	id := movie()["id"]
	var offers []map[string]any
	x.api("radarr", "GET", fmt.Sprint("/api/v3/release?movieId=", id), nil, &offers)
	if len(offers) == 0 {
		t.Fatal("nothing is on offer, so this would prove nothing")
	}
	t.Log(len(offers), "releases of it are on offer, such as", offers[0]["title"])
	x.look("radarr", "MissingMoviesSearch")
	time.Sleep(10 * time.Second)
	back := func() bool {
		var q struct{ Records []struct{ MovieID any } }
		x.api("radarr", "GET", "/api/v3/queue", nil, &q)
		for _, r := range q.Records {
			if fmt.Sprint(r.MovieID) == fmt.Sprint(id) {
				return true
			}
		}
		return movie()["hasFile"] == true
	}
	if back() {
		t.Fatal("it was downloaded again")
	}
	t.Log("it stayed away")
	t.Log("== the same search with watching switched back on, to show the test can tell")
	m := movie()
	m["monitored"] = true
	x.api("radarr", "PUT", fmt.Sprint("/api/v3/movie/", id), m, nil)
	x.look("radarr", "MissingMoviesSearch")
	again := false
	for i := 0; i < 60 && !again; i++ {
		again = back()
		time.Sleep(time.Second)
	}
	if !again {
		t.Fatal("not even a watched film came back, so the quiet above proved nothing")
	}
	t.Log("it came right back, so staying away was Reclaimarr's doing")
}

func TestLabQBittorrentSonarrJellyfin(t *testing.T) {
	x := newLabT(t, "qbittorrent", "sonarr", "jellyfin")
	const name = "One Step Beyond"
	r := x.must(name)
	season := ""
	for _, p := range x.e.Lib().Detail(r.Key).Parts {
		if p.Name == "Season 2" {
			season = p.Key
		}
	}
	s1 := len(files(x.media+"/library/tv/"+name+"/Season 1", ".mkv"))
	c := Choice{Rows: []string{season}, How: How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Manager: "unmonitor", Refresh: true}}
	t.Log("== one season, held in one file that spans two episodes, and back again")
	if o := x.do(c); o.State != "done" {
		t.Fatal(o.State)
	}
	if n := len(files(x.media+"/library/tv/"+name+"/Season 1", ".mkv")); n != s1 || len(files(x.media+"/library/tv/"+name+"/Season 2", ".mkv")) != 0 {
		t.Fatal("wrong files went", n, s1)
	}
	x.sync()
	x.look("sonarr", "MissingEpisodeSearch")
	time.Sleep(8 * time.Second)
	if len(files(x.media+"/library/tv/"+name+"/Season 2", ".mkv")) != 0 {
		t.Fatal("it was downloaded again")
	}
	var ids []string
	for _, b := range x.e.Bin() {
		ids = append(ids, b.ID)
	}
	if o := x.doBin("restore", Choice{Rows: ids, How: How{Jobs: "remove", Manager: "remove"}}); o.State != "done" {
		t.Fatal(o.State)
	}
	if len(files(x.media+"/library/tv/"+name+"/Season 2", ".mkv")) != 1 {
		t.Fatal("not back")
	}
}

func TestLabDelugeEmby(t *testing.T) {
	x := newLabT(t, "qbittorrent", "deluge", "emby")
	const name = "Charade"
	if x.find(name) == nil { // Emby has not noticed the lab's fresh copy
		c, _ := x.e.Conn("emby")
		q, _ := http.NewRequest("POST", c.URL+"/Library/Refresh", nil)
		q.Header.Set("X-Emby-Token", c.Secret["apiKey"])
		if r, err := http.DefaultClient.Do(q); err == nil {
			r.Body.Close()
		}
		for i := 0; i < 60 && x.find(name) == nil; i++ {
			time.Sleep(2 * time.Second)
			x.sync()
		}
	}
	x.hand(x.must(name), "deluge")
	r := x.settled(name, "deluge")
	if r.Status != "no manager" {
		t.Log("status without a manager:", r.Status)
	}
	o := x.do(Choice{Rows: []string{r.Key}, How: How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Forever: true, Manager: "leave", Refresh: true}})
	if o.State != "done" || o.Gained == nil || *o.Gained < *r.Back*8/10 {
		t.Fatal(o.State, "the space did not come back")
	}
	x.gone(name, "emby")
	if len(files(x.media+"/downloads", name)) != 0 || len(files(x.media+"/library/movies", name)) != 0 {
		t.Fatal("files are still there")
	}
	for _, j := range x.e.Lib().Jobs {
		if strings.Contains(j.Name, name) {
			t.Fatal("Deluge still has it")
		}
	}
}
