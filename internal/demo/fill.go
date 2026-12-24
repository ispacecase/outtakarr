package demo

import (
	"context"
	"fmt"
	"hash/fnv"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/model"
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
				kind = model.Show
			}
			t := model.Title{Conn: conn, ID: id, Kind: kind, Name: name, Year: year, IDs: map[string]string{"demo": id}, Monitored: model.P(r(5) > 0), Folder: root + "/library/" + name}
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
				t.Files = append(t.Files, model.MFile{ID: fid, Path: lib, Size: size, Quality: map[int]string{2160: "Bluray-2160p", 1080: "Bluray-1080p", 720: "WEBDL-720p"}[res], Resolution: res, Audio: []string{"eng"}, Runtime: 6000, AddedAt: &at, Units: []string{fid}})
				it := model.Item{Conn: "plex-demo", ID: "i" + fid, Kind: kind, Name: name, Year: year, IDs: map[string]string{"demo": id}, Paths: []string{lib}, Sizes: []int64{size}, Runtime: 6000, Resolution: res, Audio: []string{"eng"}, AddedAt: &at, Watch: map[string]model.Watch{}}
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
			w.TitlesL = append(w.TitlesL, t)
			if hasJob {
				job.Ratio = model.P(float64(20+r(520)) / 100)
				job.Uploaded = model.P(int64(*job.Ratio * float64(job.Size)))
				job.Downloaded, job.SeedSecs = &job.Size, model.P(int64(age)*80000)
				job.ActiveAt = model.P(w.Now.Add(-time.Duration(r(age*20+1)) * time.Hour))
				job.Seeders = model.P(1 + r(60))
				w.JobsL = append(w.JobsL, job)
				w.EventsL = append(w.EventsL, model.Event{Conn: conn, ID: "e" + job.ID, TitleID: id, Type: "imported", DownloadID: strings.ToLower(job.ID), At: at})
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
	s := e.Settings()
	s.Roots[0].Label, s.Roots[1].Label = "Film downloads", "Films"
	s.Roots = append(s.Roots, fsx.Root{ID: "dl2", Host: "demo", Label: "Show downloads", Path: "/demo/b/downloads", Purpose: "downloads", Ident: "demo"}, fsx.Root{ID: "lib2", Host: "demo", Label: "Shows", Path: "/demo/b/library", Purpose: "library", Ident: "demo"})
	e.SaveSettings(s)
	e.SyncAll(context.Background())
}
