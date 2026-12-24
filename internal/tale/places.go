package tale

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

var reels = []string{"marquee", "record", "page", "lost", "hotel", "train", "tide"}

var tins = map[string]string{
	"marquee": "Opening. Keep the lights down a little longer than is comfortable.",
	"record":  "The part with the song. You will know.",
	"page":    "Somebody reading by a window. Nothing happens. Do not cut.",
	"lost":    "The one who waited.",
	"hotel":   "A door, from the inside.",
	"train":   "Leaving. (There is always one.)",
	"tide":    "What was under the water. Take out if too much. Put it back.",
}

// where things lie at the start.
var where = map[string]string{"penny": "platform", "pencil": "post", "shell": "beach", "umbrella": "shelter", "key": "stacks", "programme": "foyer"}

type place struct {
	name  string
	exits map[string]string
	see   map[string]string // what can be looked at
}

var compass = []string{"north", "south", "east", "west", "northeast", "northwest", "southeast", "southwest", "up", "down", "in", "out"}

var short = map[string]string{"n": "north", "s": "south", "e": "east", "w": "west", "ne": "northeast", "nw": "northwest", "se": "southeast", "sw": "southwest", "u": "up", "d": "down", "upstairs": "up", "downstairs": "down", "inside": "in", "outside": "out", "leave": "out", "exit": "out"}

var places = map[string]place{
	"platform": {"The platform", map[string]string{"west": "square", "north": "lost", "south": "passage"}, map[string]string{
		"clock":         "It is right. It has the manner of a clock that has been wrong and did not enjoy it.",
		"rails":         "Two of them, going away together until they meet, which they never do. You could look at that for a while.",
		"stationmaster": "A person built entirely out of a waistcoat. They are looking at their watch as if it owed them money.",
	}},
	"lost": {"The lost property office", map[string]string{"south": "platform", "out": "platform"}, map[string]string{
		"clerk":   "The clerk has a cardigan with a label sewn in it. The label says CLERK, in case.",
		"shelves": "Umbrellas, one glove many times, a trombone, a wedding cake in good condition.",
	}},
	"passage": {"A narrow passage", map[string]string{"north": "platform", "west": "post", "south": "steps", "in": "shut"}, map[string]string{
		"weeds": "They have come up between the steps without asking anyone. One of them is flowering.",
		"shop":  "Shut. Properly shut, with brown paper over the windows. Over the door you can just make out where the letters used to be.",
		"paper": "Brown, and old, and held on with tape that has gone the colour of tea.",
	}},
	"shut":  {"The shop that was shut", map[string]string{"out": "passage"}, map[string]string{"counter": "Bare wood, worn into a dip where people leaned.", "dust": "There is less of it than you would think.", "ledger": ""}},
	"steps": {"Some steps", map[string]string{"north": "passage", "south": "promenade"}, map[string]string{"view": "You can see the whole harbour from here. It is a much better view than the one people come for. Nobody has put up a sign, and you decide not to either.", "harbour": "Boats, lights, the lights again underneath."}},
	"post": {"The post office", map[string]string{"east": "passage", "out": "passage"}, map[string]string{
		"pigeonholes": "One for every person who lives here, and one that says WHOEVER IS NEXT.",
		"stamps":      "The ones on sale this week have the pier on them. They are slightly too long.",
		"board":       "",
	}},
	"square": {"The square", map[string]string{"north": "foyer", "east": "platform", "west": "street", "south": "promenade", "northeast": "books", "northwest": "records", "up": "hill"}, map[string]string{
		"tower": "", "clock": "", "lamps": "They come on by themselves, one a little after the others.", "poster": "",
	}},
	"hill": {"The hill", map[string]string{"down": "square"}, map[string]string{"trees": "", "moon": "", "bench": "Somebody has carved into it SIT DOWN. You feel it is meant kindly."}},
	"foyer": {"The foyer of the cinema", map[string]string{"south": "square", "out": "square", "north": "house", "up": "flat"}, map[string]string{
		"marquee": "", "dial": "A brass dial by the box office, with minutes round the rim. A card says HOW LONG HAVE YOU GOT? You could *turn the dial* to any number.",
		"halloran": "Mrs Halloran has sold tickets here since before there was a door. She has seen the first ten minutes of everything.", "carpet": "The pattern was chosen to hide popcorn. It has become mostly popcorn.",
	}},
	"house": {"The auditorium", map[string]string{"south": "foyer", "out": "foyer", "up": "booth"}, map[string]string{"screen": "White, enormous, and paying attention.", "seats": "All of them are good. One of them is warm.", "curtain": "Red. It would like to be closed and opened again. It doesn't get out much."}},
	"booth": {"The projection booth", map[string]string{"down": "house"}, map[string]string{
		"projector": "It has been oiled quite recently. Where the lamp should be, there is only a shape in the dust.", "note": "", "moth": "It keeps flying into the little window. It tries again. It has learned nothing.",
	}},
	"flat": {"Your flat", map[string]string{"down": "foyer"}, map[string]string{"window": "", "wall": "", "chair": "It has the shape of you in it already."}},
	"records": {"The record shop", map[string]string{"southeast": "square", "out": "square"}, map[string]string{
		"gus": "Gus has the posture of somebody who has carried a great many boxes of records to a great many flats, always on the top floor.", "crates": "", "player": "The arm goes across the record like somebody walking home.",
	}},
	"books":  {"The bookshop", map[string]string{"southwest": "square", "out": "square", "down": "stacks"}, map[string]string{"shelves": "", "ladder": "It is on wheels, and everyone who has ever been left alone with it knows that.", "bookseller": "The bookseller is reading and holds up one finger. You are going to be here a while."}},
	"stacks": {"The stacks", map[string]string{"up": "books", "north": "stacks", "south": "stacks", "east": "stacks", "west": "stacks"}, map[string]string{"shelves": "Endings, alphabetically. You keep your eyes on the floor.", "subplots": "All alike."}},
	"street": {"The street", map[string]string{"east": "square", "north": "lobby", "west": "back"}, map[string]string{"windows": "", "window": "", "lamp": "There is one lamp for each year. They have not all been dusted."}},
	"back":   {"The old end of the street", map[string]string{"east": "street"}, map[string]string{"windows": "", "window": "", "wall": "The street stops here, because this is as far back as anyone wrote down. On the other side of the wall you can hear a television."}},
	"lobby": {"The hotel lobby", map[string]string{"south": "street", "out": "street", "up": "corridor", "east": "bar"}, map[string]string{
		"television": "", "porter": "The night porter is eating a sandwich in small, private bites.", "bell": "You are not supposed to ring it twice.", "register": "",
	}},
	"bar":        {"The hotel bar", map[string]string{"west": "lobby", "out": "lobby"}, map[string]string{}},
	"corridor":   {"The corridor", map[string]string{"down": "lobby"}, map[string]string{"doors": "", "carpet": "It goes further than the building does."}},
	"promenade":  {"The promenade", map[string]string{"north": "square", "east": "pier", "west": "laundrette", "south": "beach", "down": "beach", "southeast": "boathouse", "in": "shelter", "up": "steps"}, map[string]string{"sea": "", "wall": "", "mark": "", "tide": "", "bench": "It faces slightly the wrong way, and because of that you can see the whole town.", "lighthouse": ""}},
	"boathouse":  {"The boathouse", map[string]string{"northwest": "promenade", "out": "promenade"}, map[string]string{}},
	"shelter":    {"A shelter", map[string]string{"out": "promenade"}, map[string]string{"rain": "It is not raining. The shelter does not mind. It is patient.", "bench": "Dry. It has heard some things.", "woman": "She has a flask, and a coat for a much worse evening than this.", "errands": ""}},
	"laundrette": {"The municipal laundrette", map[string]string{"east": "promenade", "out": "promenade"}, map[string]string{"sign": "DO NOT MIX COLOURS. It has been enamelled. Somebody felt strongly.", "machines": "Two, side by side, both warm. Through the round windows something is going around that might be a detective."}},
	"pier":       {"The pier", map[string]string{"west": "promenade", "east": "end"}, map[string]string{"planks": "", "letters": "", "sea": ""}},
	"end":        {"The end of the pier", map[string]string{"west": "pier"}, map[string]string{"machine": "A glass box with half a man in it. He wears a turban he is not sure about. A slot wants a *penny*, and a card says ASK.", "sea": "", "lighthouse": ""}},
	"beach":      {"The beach", map[string]string{"north": "promenade", "up": "promenade", "south": "causeway", "down": "under"}, map[string]string{"pools": "", "sea": "", "pilings": "The feet of the pier. You can see where it has been longer."}},
	"causeway":   {"The causeway", map[string]string{"north": "beach", "south": "lighthouse"}, map[string]string{"sea": "On both sides, being polite about it."}},
	"lighthouse": {"The foot of the lighthouse", map[string]string{"north": "causeway", "out": "causeway", "up": "lamp"}, map[string]string{"door": "Not locked. Lighthouses are for everybody.", "stairs": "There are as many as there are, and then one more."}},
	"lamp":       {"The lamp room", map[string]string{"down": "lighthouse"}, map[string]string{"lamp": "", "glass": "You can see the whole town. Every window that is lit was somebody's evening, and most of them were yours.", "note": "", "projector": ""}},
	"under":      {"Under the water line", map[string]string{"up": "beach", "north": "beach"}, map[string]string{"man": "", "crate": "", "list": "", "things": ""}},
}

// low says whether the tide is out. In the game it turns by itself, so nobody's drive decides whether they may play.
func (r *Run) low() bool {
	var out, since int // which way it last stood, and when that was
	fmt.Sscanf(r.g.F["tide"], "%d %d", &out, &since)
	return (out+max(0, r.num("moves")-since)/12)%2 == 1
}

func (r *Run) exits() (out []string) {
	if strings.HasPrefix(r.at(), "room:") {
		for _, d := range r.doors(strings.TrimPrefix(r.at(), "room:")) {
			out = append(out, "through "+d.to.Name)
		}
		return append(out, "out")
	}
	ex := r.ways()
	for _, d := range compass {
		if ex[d] != "" {
			out = append(out, d)
		}
	}
	return out
}

// ways are the exits here, with whatever somebody has added to the world.
func (r *Run) ways() map[string]string {
	out := map[string]string{}
	for d, to := range places[r.at()].exits {
		out[d] = to
	}
	if v := r.here(); v != nil {
		for d, to := range v.isle.Rooms[v.room].Ways {
			out[d] = fmt.Sprintf("isle:%d:%s", v.n, to)
		}
	}
	for k, v := range r.g.F {
		if d, ok := strings.CutPrefix(k, "way:"+r.at()+":"); ok && v != "" {
			out[d] = v
		}
	}
	if len(out) == 0 && strings.HasPrefix(r.at(), "isle:") {
		out["out"] = "boathouse"
	}
	if len(out) == 0 {
		out["out"] = "square"
	}
	return out
}

func (r *Run) name() string {
	at := r.at()
	if k, ok := strings.CutPrefix(at, "room:"); ok {
		if x := r.key(k); x != nil {
			return "Room " + r.number(x) + ", " + x.Name
		}
		return "An empty room"
	}
	if strings.HasPrefix(at, "new:") {
		return r.g.F["name:"+at]
	}
	if v := r.here(); v != nil {
		return v.isle.Rooms[v.room].Name
	}
	if strings.HasPrefix(at, "isle:") {
		return "Open sea"
	}
	return places[at].name
}

func (r *Run) look(full bool) {
	at := r.at()
	first := !r.is("seen:" + at)
	r.set("seen:"+at, "1")
	if v := r.here(); v != nil && v.room == v.isle.Land && first {
		r.say("## " + v.isle.Name)
	}
	r.say("# " + r.name())
	switch {
	case strings.HasPrefix(at, "room:"):
		r.room(strings.TrimPrefix(at, "room:"), first || full)
	case strings.HasPrefix(at, "new:"):
		r.say(r.g.F["look:"+at])
	case strings.HasPrefix(at, "isle:"):
		if v := r.here(); v != nil {
			r.island(v)
		} else {
			r.say("The island has gone back to being sea, and you are in the boat. *Sail* home.")
		}
	default:
		r.describe(at, first || full)
	}
	r.lamps()
	var odd []string
	for _, k := range keys(r.g.F) {
		if n, ok := strings.CutPrefix(k, "see:"+at+":"); ok {
			odd = append(odd, "*"+n+"*")
		}
	}
	if len(odd) > 0 {
		r.say("Something from another night is still here: %s.", and(odd))
	}
	var here []string
	for _, k := range keys(r.g.F) {
		if t, ok := strings.CutPrefix(k, "in:"); ok && r.g.F[k] == at {
			here = append(here, "*"+t+"*")
		}
	}
	if len(here) > 0 {
		r.say("Lying here: %s.", and(here))
	}
	if c := r.Town.Cat; places[at].name != "" && catAt[c.Place] == at {
		if c.Name != "" {
			r.say("A *cat* is asleep on %s.", q(c.Name))
		} else {
			r.say("There is a *cat* here. It was here first.")
		}
	}
	var ways []string
	ex := r.ways()
	for _, d := range compass {
		if to := ex[d]; to != "" && !strings.HasPrefix(at, "room:") {
			w := "*" + d + "*"
			if r.is("seen:"+to) && to != at {
				n := places[to].name
				if v := r.here(); v != nil {
					if m := v.isle.Rooms[strings.SplitN(to, ":", 3)[len(strings.SplitN(to, ":", 3))-1]]; m != nil {
						n = m.Name
					}
				}
				if strings.HasPrefix(to, "new:") {
					n = r.g.F["name:"+to]
				}
				w += " (" + strings.ToLower(n[:1]) + n[1:] + ")"
			}
			ways = append(ways, w)
		}
	}
	if len(ways) > 0 {
		r.say("You can go %s.", and(ways))
	}
}

func keys(m map[string]string) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

var catAt = map[string]string{"cinema": "foyer", "station": "platform", "books": "books", "records": "records", "post": "post", "museum": "hill", "paper": "square", "laundrette": "laundrette", "flat": "flat", "bench": "promenade", "harbour": "beach", "fortune": "end"}

func (r *Run) describe(at string, full bool) {
	t := r.Town
	switch at {
	case "platform":
		r.say("One platform, one bench, one lamp with a halo it has not earned. The town is to the west. There is a door marked *lost property* to the north, and to the south a gap between two buildings that you would walk past if you were in a hurry.")
		if len(t.Arrivals) > 0 {
			a := t.Arrivals[0]
			if a.State == "arrived" {
				r.say("%s got in lately and is still looking for its hotel.", q(a.Name))
			} else {
				r.say("The board says %s is on its way.", q(a.Name))
			}
		}
		r.train(full)
	case "lost":
		r.say("A counter, and behind it shelves that go back further than the building does. A *clerk* looks up without looking pleased.")
		r.waiting(full)
	case "passage":
		if r.is("sign") {
			r.say("A flight of steps with weeds growing out of it. To the west is the post office. Beside it is the shop that used to be shut. Above the door, freshly painted: %s.", r.g.F["sign"])
		} else {
			r.say("A flight of steps with *weeds* growing out of it. To the west is the post office. Beside it there is a *shop* that is shut.")
		}
	case "shut":
		r.say("It smells of wood and somebody else's plans. There is a *counter*, and nothing on it but a *ledger*.")
		if !r.is("sign") {
			r.say("Nobody ever decided what this shop was for. The space over the door is empty. You could *name it*.")
		}
	case "steps":
		r.say("Halfway down. Nothing is here except the *view*.")
	case "post":
		r.say("Brass, varnish, and a wall of *pigeonholes*. Letters here can wait for a day, or for a person, or until somebody puts a certain film on.")
		if n := len(t.Post); n > 0 {
			r.say("There %s %d of them with your name near it.", isAre(n), n)
		}
	case "square":
		r.say("Lamps, wet cobbles, and the *cinema* to the north with its *marquee* not quite in order. The *bookshop* is to the northeast and the *record shop* to the northwest. Past the clock *tower* the street runs west with its windows. South, you can hear the sea.")
		if p := t.Paper; p != nil && len(p.Items) > 0 {
			r.say("There is a *newspaper* in the rack. %s, it says.", p.Items[0].Head)
		}
	case "hill":
		switch t.Trees {
		case 0:
			r.say("A round hill with no trees on it. There will be one when there are a hundred titles in town.")
		case 1:
			r.say("A round hill with one tree on it.")
		default:
			r.say("A round hill with %d *trees* on it, counted by somebody.", t.Trees)
		}
		r.say("Over all of it hangs the *moon*.")
	case "foyer":
		r.say("Red carpet, brass, and the smell of butter that was once near a cow. *Mrs Halloran* is in the box office. A *dial* is let into the wall. Stairs go up to a door that has your name on it.")
		r.marquee(full)
	case "house":
		r.say("Rows and rows of red seats, all facing the same way, like people who have agreed on something. A ladder goes up to the booth.")
		if f := t.Festival; f != nil && f.Open {
			r.say("A banner says: %s. You have it to yourself.", strings.ToUpper(f.Name))
		}
	case "booth":
		r.say("A room the size of a wardrobe, and warmer. There is a *projector*, a *note* pinned to the wall, and a *moth*.")
	case "flat":
		r.say("Small, and yours. Nobody tidies up here while you are out. Whatever you put down stays where you put it. The *window* looks out over the town.")
	case "records":
		r.say("*Crates* on every side, and *Gus* in the middle of them.")
		r.record(full)
	case "books":
		r.say("Taller than it is wide. A *ladder* on wheels, a *bookseller* reading, and stairs going down to where they keep the endings.")
		r.pageHere(full)
	case "stacks":
		if r.num("maze") == 0 {
			r.say("You are in a maze of twisty little *subplots*, all alike.")
		} else {
			r.say([]string{"You are in a little maze of twisting subplots, all different.", "You are in a twisty maze of little subplots, all by the same author.", "You are in a maze of subplots, one of which is a flashback."}[r.num("maze")%3])
		}
	case "street":
		n := len(r.Evenings)
		if n == 0 {
			r.say("Houses, one for each month, and every window dark. They light up when you spend an evening with something. The hotel is on the north side. It is always open.")
		} else {
			r.say("One house for each month, one *window* for each evening. %d of them are lit, and you were in all of those. The hotel is on the north side. It is always open.", n)
		}
	case "back":
		if n := len(r.Evenings); n > 0 {
			e := r.Evenings[0]
			r.say("The oldest window still lit is from %s. It was %s.", long(e.Day), q(e.Name))
		} else {
			r.say("Dark windows, and a *wall*.")
		}
	case "lobby":
		r.say("Palms, brass, and a *night porter* behind a desk with a *bell* on it. The stairs go up to the rooms. There is one for everything on your shelves, which makes it a very big hotel. A *guest book* lies open. To the east, through a curtain, is the *bar*.")
		r.television(full)
		r.errand(false)
	case "bar":
		r.bar()
	case "corridor":
		r.corridor(full)
	case "promenade":
		r.say("Railings, a *bench*, a *shelter*, the *sea*. The *pier* goes out to the east. To the west there is light in the laundrette, and southeast, down a slip, in the *boathouse*. Out past everything stands the *lighthouse*%s", map[bool]string{true: ", turning.", false: ", dark."}[r.is("lit")])
		if r.low() {
			r.say("The tide is out, and you can walk down onto the sand and a good deal further than usual.")
		} else {
			r.say("The tide is in. The shopfronts are all in the water upside down and look better there.")
		}
	case "boathouse":
		r.boathouse()
	case "shelter":
		r.say("Glass on three sides. A *woman* with a flask has the good end of the bench. On the wall is a list of *errands*.")
	case "laundrette":
		r.say("Two *machines*, and between them a large enamel *sign*.")
	case "pier":
		r.say("It is %d planks long, because the longest title in town is %s, and that is the law. The *letters* are painted along the side, one to a plank.", t.Pier.Planks, q(t.Pier.Title))
	case "end":
		r.say("Water on three sides. A fortune *machine* stands here as if it had been told to wait.")
	case "beach":
		if r.low() {
			r.say("Wet sand, ribbed like corduroy. There are rock *pools*, and past them a causeway runs south to the lighthouse. Where the sand drops away you can go *down*, further than the sea usually allows.")
		} else {
			r.say("There is not much of it. The tide is in, and most of the beach is somewhere else at the moment. *Wait* a while.")
		}
	case "causeway":
		r.say("Black stones in a line, wet, with the sea on both sides. It does not feel as if it is meant to be here, and it is not, for half of the time.")
	case "lighthouse":
		r.say("White, and wider than it looked. The door stands open. Stairs go up.")
	case "lamp":
		if r.is("lit") {
			r.say("The *lamp* goes round. Through the *glass* you can see the light walk over the roofs, one after another, like somebody checking that everyone is in.")
		} else {
			r.say("Glass all round, and in the middle no lamp at all but a *projector*, pointing out to sea. There is a *note* on it.")
		}
	case "under":
		r.under(full)
	}
}

func long(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return "some evening"
	}
	return t.Format("2 January 2006")
}

// clue is what can be said about something without giving away its name, or anything that happens in it.
func (r *Run) clue(x core.Thing) string {
	var s []string
	if x.Year > 0 {
		s = append(s, fmt.Sprintf("it is from %d", x.Year))
	}
	if x.Minutes > 0 && x.Kind == model.Movie {
		s = append(s, fmt.Sprintf("it lasts %d minutes", x.Minutes))
	}
	for _, m := range x.Motifs {
		s = append(s, "it has "+motif.Name(m)+" in it")
		break
	}
	n := 0
	for _, c := range x.Name {
		if c != ' ' {
			n++
		}
	}
	return and(append(s, fmt.Sprintf("there are %d letters in its name", n)))
}

func (r *Run) marquee(full bool) {
	if r.is("reel:marquee") {
		r.say("The marquee outside is in order again, apart from the letter %s, which falls off everywhere.", r.Town.Marquee)
		return
	}
	xs := r.some("marquee", 1, func(x core.Thing) bool {
		return (x.Kind == model.Movie || x.Kind == model.Show) && len(x.Name) >= 8 && len(x.Name) <= 30
	})
	if len(xs) == 0 {
		r.say("The *marquee* outside is blank. “Nobody's brought me a picture,” says Mrs Halloran. “I put the letters up anyway, some nights. Just to see them lit.” She looks in the box where they are kept, and finds something that is not a letter. “This isn't mine.”")
		r.reel("marquee")
		return
	}
	r.say("“The wind had the *marquee* again,” says Mrs Halloran. “It says %s. Tonight's picture. Don't tell me.” She thinks. “No, do tell me.”", holes(xs[0].Name, r.g.ID))
	if full {
		r.say("(You could *say* what you think it is.)")
	}
}

func holes(s, by string) string {
	d := seed(by, s)
	rs := []rune(strings.ToUpper(s))
	n := 0
	for i, c := range rs {
		if (c >= 'A' && c <= 'Z') && (strings.ContainsRune("AEIOU", c) && d.IntN(8) > 0 || d.IntN(4) == 0) {
			rs[i] = '_'
			n++
		}
	}
	if n == 0 {
		rs[0] = '_'
	}
	return string(rs)
}

func (r *Run) record(full bool) {
	if r.is("reel:record") {
		if full {
			if x := r.tune("shop"); x != nil {
				r.cue = &Cue{Kind: "song", Key: x.Key, Seed: r.Now.Format("0102"), Name: x.Name, Say: "Gus has put on " + x.Name + "."}
			}
		}
		return
	}
	xs := r.some("record", 4, func(x core.Thing) bool { return x.Kind == model.Music && r.Can(x.Key, "song") })
	if len(xs) >= 2 {
		r.cue = &Cue{Kind: "song", Key: xs[0].Key, Seed: r.g.ID, Say: fmt.Sprintf("If you would rather not hear it: %s.", r.clue(xs[0]))}
		r.say("A record is *playing*. “Lovely, isn't it,” says Gus. “I put it on, and then the phone went, and now I've lost the sleeve. It's one of these.” He is holding %s. “Who *is* it?”", titles(mixed(xs, r.g.ID, "sleeves")))
		return
	}
	xs = r.some("record2", 3, func(x core.Thing) bool { return x.Year > 0 })
	if len(xs) < 3 {
		r.say("“Nothing in yet,” says Gus. “I've been playing the run-out groove. It's not bad.” He lifts the needle to show you, and there is something under the mat that is not a record. “You have it,” he says. “It's no good to me, it's got pictures on.”")
		r.reel("record")
		return
	}
	r.say("“No records on your shelves, so I'm sorting what there is,” says Gus. He holds up %s. “Oldest at the front. Which one goes in *first*?”", titles(xs))
}

func (r *Run) tune(why string) *core.Thing {
	var xs []core.Thing
	for _, x := range r.Things {
		if x.Kind == model.Music && x.Key != "" && !x.Heavy && r.Can(x.Key, "song") {
			xs = append(xs, x)
		}
	}
	if len(xs) == 0 {
		return nil
	}
	return &xs[seed(r.g.ID, why, r.Now.Format("0102")).IntN(len(xs))]
}

func (r *Run) pageHere(full bool) {
	if r.is("reel:page") {
		return
	}
	xs := r.some("page", 4, func(x core.Thing) bool { return x.Kind == model.Book && r.Can(x.Key, "page") })
	text := ""
	if len(xs) >= 2 {
		text = r.Page(xs[0].Key, r.g.ID)
	}
	if text != "" {
		r.cue = &Cue{Kind: "page", Key: xs[0].Key, Seed: r.g.ID}
		r.say("A *page* is lying on the floor. It has come out of something. On the nearest shelf stand %s, and one of them is thinner than it was.", titles(mixed(xs, r.g.ID, "spines")))
	} else {
		xs = r.some("page2", 4, func(x core.Thing) bool { return x.Year > 0 && x.Kind != model.Music })
		if len(xs) < 2 {
			r.say("The shelves are nearly empty, and the bookseller is reading the only book. Without looking up, the bookseller hands you the bookmark, which is round, and flat, and made of tin.")
			r.reel("page")
			return
		}
		r.say("A *page* is lying on the floor. Somebody has torn it out of a catalogue: %s. On the nearest shelf stand %s.", r.clue(xs[0]), titles(mixed(xs, r.g.ID, "spines")))
	}
	if full {
		r.say("(You could *put the page in* one of them.)")
	}
}

type waiter struct {
	x    core.Thing
	n    int
	look string
}

var sitters = []string{
	"a man in a very good coat, holding the hand of nobody, because she had just let go",
	"a girl with one shoe on",
	"two detectives who have stopped speaking to each other",
	"a horse, who seems to be handling it best",
	"somebody halfway through a sentence",
	"a woman with a glass raised, and her arm is getting tired",
	"a small orchestra",
	"a boy who has been about to say something this whole time",
}

func (r *Run) sitting() (out []waiter) {
	for _, x := range r.Things {
		if x.Stopped > 0 && !x.Heavy && x.Work != "" && !strings.HasPrefix(r.g.F["waits:"+x.Work], "w") {
			out = append(out, waiter{x, x.Stopped, sitters[seed(x.Name).IntN(len(sitters))]})
			if len(out) == 4 {
				break
			}
		}
	}
	return out
}

func (r *Run) waiting(full bool) {
	if r.g.F["reward"] == "1" {
		r.set("reward", "2")
		r.say("One of the chairs is empty. On it is a card. “We got to the end,” it says. “I won't tell you how I felt about it. Thank you for coming back.”")
		r.reel("lost")
		r.score("thanks", 10)
	}
	xs := r.sitting()
	if len(xs) == 0 {
		if !r.is("reel:lost") {
			r.say("The row of chairs along the wall is empty. “Everybody's been fetched,” says the clerk. “You finish things. We don't get many like you. What have *you* lost, then?” (You could *say* what.)")
		}
		return
	}
	r.say("On chairs along the wall sit the ones you left in the middle of something:")
	for _, w := range xs {
		r.set("waits:"+w.x.Work, "yes")
		r.set("minute:"+w.x.Work, fmt.Sprint(w.n))
		r.say("• from *%s*, minute %d: %s.", w.x.Name, w.n, w.look)
	}
	if full {
		r.say("“They don't know what happens next,” says the clerk. “Neither do you, so don't start. You can go home and finish it, and they'll be off by the time you're back. Or give one a *ticket*, and let it go. No shame in it. We'd just like the chair.”")
	}
}

func (r *Run) television(full bool) {
	if r.is("reel:hotel") {
		return
	}
	can := func(x core.Thing) bool { return x.Kind == model.Movie && r.Can(x.Key, "clip") }
	xs := r.some("hotel", 4, func(x core.Thing) bool { return x.Done && can(x) })
	how := "clip"
	if len(xs) < 2 {
		how = ""
		xs = r.some("hotel2", 4, func(x core.Thing) bool { return x.Kind == model.Movie || x.Kind == model.Show })
	}
	if len(xs) < 2 {
		r.say("In the corner a *television* is showing the lobby. “It's quiet,” says the porter. “Not many in.” On the television a door opens at the back, and nobody comes out, and puts something down on the desk. You look round. It is on the desk.")
		r.reel("hotel")
		return
	}
	if how != "" {
		r.cue = &Cue{Kind: "clip", Key: xs[0].Key, Seed: r.g.ID, Say: "In case the picture is no help: " + r.clue(xs[0]) + "."}
		r.say("In the corner a *television* is on with nobody watching. “That's from one of the rooms,” says the porter. “They rang down for a towel and I didn't catch which. If you happen to know it, *knock* there, would you?”")
	} else {
		r.say("In the corner a *television* has stopped on a caption: %s. “That's from one of the rooms,” says the porter. “They rang down for a towel and I didn't catch which. If you happen to know it, *knock* there, would you?”", r.clue(xs[0]))
	}
	r.set("tv", xs[0].Key)
}

func (r *Run) train(full bool) {
	if r.is("reel:train") {
		return
	}
	xs := r.some("train", 4, func(x core.Thing) bool { return x.Kind == model.Movie && x.Minutes > 20 })
	if len(xs) < 2 {
		r.say("The *stationmaster* is looking down the line with a hand up against the lamp. “Nothing due,” they say, “and I've never known it be late.” They seem to like you for coming anyway. “Somebody left this on the seat, in case it's yours.”")
		r.reel("train")
		return
	}
	twice := 0
	for _, x := range xs {
		if x.Minutes == xs[0].Minutes {
			twice++
		}
	}
	r.say("The *stationmaster* is in difficulties. “I have a passenger with exactly %d minutes, and four trains, and the times have come off the board.” The trains are %s. “Which one is it? They'd know at the *cinema*.”", xs[0].Minutes, titles(mixed(xs, r.g.ID, "trains")))
	if full && twice == 1 {
		r.say("(You could *say* one. Or go and find out.)")
	}
}

func (r *Run) returning() string {
	if k := r.g.F["crate"]; k != "" {
		return k
	}
	var gone []string
	for _, x := range r.Things {
		if x.Gone != nil && !x.Heavy {
			gone = append(gone, x.Name)
		}
	}
	n := "a film you are sure you never asked for"
	if len(gone) > 0 {
		n = gone[seed(r.g.ID, "crate").IntN(len(gone))]
	} else if xs := r.some("crate", 1, func(x core.Thing) bool { return x.Kind == model.Movie }); len(xs) > 0 {
		n = xs[0].Name
	}
	r.set("crate", n)
	return n
}

func (r *Run) under(full bool) {
	r.say("The sea floor, more or less. It is quieter than it ought to be. The things that were let go live down here, and they are doing all right.")
	var gone []core.Thing
	for _, x := range r.Things {
		if x.Gone != nil && !x.Heavy {
			gone = append(gone, x)
		}
	}
	if len(gone) > 0 {
		r.say("You recognise %s.", titles(gone[:min(5, len(gone))]))
	} else {
		r.say("Nobody you know. You have let nothing go yet, or nothing you ever put on.")
	}
	if !r.is("reel:tide") {
		r.say("A *man* is standing here with a *crate*. On it is written %s. “You wanted this,” he says.", q(r.returning()))
	}
}
