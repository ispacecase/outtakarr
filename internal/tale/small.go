package tale

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

// examine looks at one thing. Most of the jokes are in here, where people who look closely will find them.
func (r *Run) examine(obj string) {
	at, t := r.at(), r.Town
	if p := r.portable(obj, "you"); p != "" || r.portable(obj, at) != "" {
		if p == "" {
			p = r.portable(obj, at)
		}
		r.item(p)
		return
	}
	if strings.Contains(obj, "cat") && r.catHere() {
		if t.Cat.Name != "" {
			r.say("It is asleep on %s, with one paw over the title. It has no opinion about it. It is simply warm there.", q(t.Cat.Name))
		} else {
			r.say("It is awake, and would prefer you not to mention it.")
		}
		return
	}
	if strings.Contains(obj, "reel") && r.g.Reels() > 0 {
		for _, k := range reels {
			if r.is("reel:" + k) {
				r.say("• %s", tins[k])
			}
		}
		return
	}
	for _, k := range keys(r.g.F) { // something a model once put here
		if n, ok := strings.CutPrefix(k, "see:"+at+":"); ok && (n == obj || named(n, obj)) {
			r.say(r.g.F[k])
			return
		}
	}
	if r.barSee(obj) {
		return
	}
	if strings.HasPrefix(at, "room:") {
		r.inRoom(obj)
		return
	}
	if at == "lobby" && strings.Contains(obj, "book") {
		var ns []string
		if r.is("signed") {
			ns = append(ns, "yours")
			for _, o := range r.Others {
				ns = append(ns, o.Name+"'s")
			}
			r.say("Names, in different hands: %s. (*Sign* again to cross yours out.)", and(ns))
		} else {
			r.say("Whoever *signs* it can be seen about the town by the others in the house who have. It says so at the top: WHERE YOU ARE OUT OF DOORS. NOT WHICH ROOM. NOT WHAT YOU WATCH. There is a pen on a chain.")
		}
		return
	}
	if strings.Contains(obj, "bottle") {
		r.bottle(obj)
		return
	}
	if r.isleSee(obj) || (at == "boathouse" || at == "promenade" && strings.Contains(obj, "chart")) && r.boatSee(obj) {
		return
	}
	k := r.scenery(obj)
	switch {
	case at == "square" && strings.Contains(obj, "paper"):
		r.newspaper()
	case k == "" && at == "square" && strings.Contains(obj, "marquee"), at == "foyer" && k == "marquee":
		if at == "square" {
			r.say("You would have to go and stand under it.")
			return
		}
		r.marquee(true)
	case at == "square" && (k == "tower" || k == "clock"):
		if t.Thirteen != "" {
			r.score("thirteen", 5)
			r.say("It strikes, and you count, and you get to thirteen. %s The clock does this when it happens, and will not discuss it.", t.Thirteen)
		} else {
			r.say("It is %s. It has been known to strike thirteen, but only when two things in town are exactly even.", r.Now.Format("15:04"))
		}
	case at == "square" && k == "poster", at == "platform" && strings.Contains(obj, "poster"):
		if f := t.Festival; f != nil {
			r.say("THE %s ANNUAL %s, it says. %s", strings.ToUpper(nth(f.Nth)), strings.ToUpper(f.Name), f.Say)
		} else {
			r.say("COMING SOON, it says, and nothing else. It is hard to argue with.")
		}
	case at == "hill" && k == "moon":
		_, m := Moon(r.Now)
		r.say("The moon is %s. That is not the game. Go to a real window if there is one near you, and see.", m)
		r.score("moon", 5)
	case at == "hill" && k == "trees":
		r.say("One for every hundred titles. There are %d. Somebody waters them.", t.Trees)
	case at == "post" && k == "board" || at == "post" && strings.Contains(obj, "letter"):
		if len(t.Post) == 0 {
			r.say("Nothing for you today. The space where it would be has been dusted.")
		} else {
			for _, l := range t.Post[:min(3, len(t.Post))] {
				if l.Shut {
					r.say("• One is sealed until %s. You hold it up to the light. Of course you do. Nothing.", long(l.Open))
				} else if !l.Mine {
					r.own = true
					r.say("• %s", l.Text)
				}
			}
		}
	case at == "shut" && k == "ledger":
		r.ledger()
	case at == "booth" && k == "note", at == "lamp" && k == "note":
		if at == "booth" {
			r.say("“Lamp too good for this room. Have taken it out to the lighthouse, where somebody might need it. Film is not finished. Have put the reels where they belong, one each, until I know how it ends. Back soon. P.” The paper is quite brown.")
		} else {
			r.say("“It turns out you do not have to know how it ends. You only have to thread it. *Put the reels in*. — P.” Under it, fainter: “Mind the tide.”")
		}
	case at == "lamp" && (k == "projector" || k == "lamp"):
		r.say("The arc lamp from the cinema, bolted to a fishing winch. There is room for %d reels. You have %d.", len(reels), r.g.Reels())
	case at == "flat" && k == "window":
		r.say("There is the town, from slightly above, and the sea behind it at %d of a hundred.%s", t.Tide.Level, map[bool]string{true: " The light goes round.", false: " Out past it something tall is standing in the dark."}[r.is("lit")])
	case at == "flat" && k == "wall":
		n := len(t.Flat.Stuff)
		if n == 0 {
			r.say("Bare, and patient about it. In the town you can bring things up here and put them where you like.")
		} else {
			var ns []string
			for _, id := range keysOf(t.Flat.Stuff) {
				if x := t.Flat.Stuff[id]; x.Name != "" && len(ns) < 4 {
					ns = append(ns, q(x.Name))
				}
			}
			r.say("Your things. %s. All of it exactly where you put it.", upper1(and(ns)))
		}
	case at == "records" && k == "crates":
		var ns []core.Thing
		for _, x := range r.Things {
			if x.Kind == model.Music && x.Key != "" {
				ns = append(ns, x)
			}
		}
		if len(ns) == 0 {
			r.say("Empty sleeves, sorted by the sound they make.")
			return
		}
		r.say("You flip through. %s. It would take you a week, and it would be a good week.", titles(mixed(ns, r.num("moves"))[:min(6, len(ns))]))
	case at == "books" && k == "shelves":
		var ns []core.Thing
		for _, x := range r.Things {
			if x.Kind == model.Book && x.Key != "" {
				ns = append(ns, x)
			}
		}
		if len(ns) == 0 {
			r.say("Books you have not got yet, spines to the wall so as not to put pressure on you.")
			return
		}
		r.say("Yours, all of them: %s. They lean on each other. It is how they stay up.", titles(mixed(ns, r.num("moves"))[:min(6, len(ns))]))
	case at == "books" && strings.Contains(obj, "page"):
		r.pageHere(true)
	case (at == "street" || at == "back") && (k == "window" || k == "windows"):
		if len(r.Evenings) == 0 {
			r.say("Dark, all of them. You see yourself in the glass, looking like somebody who is about to do something about that.")
			return
		}
		e := r.Evenings[seed(r.g.ID, r.num("moves")).IntN(len(r.Evenings))]
		r.say("You choose a window and look in. %s. There you are, putting on %s.", long(e.Day), q(e.Name))
		if e.Line != "" {
			r.own = true
			r.say("On the sill somebody has written: “%s” It is your handwriting.", e.Line)
		}
		r.score("window", 5)
	case at == "lobby" && k == "television":
		if r.is("reel:hotel") {
			r.say("It is showing the lobby. You wave. You wave back a moment later.")
			return
		}
		r.television(true)
	case at == "lobby" && k == "register":
		var ls []string
		for _, x := range mixed2(r.Things, r.g.ID, "register", r.Now.Format("2006-01-02"), r.num("moves")/4) {
			if x.Key != "" && x.Gist != "" && !x.Heavy && len(ls) < 3 {
				ls = append(ls, fmt.Sprintf("• room %s, *%s*. Reason for stay: %s", r.number(&x), x.Name, x.Gist))
			}
		}
		if len(ls) > 0 {
			r.say("The page is open at tonight.")
			r.out = append(r.out, ls...)
		}
		r.say("%d guests. You have called on %d. The last line says: “You.” It does not say when you checked in.", r.all(), r.num("rooms"))
	case at == "corridor" && k == "doors":
		r.corridor(true)
	case (at == "promenade" || at == "pier" || at == "end" || at == "beach") && k == "sea":
		if t.Tide.Known {
			r.say("It is as high as your drive is full, which today is %d of a hundred. It is a nice height for a sea.", t.Tide.Level)
		} else {
			r.say("It is there. How high it stands, nobody has been able to measure yet.")
		}
	case at == "promenade" && (k == "wall" || k == "mark" || k == "tide"):
		r.say("There are numbers cut into the harbour wall. The water is at %d. Above that the stone is dry and a slightly different colour, with a snail.", t.Tide.Level)
	case at == "promenade" && k == "lighthouse", at == "end" && k == "lighthouse":
		if r.is("lit") {
			r.say("Lit. You did that.")
		} else {
			r.say("Dark. At low water you could walk there.")
		}
	case at == "pier" && k == "planks":
		r.say("You walk along and count them. %d. By law there is one for every character in %s. It gets longer in the night sometimes.", t.Pier.Planks, q(t.Pier.Title))
		r.score("pier", 5)
	case at == "pier" && k == "letters":
		r.say(spaced(t.Pier.Title))
	case at == "beach" && k == "pools":
		if !r.low() {
			r.say("They are under the sea at the moment, being the sea.")
		} else {
			r.say([]string{"In the first pool there is a crab with a ticket stub. It is not giving it back.", "In the pool there is a very small lighthouse, lit. When you look closer it is a reflection, but the big one is dark.", "An anemone, closed. You wait. It opens, looks at you, and closes, like a box office.", "One starfish. It has the air of having been in something."}[r.num("moves")%4])
		}
	case at == "shelter" && k == "errands":
		r.away()
	case at == "under":
		r.lookUnder(obj, k)
	case k != "" && places[at].see[k] != "":
		r.say(places[at].see[k])
	case strings.Contains(obj, "moth") && at == "house" && r.is("score:moth"):
		r.say("In the middle of the screen, twelve feet away from anything, being happy.")
	case r.thing(obj) != nil:
		x := r.thing(obj)
		r.about(x)
	case obj == "me" || obj == "myself" || obj == "self":
		r.say("You look like somebody who has %d things to watch, read and hear, and came for a walk instead.", r.all())
	default:
		r.mute = true
		r.say("You look for that. If it is here, it is being modest.")
	}
}

func keysOf[V any](m map[string]V) (out []string) {
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func nth(n int) string {
	if n < 6 {
		return []string{"", "first", "second", "third", "fourth", "fifth"}[max(n, 1)]
	}
	return fmt.Sprint(n, "th")
}

func spaced(s string) string { return strings.Join(strings.Split(strings.ToUpper(s), ""), " ") }

func (r *Run) about(x *core.Thing) {
	what := map[string]string{model.Movie: "a film", model.Show: "a show", model.Music: "music", model.Book: "a book"}[x.Kind]
	s := q(x.Name) + " is " + what
	if x.Year > 0 {
		s += fmt.Sprintf(" from %d", x.Year)
	}
	switch {
	case x.Gone != nil:
		s += ". It was let go. The evenings weren't"
	case x.Stopped > 0:
		s += fmt.Sprintf(". You are at minute %d of it", x.Stopped)
	case x.Nights > 1:
		s += fmt.Sprintf(". You have spent %d evenings with it", x.Nights)
	case x.Last == nil:
		s += ". You have not met"
	}
	r.say(s + ". It lives in room " + r.number(x) + " at the hotel.")
	if x.Gist != "" && !x.Heavy && x.Gone == nil {
		r.say("In the register, under reason for stay: %s", x.Gist)
	}
}

func (r *Run) item(p string) {
	if w := r.g.F["what:"+p]; w != "" {
		r.say(w)
		return
	}
	r.say(map[string]string{
		"penny":     "Very old, very thin, and quite unbothered. It is good for one *ticket* at the station or one question at the end of the pier. It always seems to come back.",
		"pencil":    "HB, and chewed. On the side in gold: FOR CROSSING THINGS OUT.",
		"shell":     "You hold it to your ear. It is not the sea. It is a cinema, just before.",
		"umbrella":  "Black, with a wooden handle in the shape of somebody else's hand.",
		"ticket":    "ANYWHERE THAT ISN'T MINUTE. It is not made out to anybody.",
		"key":       "Small. The label says NOT THIS CHAPTER. There is brown paper caught in the teeth.",
		"programme": r.programme(),
	}[p] + map[bool]string{true: "It is a small thing somebody left behind. It is oddly good to hold."}[strings.Contains(p, " from ")])
	if p == "shell" {
		r.score("shell", 5)
	}
}

func (r *Run) programme() string {
	f := r.Town.Festival
	if f == nil {
		return "It is blank, on very good paper."
	}
	var ns []string
	for _, p := range f.Films {
		ns = append(ns, p.Name)
	}
	return fmt.Sprintf("“The %s Annual %s. %s” Then: %s. Refreshments will be the usual.", upper1(nth(f.Nth)), f.Name, f.Say, and(ns))
}

func (r *Run) inRoom(obj string) {
	x := r.key(strings.TrimPrefix(r.at(), "room:"))
	if x == nil {
		r.say("Only the pale square.")
		return
	}
	ws := strings.Fields(obj)
	for _, m := range x.Motifs {
		f, ok := furniture[m]
		if !ok {
			continue
		}
		have := strings.Fields(words(f[0]))
		for _, w := range ws {
			if len(w) > 2 && !articles[w] && slices.Contains(have, w) {
				r.say(f[1])
				return
			}
		}
	}
	if strings.Contains(obj, "pencil") || strings.Contains(obj, "writing") {
		if ls := r.pencilled(x); len(ls) > 0 {
			r.out = append(r.out, ls...)
			r.own = true // what they wrote for themselves is not for a company to read
			return
		}
	}
	if strings.Contains(obj, "door") {
		r.say("They hum a little, each on its own note.")
		return
	}
	if strings.Contains(obj, "page") && x.Kind == model.Book {
		r.cue = &Cue{Kind: "page", Key: x.Key, Name: x.Name, Seed: fmt.Sprint(r.num("moves"))}
		r.say("You turn it over. There is always another side.")
		return
	}
	if y := r.thing(obj); y != nil {
		r.about(y)
		return
	}
	r.mute = true
	r.say("You look. It is that sort of room: there is less in it than you remember a moment later.")
}

// pencilled is what they wrote about it themselves, on the evenings they spent with it.
func (r *Run) pencilled(x *core.Thing) (out []string) {
	for _, e := range r.Evenings {
		if e.Name == x.Name && len(out) < 12 {
			s := "• " + long(e.Day)
			if e.Line != "" {
				s += ": “" + e.Line + "”"
			}
			out = append(out, s)
		}
	}
	return out
}

func (r *Run) lookUnder(obj, k string) {
	switch {
	case k == "list" && !r.is("reel:tide"):
		r.set("asked list", "1")
		r.say("It is a long list, in several colours of ink. %s is on it. Nobody has *crossed it out*. Next to it he has made a small tick each time he brought it. There are eleven ticks.", q(r.returning()))
	case k == "man" && !r.is("reel:tide"):
		r.say("A big, tired, careful man with straw on his sleeves. He is not angry. He only wants to do it right. There is a *list* sticking out of his pocket.")
	case k == "crate" && !r.is("reel:tide"):
		r.say("“%s,” it says on the side. HANDLE WITH CARE. AGAIN.", r.returning())
	default:
		if x := r.thing(obj); x != nil && x.Gone != nil {
			r.say("%s. You gave it %d evening%s. It bears no grudge. It would like to know how the cat is.", q(x.Name), max(1, x.Nights), map[bool]string{false: "s"}[x.Nights <= 1])
			return
		}
		r.say("Green light, slow. They nod to you as you go by.")
	}
}

func (r *Run) ledger() {
	r.say("It is an account of you, in somebody's neat hand:")
	r.say("• moves made: %d", r.num("moves"))
	r.say("• rooms called at: %d", r.num("rooms"))
	r.say("• trays carried: %d", r.num("errands"))
	r.say("• islands: %d", r.num("isles"))
	r.say("• times he brought the crate back: %d", r.num("crated"))
	n := 0
	for k := range r.g.F {
		if strings.HasPrefix(k, "name:new:") {
			n++
		}
	}
	if n > 0 {
		r.say("• places nobody had built until you said so: %d", n)
	}
	if v := r.g.F["postcards"]; v != "" {
		r.say("• brought back from outside: %s", strings.ReplaceAll(v, "\n", "; "))
	}
	r.say("The rest of the pages are empty. There are a lot of them.")
}

// outside sends people away from the screen. The game waits, and it is better when they come back.
var outside = []string{
	"Go to a window. The real one. Find a light that is on in somebody else's house, and decide what they are watching.",
	"Go and find the oldest thing in your kitchen. Not the food, necessarily.",
	"Ring somebody up, or knock on their door, and ask them what film they have seen the most times. Don't tell them yours until they ask.",
	"Stand outside for as long as one song takes. Don't bring the song.",
	"Take a book off a shelf, open it in the middle, and read one sentence out loud to whoever is there. A plant will do.",
	"Make something hot to drink, and drink all of it while it is still hot. Nobody has managed this in years.",
	"Go and look for the moon. If it's not up, find out where it would be.",
	"Find something you have been meaning to give back to somebody. You don't have to do it now. Put it by the door.",
	"Walk to the end of your street and back, and look only at things above head height.",
	"Find a photograph with somebody in it whose name you would have to think about. Think about it.",
	"Sit in a chair in your home that you never sit in. See what they see.",
	"Write down one thing somebody said today, before it goes.",
	"Turn off every light but one.",
	"Hum something to somebody and see if they can get it. No words. No clues.",
}

func (r *Run) away() {
	n := r.num("away:n")
	if !r.is("away") {
		n = seed(r.g.ID, "away", r.num("away:n")).IntN(len(outside))
		r.set("away", outside[n])
	}
	r.say("The list is handwritten and most of it has been ticked. The next one says:")
	r.say("“%s”", r.g.F["away"])
	r.say("“Off you go,” says the woman. “It'll all be here. Come and *tell me* how it was.”")
}

func (r *Run) back(said string) {
	said = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(said, "woman "), "her "))
	if len(said) < 4 {
		r.say("“And?” says the woman. (*Tell her* what happened.)")
		return
	}
	if len(said) > 160 {
		said = said[:160]
	}
	r.set("away", "")
	r.set("away:n", fmt.Sprint(r.num("away:n")+1))
	r.set("postcards", strings.TrimPrefix(r.g.F["postcards"]+"\n"+said, "\n"))
	r.score("away", 10)
	r.say("She listens to all of it. “Well,” she says. “There you are, then.” She writes it on a postcard and puts it in her coat with the others. “That's the best one this week.”")
	r.say("You can tell from how she says it that it is.")
}

func (r *Run) small(v, first, obj string) {
	at := r.at()
	one := func(lines ...string) string { return lines[r.num("moves")%len(lines)] }
	switch v {
	case "listen":
		switch {
		case at == "records" || strings.HasPrefix(at, "room:"):
			r.look(true)
		case strings.Contains(obj, "shell") && r.has("shell"):
			r.item("shell")
		default:
			r.say(one("The sea, doing the same line again until it is right.", "Somebody is laughing two streets away. It is not at you.", "A train, or the idea of one."))
		}
	case "play":
		if x := r.thing(obj); x != nil && x.Key != "" {
			switch {
			case x.Kind == model.Music && r.Can(x.Key, "song"), x.Kind == model.Book && r.Can(x.Key, "song"):
				r.cue = &Cue{Kind: "song", Key: x.Key, Name: x.Name, Seed: fmt.Sprint(r.num("moves"))}
				r.say("From an open window somewhere above you: %s.", q(x.Name))
			case x.Done && r.Can(x.Key, "clip"):
				r.cue = &Cue{Kind: "clip", Key: x.Key, Name: x.Name, Seed: fmt.Sprint(r.num("moves"))}
				r.say("The nearest blank wall lights up with a little of %s.", q(x.Name))
			case x.Stopped > 0:
				r.say("You are only at minute %d. Not here, not in pieces.", x.Stopped)
			case x.Kind == model.Book && r.Can(x.Key, "page"):
				r.cue = &Cue{Kind: "page", Key: x.Key, Name: x.Name, Seed: fmt.Sprint(r.num("moves"))}
				r.say("A page of it blows past, and you catch it.")
			default:
				r.say("You have not seen how that one ends, so the town would rather not start.")
			}
			return
		}
		r.mute = true
		r.say("Play what? Anything on your shelves that you have finished, or anything with a tune.")
	case "sail":
		switch {
		case at == "boathouse" && obj != "":
			r.back2(obj)
		case at == "boathouse":
			r.sail()
		case strings.HasPrefix(at, "isle:"):
			if v := r.here(); v != nil && v.room != v.isle.Land {
				r.say("You go back down to where the boat is.")
			}
			r.say("The light finds you a long way out, goes on, and comes back to make sure.")
			r.go_("boathouse")
		default:
			r.say("The boat is at the *boathouse*, down the slip from the promenade.")
		}
	case "sign":
		r.sign()
	case "smell":
		r.say(map[string]string{"foyer": "Butter, dust, velvet, and somebody's courage.", "books": "Vanilla and patience.", "laundrette": "Warm cotton, and a hint of film noir.", "beach": "Salt, and something that was a plan once."}[at] + map[bool]string{true: "Salt. It gets into everything here, including the sentences."}[!slices.Contains([]string{"foyer", "books", "laundrette", "beach"}, at)])
	case "pet":
		if r.catHere() && (obj == "" || strings.Contains(obj, "cat")) {
			r.score("cat", 10)
			r.say("The cat pushes its head up into your hand, once, and then pretends it was something else.")
		} else {
			r.say("It is taken in the spirit in which it was meant.")
		}
	case "score":
		n := r.g.Score()
		rank := "somebody who just got off the train"
		for _, x := range []struct {
			n int
			s string
		}{{20, "a visitor"}, {60, "a regular"}, {120, "somebody people nod to"}, {200, "practically local"}, {280, "keeper of the light"}, {350, "the reason there is a town"}} {
			if n >= x.n {
				rank = x.s
			}
		}
		r.say("You have %d of a possible %d, in %d moves, which makes you %s. You have %d of seven reels, and you have called at %d of %d rooms and %d island%s.", n, top, r.num("moves"), rank, r.g.Reels(), r.num("rooms"), r.all(), r.num("isles"), map[bool]string{false: "s"}[r.num("isles") == 1])
		if n >= top {
			r.say("(The board only goes up to %d. Nobody minds. It was the wrong thing to be counting.)", top)
		}
	case "map":
		r.say("MAP")
		for _, l := range strings.Split(chart, "\n") {
			r.say("| " + l)
		}
	case "help":
		r.say("Type short things. *LOOK*. *LOOK AT* the *anything*. *GO* north, south, in, up, or just *N*. *TAKE* and *DROP*. *TALK TO* people. *SAY* an answer. *GIVE*, *PUT* one thing *IN* another, *OPEN*, *READ*, *TURN*, *WAIT*, *SIT*, *LISTEN*. *INVENTORY*, *SCORE*, *MAP*, *UNDO*, *HINT*.")
		r.say("Words like *this* can be tapped. The town keeps your place by itself, so there is nothing to save and nothing to lose. Nothing you do in here can touch anything on your shelves.")
	case "hint":
		r.hint()
	case "about":
		r.say("This is a town made of your shelves. Everything named in it is really yours. The people are made up, except the one who is reading this.")
	case "xyzzy":
		if r.score("xyzzy", 5) {
			r.say("A hollow voice says, “Oh, it's *you*. Hang on.” There is a sound of papers. “No, we're all out of those. Here's five points.”")
		} else {
			r.say("The hollow voice is at lunch.")
		}
	case "hello":
		r.say(one("“Evening,” says somebody, though you can't see who.", "Hello, sailor.", "The town says it back, a bit later, in lights."))
	case "dance":
		r.score("dance", 5)
		if x := r.tune("dance"); x != nil {
			r.cue = &Cue{Kind: "song", Key: x.Key, Name: x.Name, Seed: fmt.Sprint(r.num("moves"))}
			r.say("You dance. Somebody somewhere puts on %s to help. A window opens, and stays open.", q(x.Name))
		} else {
			r.say("You dance, to nothing at all, quite well.")
		}
	case "sing":
		r.say("You sing. A dog joins in, two streets off, a third below. It is the better part.")
	case "jump":
		r.say("Wheeeee. (It is traditional.)")
	case "swim":
		r.say("In that? It is made of films.")
	case "swear":
		r.say(one("“Language,” says the sea.", "The cat, wherever it is, opens one eye.", "It helps a bit. It always does."))
	case "dir":
		n := 0
		for _, x := range r.Things {
			if x.Key != "" && n < 6 {
				n++
				r.say("| %-28s <ROOM>  %s", dos(x.Name), r.number(&x))
			}
		}
		r.say("| %d room(s)   %d byte(s) free", r.all(), max(0, r.Town.Tide.Total-r.Town.Tide.Used))
		r.score("dos", 5)
	case "cd":
		if obj == "" || strings.Trim(obj, "./\\") == "" {
			r.move("out")
			return
		}
		r.walk(obj)
	case "del":
		r.say("Access denied. There is nothing in this whole town, not one word you could type, that can remove a real file. We made very sure. Then we went for a walk on the pier.")
	case "cls":
		r.say("CLS")
	case "ver":
		r.say("| Town by the Sea, Release %d / Serial number %s / not MS-DOS, but it remembers MS-DOS fondly", max(1, r.Town.Pier.Planks), r.Now.Format("060102"))
	case "quit":
		r.say("You can just go. The town keeps your place, and leaves one lamp on. The last train is always about to come in.")
	case "save":
		r.say("It has been saving all along. It was only waiting for you to ask.")
	case "ring":
		if at == "lobby" {
			if r.num("rang") > 0 {
				r.say("“*Don't*,” says the porter, with his mouth full. Somewhere above, the manager's door opens. Everyone waits. It closes.")
			} else {
				r.say("Ding. “I'm right here,” says the porter.")
			}
			r.set("rang", fmt.Sprint(r.num("rang")+1))
			return
		}
		r.say("Nothing here rings. It might be your phone.")
	case "hit":
		r.say(one("You think better of it. It is a small town, and people talk.", "It has done nothing to you.", "The town has seen a great many films, and knows how that goes."))
	case "yes", "no":
		r.say("That was a rhetorical question. Or it was not a question. But thank you.")
	case "eat":
		r.say("You look for something of that kind. There is popcorn in the carpet at the cinema. You are not there yet, as a person.")
	case "wear":
		r.say("It suits you. You take it off again.")
	case "throw":
		if at == "under" && !r.is("reel:tide") {
			r.set("crated", fmt.Sprint(r.num("crated")+1))
			r.say("You pick up the crate and throw it as far as you can, which under the sea is slowly. He watches it go. He goes and gets it. “You wanted this,” he says.")
			return
		}
		r.say("It comes down again. Everything here has very good manners.")
	case "fish":
		r.say("You catch nothing, expertly.")
	case "think":
		r.hint()
	case "wash":
		if at == "laundrette" {
			r.say("You put one thing in each machine and you mix the colours. The sign looks on. (The real machines are in the town: open the laundrette there and wash two covers. They come out in each other's colours.)")
			r.score("wash", 5)
			return
		}
		r.say("There is a laundrette by the promenade.")
	default:
		r.shrug(first)
	}
}

func dos(s string) string {
	s = strings.ToUpper(strings.Join(strings.Fields(words(s)), "_"))
	if len(s) > 26 {
		s = s[:24] + "~1"
	}
	return s
}

const chart = `   hotel      cinema   books
     |          |     /
  the street - square - platform - lost property
  (years)       |          |
                |        passage - post office
  laundrette - promenade - pier ------------- *
                |    \_ boathouse ~ ~ ~ islands
              beach
                :        (only when the tide is out)
              lighthouse`

func (r *Run) hint() {
	type h struct{ k, s string }
	for _, x := range []h{
		{"marquee", "Mrs Halloran, at the *cinema*, would like to know what is on tonight."},
		{"record", "Somebody in the *record shop* has lost a sleeve."},
		{"page", "There is something on the floor of the *bookshop*."},
		{"train", "The stationmaster has a passenger and a number. The *dial* in the cinema understands numbers."},
		{"hotel", "The *hotel* is north of the street. Look at what is on in the corner of the lobby."},
		{"lost", "Go to *lost property*, north of the platform. It is about something you left in the middle. It takes a *ticket*, or it takes an evening on your own sofa."},
		{"tide", "*Wait* until the tide is out, and go down from the beach. Bring something to write with."},
	} {
		if !r.is("reel:" + x.k) {
			r.say(x.s)
			return
		}
	}
	if !r.is("lit") {
		r.say("Seven reels, and one very large projector. *Wait* for the tide, and walk out.")
		return
	}
	for _, x := range []h{{"shop", "One shop is shut, and one key is lost among the *stacks* under the bookshop. Keep turning."}, {"moth", "Somebody in the projection booth keeps trying to get somewhere. You have hands."}, {"away", "Read the *errands* in the shelter, and do one."}, {"errand", "The night porter has a *tray*."}} {
		if !r.is("score:" + x.k) {
			r.say(x.s)
			return
		}
	}
	r.say("The *boatman* at the *boathouse* is always about to *sail*, and it is never to the same place.")
}
