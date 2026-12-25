package tale

import (
	"encoding/json"
	"fmt"
	"go/parser"
	"go/token"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/town"
)

// The game must have nothing within reach that could change anything. If this fails, do not add to the list; move the code.
func TestNothingToReachFor(t *testing.T) {
	fine := []string{"embed", "regexp", "encoding/json", "fmt", "hash/fnv", "math", "math/rand/v2", "slices", "strconv", "strings", "time", "github.com/ispacecase/outtakarr/internal/core", "github.com/ispacecase/outtakarr/internal/model", "github.com/ispacecase/outtakarr/internal/motif", "github.com/ispacecase/outtakarr/internal/town"}
	fs, _ := os.ReadDir(".")
	for _, f := range fs {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f.Name())
		x, err := parser.ParseFile(token.NewFileSet(), f.Name(), b, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, i := range x.Imports {
			if p := strings.Trim(i.Path.Value, `"`); !slices.Contains(fine, p) {
				t.Errorf("%s imports %s", f.Name(), p)
			}
		}
		for _, bad := range []string{"core.Engine", ".E.", "town.Visit", "town.House"} {
			if strings.Contains(string(b), bad) {
				t.Errorf("%s mentions %s", f.Name(), bad)
			}
		}
	}
}

func world(kinds ...string) *World {
	now := time.Date(2026, 12, 24, 22, 10, 0, 0, time.UTC)
	ago := func(d int) *time.Time { x := now.AddDate(0, 0, -d); return &x }
	motifs := []string{"sea", "trains", "cat", "clock", "ghost", "snow", "letters", "piano"}
	w := &World{Now: now, Name: "ada", Town: &town.Town{Pier: town.Pier{Title: "The Long Way Round", Planks: 18}, Marquee: "Q", Trees: 1, Tide: town.Tide{Known: true, Level: 81}, Cat: town.Cat{Place: "bookshop", Name: "The Long Way Round"}}}
	names := strings.Fields("Harbour Marigold Lantern Orchard Quarry Violin Saffron Thunder Umbrella Willow Zephyr Copper Dahlia Ember Falcon Garnet Hazel Indigo Juniper Kestrel")
	for i, k := range kinds {
		x := core.Thing{Key: fmt.Sprint(k, i), Work: fmt.Sprint("w", i), Name: names[i%len(names)] + " " + []string{"Road", "Hour", "Letters", "Season"}[i/len(names)%4], Year: 1950 + i*3%70, Kind: k, Motifs: []string{motifs[i%8], motifs[(i*3+1)%8]}, Ties: []string{fmt.Sprint("by:Maker ", i%5)}, Gist: "A keeper finds a letter in the wall, and the town has to decide who it was for.", Last: ago(i * 9), Nights: 1 + i%4}
		if k == model.Movie || k == model.Book {
			x.Minutes = 81 + i
			x.Done = i%4 != 0
			if !x.Done {
				x.Stopped = 20 + i
			}
		}
		w.Things = append(w.Things, x)
	}
	if len(kinds) > 0 {
		w.Things = append(w.Things, core.Thing{Work: "gone", Name: "The Returned", Kind: kinds[0], Gone: ago(90), Nights: 2, Done: true})
	}
	w.Can = func(k, what string) bool { return what != "clip" || strings.HasPrefix(k, "movie") }
	w.Page = func(k, s string) string { return "It was a long way to the harbour and nobody had said so." }
	w.Fits = func(n int) []town.Bill { return nil }
	w.Fortune = func(string) *town.Fortune { return nil }
	for i := range 9 {
		w.Evenings = append(w.Evenings, Evening{ago(i * 30).Format("2006-01-02"), names[i], map[bool]string{true: "We laughed until the neighbours knocked."}[i%3 == 0]})
	}
	return w
}

func shelf(n int, ks ...string) (out []string) {
	for i := range n {
		out = append(out, ks[i%len(ks)])
	}
	return out
}

func answer(w *World, g *Game, pick string) string {
	for _, x := range w.Things {
		if x.Key == strings.Split(g.F["pick:"+pick], "\n")[0] && x.Key != "" {
			return x.Name
		}
	}
	return "?"
}

func finish(t *testing.T, w *World) *Game {
	g := New("ada")
	do := func(s ...string) {
		for _, in := range s {
			l, ok := w.Do(g, in)
			if testing.Verbose() {
				fmt.Printf("\n> %s\n%s\n", in, strings.Join(l.Out, "\n"))
				if l.Cue != nil {
					fmt.Printf("[%s %s]\n", l.Cue.Kind, l.Cue.Name)
				}
			}
			for _, o := range l.Out {
				if strings.Contains(o, "%!") || strings.Contains(o, "{") {
					t.Error(o)
				}
			}
			if !ok {
				t.Errorf("did not understand %q at %s", in, g.F["at"])
			}
		}
	}
	reel := func(k string) {
		if g.F["reel:"+k] == "" {
			t.Errorf("no reel %q; at %s; picked %q", k, g.F["at"], g.F["pick:"+k])
		}
	}
	do("", "look", "take penny", "examine stationmaster")
	if a := answer(w, g, "train"); a != "?" {
		do("say " + a)
	}
	reel("train")
	do("n", "talk to clerk")
	if g.F["reel:lost"] == "" {
		var who string
		for k, v := range g.F {
			if id, ok := strings.CutPrefix(k, "waits:"); ok && v == "yes" {
				for _, x := range w.Things {
					if x.Work == id {
						who = x.Name
					}
				}
			}
		}
		if who != "" {
			do("s", "buy ticket", "n", "give ticket to "+who)
		} else {
			do("say my other glove")
		}
	}
	reel("lost")
	do("s", "w", "look at tower", "read the newspaper", "n", "look at marquee")
	if a := answer(w, g, "marquee"); a != "?" {
		do("say " + a)
	} else if g.F["reel:marquee"] == "" {
		do("say anything")
	}
	reel("marquee")
	do("turn dial to 90", "take programme", "n", "sit", "up", "look at note", "open window", "d", "s", "s", "nw", "listen", "talk to gus")
	if g.F["reel:record"] == "" {
		for i, x := range w.Things {
			if i < 200 && g.F["reel:record"] == "" && x.Key != "" && slices.Contains(strings.Split(g.F["pick:record"]+"\n"+g.F["pick:record2"], "\n"), x.Key) {
				do("say " + x.Name)
			}
		}
	}
	reel("record")
	do("out", "ne", "look at shelves")
	if g.F["reel:page"] == "" {
		do("take page")
		for _, k := range strings.Split(g.F["pick:page"]+"\n"+g.F["pick:page2"], "\n") {
			for _, x := range w.Things {
				if x.Key == k && k != "" && g.F["reel:page"] == "" {
					do("put page in " + x.Name)
				}
			}
		}
	}
	reel("page")
	do("down", "n", "n", "e")
	for range 12 {
		if g.F["in:key"] != "you" {
			do("take key", "w", "n", "e")
		}
	}
	do("up")
	if g.F["in:key"] != "you" {
		t.Error("the key is not to be found", g.F["in:key"], g.F["maze"])
	}
	do("out", "w", "look in window", "n", "look at television", "talk to porter", "up")
	if g.F["reel:hotel"] == "" {
		for _, x := range w.Things {
			if x.Key == g.F["tv"] && x.Key != "" {
				do("knock on "+x.Name, "listen", "out")
			}
		}
	}
	reel("hotel")
	do("go to platform", "s", "in", "look at ledger", "call it Second Hand Weather", "out", "w", "take pencil", "read letters", "out", "s", "s", "in", "sit", "read errands", "tell her the moon was out and so was next door's cat", "out", "e", "count planks", "look at planks", "e", "w", "w")
	if g.F["sign"] != "Second Hand Weather" {
		t.Error("the shop has no name", g.F["sign"])
	}
	for range 3 {
		if g.F["reel:tide"] == "" {
			do("s", "wait", "down")
			if g.F["at"] != "under" {
				do("wait", "down")
			}
			do("talk to man", "throw crate", "look at list", "cross out list", "up")
		}
	}
	reel("tide")
	for range 6 {
		if g.F["at"] != "lighthouse" {
			do("s")
			if g.F["at"] == "beach" {
				do("wait")
			}
		}
	}
	do("up", "read note", "put reels in projector", "score")
	if g.F["lit"] == "" || g.Reels() != 7 {
		t.Error("the lighthouse is dark", g.Reels(), g.F["at"])
	}
	// and it goes on
	do("d")
	for range 3 {
		if g.F["at"] != "boathouse" {
			do("wait", "n", "n", "n", "se")
		}
	}
	if len(w.Things) == 0 {
		return g
	}
	met := map[string]bool{}
	for i := 1; i <= 24; i++ {
		do("sail")
		v := (&Run{World: w, g: g}).here()
		if v == nil {
			t.Fatal("no island", i, g.F["at"])
		}
		met[v.isle.ID] = true
		for _, k := range v.isle.Order { // straight there, the ways are tested with the islands
			if m := v.isle.Rooms[k]; m.Ask != "" {
				g.F["at"] = fmt.Sprintf("isle:%d:%s", i, k)
				do("look")
				r := &Run{World: w, g: g}
				v = r.here()
				r.riddle(v)
				do(v.is[0])
				if g.F[fmt.Sprintf("isle:%d:done", i)] == "" {
					t.Errorf("%s would not take %q for %q", v.isle.Name, v.is[0], v.ask)
				}
			}
		}
		do("sail")
	}
	if len(met) < len(isles) {
		t.Errorf("only %d of %d islands in 24 crossings", len(met), len(isles))
	}
	do("look at chart", "look at ledger", "look at moorings", "look at trunks", "i")
	return g
}

func TestPlayedThrough(t *testing.T) {
	for name, w := range map[string]*World{
		"everything": world(shelf(60, model.Movie, model.Show, model.Music, model.Book)...),
		"books":      world(shelf(12, model.Book)...),
		"music":      world(shelf(7, model.Music)...),
		"films":      world(shelf(30, model.Movie)...),
		"one show":   world(model.Show),
		"nothing":    world(),
	} {
		t.Run(name, func(t *testing.T) {
			g := finish(t, w)
			t.Log(name, g.Score(), "points in", g.F["moves"], "moves")
		})
	}
}

// Whatever anybody types, it answers, and never breaks.
func TestNonsense(t *testing.T) {
	ws := []string{}
	for v := range verbs {
		ws = append(ws, v)
	}
	for _, p := range places {
		for k := range p.see {
			ws = append(ws, k)
		}
	}
	slices.Sort(ws)
	ws = append(ws, append(compass, "penny", "pencil", "key", "reel", "ticket", "Harbour Road", "list", "to", "in", "with", "%s", "*", "\"hi", "🌊", "90", "", "through", "page in Violin Road")...)
	for _, n := range []int{0, 1, 3, 9, 60} {
		w := world(shelf(n, model.Movie, model.Show, model.Music, model.Book)...)
		g := New(fmt.Sprint("x", n))
		d := rand.New(rand.NewPCG(uint64(n), 5))
		seen := map[string]bool{}
		for range 6000 {
			s := []string{ws[d.IntN(len(ws))], ws[d.IntN(len(ws))], ws[d.IntN(len(ws))]}[:1+d.IntN(3)]
			if d.IntN(3) == 0 {
				s = []string{compass[d.IntN(len(compass))]}
			}
			in := strings.Join(s, " ")
			l, _ := w.Do(g, in)
			seen[strings.Split(g.F["at"], ":")[0]] = true
			if len(l.Out) == 0 {
				t.Fatalf("silence after %q at %s", in, g.F["at"])
			}
			for _, o := range l.Out {
				if strings.Contains(o, "%!") || strings.TrimSpace(o) == "" || strings.Contains(o, "“”") {
					t.Errorf("%q at %s: %q", in, g.F["at"], o)
				}
			}
		}
		t.Log(n, len(seen), g.Score(), g.Reels())
	}
}

// An island somebody has written can be walked, looked at and talked to, all of it.
func TestIslands(t *testing.T) {
	fs, _ := shipped.ReadDir("islands")
	for _, f := range fs {
		b, _ := shipped.ReadFile("islands/" + f.Name())
		x, err := ReadIsle(f.Name(), string(b))
		if err != nil {
			t.Errorf("%s: %v", f.Name(), err)
			continue
		}
		w := world(shelf(20, model.Movie, model.Show, model.Music, model.Book)...)
		w.Isles = []*Isle{x}
		g := New("i")
		w.Do(g, "")
		g.F["voyage"], g.F["isle:1"] = "1", x.ID+"\nmovie0\nshow1\nmusic2"
		for _, k := range x.Order {
			g.F["at"] = "isle:1:" + k
			l, _ := w.Do(g, "look")
			all := strings.Join(l.Out, " ")
			m := x.Rooms[k]
			for _, s := range strings.Split(all, "*") {
				_ = s
			}
			for n := range m.See {
				if l, ok := w.Do(g, "look at "+n); !ok || len(l.Out) == 0 {
					t.Errorf("%s: cannot look at %q", f.Name(), n)
				}
			}
			for n := range m.Folk {
				if l, ok := w.Do(g, "talk to "+n); !ok || len(l.Out) == 0 {
					t.Errorf("%s: cannot talk to %q", f.Name(), n)
				}
				if !strings.Contains(m.Text+m.Ask, n) {
					t.Errorf("%s: nobody is told that there is a %q in %q", f.Name(), n, m.Name)
				}
			}
		}
	}
	if _, err := ReadIsle("x", "# A\n== a: B\ntext\n> north: c"); err == nil {
		t.Error("a way to nowhere was let through")
	}
}

// Nobody is seen who has not said so, and a room is never given away.
func TestOthers(t *testing.T) {
	w := world(shelf(8, model.Movie)...)
	nora, ben := New("nora"), New("ben")
	w.Do(nora, "")
	w.Do(ben, "")
	if Signed("Nora", nora, w.Now) != nil {
		t.Fatal("seen without having signed")
	}
	for _, g := range []*Game{nora, ben} {
		g.F["at"] = "lobby"
		w.Do(g, "sign the guest book")
		g.F["at"] = "beach"
	}
	w.Do(nora, "write bottle: The moon is up. Go and look!")
	o := Signed("Nora", nora, w.Now)
	if o == nil || o.Place != "beach" {
		t.Fatal(o)
	}
	w.Others = []Other{*o}
	l, _ := w.Do(ben, "look")
	if s := strings.Join(l.Out, " "); !strings.Contains(s, "Nora is here") || !strings.Contains(s, "*bottle*") {
		t.Error(s)
	}
	secret := func(who *Game, what string) {
		t.Helper()
		if strings.Contains(w.Brief(who, "x"), what) {
			t.Errorf("a model is told %q, which somebody here wrote: %s", what, w.Brief(who, "x"))
		}
	}
	if l := w.Tell(ben, "peek", &Told{Try: "open the bottle"}); !strings.Contains(strings.Join(l.Out, " "), "The moon is up. Go and look!") {
		t.Error(l.Out)
	}
	secret(ben, "Go and look")
	secret(ben, "Nora")
	delete(ben.F, "found:"+keys(o.Bottles)[0])
	if l, _ = w.Do(ben, "open the bottle"); !strings.Contains(l.Out[0], "The moon is up. Go and look!") {
		t.Error(l.Out)
	}
	secret(ben, "Go and look")
	w.Town.Post = []town.Letter{{ID: "a", Text: "I sold the piano."}}
	ben.F["at"] = "post"
	if l := w.Tell(ben, "peek", &Told{Try: "read letter"}); !strings.Contains(strings.Join(l.Out, " "), "piano") {
		t.Error(l.Out)
	}
	w.Do(ben, "read letter")
	secret(ben, "sold the")
	w.Others[0].Sign = "Pianos and Co"
	ben.F["at"] = "passage"
	w.Do(ben, "look")
	secret(ben, "Pianos and Co")
	ben.F["at"] = "beach"
	nora.F["at"] = "room:movie1"
	if o = Signed("Nora", nora, w.Now); o.Place != "" {
		t.Error("the room was given away")
	}
	nora.F["at"] = "lobby"
	if w.Do(nora, "sign"); Signed("Nora", nora, w.Now) != nil {
		t.Error("still seen")
	}
}

// Cody's text is played to the last word, in order, unchanged, and is never given to a model. The second night waits
// eight real days and says nothing about it.
func TestTwoReadings(t *testing.T) {
	w := world(shelf(20, model.Movie, model.Book)...)
	g := New("c")
	w.Do(g, "")
	g.F["lit"], g.F["voyage"], g.F["isle:1"], g.F["at"] = "1", "1", "two-readings\nmovie0\nbook1\nmovie2", "isle:1:room"
	do := func(s string) string { l, _ := w.Do(g, s); return strings.Join(l.Out, "\n") }
	if s := do("look at face"); strings.Contains(s, "your own") {
		t.Error("gave the end away:", s)
	}
	night := func(n int, first string) {
		var heard []string
		l, _ := w.Do(g, first)
		for i := 0; ; i++ {
			for _, p := range l.Out {
				if !strings.HasPrefix(p, "(*") && !strings.Contains(p, "© 2026") {
					heard = append(heard, strings.TrimPrefix(p, "## "))
				}
			}
			if !l.Own {
				t.Fatal("a model could be given this")
			}
			if g.F["night:at"] == "" {
				if !strings.Contains(l.Out[len(l.Out)-1], "© 2026 Cody Ellis") {
					t.Error("the notice is missing")
				}
				t.Log("night", n, "in", i+1, "breaths")
				break
			}
			if strings.Contains(w.Brief(g, "x"), "old man answered") {
				t.Fatal("a model was given this")
			}
			if i == 3 {
				do("stand")
				if n == 1 {
					l, _ = w.Do(g, "sit")
					continue
				}
				l, _ = w.Do(g, "light the lamp")
				continue
			}
			l, _ = w.Do(g, []string{"ask", "listen", "", "why?"}[i%4])
		}
		b, _ := readings.ReadFile(fmt.Sprintf("readings/part-%d.txt", n))
		if a, b := strings.Join(heard, " "), string(b); strings.Join(strings.Fields(a), " ") != strings.Join(strings.Fields(b), " ") {
			t.Errorf("night %d was not played as written", n)
		}
	}
	night(1, "sit")
	if s := do("look at the piece of glass"); !strings.Contains(s, "palm") {
		t.Error(s)
	}
	w.Now = w.Now.AddDate(0, 0, 7)
	if s := do("look"); strings.Contains(s, "dark") {
		t.Error("too early")
	}
	w.Now = w.Now.AddDate(0, 0, 1)
	do("out")
	do("sail")
	if s := do("sail to the island of the two readings"); !strings.Contains(s, "broken glass") {
		t.Fatal(s)
	}
	if s := do("in"); !strings.Contains(s, "nobody has lit") {
		t.Fatal(s)
	}
	if s := do("sit"); !strings.Contains(s, "too dark") {
		t.Error(s)
	}
	night(2, "light the lamp")
	if s := do("look"); !strings.Contains(s, "door is open") {
		t.Error(s)
	}
}

func TestTheBarAndTheRegister(t *testing.T) {
	w := world(shelf(20, model.Movie, model.Book)...)
	w.Line = func(key, seed string) string { return "Somebody has to be the one who stays up." }
	w.Evenings = []Evening{{"2026-03-14", w.Things[2].Name, "we burned the rice"}}
	g := New("c")
	w.Do(g, "")
	do := func(s string) string { l, _ := w.Do(g, s); return strings.Join(l.Out, "\n") }
	g.F["at"] = "lobby"
	has := func(got, want string) {
		t.Helper()
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	has(do("look at register"), "Reason for stay: A keeper")
	has(do("e"), "*Maker 0*")
	has(do("look at maker 2"), "times: in")
	heard := false
	for range 8 {
		heard = heard || strings.Contains(do("talk to barman"), "stays up")
	}
	if !heard {
		t.Error("the barman never repeats it")
	}
	has(do("say "+(&Run{World: w, g: g}).key(g.F["heard"]).Name), "That's the one")
	g.F["at"] = "room:" + w.Things[2].Key
	has(do("look"), "pencil writing")
	has(do("read pencil writing"), "we burned the rice")
	if b := w.Brief(g, "x"); strings.Contains(b, "burned the rice") {
		t.Error("what they wrote for themselves is sent to a model")
	}
	g.F["at"] = "street"
	has(do("look in window"), "burned the rice")
	if b := w.Brief(g, "x"); strings.Contains(b, "burned the rice") {
		t.Error("what they wrote for themselves is sent to a model")
	}
	for at, try := range map[string]string{"street": "look in window", "room:" + w.Things[2].Key: "read pencil writing"} { // and not when it was the model that looked
		g.F["at"] = at
		l := w.Tell(g, "peek", &Told{Say: json.RawMessage(`"You look."`), Try: try})
		has(strings.Join(l.Out, "\n"), "burned the rice")
		if strings.Contains(w.Brief(g, "x"), "burned the rice") {
			t.Error("a model can ask for what they wrote for themselves")
		}
	}
	has(w.Brief(g, "x"), "It begins like this")
	if s := hides("The keepers of the Lantern Road find a lantern.", "Lantern Road"); strings.Contains(strings.ToLower(s), "lantern") || !strings.Contains(s, "keepers") {
		t.Error(s)
	}
}

func TestHowPeopleTalk(t *testing.T) {
	w := world(shelf(20, model.Movie, model.Show, model.Music, model.Book)...)
	g := New("i")
	w.Do(g, "")
	for _, l := range []string{"I take the penny", "i want to go west", "I'd like to look around", "i", "let me go east"} {
		if x, ok := w.Do(g, l); !ok {
			t.Errorf("%q: %q", l, x.Out)
		}
	}
	if g.F["in:penny"] != "you" || g.F["at"] != "platform" {
		t.Error(g.F["in:penny"], g.F["at"])
	}
	if _, ok := w.Do(g, "I juggle three oranges for the cat"); ok {
		t.Error("the game thinks it knows juggling")
	}
	ask := "ask the stationmaster why the sea is so quiet tonight"
	if _, ok := w.Do(g, ask); !ok {
		t.Error("nobody answers without a model")
	}
	if w.Told = true; true {
		if _, ok := w.Do(g, ask); ok {
			t.Error("a real question did not get to the model")
		}
	}
}
