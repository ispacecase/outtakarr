package demo

import (
	"fmt"
	"path"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/model"
)

type part struct {
	file, group string
	units       []string // S01E01, 1-03
	gib         int64
	res         int
}

// thing puts a title of any shape in the world: its library files, and one download that holds all of them.
func (r *rig) thing(kind, conn, id, name string, ids map[string]string, ps ...part) {
	r.w.Lock(func() {
		at := r.w.Now.Add(-400 * 24 * time.Hour)
		t := model.Title{Conn: conn, ID: id, Kind: kind, Name: name, IDs: ids, Monitored: model.P(true), Folder: "/demo/library/" + conn + "/" + name}
		j := model.Job{Conn: "rtorrent-demo", ID: "J" + conn + id, Name: name, State: "seeding", Complete: true, FilesKnown: true, Dir: "/demo/downloads/" + conn + id, Ratio: model.P(5.0), DoneAt: &at, Trackers: []string{"tracker.example"}}
		for _, p := range ps {
			lib, down := t.Folder+"/"+p.file, j.Dir+"/"+path.Base(p.file)
			r.w.Disk.next++
			n := &inode{id: fsx.Ident{Dev: 65, Ino: r.w.Disk.next, Size: p.gib * GiB, Mtime: 1}, alloc: p.gib * GiB, nlink: 2, pool: "A", body: lib}
			r.w.Disk.Files[lib], r.w.Disk.Files[down] = n, n
			j.Files, j.Size = append(j.Files, model.JobFile{Path: down, Size: p.gib * GiB}), j.Size+p.gib*GiB
			f := model.MFile{ID: conn + p.file, Path: lib, Size: p.gib * GiB, Resolution: p.res}
			for _, u := range p.units {
				f.Units = append(f.Units, id+u)
				t.Units = append(t.Units, model.Unit{ID: id + u, Key: u, Name: u, Group: p.group, GroupID: p.group, Monitored: model.P(true)})
			}
			t.Files = append(t.Files, f)
		}
		r.w.TitlesL, r.w.JobsL = append(r.w.TitlesL, t), append(r.w.JobsL, j)
	})
}

func (r *rig) keep(row string) {
	r.Helper()
	if r.e.Lib().Scope(row) == nil {
		r.Fatal("no such row", row)
	}
	r.e.DB.Put("mark", row, core.Mark{ID: row, Kind: "keep", Row: row, By: "me", At: r.w.Now})
	r.e.Rebuild()
}

func (r *rig) refused(what string, c core.Choice) {
	r.Helper()
	p := r.plan(c)
	r.Log(what, "is refused:", codes(p.Blocks), p.Blocks)
	if len(p.Blocks) == 0 {
		r.Fatalf("%s was allowed: %v", what, p.Steps)
	}
}

func TestSeasonPackWithOneEpisodeKept(t *testing.T) {
	r := newRig(t)
	r.thing(model.Show, "radarr-demo", "900", "Harbor County", map[string]string{"tvdb": "1"},
		part{"Season 1/S01E01.mkv", "Season 1", []string{"S01E01"}, 2, 1080}, part{"Season 1/S01E02.mkv", "Season 1", []string{"S01E02"}, 2, 1080},
		part{"Season 1/S01E03-E04.mkv", "Season 1", []string{"S01E03", "S01E04"}, 4, 1080}, part{"Season 2/S02E01.mkv", "Season 2", []string{"S02E01"}, 2, 1080})
	r.e.SyncAll(bg)
	key := func(g, u string) string { return r.subKey(g, u) }
	r.keep(key("Season 1", "S01E04"))
	r.refused("the whole show", with(full, r.row("Harbor County").Key))
	r.refused("the season", with(full, key("Season 1", "")))
	r.refused("the other half of the same file", with(full, key("Season 1", "S01E03")))
	r.refused("another episode, with the pack that also holds the kept one", with(full, key("Season 1", "S01E01")))
	// without touching the shared download, episode 1 can still leave the library; the pack goes on seeding from its own name
	before := r.w.Shown()
	p := r.plan(core.Choice{Rows: []string{key("Season 1", "S01E01")}, How: core.How{Jobs: "keep", Copies: []string{"library"}, Manager: "unmonitor", Refresh: true}})
	r.clean(p)
	r.totals(p, 0, 0)
	if o := r.run(p); o.State != "done" {
		t.Fatal(o.State, o.Steps)
	}
	var gone []string
	for _, l := range strings.Split(before, "\n") {
		if !strings.Contains(r.w.Shown(), l) {
			gone = append(gone, l)
		}
	}
	if len(gone) != 1 || !strings.Contains(gone[0], "Season 1/S01E01.mkv") {
		t.Fatal("wrong files went:", gone)
	}
	for _, x := range r.w.TitlesL {
		for _, u := range x.Units {
			if want := u.Key != "S01E01"; x.Name == "Harbor County" && *u.Monitored != want {
				t.Fatal("watching changed for", u.Key)
			}
		}
	}
}

// subKey finds the row of a season, album, episode or track by its name.
func (r *rig) subKey(group, unit string) string {
	r.Helper()
	level := "group"
	if unit != "" {
		level = "unit"
	}
	for _, x := range r.e.Lib().Rows(level) {
		if s := r.e.Lib().Scope(x.Key); s.Group == group && (unit == "" || s.Unit != nil && s.Unit.Key == unit) {
			return x.Key
		}
	}
	r.Fatal("no row for", group, unit)
	return ""
}

func TestOneAlbumOfSeveral(t *testing.T) {
	r := newRig(t)
	r.thing(model.Music, "radarr-demo", "901", "The Tin Roofs", map[string]string{"mbid": "a"}, part{"First/01.flac", "First", []string{"1-01"}, 1, 0}, part{"First/02.flac", "First", []string{"1-02"}, 1, 0})
	r.w.Lock(func() { // the second album is its own download
		t, j := &r.w.TitlesL[len(r.w.TitlesL)-1], r.w.JobsL[len(r.w.JobsL)-1]
		_ = j
		lib, down := t.Folder+"/Second/01.flac", "/demo/downloads/second/01.flac"
		r.w.Disk.next++
		n := &inode{id: fsx.Ident{Dev: 65, Ino: r.w.Disk.next, Size: GiB, Mtime: 1}, alloc: GiB, nlink: 2, pool: "A", body: lib}
		r.w.Disk.Files[lib], r.w.Disk.Files[down] = n, n
		t.Units = append(t.Units, model.Unit{ID: "s1", Key: "2-01", Name: "x", Group: "Second", GroupID: "2", Monitored: model.P(true)})
		t.Files = append(t.Files, model.MFile{ID: "sf", Path: lib, Size: GiB, Units: []string{"s1"}})
		j.ID, j.Dir, j.Files, j.Size = "JSECOND", "/demo/downloads/second", []model.JobFile{{Path: down, Size: GiB}}, GiB
		r.w.JobsL = append(r.w.JobsL, j)
	})
	r.e.SyncAll(bg)
	r.keep(r.subKey("First", ""))
	r.refused("the artist", with(full, r.row("The Tin Roofs").Key))
	c := with(full, r.subKey("Second", ""))
	c.Manager = "forget"
	r.refused("a word that does not exist", c)
	c.Manager = "remove"
	r.refused("forgetting an artist for one album", c)
	p := r.plan(with(full, r.subKey("Second", "")))
	r.clean(p)
	r.totals(p, 1, 0)
	if o := r.run(p); o.State != "done" {
		t.Fatal(o.State, o.Steps)
	}
	if s := r.w.Shown(); strings.Contains(s, "Second/01") || !strings.Contains(s, "First/01.flac") || !strings.Contains(s, "First/02.flac") {
		t.Fatal(s)
	}
}

func TestTwoFormatsOfOneBook(t *testing.T) {
	r := newRig(t)
	r.thing(model.Book, "radarr-demo", "902", "Mara Quill", map[string]string{"goodreads": "7"}, part{"Salt/Salt.epub", "Salt", []string{"Salt"}, 1, 0})
	r.w.Lock(func() {
		t := &r.w.TitlesL[len(r.w.TitlesL)-1]
		lib := t.Folder + "/Salt/Salt.m4b"
		r.w.Disk.next++
		r.w.Disk.Files[lib] = &inode{id: fsx.Ident{Dev: 65, Ino: r.w.Disk.next, Size: 3 * GiB, Mtime: 1}, alloc: 3 * GiB, nlink: 1, pool: "A", body: lib}
		t.Files = append(t.Files, model.MFile{ID: "m4b", Path: lib, Size: 3 * GiB, Units: []string{t.Units[0].ID}})
	})
	r.e.SyncAll(bg)
	row := ""
	for _, f := range r.e.Lib().Detail(r.row("Mara Quill").Key).Files {
		if f.Size == 3*GiB {
			row = f.Key
		}
	}
	p := r.plan(core.Choice{Rows: []string{row}, How: core.How{Jobs: "remove", Copies: []string{"library", "download"}, Manager: "leave", Forever: true, Refresh: true}})
	r.clean(p)
	r.totals(p, 3, 0)
	if o := r.run(p); o.State != "done" {
		t.Fatal(o.State, o.Steps)
	}
	if s := r.w.Shown(); strings.Contains(s, "Salt.m4b") || !strings.Contains(s, "Salt.epub") {
		t.Fatal(s)
	}
}

// Two Radarrs number their films the same way. One keeps 1080p, the other 4K.
func TestTwoManagersWithTheSameNumbers(t *testing.T) {
	r := newRig(t)
	r.e.SaveConn(adapter.Conn{ID: "radarr-4k", Kind: "radarr", Name: "Radarr 4K", Host: "demo", URL: "http://demo.invalid"})
	ids := map[string]string{"tmdb": "55"}
	r.thing(model.Movie, "radarr-demo", "77", "Kestrel", ids, part{"Kestrel 1080p.mkv", "", nil, 6, 1080})
	r.thing(model.Movie, "radarr-4k", "77", "Kestrel", ids, part{"Kestrel 2160p.mkv", "", nil, 20, 2160})
	r.thing(model.Movie, "radarr-4k", "1", "Somebody Else", map[string]string{"tmdb": "56"}, part{"Else.mkv", "", nil, 3, 2160}) // Northbound is number 1 at the first
	r.e.SaveConn(adapter.Conn{ID: "seerr-demo", Kind: "seerr", Name: "Seerr", Host: "demo", URL: "http://demo.invalid"})
	r.w.Lock(func() {
		r.w.AskedL = []model.Request{{Conn: "seerr-demo", ID: "1", Kind: model.Movie, IDs: ids, Title: "Kestrel", User: "7", Name: "Ada", Status: "pending", Is4K: true}}
	})
	r.e.SyncAll(bg)
	hd, uhd := "", ""
	for _, f := range r.e.Lib().Detail(r.row("Kestrel").Key).Files {
		if f.Size == 6*GiB {
			hd = f.Key
		} else {
			uhd = f.Key
		}
	}
	r.refused("the 4K file somebody is waiting for", with(full, uhd))
	p := r.plan(with(full, hd))
	r.clean(p)
	r.totals(p, 6, 0)
	if o := r.run(p); o.State != "done" {
		t.Fatal(o.State, o.Steps)
	}
	watching := func(conn, id string) bool {
		for _, x := range r.w.TitlesL {
			if x.Conn == conn && x.ID == id {
				return *x.Monitored
			}
		}
		t.Fatal("lost", conn, id)
		return false
	}
	if watching("radarr-demo", "77") || !watching("radarr-4k", "77") || !strings.Contains(r.w.Shown(), "Kestrel 2160p.mkv") {
		t.Fatal("the other Radarr was touched")
	}
	p = r.plan(with(full, r.row("Northbound").Key))
	r.clean(p)
	r.run(p)
	if watching("radarr-demo", "1") || !watching("radarr-4k", "1") || !strings.Contains(r.w.Shown(), "Else.mkv") {
		t.Fatal("number 1 at the other Radarr was touched")
	}
}

func TestOnlyADownloadProgram(t *testing.T) {
	r := newRig(t)
	r.e.DropConn("radarr-demo")
	r.e.DropConn("plex-demo")
	r.e.SyncAll(bg)
	var row *core.Row
	for _, x := range r.e.Lib().Rows("job") {
		if strings.HasPrefix(x.Title, "Northbound") || strings.HasPrefix(x.Name, "Northbound") {
			row = x
		}
	}
	if row == nil {
		t.Fatal("no download row")
	}
	if row.All != nil || row.Any != nil {
		t.Fatal("nobody can say it was watched, yet it says so")
	}
	p := r.plan(core.Choice{Rows: []string{row.Key}, How: core.How{Jobs: "remove", Copies: []string{"download", "library", "other"}, Manager: "leave", Forever: true}})
	r.clean(p)
	r.totals(p, 8, 0)
	if o := r.run(p); o.State != "done" {
		t.Fatal(o.State, o.Steps)
	}
	if strings.Contains(r.w.Shown(), "NB.mkv") {
		t.Fatal(fmt.Sprint("still there: ", r.w.Shown()))
	}
}
