package demo

import (
	"context"
	"fmt"
	"hash/fnv"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

// The demo's drive is nearly full of films and shows that do not exist.
const films = `The Last Dial Tone|Moth Season|A Quiet Tariff|Salt Cathedral|The Understudy's Understudy|Ninety Miles of Fog|Paper Lions|The Cartographer's Alibi|Slow Lightning|Dead Reckoning at Dawn|The Orchard Clause|Velvet Hammer|Two Tickets to Nowhere Much|The Long Intermission|Copper Moon|Everyone Leaves Tulsa|The Beekeeper's Ledger|Night Bus to Marseille|Cold Open|The Second Lighthouse|Static Bloom|A Field Guide to Falling|The Ministry of Rain|Halfway House Band|The Weight of Feathers|Neon Pastoral|Three Kinds of Quiet|The Glassblower|Iron Lullaby|Borrowed Thunder|The Museum of Small Disasters|Kingdom of Rust|Low Clouds, Long Shadows|The Accidental Admiral|Marigold Falls|Blackout Tuesday|The Tuning Fork|Somewhere Past Reno|The Archivist|Pilot Light|Hotel Meridian|A Bad Year for Tomatoes|The Ferryman's Daughter|Undertow|Ghost in the Switchboard|The Seventh Extra|Thaw|Wolves at the Matinee|The Honest Forger|Tin Roof Symphony|Leaving Jupiter|The Clockmaker's War|Dust and Diesel|Afternoon of the Giants|The Pretender's Coat|Crosswind|Parallel Parking|The Night Gardener|Bright Ruin|Harbor Lights Out|The Unlikely Heist|Silver Nitrate|The Widow's Atlas|High Desert Radio|Penny Arcade|The Inkwell Affair|Every Other Sunday|The Hollow Crown Hotel|Snowblind|The Runner-Up|Magnetic North|The Tailor of Trieste|Midnight Laundromat|Fathom Five|The Color of Distance|Old Money, New Teeth|The Lamplighters|Outbound|The Perfect Stranger's Wedding|Cinder Road|Aftershock Avenue|The Interpreter of Maps|Dog Days at the Observatory|The Sleepwalker's Union|Red Sky at Mourning|Counterweight|The Marble Swimmer|One Good Lie|Northern Exposure Time|The Vanishing Quartet|Loose Change|The Emperor of Ice|Fever Dream Motel|Under a Tin Sky|The Last Projectionist|Quicksilver|A House Without Clocks|The Diplomat's Parrot|Falling Upstairs|Zero Hour Bakery|The Echo Chamber|Boxcar Serenade|The Mapmaker's Apprentice|Sundown Boulevard|The Third Rail|Wherever the Wind Quits|The Patience of Stones|Lost Luggage|The Fifth Season of Rain|Starlight Drive-In`
const shows = `Harbor County|The Night Desk|Signal Lost|Bakers of Bell Street|The Assembly|Low Orbit|Coroner Pike|Second Shift|The Reservoir|Kestrel Bay|Paper Trail|Good Neighbors|The Understory|Mission Drift`

func roll(s string) func(n int) int { // the same every time, so the demo never surprises itself
	h := fnv.New64a()
	h.Write([]byte(s))
	x := h.Sum64()
	return func(n int) int {
		x ^= x << 13
		x ^= x >> 7
		x ^= x << 17
		return int(x % uint64(n))
	}
}

// Films gives n made-up titles; past the first hundred or so they are built from spare parts.
func Films(n int) []string {
	out := strings.Split(films, "|")
	as := strings.Fields("Glass Winter Hollow Second Paper Burning Quiet Borrowed Last Copper Velvet Distant Broken Midnight Salt Electric Forgotten Golden Crooked Silent Northern Hidden Summer Iron Painted")
	bs := strings.Fields("Harbor Orchard Highway Moon Clerk City Mountain River House Stranger Season Station Garden Detective Island Hotel Winter Signal Daughter Road Forest Theater Tide Money Widow Avenue")
	for i := 0; len(out) < n; i++ {
		round, j := i/(len(as)*len(bs)), i%(len(as)*len(bs))
		a, b := as[j%len(as)], bs[(j/len(as)+j*7)%len(bs)]
		name := []string{"The " + a + " " + b, a + " " + b, "A " + a + " " + b, "The " + b + "'s " + a + " Hour"}[round%4]
		if round > 3 {
			name += fmt.Sprintf(", Part %d", round/4+1)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out[:n]
}

// Fill makes the demo look like a drive someone has really been using for a few years.
func Fill(e *core.Engine, w *World, films []string) {
	w.Lock(func() {
		used := map[string]int64{}
		n := 1000
		for i, name := range append(films, strings.Split(shows, "|")...) {
			show := i >= len(films)
			r := roll(name)
			pool := map[bool]string{false: "A", true: "B"}[show || r(9) == 0]
			n++
			root := map[string]string{"A": "/demo", "B": "/demo/b"}[pool]
			age := 6 + r(900)
			at := w.Now.Add(-time.Duration(age*24+r(20)) * time.Hour)
			year := 1961 + r(65)
			res := []int{2160, 1080, 1080, 1080, 720}[r(5)]
			id := fmt.Sprint(n)
			kind, conn := model.Movie, "radarr-demo"
			if show {
				kind, conn = model.Show, "sonarr-demo"
			}
			t := model.Title{Conn: conn, ID: id, Kind: kind, Name: name, Year: year, IDs: map[string]string{"demo": id}, Monitored: model.P(r(5) > 0), Folder: root + "/library/" + name, Motifs: motif.Of(name, blurbs[name]), Gist: blurbs[name]}
			job := model.Job{Conn: "rtorrent-demo", ID: fmt.Sprintf("D%d", n), Name: strings.NewReplacer(" ", ".", "'", "", ",", "").Replace(name) + fmt.Sprintf(".%d.%dp.BluRay.x265-DEMO", year, res), State: "seeding", Complete: true, FilesKnown: true, DoneAt: &at, AddedAt: &at, Trackers: []string{[]string{"tracker.example", "archive.example"}[r(2)]}, Dir: root + "/downloads"}
			units := 1
			seasons := 1
			if show {
				seasons = 1 + r(3)
				units = seasons * (6 + r(5))
			}
			seenBy := r(8) // 0-3 everyone, 4-5 one of them, 6-7 nobody
			linked, hasJob := r(7) > 0, r(6) > 0
			last := at.Add(time.Duration(r(age*18+1)) * time.Hour)
			secs := float64(4800 + r(4200))
			if show {
				secs = 2700
			}
			voices := []string{"eng"}
			if r(6) == 0 {
				voices = []string{"eng", "spa"}
			}
			for u := 0; u < units; u++ {
				gib := []int64{44, 38, 52, 61}[r(4)]
				switch {
				case show:
					gib = int64(2 + r(4))
				case res == 1080:
					gib = int64(7 + r(16))
				case res == 720:
					gib = int64(3 + r(4))
				}
				size := gib*GiB - int64(r(900))<<20 // no two alike, like real files
				season := u*seasons/units + 1
				ep := u%(units/seasons) + 1
				file := fmt.Sprintf("%s (%d).mkv", name, year)
				if show {
					file = fmt.Sprintf("Season %d/%s S%02dE%02d.mkv", season, name, season, ep)
				}
				lib, dl := root+"/library/"+name+"/"+file, root+"/downloads/"+job.Name+"/"+path.Base(file)
				add := func(p string) *inode {
					w.Disk.next++
					i := &inode{id: fsx.Ident{Dev: uint64(pool[0]), Ino: w.Disk.next, Size: size, Mtime: 1}, alloc: size, nlink: 1, pool: pool, body: name}
					w.Disk.Files[p] = i
					used[pool] += i.alloc
					return i
				}
				i := add(lib)
				if hasJob {
					if linked {
						w.Disk.Files[dl], i.nlink = i, 2
					} else {
						add(dl)
					}
					job.Files = append(job.Files, model.JobFile{Path: dl, Size: size})
					job.Size += size
				}
				fid := fmt.Sprintf("%s-%d", id, u)
				t.Files = append(t.Files, model.MFile{ID: fid, Path: lib, Size: size, Quality: map[int]string{2160: "Bluray-2160p", 1080: "Bluray-1080p", 720: "WEBDL-720p"}[res], Resolution: res, Audio: voices, Runtime: secs, AddedAt: &at, Units: []string{fid}})
				it := model.Item{Conn: "plex-demo", ID: "i" + fid, Kind: kind, Name: name, Year: year, IDs: map[string]string{"demo": id}, Paths: []string{lib}, Sizes: []int64{size}, Runtime: secs, Resolution: res, Audio: voices, AddedAt: &at, Watch: map[string]model.Watch{}}
				if show {
					g := fmt.Sprintf("Season %d", season)
					key := fmt.Sprintf("S%02dE%02d", season, ep)
					t.Units = append(t.Units, model.Unit{ID: fid, Key: key, Name: fmt.Sprintf("Part %d", u+1), Group: g, GroupID: fmt.Sprint(season), Monitored: model.P(true)})
					it.Show, it.ShowID, it.ShowIDs, it.IDs = name, id, it.IDs, nil
					it.Show, it.Name, it.UnitKey, it.Group = name, fmt.Sprintf("Part %d", u+1), key, g
				}
				for k, who := range []string{"u1", "u2"} {
					did := seenBy < 4 || seenBy < 6 && k == 0
					v := model.Watch{Played: &did, Percent: model.P(0.0)}
					if did {
						v.Percent, v.Last = model.P(100.0), &last
					}
					if r(37) == 0 && u == 0 && k == 0 {
						it.Fav = []string{who}
					}
					it.Watch[who] = v
				}
				w.ItemsL = append(w.ItemsL, it)
			}
			if !show && r(14) == 0 { // another cut, kept beside the first
				w.Disk.next++
				size, p := int64(5+r(9))*GiB+int64(r(900))<<20, root+"/library/"+name+"/"+name+" (director's cut).mkv"
				w.Disk.Files[p] = &inode{id: fsx.Ident{Dev: uint64(pool[0]), Ino: w.Disk.next, Size: size, Mtime: 1}, alloc: size, nlink: 1, pool: pool, body: p}
				used[pool] += size
				w.ItemsL = append(w.ItemsL, model.Item{Conn: "plex-demo", ID: "cut" + id, Kind: kind, Name: name, Year: year, IDs: map[string]string{"demo": id}, Paths: []string{p}, Sizes: []int64{size}, Runtime: secs + 900, Resolution: 1080, Audio: voices, AddedAt: &at, Watch: map[string]model.Watch{}})
			}
			w.TitlesL = append(w.TitlesL, t)
			if hasJob {
				job.Ratio = model.P(float64(20+r(520)) / 100)
				job.Uploaded = model.P(int64(*job.Ratio * float64(job.Size)))
				job.Downloaded, job.SeedSecs = &job.Size, model.P(int64(age)*80000)
				job.ActiveAt = model.P(w.Now.Add(-time.Duration(r(age*20+1)) * time.Hour))
				job.Seeders = model.P(1 + r(60))
				w.JobsL = append(w.JobsL, job)
				w.EventsL = append(w.EventsL, model.Event{Conn: conn, ID: "e" + job.ID, TitleID: id, Type: "imported", DownloadID: strings.ToLower(job.ID), At: at})
				if n := len(w.JobsL); n%4 == 0 { // some trackers say what counts
					w.EventsL[len(w.EventsL)-1].Free = model.P(n%8 == 0)
				}
			}
		}
		for _, x := range []struct {
			p string
			g int64
		}{{"/demo/downloads/old laptop backup/holiday 2019.mkv", 9}, {"/demo/downloads/Unsorted/untitled project FINAL (2).mkv", 14}, {"/demo/library/The Lamplighters/The Lamplighters (sample).mkv", 1}} {
			w.Disk.next++
			w.Disk.Files[x.p] = &inode{id: fsx.Ident{Dev: 'A', Ino: w.Disk.next, Size: x.g*GiB + 77, Mtime: 1}, alloc: x.g * GiB, nlink: 1, pool: "A", body: x.p}
			used["A"] += x.g * GiB
		}
		for p, spare := range map[string]int64{"A": 31, "B": 214} {
			w.Disk.Free[p] = spare * GiB
			w.Disk.Total[p] = used[p] + spare*GiB + 100*GiB + 42*GiB
		}
	})
	shelves(w)
	evenings(w)
	s := e.Settings()
	s.Roots[0].Label, s.Roots[1].Label = "Film downloads", "Films"
	s.Roots = append(s.Roots, fsx.Root{ID: "dl2", Host: "demo", Label: "Show downloads", Path: "/demo/b/downloads", Purpose: "downloads", Ident: "demo"}, fsx.Root{ID: "lib2", Host: "demo", Label: "Shows", Path: "/demo/b/library", Purpose: "library", Ident: "demo"}, fsx.Root{ID: "music", Host: "demo", Label: "Music", Path: music, Purpose: "library", Ident: "demo"}, fsx.Root{ID: "books", Host: "demo", Label: "Books", Path: books, Purpose: "library", Ident: "demo"})
	s.People = []core.Person{{ID: "ada", Name: "Ada", Counts: true, Accounts: []string{"plex-demo|u1", "books-demo|b1", "seerr-demo|7"}}, {ID: "ben", Name: "Ben", Counts: true, Accounts: []string{"plex-demo|u2", "books-demo|b2", "seerr-demo|8"}}}
	s.Automatic = core.Automation{Mode: "suggest", Rules: []core.AutoRule{{ID: "r1", Name: "When the films drive gets tight", Pool: "demo/A", LowPct: 5, TargetPct: 6, MaxItems: 4, MaxBytes: 400 * GiB, WaitHours: 72, CoolHours: 24, Manager: "unmonitor"}}}
	e.SaveSettings(s)
	e.SaveConn(adapter.Conn{ID: "sonarr-demo", Kind: "sonarr", Name: "Sonarr (demo)", Host: "demo", URL: "http://demo.invalid"})
	e.SaveConn(adapter.Conn{ID: "books-demo", Kind: "audiobookshelf", Name: "Audiobookshelf (demo)", Host: "demo", URL: "http://demo.invalid"})
	e.SaveConn(adapter.Conn{ID: "seerr-demo", Kind: "seerr", Name: "Seerr (demo)", Host: "demo", URL: "http://demo.invalid"})
	for i, u := range []string{"you", "ben"} {
		e.DB.Put("light", u, core.Light{ID: u, Accts: []string{fmt.Sprint("plex-demo|u", i+1), fmt.Sprint("books-demo|b", i+1)}, To: []string{"*"}})
	}
	past(e, w)
	e.SyncAll(context.Background())
	e.Automate(context.Background())
	lines(e)
}

// past gives the demo a few months behind it: readings of how the drives filled, two cleanups that really ran on the
// made-up drive, a request that was only meant to last a while, and somebody who would like to keep something.
func past(e *core.Engine, w *World) {
	ctx, now := context.Background(), w.Now
	e.SyncAll(ctx)
	take := func(ago int, forever bool, skip int, n int) {
		w.Lock(func() { w.Now = now.AddDate(0, 0, -ago) })
		rows := []string{}
		for _, r := range e.Lib().Rows("title") {
			if yes(r.Ready) && r.Size < 30*GiB && yes(r.All) {
				if skip--; skip < 0 && len(rows) < n {
					rows = append(rows, r.Key)
				}
			}
		}
		p, err := e.Preview(ctx, "you", core.Choice{Rows: rows, How: core.How{Jobs: "remove", Copies: []string{"download", "library"}, Manager: "unmonitor", Forever: forever, Refresh: true}})
		if err != nil || len(p.Blocks) > 0 || len(rows) == 0 {
			return
		}
		if o, err := e.Run(ctx, "you", p.ID); err == nil {
			for i := 0; i < 500; i++ {
				if x, _ := e.Op(o.ID); x != nil && x.State != "running" {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
		}
	}
	take(41, true, 3, 3)
	take(4, false, 9, 2)
	w.Lock(func() { w.Now = now })
	for _, pool := range []string{"A", "B"} {
		r := roll("drive " + pool)
		free, total := w.Disk.Free[pool], w.Disk.Total[pool]
		for d := 1; d <= 120; d++ {
			free += int64(1+r(map[string]int{"A": 9, "B": 5}[pool])) * GiB
			if pool == "A" && d == 41 || d == 97 {
				free -= int64(150+r(90)) * GiB
			}
			e.DB.Sample("space", "demo/"+pool, now.AddDate(0, 0, -d), min(max(free, 9*GiB), total), total)
		}
	}
	size, up := int64(0), int64(0)
	for _, j := range w.JobsL {
		if j.Uploaded != nil {
			size, up = size+j.Size, up+*j.Uploaded
		}
	}
	for d := 1; d <= 60; d++ {
		up -= int64(18+d%11) * GiB
		e.DB.Sample("upload", "rtorrent-demo", now.AddDate(0, 0, -d), max(up, 0), size)
	}
	w.Lock(func() {
		for i, t := range w.TitlesL {
			if r := roll("asked " + t.Name); r(6) == 0 && t.IDs["demo"] != "" {
				u := r(2)
				t.IDs["tmdb"] = "9" + t.ID
				w.AskedL = append(w.AskedL, model.Request{Conn: "seerr-demo", ID: fmt.Sprint(i), Kind: t.Kind, IDs: t.IDs, Title: t.Name, User: []string{"7", "8"}[u], Name: []string{"Ada", "Ben"}[u], Status: "available", At: model.P(now.AddDate(0, 0, -30-r(200)))})
			}
		}
	})
	e.SyncAll(ctx)
	ended, asked := false, false
	for _, r := range e.Lib().Rows("title") {
		if len(r.Requester) > 0 && yes(r.ReqSeen) && !ended {
			for _, q := range e.Lib().Detail(r.Key).Requests {
				ended = true
				e.DB.Put("end", q.Key, core.EndDate{Request: q.Key, At: now.AddDate(0, 0, -2)})
			}
		} else if yes(r.Ready) && !asked && r.Size > 20*GiB {
			asked = true
			e.DB.Put("mark", "demo-ask", core.Mark{ID: "demo-ask", Kind: "ask", Row: r.Key, Name: r.Title, Why: "I want to watch it with my sister in March", By: "Ben", At: now.Add(-5 * time.Hour)})
		}
	}
}

func yes(b *bool) bool { return b != nil && *b }

// Many puts n more films in the world, each with a download, for measuring how it holds up.
func Many(w *World, n int) {
	w.Lock(func() {
		at := w.Now.AddDate(-1, 0, 0)
		w.Disk.Total["A"], w.Disk.Free["A"] = 1<<50, 1<<49
		for i := range n {
			id, name := fmt.Sprint(10000+i), fmt.Sprintf("Reel %d", i)
			lib, down := "/demo/library/"+name+"/"+name+".mkv", "/demo/downloads/"+name+".mkv"
			size := int64(1+i%40)*GiB + int64(i)
			w.Disk.next++
			f := &inode{id: fsx.Ident{Dev: 65, Ino: w.Disk.next, Size: size, Mtime: 1}, alloc: size, nlink: 2, pool: "A", body: name}
			w.Disk.Files[lib], w.Disk.Files[down] = f, f
			ids := map[string]string{"tmdb": id}
			w.TitlesL = append(w.TitlesL, model.Title{Conn: "radarr-demo", ID: id, Kind: model.Movie, Name: name, Year: 1950 + i%75, IDs: ids, Monitored: model.P(true), Folder: path.Dir(lib), Files: []model.MFile{{ID: id, Path: lib, Size: size, Resolution: 1080}}})
			w.JobsL = append(w.JobsL, model.Job{Conn: "rtorrent-demo", ID: "M" + id, Name: name, State: "seeding", Complete: true, FilesKnown: true, Files: []model.JobFile{{Path: down, Size: size}}, Size: size, Dir: "/demo/downloads", Ratio: model.P(float64(i%50) / 10), DoneAt: &at, AddedAt: &at, Trackers: []string{"tracker.example"}})
			w.ItemsL = append(w.ItemsL, model.Item{Conn: "plex-demo", ID: "M" + id, Kind: model.Movie, Name: name, IDs: ids, Paths: []string{lib}, Sizes: []int64{size}, AddedAt: &at, Watch: map[string]model.Watch{"u1": {Played: model.P(i%2 == 0)}}})
		}
	})
}
