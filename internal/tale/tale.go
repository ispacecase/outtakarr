// Package tale is the game: a town you can type your way around, made out of what somebody has on their shelves.
//
// It is given facts and a way to look for something to play. It has no engine, no files and no settings to reach for,
// and a test keeps it that way: whatever is said in here, by a person or by a model, nothing outside can change.
package tale

import (
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/town"
)

// Game is where somebody is and what they have done. It is a flat list of facts, so that two copies of one game that
// were both played on can be put together again without losing anything.
type Game struct {
	ID   string            `json:"id"`
	F    map[string]string `json:"f"`
	Log  []Line            `json:"log"`
	Prev map[string]string `json:"prev,omitempty"` // for UNDO
}

type Line struct {
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	In   string    `json:"in,omitempty"`
	Out  []string  `json:"out"`
	AI   bool      `json:"ai,omitempty"`
	Own  bool      `json:"own,omitempty"` // somebody's own words, which no model is to be given
	Cue  *Cue      `json:"cue,omitempty"`
	Exit []string  `json:"exit,omitempty"`
}

// Cue is something off the player's own shelves to hear, see or read at this moment.
type Cue struct {
	Kind string   `json:"kind"` // song, clip, page, film
	Key  string   `json:"key,omitempty"`
	Seed string   `json:"seed,omitempty"`
	Name string   `json:"name,omitempty"` // only when it is no secret
	Say  string   `json:"say,omitempty"`  // for those who cannot or would rather not hear
	Reel []string `json:"reel,omitempty"` // the titles of the last film, in order
	Told []string `json:"told,omitempty"` // and what is written over it
}

// Evening is one lit window.
type Evening struct {
	Day, Name, Line string
}

// World is what the game may know. Everything in it is already this player's to know.
type World struct {
	Now      time.Time
	Name     string
	Things   []core.Thing
	Town     *town.Town
	Evenings []Evening
	Can      func(key, what string) bool   // whether there is a file that could be played or read
	Page     func(key, seed string) string // a page of a book
	Line     func(key, seed string) string // something said in a film they have finished
	Fits     func(minutes int) []town.Bill
	Fortune  func(q string) *town.Fortune
	Harbour  *core.Harbour
	Others   []Other // who else lives here and has signed the guest book, when this player has too
	Told     bool    // a model is there for what the game has no words for
	Isles    []*Isle // that somebody has added to this copy
}

type Run struct {
	*World
	g    *Game
	out  []string
	cue  *Cue
	own  bool
	mute bool // said nothing the game knows
	long bool // a whole sentence
}

const top = 350

func seed(words ...any) *rand.Rand {
	f := fnv.New64a()
	fmt.Fprintln(f, words...)
	return rand.New(rand.NewPCG(f.Sum64(), 7))
}

func New(id string) *Game { return &Game{ID: id, F: map[string]string{}} }

func (r *Run) say(s string, a ...any) {
	if len(a) > 0 {
		s = fmt.Sprintf(s, a...)
	}
	r.out = append(r.out, s)
}
func (r *Run) is(k string) bool      { return r.g.F[k] != "" }
func (r *Run) set(k, v string)       { r.g.F[k] = v }
func (r *Run) num(k string) int      { n, _ := strconv.Atoi(r.g.F[k]); return n }
func (r *Run) at() string            { return r.g.F["at"] }
func (r *Run) has(thing string) bool { return r.g.F["in:"+thing] == "you" }

func (r *Run) score(what string, n int) bool {
	if r.is("score:" + what) {
		return false
	}
	r.set("score:"+what, strconv.Itoa(n))
	return true
}

func (g *Game) Score() (n int) {
	for k, v := range g.F {
		if strings.HasPrefix(k, "score:") {
			x, _ := strconv.Atoi(v)
			n += x
		}
	}
	return min(n, top)
}

func (g *Game) Reels() (n int) {
	for _, k := range reels {
		if g.F["reel:"+k] != "" {
			n++
		}
	}
	return n
}

func (r *Run) night() bool { h := r.Now.Hour(); return h < 6 || h >= 18 }

// Do plays one line. It says false when the game did not know what to make of it, and a model may have a try.
func (w *World) Do(g *Game, in string) (Line, bool) {
	r := &Run{World: w, g: g}
	if g.F == nil {
		g.F = map[string]string{}
	}
	in = strings.TrimSpace(in)
	if len(in) > 400 {
		in = in[:400]
	}
	before := make(map[string]string, len(g.F))
	for k, v := range g.F {
		before[k] = v
	}
	if !r.is("at") {
		r.begin()
	} else {
		low := words(in)
		if (low == "again" || low == "g") && r.is("last") {
			in = r.g.F["last"]
			low = words(in)
		}
		r.set("moves", strconv.Itoa(r.num("moves")+1))
		r.home()
		if low == "undo" {
			if g.Prev == nil {
				r.say("There is nothing to undo. You could go and stand where it happened.")
			} else {
				g.F, g.Prev = g.Prev, nil
				r.say("The town clears its throat and pretends that did not happen.")
				r.look(false)
			}
		} else {
			r.parse(low, in)
			if len(r.out) == 0 {
				r.shrug(low)
			}
			if !r.mute {
				r.set("last", in)
				g.Prev = before
			}
		}
	}
	l := Line{ID: core.NewID(), At: w.Now.UTC(), In: in, Out: r.out, Own: r.own, Cue: r.cue, Exit: r.exits()}
	if r.mute {
		g.F = before
		return l, false
	}
	g.Keep(l)
	return l, true
}

func (g *Game) Keep(l Line) {
	g.Log = append(g.Log, l)
	if len(g.Log) > 80 {
		g.Log = slices.Clone(g.Log[len(g.Log)-80:])
	}
}

func (r *Run) begin() {
	r.set("at", "platform")
	for k, v := range where {
		r.set("in:"+k, v)
	}
	r.say("The last train of the night lets you out, thinks about it, and leaves.")
	r.say("You are fairly sure this town was not on the map. You are also fairly sure you have been here before: the poster by the clock is from something you own, and so is the next one.")
	r.look(true)
	r.say("(Type what you want to do. *LOOK*, *GO WEST* and *TAKE PENNY* are the old way of speaking here and still the best. *HELP* helps.)")
}

// home notices what happened outside the game: somebody's unfinished film was finished on the sofa.
func (r *Run) home() {
	for k, v := range r.g.F {
		id, ok := strings.CutPrefix(k, "waits:")
		if !ok || v != "yes" {
			continue
		}
		for _, x := range r.Things {
			if x.Work == id && x.Done {
				r.set(k, "went")
				r.set("reward", "1")
				r.say("(Somewhere behind you a chair scrapes. Whoever was waiting in minute %s of %s has seen how it ends, because you have. There is something for you at the *lost property* office.)", r.g.F["minute:"+id], q(x.Name))
				r.score("finished", 10)
			}
		}
	}
}

func q(s string) string { return "“" + s + "”" }

var articles = map[string]bool{"the": true, "a": true, "an": true, "my": true, "some": true, "please": true}

// words is a line as the game reads it.
func words(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(c rune) rune {
		if strings.ContainsRune(".,!?;:\"“”‘*()", c) {
			return ' '
		}
		return c
	}, strings.ReplaceAll(s, "’", "'"))
	return strings.Join(strings.Fields(s), " ")
}

func bare(s string) string {
	ws := strings.Fields(s)
	for len(ws) > 1 && articles[ws[0]] {
		ws = ws[1:]
	}
	return strings.Join(ws, " ")
}

// named says whether somebody means this title.
func named(title, said string) bool {
	a, b := bare(words(title)), bare(words(said))
	if b == "" {
		return false
	}
	if a == b {
		return true
	}
	return len(b) >= 4 && strings.Contains(" "+a+" ", " "+b+" ") || len(a) >= 4 && strings.Contains(" "+b+" ", " "+a+" ")
}

func (r *Run) thing(said string) *core.Thing {
	for i := range r.Things {
		if bare(words(r.Things[i].Name)) == bare(words(said)) {
			return &r.Things[i]
		}
	}
	for i := range r.Things {
		if named(r.Things[i].Name, said) {
			return &r.Things[i]
		}
	}
	return nil
}

func (r *Run) key(k string) *core.Thing {
	for i := range r.Things {
		if r.Things[i].Key == k && k != "" {
			return &r.Things[i]
		}
	}
	return nil
}

// some picks titles that suit, the same ones for as long as the game lasts.
func (r *Run) some(what string, n int, ok func(core.Thing) bool) (out []core.Thing) {
	if had := r.g.F["pick:"+what]; had != "" {
		for _, k := range strings.Split(had, "\n") {
			if x := r.key(k); x != nil {
				out = append(out, *x)
			}
		}
		if len(out) == n || len(out) > 1 && r.key(strings.Split(had, "\n")[0]) != nil {
			return out // the first is the answer; the others may have left town
		}
		out = nil
	}
	var from []core.Thing
	for _, x := range r.Things {
		if x.Key != "" && !x.Heavy && ok(x) {
			from = append(from, x)
		}
	}
	d := seed(r.g.ID, what, len(from))
	d.Shuffle(len(from), func(i, j int) { from[i], from[j] = from[j], from[i] })
	seen, ks := map[string]bool{}, []string{}
	for _, x := range from {
		if k := words(x.Name); !seen[k] && len(out) < n {
			seen[k] = true
			out = append(out, x)
			ks = append(ks, x.Key)
		}
	}
	r.set("pick:"+what, strings.Join(ks, "\n"))
	return out
}

func mixed(xs []core.Thing, by ...any) []core.Thing {
	out := slices.Clone(xs)
	seed(by...).Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func titles(xs []core.Thing) string {
	var out []string
	for _, x := range xs {
		out = append(out, "*"+x.Name+"*")
	}
	return and(out)
}

func and(xs []string) string {
	switch len(xs) {
	case 0:
		return "nothing"
	case 1:
		return xs[0]
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " and " + xs[len(xs)-1]
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func (r *Run) reel(k string) {
	if r.is("reel:" + k) {
		return
	}
	r.set("reel:"+k, "yes")
	r.score("reel "+k, 30)
	n := r.g.Reels()
	r.say("*You have a reel of film.* On the tin, in pencil: %s", q(tins[k]))
	switch {
	case n == 1:
		r.say("It is thirty seconds long at most, and it is not from anything you own. Somebody made this here. If there is a use for it, it will be somewhere very bright, or somewhere that used to be.")
	case n == len(reels):
		r.say("That is all seven. Out past the harbour the *lighthouse* is standing in the dark, the way people stand when they are waiting to be asked.")
	default:
		r.say("That makes %d of seven.", n)
	}
}
