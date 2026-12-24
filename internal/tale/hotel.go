package tale

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

// The hotel has a room for everything on the shelves. Doors between rooms are real connections: the same maker, the
// same face, the same small thing in both. Somebody could spend a long time in here.

type door struct {
	to  *core.Thing
	why string
}

func (r *Run) number(x *core.Thing) string {
	return fmt.Sprint(100*(1+seed(x.Kind, "floor").IntN(3)+map[string]int{model.Movie: 1, model.Show: 4, model.Music: 7, model.Book: 10}[x.Kind]) + seed(x.Name, x.Year).IntN(98) + 1)
}

// doors never depend on whose hotel it is, only on what is in it.
func (r *Run) doors(key string) (out []door) {
	x := r.key(key)
	if x == nil {
		return nil
	}
	type cand struct {
		d door
		n int
	}
	var cs []cand
	for i := range r.Things {
		y := &r.Things[i]
		if y.Key == "" || y.Key == key || y.Heavy || x.Heavy {
			continue
		}
		if why, n := link(x, y); n > 0 {
			cs = append(cs, cand{door{y, why}, n*1000 + seed(min(x.Key, y.Key), max(x.Key, y.Key)).IntN(999)})
		}
	}
	slices.SortFunc(cs, func(a, b cand) int { return b.n - a.n })
	kinds := map[string]int{} // four doors, not all for one reason
	for _, c := range cs {
		if k := c.d.why; kinds[k] < 2 && len(out) < 4 {
			kinds[k]++
			out = append(out, c.d)
		}
	}
	return out
}

func link(a, b *core.Thing) (string, int) {
	for _, t := range a.Ties {
		k, v, _ := strings.Cut(t, ":")
		if !slices.Contains(b.Ties, t) {
			continue
		}
		switch k {
		case "by":
			return "with a brass plate: " + v, 5
		case "set":
			return "that was never really a wall: " + v, 5
		case "with":
			return "with a star on it: " + v, 4
		}
	}
	for _, m := range a.Motifs {
		if slices.Contains(b.Motifs, m) {
			return marks(m), 3
		}
	}
	if a.Year > 0 && a.Year == b.Year {
		return fmt.Sprintf("with %d scratched into it", a.Year), 1
	}
	return "", 0
}

func marks(m string) string { return "with a drawing of " + motif.Name(m) + " on it" }

var furniture = map[string][2]string{ // what a motif leaves in a room, and what it is like up close
	"sea": {"a bath that is slightly tidal", "You put a hand in. It tastes of salt, and something brushes past it, on its way to work."}, "boats": {"a rowing boat, made up as a bed", "It rocks when you sit on it. The oars are under the pillow."}, "lighthouse": {"a lamp that turns", "Every eleven seconds it finds you. You start to wait for it."},
	"island": {"a rug with sand under it", "You lift a corner. There are footprints, going one way."}, "trains": {"a window with a landscape going past", "The hotel is not moving. You check. A cow looks at you as it goes by."}, "road": {"a map folded wrong", "Somebody has tried to fold it back at least nine times and then drawn a small angry face."}, "snow": {"a snowdrift in the wardrobe", "It is a very ordinary wardrobe. You decide not to."},
	"rain": {"an umbrella, open, indoors", "It is raining under it."}, "mountain": {"a very steep armchair", "Halfway up there is a small hut and somebody has signed the book."}, "desert": {"an hourglass the size of a person", "It has been turned over recently. You didn't see by whom."}, "forest": {"wallpaper with trees on it, and wind in them", "Something behind the third tree moves out of the pattern and back in."},
	"garden": {"a radiator with tomatoes on it", "Nearly ripe. A label says NOT YET."}, "farm": {"a hen, who has a reservation", "She shows you the paperwork."}, "space": {"a ceiling that is farther away than it should be", "You drop a coin. It goes up for a while."}, "moon": {"a round lamp with a dark side", "You walk round it. It turns with you, so you never see."},
	"robot": {"a trouser press with opinions", "“You're not going out in those,” it says."}, "time": {"two identical beds, one of which is yesterday's", "It has you in it. You leave quietly."}, "heist": {"a safe, already open", "There is a thank-you note in it."}, "detective": {"a hat stand with one wet coat", "In the pocket is a list of everyone in the building. You are at the bottom, with a question mark."},
	"spy": {"a painting whose eyes are politely closed", "“Sorry,” says the painting. “I was told nobody was in.”"}, "letters": {"a drawer full of unposted letters", "All of them begin well."}, "map": {"a globe with this hotel on it", "You find the room. There is a very small light on."}, "treasure": {"a loose floorboard", "Under it there is another floorboard, much older, and also loose."}, "pirate": {"a parrot under a cloth", "“I said nothing,” says the cloth."},
	"dog": {"a dog, who has been told you were coming", "It has been a very good dog about it, and now it can stop."}, "cat": {"a cat-shaped dent in the duvet", "Warm."}, "horse": {"a horse, in the bathroom, with the door open", "It gives you the look of somebody who has booked until eleven."}, "bird": {"a window box with a great deal going on in it", "It appears to be a meeting."}, "bee": {"a wall that hums", "In a key you know."}, "wolf": {"a coat on the bed that is breathing", "You close the wardrobe on your way out, as a courtesy."},
	"dragon": {"a fireplace that is looking at you", "It breathes in. The curtains lean over."}, "witch": {"a kettle that has had a thought", "“Leave,” it says, “at once, or have a biscuit.”"}, "ghost": {"a chair that has just been sat in", "It says “no, no, you have it.”"}, "circus": {"a trapeze where the light should be", "Somebody has left their glasses on it."}, "hotel": {"a smaller hotel, on the dressing table", "There is a light on in one of the rooms. You decide not to look closer, and then you wave, and then the ceiling creaks."},
	"kitchen": {"a pan of something that wants stirring", "You stir it. You are now part of this."}, "radio": {"a radio, talking low", "It is the shipping forecast for a sea you do not know. Rising slowly. Good."}, "piano": {"a piano with one key down", "You lift it. Somewhere downstairs a note stops that you had not noticed."}, "band": {"an amplifier, still warm", "Somebody has taped a set list to it. The last song is called LEAVE BEFORE THEY ASK."},
	"dance": {"footprints painted on the floor", "You try. It is a waltz, and the other person is late."}, "theatre": {"curtains with nothing behind them but applause", "You bow. It would be rude."}, "film": {"a chair with DIRECTOR on it", "Nobody has ever sat in it for long."}, "paint": {"a portrait that is still wet", "It is of the room, and there is somebody standing where you are."}, "book": {"a wall that is entirely books", "One of them is a door. All of them are, says the wall."},
	"chess": {"a chess game somebody left", "It is your move. It has been for some time."}, "football": {"a scarf nailed to the wall", "Nil, it says on it. Just nil."}, "bicycle": {"a bicycle leaning on nothing", "It would rather you didn't ask."}, "plane": {"a paper plane on the lamp", "You unfold it. Air mail."}, "balloon": {"a balloon against the ceiling, with a very long string", "You hold it for a moment. It is stronger than it looks."}, "clock": {"nineteen clocks, agreeing", "You clear your throat and they all look at you."},
	"key": {"a keyhole with no door", "On the other side of the wall somebody is also bending down."}, "twins": {"a mirror, slightly early", "It nods first."}, "school": {"a blackboard with your name on it", "You have to write it a hundred times. Somebody has done ninety-one."}, "summer": {"a window that is open onto July", "Someone down there is calling somebody else in for supper."}, "christmas": {"a tree, lit, whatever month it is", "There is a parcel with no name on it. It ticks, in a friendly way."},
	"smalltown": {"a net curtain that moves when you do", "On the other side of it, somebody writes something down."}, "home": {"a doormat with your old address on it", "You wipe your feet."}, "night": {"a neon sign outside that says OT", "The H went first. The EL went looking for it."}, "museum": {"a rope around the bed", "PLEASE DO NOT LIE ON THE EXHIBIT."}, "food": {"a loaf of bread, still warm, on the pillow", "House policy."}, "river": {"a carpet that is flowing", "Slowly. You could cross at the chair."}, "king": {"a throne, with a cushion added later", "The cushion was the sensible one."},
	"knight": {"a suit of armour with slippers on", "It is off duty."}, "samurai": {"a sword, holding up a shelf", "It seems content."}, "cowboy": {"swing doors on the wardrobe", "The clothes stop talking when you come in."}, "dinosaur": {"a very large egg in the sink", "It taps. You tap back. That was perhaps a mistake."}, "toy": {"a tin soldier who has been promoted", "Major, now. He doesn't like to go on about it."}, "mail": {"a letter addressed to whoever reads it", "“Thank you,” it says. “I felt silly writing it.”"}, "telephone": {"a telephone, off the hook", "“…and that's when I noticed you listening,” it says."},
	"volcano": {"a kettle under a mountain of its own making", "It has been nearly ready for two thousand years."}, "shark": {"a bath with a fin in it", "It is only a fin. That's what is so worrying."}, "whale": {"a very low sound", "You feel it in the bed. It is asking after somebody."}, "lake": {"a mirror lying on the floor with ducks on it", "They have seen you. They want bread. See the pillow in another room."}, "fog": {"no far wall that you can see", "You hear a buoy, and somebody apologising to it."},
}

var plain = map[string][]string{
	model.Movie: {"A single bed, a single chair, and a beam of light from nowhere with dust going through it.", "The room is wider than it is tall. There are black bars along the top and the bottom.", "It is exactly the length of a film, this room. By the time you have crossed it something has changed."},
	model.Show:  {"Whoever lives here has been here for a while. There is a kettle, and a nail in the wall for the coat.", "The room is like the last one, only everybody has slightly different hair.", "A sofa everyone sits on the same side of. It ends just as it was getting going."},
	model.Music: {"No furniture. It turns out there is no need for any.", "The walls are padded, and the padding remembers.", "A bed, a window, and a stool with a circle worn into the floor around it."},
	model.Book:  {"A lamp and an armchair, and a silence with a person in it.", "The wallpaper is text. You catch yourself reading the skirting board.", "One corner of the room is folded down."},
}

var trinkets = []string{"a matchbook", "a button", "a key ring with no key", "a pressed flower", "a teaspoon", "a ticket stub", "a postcard with nothing on it", "a small brass bell", "a chess pawn", "a left glove", "a bookmark", "a sugar lump in paper", "a tuning peg", "a marble", "a luggage label"}

func (r *Run) room(key string, full bool) {
	x := r.key(key)
	if x == nil {
		r.say("The room has been cleared. There is a paler square on the wall where something used to hang.")
		return
	}
	n := r.num("rooms")
	if !r.is("visited:" + x.Key) {
		r.set("visited:"+x.Key, "1")
		n++
		r.set("rooms", fmt.Sprint(n))
	}
	d := seed(x.Name, x.Year)
	p := plain[x.Kind]
	r.say(p[d.IntN(len(p))])
	var bits []string
	for _, m := range x.Motifs {
		if f, ok := furniture[m]; ok && len(bits) < 2 {
			bits = append(bits, "*"+f[0]+"*")
		}
	}
	if len(bits) > 0 {
		r.say("There is %s.", and(bits))
	}
	switch {
	case x.Stopped > 0:
		r.say("The light goes as far as minute %d. After that the room carries on in the dark, and you don't.", x.Stopped)
	case x.Kind == model.Music && r.Can(x.Key, "song"):
		r.cue = &Cue{Kind: "song", Key: x.Key, Name: x.Name, Seed: r.Now.Format("0102"), Say: x.Name + " is playing."}
	case x.Kind == model.Book && r.Can(x.Key, "page"):
		r.cue = &Cue{Kind: "page", Key: x.Key, Name: x.Name, Seed: r.Now.Format("0102")}
		r.say("A *page* is lying where somebody was standing.")
	case x.Kind == model.Book && r.Can(x.Key, "song"):
		r.cue = &Cue{Kind: "song", Key: x.Key, Name: x.Name, Seed: r.Now.Format("0102"), Say: "Somebody is reading aloud."}
		r.say("Somebody is *reading aloud*, on the other side of a curtain.")
	case x.Done && r.Can(x.Key, "clip"):
		r.cue = &Cue{Kind: "clip", Key: x.Key, Name: x.Name, Seed: r.Now.Format("0102")}
		r.say("On the wall a bit of it is still going round.")
	}
	if x.Done && !x.Heavy && r.Line != nil {
		if s := r.Line(x.Key, r.Now.Format("0102")); s != "" {
			r.say("Through the wall, in a voice you know, somebody says: “%s”", s)
		}
	}
	if n := len(r.pencilled(x)); n > 0 {
		r.say("Inside the door is some *pencil writing*, in your hand. %s", map[bool]string{true: "One evening.", false: fmt.Sprintf("%d evenings.", n)}[n == 1])
	}
	if !r.is("in:" + r.trinket(x)) {
		r.set("in:"+r.trinket(x), r.at())
	}
	ds := r.doors(key)
	if len(ds) == 0 {
		r.say("The only door is the one you came in by. *Out* is the corridor.")
	}
	for _, x := range ds {
		r.say("• a door %s. It goes *through* to *%s*.", x.why, x.to.Name)
	}
	if len(ds) > 0 {
		r.say("*Out* is the corridor.")
	}
	r.errand(true)
	switch n {
	case 10, 25, 50, 100, 250:
		if r.score(fmt.Sprint("rooms", n), 5) {
			r.say("(That is room number %d you have been in. The hotel has %d. Nobody is counting. Somebody is.)", n, r.all())
		}
	}
}

func (r *Run) all() (n int) {
	for _, x := range r.Things {
		if x.Key != "" {
			n++
		}
	}
	return n
}

func (r *Run) trinket(x *core.Thing) string {
	t := trinkets[seed(x.Name, "trinket").IntN(len(trinkets))]
	return strings.TrimPrefix(t, "a ") + " from " + r.number(x)
}

// corridor shows a few doors, others each day, and the ones the rest of the game is about.
func (r *Run) corridor(full bool) {
	r.say("Doors on both sides, one for everything you have. The *register* downstairs says there are %d. You can *knock* at any of them by name, whether or not you can see it from here.", r.all())
	var xs []core.Thing
	for _, k := range []string{r.g.F["tv"], r.g.F["errand:from"]} {
		if x := r.key(k); x != nil && (k != r.g.F["tv"] || !r.is("reel:hotel")) {
			xs = append(xs, *x)
		}
	}
	if !r.is("reel:hotel") {
		xs = append(xs, r.some("hotel", 4, func(x core.Thing) bool { return x.Kind == model.Movie })...)
	}
	var rest []core.Thing
	for _, x := range r.Things {
		if x.Key != "" && !x.Heavy {
			rest = append(rest, x)
		}
	}
	xs = append(xs, mixed(rest, r.g.ID, r.Now.Format("0102"))[:min(7, len(rest))]...)
	seen := map[string]bool{}
	var out []core.Thing
	for _, x := range xs {
		if !seen[x.Key] && len(out) < 7 {
			seen[x.Key] = true
			out = append(out, x)
		}
	}
	if len(out) > 0 {
		r.say("The nearest are %s.", titles(mixed(out, "corridor", r.Now.Format("0102"))))
	}
}

func (r *Run) knock(said string) {
	if said == "" {
		r.say("On what? Every door has a name on it.")
		return
	}
	x := r.thing(said)
	if x == nil {
		r.say("You go along the corridor reading names until you are sure. There is no room for that here. Not yet.")
		return
	}
	if x.Key == "" {
		r.say("The door is there, but it is only the shape of a door. %s was let go. You might find it further *down*, when the tide is out.", q(x.Name))
		return
	}
	if x.Heavy {
		r.say("There is a card on the handle. PLEASE DO NOT DISTURB. You think that is fair, and leave it.")
		return
	}
	if x.Key == r.g.F["tv"] && !r.is("reel:hotel") {
		r.say("The door opens a hand's width. A wet arm comes out and takes the towel. A dry arm comes out and gives you something round and flat. “This was under the bed,” says a voice. “It isn't ours.”")
		r.reel("hotel")
	}
	r.set("at", "room:"+x.Key)
	r.look(true)
}

func (r *Run) through(said string) {
	ds := r.doors(strings.TrimPrefix(r.at(), "room:"))
	for _, d := range ds {
		if named(d.to.Name, said) || said != "" && strings.Contains(words(d.why), said) {
			r.step(d.to.Key)
			return
		}
	}
	if len(ds) == 1 || said == "" && len(ds) > 0 {
		r.step(ds[0].to.Key)
		return
	}
	r.say("There is no such door in this room.")
}

func (r *Run) step(key string) {
	if r.is("errand:to") && !r.is("errand:done") {
		r.set("errand:steps", fmt.Sprint(r.num("errand:steps")+1))
	}
	r.set("at", "room:"+key)
	r.look(true)
}

// errand is what the night porter asks each week: carry a tray from one room to another without using the corridor.
// It can always be done, because the way was found before it was asked.
func (r *Run) errand(arrived bool) {
	y, w := r.Now.ISOWeek()
	week := fmt.Sprint(y, "-", w)
	if r.g.F["errand:week"] != week {
		var from []core.Thing
		for _, x := range r.Things {
			if x.Key != "" && !x.Heavy {
				from = append(from, x)
			}
		}
		if len(from) < 8 {
			return
		}
		d := seed(r.g.ID, "errand", week)
		for range 30 {
			a := from[d.IntN(len(from))]
			dist, last := r.far(a.Key)
			if n := dist[last]; n >= 3 && n <= 7 {
				for k, v := range map[string]string{"week": week, "from": a.Key, "to": last, "par": fmt.Sprint(n), "steps": "", "done": "", "tray": ""} {
					r.set("errand:"+k, v)
				}
				break
			}
		}
		if r.g.F["errand:week"] != week {
			return
		}
	}
	a, b := r.key(r.g.F["errand:from"]), r.key(r.g.F["errand:to"])
	if a == nil || b == nil || r.is("errand:done") {
		return
	}
	at := strings.TrimPrefix(r.at(), "room:")
	switch {
	case !arrived:
		r.say("There is a *tray* on the desk under a silver lid. “From *%s* to *%s*,” says the porter. “And not by the corridor. The manager is in the corridor. You'll have to go *through* the rooms. I've done it in %s doors.”", a.Name, b.Name, r.g.F["errand:par"])
	case at == a.Key && !r.is("errand:tray"):
		r.set("errand:tray", "1")
		r.set("errand:steps", "0")
		r.say("The *tray* is here, waiting under its lid. You pick it up. It is for *%s*, and you can only go *through* the doors between rooms.", b.Name)
	case at == b.Key && r.is("errand:tray"):
		n, par := r.num("errand:steps"), r.num("errand:par")
		r.set("errand:done", "1")
		r.set("errands", fmt.Sprint(r.num("errands")+1))
		r.score("errand", 10)
		if n <= par {
			r.say("You put down the *tray*. %d doors. The porter could not have done it faster. Under the silver lid is a slightly smaller silver lid, and under that a biscuit, which is for you.", n)
		} else {
			r.say("You put down the *tray*. It took you %d doors, and the porter says %d. But the porter didn't stop to look at anything.", n, par)
		}
		r.say("(There will be another tray next week.)")
	case r.is("errand:tray"):
		r.say("(You are carrying a tray to %s. %d doors so far.)", b.Name, r.num("errand:steps"))
	}
}

// far walks every door from one room, and says how far away each is and which is the farthest worth the trouble.
func (r *Run) far(from string) (map[string]int, string) {
	dist, at, last := map[string]int{from: 0}, []string{from}, from
	for len(at) > 0 && len(dist) < 400 {
		k := at[0]
		at = at[1:]
		for _, d := range r.doors(k) {
			if _, ok := dist[d.to.Key]; !ok {
				dist[d.to.Key] = dist[k] + 1
				at = append(at, d.to.Key)
				if n := dist[d.to.Key]; n > dist[last] && n <= 6 {
					last = d.to.Key
				}
			}
		}
	}
	return dist, last
}
