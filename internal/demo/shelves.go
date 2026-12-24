package demo

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

type volume struct {
	name, by string
	year     int
	form     string
	gist     string
	mb       int // of one file
}

// The books are real, and old enough to belong to everybody. The comics are not real at all.
var volumes = []volume{
	{"Dracula", "Bram Stoker", 1897, "", "A solicitor travels to a castle in the mountains and notices, too late, that his host casts no reflection.", 2},
	{"Frankenstein", "Mary Shelley", 1818, "", "A student makes a man, and is not ready for what he asks.", 1},
	{"Moby Dick", "Herman Melville", 1851, "", "A captain takes his whole ship across the sea after one whale.", 2},
	{"Treasure Island", "Robert Louis Stevenson", 1883, "", "A boy, a map, an island, and a cook who is not only a cook.", 3},
	{"Jane Eyre", "Charlotte Brontë", 1847, "", "A governess hears somebody laughing upstairs in a house with too many rooms.", 2},
	{"Pride and Prejudice", "Jane Austen", 1813, "", "Two people are wrong about each other for the length of several balls.", 1},
	{"Twenty Thousand Leagues under the Sea", "Jules Verne", 1870, "", "Three men are guests, or prisoners, aboard a submarine whose captain has given up the land.", 6},
	{"The War of the Worlds", "H. G. Wells", 1898, "", "Something lands on a heath in Surrey one summer night.", 1},
	{"Around the World in Eighty Days", "Jules Verne", 1873, "", "A very punctual man makes a bet about trains and steamships.", 2},
	{"The Hound of the Baskervilles", "Arthur Conan Doyle", 1902, "", "A detective, a moor, and the footprints of a very large dog.", 1},
	{"Alice's Adventures in Wonderland", "Lewis Carroll", 1865, "", "A girl follows a rabbit with a watch, and stops being the same size.", 5},
	{"The Secret Garden", "Frances Hodgson Burnett", 1911, "", "A cross little girl finds a key, and then a garden that has been locked for ten years.", 2},
	{"Wuthering Heights", "Emily Brontë", 1847, "", "A house on the moors remembers more than its lodger would like to hear.", 2},
	{"The Wind in the Willows", "Kenneth Grahame", 1908, "", "A mole meets a rat, a river and a toad who should not be allowed to drive.", 4},
	{"The Time Machine", "H. G. Wells", 1895, model.Audiobook, "A man comes late to his own dinner party, by about eight hundred thousand years.", 118},
	{"Three Men in a Boat", "Jerome K. Jerome", 1889, model.Audiobook, "Three friends and a dog row up a river, and are defeated by a tin of pineapple.", 240},
	{"A Christmas Carol", "Charles Dickens", 1843, model.Audiobook, "A man who hates Christmas is visited, four times, on one night of snow.", 96},
	{"The Lighthouse at the End of the World", "Jules Verne", 1905, model.Audiobook, "Three keepers light a new lighthouse on an island nobody visits by accident.", 210},
	{"Captain Low Tide", "", 2014, model.Comic, "A retired pirate runs a very small harbor and keeps being asked to be a hero.", 61},
	{"The Moon Is Closed", "", 2019, model.Comic, "Two caretakers on the moon wait for somebody to tell them it is over.", 74},
	{"Bus Stop Detectives", "", 2021, model.Comic, "Four children solve crimes, but only on route 11.", 55},
}

var records = []struct {
	artist string
	albums []string
	year   int
}{
	{"The Paper Lanterns", []string{"Songs for a Power Cut", "Everybody Hum"}, 1997}, {"Odile Farrant", []string{"Piano, Mostly at Night"}, 1964}, {"Municipal Swimming", []string{"Deep End", "No Running", "Lost Property"}, 2008},
	{"The Tern Rock Shanty Choir", []string{"Haul Away, Politely"}, 1971}, {"Low Battery", []string{"Two Percent"}, 2016}, {"Bernice and the Weather", []string{"Drizzle", "Bright Intervals"}, 1983}, {"Slow Elevator", []string{"Going Down"}, 2003}, {"The Night Bakers", []string{"Bread at Four"}, 1979},
}

const (
	booksConn = "books-demo"
	music     = "/demo/b/music"
	books     = "/demo/b/books"
)

func shelves(w *World) {
	w.Lock(func() {
		put := func(p string, size int64) {
			w.Disk.next++
			w.Disk.Files[p] = &inode{id: fsx.Ident{Dev: 'B', Ino: w.Disk.next, Size: size, Mtime: 1}, alloc: size, nlink: 1, pool: "B", body: p}
			w.Disk.Total["B"] += size
		}
		watch := func(r func(int) int, us []string, added time.Time) map[string]model.Watch {
			m, days := map[string]model.Watch{}, max(1, int(w.Now.Sub(added).Hours()/24))
			for _, u := range us {
				x := model.Watch{Played: model.P(false), Percent: model.P(0.0)}
				if n, at := r(10), added.Add(time.Duration(r(days)*24+21)*time.Hour); n < 5 {
					x = model.Watch{Played: model.P(true), Percent: model.P(100.0), Last: &at}
				} else if n == 9 {
					x = model.Watch{Played: model.P(false), Percent: model.P(float64(12 + r(70))), Last: &at}
				}
				m[u] = x
			}
			return m
		}
		w.UsersL = append(w.UsersL, model.User{Conn: booksConn, ID: "b1", Name: "Ada"}, model.User{Conn: booksConn, ID: "b2", Name: "Ben"})
		for n, v := range volumes {
			r := roll("book " + v.name)
			at := w.Now.AddDate(0, 0, -20-r(1100))
			it := model.Item{Conn: booksConn, ID: fmt.Sprintf("b%d", n), Kind: model.Book, Form: v.form, Name: v.name, Year: v.year, AddedAt: &at, Gist: v.gist, Motifs: motif.Of(v.name, v.gist)}
			if v.by != "" {
				it.Ties = model.Tie(nil, "by", v.by)
			}
			dir := books + "/" + strings.Trim(v.by+"/"+v.name, "/")
			switch v.form {
			case model.Comic:
				for k := 1; k <= 3+r(4); k++ {
					x := it
					x.ID, x.Show, x.ShowID, x.UnitKey, x.Group, x.Name = fmt.Sprintf("b%d-%d", n, k), v.name, it.ID, fmt.Sprint(k), "Issues", fmt.Sprintf("%s #%d", v.name, k)
					p, size := fmt.Sprintf("%s/%s #%02d.cbz", dir, v.name, k), int64(v.mb)<<20+int64(r(9000))<<10
					x.Paths, x.Sizes, x.Watch = []string{p}, []int64{size}, watch(r, []string{"b1", "b2"}, at)
					put(p, size)
					w.ItemsL = append(w.ItemsL, x)
				}
				continue
			case model.Audiobook:
				it.Runtime = float64(v.mb) * 130
				it.Paths = []string{dir + "/" + v.name + ".m4b"}
			default:
				it.Paths = []string{dir + "/" + v.name + ".epub"}
			}
			size := int64(v.mb)<<20 + int64(r(900))<<10
			put(it.Paths[0], size)
			it.Sizes, it.Watch = []int64{size}, watch(r, []string{"b1", "b2"}, at)
			w.ItemsL = append(w.ItemsL, it)
		}
		for n, a := range records {
			for k, album := range a.albums {
				r := roll("record " + a.artist + album)
				at := w.Now.AddDate(0, 0, -20-r(1100))
				it := model.Item{Conn: "plex-demo", ID: fmt.Sprintf("r%d-%d", n, k), Kind: model.Music, Name: album, Show: a.artist, ShowID: fmt.Sprintf("r%d", n), UnitKey: album, Group: "Albums", Year: a.year + 3*k, AddedAt: &at, Runtime: 2400, Motifs: motif.Of(a.artist+" "+album, ""), Watch: watch(r, []string{"u1", "u2"}, at)}
				for t := 1; t <= 9+r(4); t++ {
					p, size := fmt.Sprintf("%s/%s/%s/%02d.flac", music, a.artist, album, t), int64(19+r(24))<<20
					put(p, size)
					it.Paths, it.Sizes = append(it.Paths, p), append(it.Sizes, size)
				}
				w.ItemsL = append(w.ItemsL, it)
			}
		}
	})
}

// Art is only drawn for what has a picture on it. A book here is bound in cloth, with its title stamped on.
func (s pl) Art(_ context.Context, id string) ([]byte, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	for _, i := range s.w.ItemsL {
		if i.Conn == s.id && (i.ID == id || i.ShowID == id) && (i.Kind == model.Music || i.Form != "") {
			if i.Show != "" {
				return poster(i.Show), nil
			}
			return poster(i.Name), nil
		}
	}
	return nil, adapter.ErrUnsupported
}
