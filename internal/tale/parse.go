package tale

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

var verbs = map[string]string{
	"look": "look", "l": "look", "x": "look", "examine": "look", "inspect": "look", "watch": "look", "search": "look", "describe": "look", "see": "look", "check": "look",
	"go": "go", "walk": "go", "run": "go", "head": "go", "climb": "go", "enter": "go", "return": "go",
	"take": "take", "get": "take", "grab": "take", "steal": "take", "carry": "take", "pocket": "take", "pick": "take",
	"drop": "drop", "leave": "drop", "i": "have", "inventory": "have", "inv": "have", "read": "read",
	"say": "say", "answer": "say", "shout": "say", "whisper": "say", "guess": "say", "it's": "say", "its": "say",
	"talk": "talk", "ask": "talk", "tell": "talk", "greet": "talk", "speak": "talk",
	"give": "give", "hand": "give", "offer": "give", "show": "give", "feed": "give", "release": "give", "free": "give",
	"put": "put", "insert": "put", "place": "put", "load": "put", "return page": "put",
	"open": "open", "unlock": "open", "knock": "knock", "turn": "turn", "set": "turn", "dial": "turn", "switch": "turn", "light": "turn", "start": "turn",
	"through": "through", "wait": "wait", "z": "wait", "sit": "sit", "rest": "sit", "sleep": "sit", "listen": "listen", "hear": "listen", "play": "play", "smell": "smell", "sniff": "smell",
	"pet": "pet", "stroke": "pet", "hug": "pet", "kiss": "pet", "score": "score", "map": "map", "help": "help", "?": "help", "hint": "hint", "about": "about", "credits": "about",
	"xyzzy": "xyzzy", "plugh": "xyzzy", "plover": "xyzzy", "hello": "hello", "hi": "hello", "dance": "dance", "sing": "sing", "jump": "jump", "swim": "swim", "swear": "swear", "damn": "swear", "shit": "swear", "fuck": "swear",
	"dir": "dir", "ls": "dir", "cd": "cd", "del": "del", "delete": "del", "rm": "del", "format": "del", "erase": "del", "fdisk": "del", "cls": "cls", "ver": "ver", "quit": "quit", "q": "quit", "bye": "quit", "save": "save", "restore": "save", "cross": "cross", "strike": "cross", "name": "name", "call": "name", "ring": "ring", "break": "hit", "hit": "hit", "kill": "hit", "attack": "hit", "burn": "hit", "yes": "yes", "no": "no", "eat": "eat", "drink": "eat", "wear": "wear", "throw": "throw", "write": "write", "fish": "fish", "pray": "sit", "think": "think", "wash": "wash", "mix": "wash", "buy": "buy", "sail": "sail", "row": "sail", "embark": "sail", "voyage": "sail", "count": "look", "sign": "sign", "signs": "sign", "send": "write", "wind": "turn",
}

var meant = regexp.MustCompile(`^(?:i|i'd|i'll|let me|let's) (?:(?:now|then|just|try|want|would|will|like|carefully|quietly|slowly|quickly|please) (?:to )?)*`)

func (r *Run) parse(low, raw string) {
	if r.lamp(low) {
		return
	}
	if low == "" {
		r.say("The sea fills in for you.")
		return
	}
	r.long = strings.Count(low, " ") >= 5
	if x := meant.ReplaceAllString(low, ""); x != "" { // “I open the door” is how people talk
		low = x
	}
	ws := strings.Fields(low)
	first := ws[0]
	rest := strings.Join(ws[1:], " ")
	if d := dir(low); d != "" {
		r.move(d)
		return
	}
	if strings.HasPrefix(raw, "\"") || strings.HasPrefix(raw, "“") {
		r.speak(low)
		return
	}
	v := verbs[first]
	if strings.Contains(low, "bottle") && v != "drop" {
		r.bottle(raw)
		return
	}
	obj := bare(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(rest, "at "), "in "), "around"))
	switch v {
	case "look":
		if obj == "" {
			r.look(true)
			return
		}
		r.examine(obj)
	case "go":
		obj = bare(strings.TrimPrefix(strings.TrimPrefix(rest, "to "), "into "))
		if d := dir(obj); d != "" {
			r.move(d)
		} else if t, ok := strings.CutPrefix(obj, "through"); ok {
			r.through(bare(strings.TrimPrefix(strings.TrimSpace(t), "to ")))
		} else if obj == "" {
			r.say("Where to?")
		} else {
			r.walk(obj)
		}
	case "through":
		r.through(bare(strings.TrimPrefix(rest, "to ")))
	case "take":
		if first == "pick" {
			obj = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(obj, "up "), " up"))
		}
		r.take(bare(obj))
	case "drop":
		if first == "leave" && obj == "" {
			r.move("out")
			return
		}
		r.drop(obj)
	case "have":
		r.pockets()
	case "read":
		r.examine(obj)
	case "say":
		r.speak(rest)
	case "talk":
		r.talk(rest)
	case "give":
		r.give(rest)
	case "put":
		r.put(rest)
	case "open":
		r.open(obj, first == "unlock")
	case "knock":
		r.knocking(bare(strings.TrimPrefix(strings.TrimPrefix(rest, "on "), "at ")))
	case "turn":
		r.turn(rest)
	case "wait":
		r.wait()
	case "sit":
		r.sit(first)
	case "cross":
		r.cross(bare(strings.TrimPrefix(strings.TrimPrefix(rest, "out "), "off ")))
	case "name":
		_, said, ok := cutFold(raw, first+" ")
		if !ok || r.at() != "shut" {
			said = strings.TrimSpace(said)
		}
		r.naming(said)
	case "buy":
		if strings.Contains(obj, "ticket") {
			r.ticket()
		} else {
			r.mute = true
		}
	case "write":
		r.write(raw)
	case "":
		if r.at() == "shut" && !r.is("sign") && r.is("asked name") {
			r.naming(raw)
			return
		}
		if r.answers() && r.thing(low) != nil { // people do not say SAY
			r.speak(low)
			return
		}
		if n, err := strconv.Atoi(first); err == nil && r.at() == "foyer" {
			r.turn(fmt.Sprint("dial to ", n))
			return
		}
		r.shrug(first)
	default:
		r.small(v, first, obj)
	}
}

// shrug is what the game says when it has no idea. With a model listening, the model gets a try before anybody sees it.
func (r *Run) shrug(first string) {
	r.mute = !r.inLamplight()
	lines := []string{"The town considers that, and goes on being a town.", "Nobody here has ever tried to “%s” before. You feel them making a note.", "You are not sure how one would “%s” here.", "There is a pause in which the sea can be heard not understanding either."}
	l := lines[(r.num("moves"))%len(lines)]
	if strings.Contains(l, "%s") {
		l = fmt.Sprintf(l, first)
	}
	r.say(l)
}

func cutFold(s, pre string) (string, string, bool) {
	if len(s) >= len(pre) && strings.EqualFold(s[:len(pre)], pre) {
		return pre, strings.TrimSpace(s[len(pre):]), true
	}
	return "", s, false
}

func dir(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "the "))
	if short[s] != "" {
		return short[s]
	}
	if slices.Contains(compass, s) {
		return s
	}
	return ""
}

func (r *Run) move(d string) {
	if strings.HasPrefix(r.at(), "room:") {
		if d == "out" || d == "down" {
			r.set("at", "corridor")
			r.look(false)
			return
		}
		r.say("It is a room. There is *out*, and there are the doors.")
		return
	}
	ways := r.ways()
	to := ways[d]
	if to == "" && d == "out" && len(ways) == 1 {
		for _, x := range ways {
			to = x
		}
	}
	switch {
	case to == "" && r.at() == "pier" && d == "down" || to == "" && r.at() == "end" && (d == "east" || d == "down" || d == "south"):
		r.say("You look over the edge. The sea looks back up, without any particular expression.")
	case to == "":
		r.say([]string{"Not that way. There is only a wall there, and it is somebody's.", "The town does not go in that direction. It is thinking about it.", "You could, but you would be the first."}[r.num("moves")%3])
	case to == "shut" && !r.is("open"):
		if r.has("key") {
			r.say("The *key* turns as if it had been oiled yesterday. The brown paper has been hung from the inside.")
			r.set("open", "1")
			r.score("shop", 15)
			r.go_(to)
			return
		}
		r.say("Shut. You try the handle anyway, as everybody does. There is a small keyhole, quite clean.")
	case (to == "causeway" || to == "under") && !r.low():
		r.say("The tide is in, and that way is under it. You could *wait*.")
	case to == "causeway" && r.at() == "lighthouse" && !r.low():
		r.say("The sea has closed over the stones behind you. You could *wait*. People who look after lighthouses are used to it.")
	case r.at() == "stacks":
		r.maze(d)
	default:
		r.go_(to)
	}
}

func (r *Run) go_(to string) {
	r.set("at", to)
	r.look(false)
}

// maze has the oldest solution there is: drop something, or go back up. The way on is three turns along.
func (r *Run) maze(d string) {
	if d == "up" {
		r.set("maze", "")
		r.go_("books")
		return
	}
	n := r.num("maze") + 1
	r.set("maze", fmt.Sprint(n))
	if n == 3 && r.g.F["in:key"] == "stacks" {
		r.set("in:key", "deep")
	}
	if n%3 == 0 && r.g.F["in:key"] == "deep" {
		r.say("# The stacks")
		r.say("Between two subplots, on the floor, something small has fallen out of a mystery: a *key*. The label on it says NOT THIS CHAPTER.")
		return
	}
	r.look(false)
}

var near = map[string]string{"cinema": "foyer", "theater": "foyer", "movies": "foyer", "station": "platform", "bookshop": "books", "library": "books", "bookstore": "books", "record shop": "records", "hotel": "lobby", "sea": "beach", "post office": "post", "home": "flat", "flat": "flat", "lighthouse": "lighthouse", "laundrette": "laundrette", "laundry": "laundrette", "shop": "shut", "hill": "hill", "tree": "hill", "pier": "pier", "square": "square", "street": "street", "shelter": "shelter", "passage": "passage", "auditorium": "house", "booth": "booth", "corridor": "corridor", "lobby": "lobby", "bar": "bar", "beach": "beach", "promenade": "promenade", "lost property": "lost", "stacks": "stacks", "fortune machine": "end", "boathouse": "boathouse", "harbour": "boathouse", "harbor": "boathouse", "boat": "boathouse", "end of the pier": "end", "town": "square"}

// open is what anybody can see from anywhere in town, and so walk to without knowing the way.
var open = []string{"street", "lobby", "square", "foyer", "books", "records", "post", "laundrette", "platform", "passage", "promenade", "shelter", "boathouse", "pier", "end", "beach", "hill"}

// walk goes to a place by name, if somebody has been there before or it is next door.
func (r *Run) walk(to string) {
	if strings.HasPrefix(r.at(), "room:") || r.at() == "corridor" {
		if x := r.thing(strings.TrimPrefix(to, "room ")); x != nil {
			if r.at() == "corridor" {
				r.knock(x.Name)
			} else {
				r.through(to)
			}
			return
		}
	}
	id := near[to]
	for k, p := range places {
		if id == "" && strings.EqualFold(strings.TrimPrefix(strings.ToLower(p.name), "the "), to) {
			id = k
		}
	}
	for k, v := range r.g.F {
		if n, ok := strings.CutPrefix(k, "name:"); ok && named(v, to) {
			id = n
		}
	}
	if id == "" {
		if r.at() == "lobby" && r.thing(to) != nil {
			r.say("The stairs go *up*.")
			return
		}
		r.mute = true
		r.say("There is no such place that you know of.")
		return
	}
	for d, x := range r.ways() {
		if x == id {
			r.move(d)
			return
		}
	}
	if id == r.at() {
		r.say("You are there. This is what it is like.")
		return
	}
	if (id == "lighthouse" || id == "lamp" || r.at() == "lighthouse" || r.at() == "lamp") && !r.low() {
		r.say("The tide is in. Nobody is walking that way until it goes out.")
		return
	}
	if id == "shut" && !r.is("open") {
		id = "passage" // as near as anybody gets
	}
	if r.at() == id {
		r.look(true)
		return
	}
	if !r.is("seen:"+id) && slices.Contains(open, id) {
		r.say("You can see it from here. It is a small town.")
		r.set("maze", "")
		r.go_(id)
		return
	}
	if !r.is("seen:" + id) {
		r.say("You have an idea of where that might be, but not of the way. It is a small town. Try a direction.")
		return
	}
	r.say("You know the way by now.")
	r.set("maze", "")
	r.go_(id)
}

// thingHere finds a portable thing by what somebody calls it.
func (r *Run) portable(said, at string) string {
	for _, k := range keys(r.g.F) {
		if t, ok := strings.CutPrefix(k, "in:"); ok && r.g.F[k] == at && said != "" && (t == said || strings.HasPrefix(t, said+" ") || named(t, said)) {
			return t
		}
	}
	return ""
}

func (r *Run) take(obj string) {
	if obj == "" {
		r.say("Take what?")
		return
	}
	at := r.at()
	if at == "stacks" && r.g.F["in:key"] == "deep" && strings.Contains(obj, "key") && r.num("maze")%3 == 0 && r.num("maze") > 0 {
		r.set("in:key", "you")
		r.say("It is warm, as if somebody had only just put it down. You have a *key*.")
		r.score("key", 5)
		return
	}
	if t := r.portable(obj, "you"); t != "" {
		r.say("You already have it.")
		return
	}
	if t := r.portable(obj, at); t != "" {
		r.set("in:"+t, "you")
		r.say(map[string]string{"penny": "You take the *penny*. It is a very old one. On the back, where Britannia should be, is a projectionist.", "pencil": "It has been chewed by somebody thoughtful. You put it behind your ear.", "shell": "You take the *shell*. It is already talking.", "umbrella": "You take the *umbrella*. It gives a small sigh of being useful.", "programme": "You take the *programme*."}[t] + map[bool]string{true: "You take it."}[!slices.Contains([]string{"penny", "pencil", "shell", "umbrella", "programme"}, t)])
		return
	}
	switch {
	case strings.Contains(obj, "cat") && r.catHere():
		r.say("You pick up the cat. It allows this. After a while it stops allowing it, and you put it back exactly where it was.")
	case strings.Contains(obj, "crate") && at == "under":
		r.say("You take the crate and put it down behind you. When you turn round he is holding it. “You wanted this,” he says.")
		r.set("crated", fmt.Sprint(r.num("crated")+1))
	case strings.Contains(obj, "page") && at == "books" && !r.is("reel:page"):
		r.say("You have the page. It would like to go home. *Put it in* one of the books.")
	case strings.Contains(obj, "tray") && at == "lobby":
		r.say("“From the room, please,” says the porter. “I just keep the lid warm.”")
	case strings.Contains(obj, "ticket") && at == "platform":
		r.ticket()
	case strings.Contains(obj, "newspaper") && at == "square":
		r.newspaper()
	case strings.Contains(obj, "moth"):
		r.say("You cup your hands. It walks across your thumb, thinks, and goes back to the window. It tries again.")
	case r.scenery(obj) != "":
		r.say("It is better where it is.")
	default:
		r.mute = true
		r.say("There is nothing like that here to take.")
	}
}

func (r *Run) ticket() {
	if r.at() != "platform" {
		r.say("They sell those at the station.")
		return
	}
	if r.has("ticket") {
		r.say("You have one. One is plenty. Ask anybody.")
		return
	}
	if !r.has("penny") {
		r.say("“A penny,” says the stationmaster. “It has been a penny since there were pennies.”")
		return
	}
	r.set("in:ticket", "you")
	r.set("in:penny", "end")
	r.say("You hand over the penny and get a *ticket*. In the space for the destination it says ANYWHERE THAT ISN'T MINUTE. (The penny, you have a feeling, will turn up. They do.)")
}

func (r *Run) drop(obj string) {
	t := r.portable(obj, "you")
	if t == "" {
		r.say("You do not have that. You check twice.")
		return
	}
	r.set("in:"+t, r.at())
	if r.at() == "flat" {
		r.say("You put down the *%s*. It will be there tomorrow, and the day after. Nobody tidies.", t)
		return
	}
	r.say("You put down the *%s*.", t)
}

func (r *Run) pockets() {
	var out []string
	for _, k := range keys(r.g.F) {
		if t, ok := strings.CutPrefix(k, "in:"); ok && r.g.F[k] == "you" {
			out = append(out, "*"+t+"*")
		}
	}
	if n := r.g.Reels(); n > 0 {
		out = append(out, fmt.Sprintf("%d *reel%s* of film", n, map[bool]string{false: "s"}[n == 1]))
	}
	if r.is("errand:tray") && !r.is("errand:done") {
		out = append(out, "a *tray* that belongs to somebody else")
	}
	if x := r.key(r.g.F["carry"]); x != nil {
		out = append(out, q(x.Name)+", under one arm")
	}
	if len(out) == 0 {
		r.say("You have your hands, and your pockets to put them in.")
		return
	}
	r.say("You are carrying %s.", and(out))
}

func (r *Run) scenery(obj string) string {
	for k := range places[r.at()].see {
		if k == obj || k+"s" == obj || strings.TrimSuffix(k, "s") == obj || len(obj) > 3 && strings.Contains(obj, k) || k == "halloran" && strings.Contains(obj, "mrs") {
			return k
		}
	}
	return ""
}

func (r *Run) catHere() bool { return catAt[r.Town.Cat.Place] == r.at() }

func (r *Run) answers() bool {
	return slices.Contains([]string{"foyer", "records", "platform", "books", "corridor", "lobby"}, r.at()) || strings.HasPrefix(r.at(), "isle:") || strings.HasPrefix(r.at(), "room:")
}

// speak is saying something out loud, which is how most riddles here are answered.
func (r *Run) speak(said string) {
	said = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(said, "it is "), "it's "))
	if said == "" {
		r.say("You open your mouth, and close it again. It was a good moment for it.")
		return
	}
	if x := r.key(r.g.F["heard"]); x != nil && r.at() == "bar" {
		if named(x.Name, said) {
			r.set("heard", "")
			r.say("“That's the one,” says the barman. “%s. I'd have been up all night.” He puts a small glass of something in front of you, and will not say what it is called either.", q(x.Name))
			r.score("barman", 5)
		} else {
			r.say("“No,” he says. “No, it wasn't that.” He goes back to the glass.")
		}
		return
	}
	is := func(what string) (right, wrong bool) {
		had := r.g.F["pick:"+what]
		if had == "" {
			return false, false
		}
		for i, k := range strings.Split(had, "\n") {
			if x := r.key(k); x != nil && named(x.Name, said) {
				return i == 0, i > 0
			}
		}
		return false, r.thing(said) != nil
	}
	if r.isleSay(said) {
		return
	}
	switch r.at() {
	case "foyer":
		if !r.is("reel:marquee") {
			if right, wrong := is("marquee"); right {
				r.say("“That's it!” says Mrs Halloran. “I had *vowels* on the tip of my tongue.” She climbs out with a long pole and puts the letters back, all but one. In the box where they are kept there is something that is not a letter.")
				r.reel("marquee")
				return
			} else if wrong {
				r.say("Mrs Halloran counts on her fingers. “Doesn't fit the gaps, love.”")
				return
			}
		}
	case "records":
		if !r.is("reel:record") {
			right, wrong := is("record")
			if r.g.F["pick:record2"] != "" && !strings.Contains(r.g.F["pick:record"], "\n") {
				right, wrong = r.eldest(said)
			}
			if right {
				r.say("“*That's* it,” says Gus, and all of him relaxes, floor by floor. He slides it home, and something slides out at the other end of the shelf.")
				r.reel("record")
				return
			} else if wrong {
				r.say("Gus listens a little longer. “No,” he says. “Close, though. Everything's close, if you play it late enough.”")
				return
			}
		}
	case "platform":
		if !r.is("reel:train") {
			if xs := strings.Split(r.g.F["pick:train"], "\n"); len(xs) > 1 {
				want := r.key(xs[0])
				for _, k := range xs {
					if x := r.key(k); x != nil && want != nil && named(x.Name, said) {
						if x.Minutes == want.Minutes {
							r.say("“%d minutes to the second,” says the stationmaster, and blows a whistle. Somebody runs. The train takes them. On the bench where they were sitting is something they did not have when they came.", x.Minutes)
							r.reel("train")
						} else {
							r.say("The stationmaster looks at the watch, and at you, and at the watch. “They'd miss it,” they say. “Or they'd miss the end, which is worse.” The *dial* at the cinema would know.")
						}
						return
					}
				}
			}
		}
	case "lost":
		if !r.is("reel:lost") && len(r.sitting()) == 0 {
			r.say("“%s,” writes the clerk. Then a long time in the back, with noises. “We haven't got that,” says the clerk. “We've had four people ask for it this week. Here. It's not the same, but it's round.”", upper1(said))
			r.reel("lost")
			return
		}
	case "books", "corridor", "lobby":
		if r.at() == "books" && !r.is("reel:page") {
			r.put("page in " + said)
			return
		}
		if r.thing(said) != nil {
			if r.at() == "lobby" {
				r.say("“Could be,” says the porter. “Would you mind? It's up the stairs. *Knock* first.”")
			} else {
				r.knock(said)
			}
			return
		}
	case "end":
		r.fortune(said)
		return
	case "shelter":
		if r.is("away") {
			r.back(said)
			return
		}
	case "under":
		r.pleading()
		return
	case "shut":
		if !r.is("sign") {
			r.naming(said)
			return
		}
	case "steps":
		r.say("You say it to the view. It is that kind of view.")
		return
	}
	r.mute = true
	r.say("You say it. It hangs in the air a moment and goes out to sea.")
}

func upper1(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (r *Run) eldest(said string) (right, wrong bool) {
	var best *core.Thing
	var got *core.Thing
	for _, k := range strings.Split(r.g.F["pick:record2"], "\n") {
		x := r.key(k)
		if x == nil {
			continue
		}
		if best == nil || x.Year < best.Year {
			best = x
		}
		if named(x.Name, said) {
			got = x
		}
	}
	return got != nil && got.Year == best.Year, got != nil
}

func (r *Run) talk(rest string) {
	rest = strings.TrimPrefix(strings.TrimPrefix(rest, "to "), "with ")
	who := bare(rest)
	if r.isleTalk(who) {
		return
	}
	if r.barTalk() {
		return
	}
	switch at := r.at(); {
	case at == "boathouse":
		r.pick("boatman", "“A boat that's gone and come back is the best sort,” says the boatman. “You know something about it.” He nods at the *moorings*.", "“I write down what goes,” he says. “Not why. If I wrote down why, nobody'd ever let me help them carry.”", "“Folk always ask me if they should,” he says. “I say, it'll be in the *ledger* either way. Nice clear hand.”", "“Tide goes out,” says the boatman. “You don't mark it out of ten.”")
	case at == "end":
		r.fortune(strings.TrimPrefix(strings.TrimPrefix(who, "machine "), "about "))
	case at == "under":
		r.pleading()
	case at == "foyer" && strings.Contains(who, "halloran"):
		r.pick("halloran", "“I've seen the first ten minutes of everything,” says Mrs Halloran. “I make up the rest. Mine are kinder.”", "“The projectionist? Went out to put a new lamp in the lighthouse. Took the old one out first, you see. Then the tide came in.” She looks at her tickets. “It's been a while.”", "“There was a film,” she says. “Never finished. Seven reels, and he hid every one of them, because he could not decide about the ending. I told him, love, nobody can.”")
	case at == "records":
		r.pick("gus", "“People come in and hum,” says Gus. “I love that. It's the bravest thing people do.”", "“That projectionist used to come in for the quiet ones,” says Gus. “He said a film is just a record you can see out of.”")
	case at == "platform":
		r.pick("master", "“All of them are on time,” says the stationmaster. “It is the time that is late.”", "“Tickets are a *penny*. We don't ask where to. People don't like it when you ask.”")
	case at == "lobby":
		r.pick("porter", "“It's a big hotel,” says the porter. “Everyone's in. Hardly anybody's been visited.”", "“There used to be a manager,” says the porter. “There still is. That's why I'm down here.”")
	case at == "lost":
		if xs := r.sitting(); len(xs) > 0 && !strings.Contains(who, "clerk") {
			w := xs[0]
			for _, y := range xs {
				if named(y.x.Name, who) {
					w = y
				}
			}
			r.say("“Do you know what happens?” asks %s. You say you don't. “No,” they say. “Nobody does. It's minute %d. It has been minute %d since %s. It's a *good* minute, mind.”", w.look, w.n, w.n, since(w.x.Last, r.Now))
			return
		}
		r.pick("clerk", "“You'd be amazed what people leave,” says the clerk. “Halfway, mostly.”", "“A gentleman came for the reels once,” says the clerk. “I said I'd only the one. He said, good, keep it till somebody's sorry to go.”")
	case at == "books":
		r.pick("seller", "The bookseller holds up the finger again. It means *two more pages*. It has always meant that.", "“The *endings* are downstairs,” says the bookseller. “People go down for a quick look and we find them days later. Leave by going *up*.”")
	case at == "shelter":
		if r.is("away") {
			r.back(who)
			return
		}
		r.pick("woman", "“You've been in there a good while,” says the woman, nodding at the whole town. “It'll keep. Have a look at the *errands*.”", "“I used to go out,” she says. “Then I found out you could come back.”")
	case r.catHere() && strings.Contains(who, "cat"):
		r.say("The cat closes its eyes, which is a whole paragraph.")
	default:
		r.mute = true
		r.say("Nobody here answers to that.")
	}
}

// pick says the next of a few lines, and stays on the last.
func (r *Run) pick(who string, lines ...string) {
	r.mute = r.mute || r.Told && r.long // something was really said to them, and there is somebody who can answer it
	n := r.num("talk:" + who)
	r.set("talk:"+who, fmt.Sprint(n+1))
	r.say(lines[min(n, len(lines)-1)])
}

func since(t *time.Time, now time.Time) string {
	if t == nil {
		return "nobody remembers when"
	}
	switch d := int(now.Sub(*t).Hours() / 24); {
	case d < 2:
		return "yesterday"
	case d < 40:
		return fmt.Sprintf("%d days ago", d)
	case d < 700:
		return fmt.Sprintf("%d months ago", max(2, d/30))
	default:
		return fmt.Sprintf("%d years ago", d/365)
	}
}

func (r *Run) give(rest string) {
	at := r.at()
	if at == "lost" {
		if !r.has("ticket") {
			r.say("You would need something to give them. A *ticket* somewhere. The station sells them.")
			return
		}
		xs := r.sitting()
		if len(xs) == 0 {
			r.say("There is nobody waiting.")
			return
		}
		w := xs[0]
		if len(xs) > 1 {
			w.n = 0
			for _, y := range xs {
				if _, who, ok := strings.Cut(rest, " to "); ok && named(y.x.Name, who) || !ok && named(y.x.Name, rest) {
					w = y
				}
			}
			if w.n == 0 {
				r.say("To which of them? *Give the ticket to* and then the name of what they are from.")
				return
			}
		}
		r.set("in:ticket", "")
		r.set("waits:"+w.x.Work, "went off")
		r.say("You hold out the ticket. %s: that is who takes it. They look at it, and at you, and you say that it was not their fault. It was a Tuesday. “Oh,” they say. “It was *good*, though. The %d minutes.” It was. They go out through the door to the platform and do not look round, and it is a surprisingly good exit.", upper1(strings.Split(w.look, ",")[0]), w.n)
		r.say("(Nothing on your shelves has changed. You can still finish %s any time you like.)", q(w.x.Name))
		r.reel("lost")
		return
	}
	if at == "under" && (strings.Contains(rest, "list") || strings.Contains(rest, "pencil")) {
		r.cross("list")
		return
	}
	if (at == "records" || at == "books" || at == "foyer") && r.has("shell") && strings.Contains(rest, "shell") {
		r.say("They hold it to their ear for a long time, and hand it back carefully. “It's for you,” they say.")
		return
	}
	if at == "end" && strings.Contains(rest, "penny") {
		r.put("penny in machine")
		return
	}
	r.mute = true
	r.say("It is a kind thought. Nobody takes you up on it.")
}

func (r *Run) put(rest string) {
	at := r.at()
	switch {
	case at == "books" && !r.is("reel:page") && (strings.Contains(rest, "page") || strings.HasPrefix(rest, "it ")):
		_, to, ok := strings.Cut(rest, " in ")
		if !ok {
			_, to, ok = strings.Cut(rest, " into ")
		}
		if !ok {
			_, to, ok = strings.Cut(rest, " back in ")
		}
		if to = bare(to); !ok || to == "" {
			r.say("In which of them?")
			return
		}
		had := r.g.F["pick:page"]
		if !strings.Contains(had, "\n") {
			had = r.g.F["pick:page2"]
		}
		for i, k := range strings.Split(had, "\n") {
			if x := r.key(k); x != nil && named(x.Name, to) {
				if i == 0 {
					r.say("It goes in as if the book had been holding its breath. The bookseller looks up for the first time in what may be years. “Thank you,” says the bookseller. “I *wondered* how he got from the one place to the other.” Between two shelves something round has been used as a bookend.")
					r.reel("page")
				} else {
					r.say("You try it. The book closes on your fingers, not hard. Not one of its own.")
				}
				return
			}
		}
		r.say("That one isn't on the shelf in front of you.")
	case at == "end" && strings.Contains(rest, "penny"):
		if !r.has("penny") {
			r.say("You have no penny.")
			return
		}
		r.set("in:penny", "")
		r.set("fed", "1")
		r.say("The *penny* goes down, and down, and there is a clunk. The half man opens his eyes. *Ask* him something.")
	case at == "lamp" && (strings.Contains(rest, "reel") || strings.Contains(rest, "film")):
		r.finale()
	case at == "booth" && strings.Contains(rest, "reel"):
		r.say("It would run, but there is no lamp in this one. There is a *note* about that.")
	case at == "laundrette":
		r.small("wash", "put", rest)
	default:
		if t := r.portable(bare(strings.Split(rest, " in ")[0]), "you"); t != "" {
			r.drop(t)
			return
		}
		r.mute = true
		r.say("It does not seem to go there.")
	}
}

func (r *Run) open(obj string, unlock bool) {
	switch at := r.at(); {
	case at == "passage" && (obj == "" || strings.Contains(obj, "shop") || strings.Contains(obj, "door")):
		r.move("in")
	case at == "corridor" || at == "lobby" && r.thing(obj) != nil:
		if at == "lobby" {
			r.say("The rooms are *up* the stairs.")
			return
		}
		r.knock(strings.TrimPrefix(obj, "door to "))
	case strings.HasPrefix(at, "room:"):
		r.through(strings.TrimPrefix(obj, "door to "))
	case at == "booth" && strings.Contains(obj, "window"):
		if r.score("moth", 10) {
			r.say("You open the little window. The *moth* goes out over all those empty seats, up through the beam that is not there, and settles on the exact middle of the screen. It has got in. It looks very small, and extremely pleased.")
		} else {
			r.say("It is open. There is a moth on the screen, being the whole programme.")
		}
	case at == "flat" && strings.Contains(obj, "window"):
		r.examine("window")
	case strings.Contains(obj, "umbrella") && r.has("umbrella"):
		r.say("You open the *umbrella*. It is not raining. For a second, all the same, you can hear it.")
	default:
		r.mute = true
		r.say("It is not that kind of thing, or not that kind of day.")
	}
}

func (r *Run) knocking(obj string) {
	switch at := r.at(); {
	case at == "corridor":
		r.knock(strings.TrimPrefix(obj, "door to "))
	case strings.HasPrefix(at, "room:"):
		r.through(obj)
	case at == "passage":
		r.say("You knock. After a while, from inside, somebody knocks back. It is probably the echo.")
	case at == "lobby":
		r.say("The rooms are *up*.")
	default:
		r.say("You knock. Nobody was expecting it, least of all the thing you knocked on.")
	}
}

func (r *Run) turn(rest string) {
	at := r.at()
	n := 0
	for _, w := range strings.Fields(rest) {
		if x, err := strconv.Atoi(w); err == nil {
			n = x
		}
	}
	switch {
	case at == "foyer" && (strings.Contains(rest, "dial") || n > 0):
		if n <= 0 || n > 1200 {
			r.say("To how many minutes? The rim goes all the way round to a very long night.")
			return
		}
		bs := r.Fits(n)
		var ls []string
		for _, b := range bs[:min(5, len(bs))] {
			var ns []string
			for _, p := range b.Films {
				ns = append(ns, "*"+p.Name+"*")
			}
			ls = append(ls, fmt.Sprintf("• %s: %d minutes. %s", and(ns), b.Minutes, b.Say))
		}
		for _, k := range strings.Split(r.g.F["pick:train"], "\n") { // it knows about the trains
			if x := r.key(k); x != nil && x.Minutes == n {
				ls = append(ls, fmt.Sprintf("• *%s*: %d minutes, exactly. Somebody at the station would like to know that.", x.Name, n))
			}
		}
		if len(ls) == 0 {
			r.say("The dial ticks round to %d and stays there, humming. Nothing in the house fits that. “Have you thought about a walk?” says Mrs Halloran.", n)
			return
		}
		r.say("The dial ticks round to %d. A strip of card comes out:", n)
		for _, l := range ls {
			r.say(l)
		}
	case at == "lamp":
		r.finale()
	case strings.Contains(rest, "light") || strings.Contains(rest, "lamp"):
		r.say("The lamp flickers, to show willing.")
	case strings.Contains(rest, "sound") || strings.Contains(rest, "music"):
		r.mute = true
		r.say("(Sound has its own switch, next to where you type. *Quiet* always works.)")
	case strings.Contains(rest, "television") && at == "lobby":
		r.say("“I'd leave it,” says the porter. “It gets lonely.”")
	default:
		r.mute = true
		r.say("It turns, a little, out of politeness.")
	}
}

func (r *Run) wait() {
	r.set("tide", fmt.Sprintf("%d %d", map[bool]int{false: 1}[r.low()], r.num("moves")))
	if r.low() {
		r.say("You wait. The sea goes out, the way people leave a room when they do not want to wake somebody. There is a lot more beach than there was.")
	} else {
		r.say("You wait. The sea comes in and puts everything back under itself.")
	}
	if r.at() == "under" && !r.low() {
		r.say("Water comes in over your shoes, very tactful about it. You go up.")
		r.go_("beach")
	} else if r.at() == "causeway" && !r.low() {
		r.say("You make it to the lighthouse with wet feet.")
		r.go_("lighthouse")
	}
}

func (r *Run) sit(first string) {
	switch r.at() {
	case "house":
		if x := r.tune("house"); x != nil && !r.is("lit") {
			r.say("You sit in the warm one. The curtain opens, on nothing, beautifully, and closes again. You feel you ought to clap.")
		} else {
			r.say("You sit in the warm one. It is an excellent seat.")
		}
	case "hill", "promenade", "shelter", "steps":
		if r.score("bench", 5) {
			r.say("You sit down. Nothing happens. It goes on not happening for some time, at its own pace, and you notice that your shoulders have come down.")
		} else {
			r.say("You sit. It is still here.")
		}
	case "flat":
		r.say("The chair has the shape of you in it already. You sit until the light on the wall has moved a hand's width.")
	default:
		r.say("You make yourself comfortable, as far as the place allows.")
	}
}

func (r *Run) write(raw string) {
	r.say("There is a real pen for that. In the *post office*, the one in the town and not only the one in here, you can leave a letter for a day or for a person.")
}

func (r *Run) cross(obj string) {
	if r.at() != "under" || r.is("reel:tide") {
		r.say("There is nothing here to cross out.")
		return
	}
	if !r.is("asked list") && !strings.Contains(obj, "list") && !named(r.returning(), obj) && obj != "it" && obj != "" {
		r.say("Cross out what?")
		return
	}
	if !r.has("pencil") {
		r.say("You pat your pockets for something to write with. He pats his, to help. Nothing. There must be a *pencil* somewhere in this town. Somewhere people write things.")
		return
	}
	r.say("You take his *list*, and the pencil from behind your ear, and draw one line through %s. It makes a small sound. He looks at the paper for a long time.", q(r.returning()))
	r.say("“Nobody ever did that,” he says. “They always just threw it away. And it was *on the list*. So I went and got it again.” He puts the crate down. He looks at his hands, which are empty, and turns them over, and back. “Can I go home?”")
	if n := r.num("crated"); n > 0 {
		r.score("crates", 5)
	}
	r.say("You say that he can. In the crate, under all that straw, there was never a film at all.")
	r.reel("tide")
	r.score("man", 15)
}

func (r *Run) pleading() {
	if r.is("reel:tide") {
		r.say("You say it to the water. It is a very good listener.")
		return
	}
	r.set("asked list", "1")
	r.pick("man", "“It's on the *list*,” says the man, and shows you. It is on the list.", "“I know you threw it away,” he says. “I saw. I went and got it again. It's no trouble.” It has clearly been a lot of trouble.", "“If it were *crossed out*,” he says slowly, like somebody hearing his own idea, “I wouldn't have to.”")
}

func (r *Run) naming(said string) {
	said = strings.TrimSpace(said)
	if r.at() != "shut" {
		r.mute = true
		r.say("Nothing here is waiting for a name.")
		return
	}
	for _, p := range []string{"it ", "shop ", "the shop ", "this "} {
		if _, rest, ok := cutFold(said, p); ok && rest != "" {
			said = rest
		}
	}
	if said == "" || strings.EqualFold(said, "it") || strings.EqualFold(said, "shop") {
		r.set("asked name", "1")
		r.say("What should it say over the door? Type it just as it ought to be painted.")
		return
	}
	if len([]rune(said)) > 40 {
		said = string([]rune(said)[:40])
	}
	r.set("sign", said)
	r.say("You say it out loud, to hear how it sounds in here. Outside, somebody puts a ladder against the wall. By the time you have gone to the window they have finished, and the paint is wet, and it says %s.", q(said))
	r.score("sign", 10)
	r.say("(It says so in the town as well. Look over the door.)")
}

func (r *Run) fortune(ask string) {
	if !r.is("fed") {
		r.say("The half man keeps his eyes shut. A card says ONE PENNY. He has his principles, or half of them.")
		return
	}
	if ask == "" || ask == "him" || ask == "machine" {
		r.say("Ask him what?")
		return
	}
	r.set("fed", "")
	r.set("in:penny", "end")
	f := r.Fortune(ask)
	if f == nil {
		r.say("His jaw moves. Nothing comes out. He has nothing to go on yet.")
		return
	}
	r.say("His hand moves over the cards, and stops, and one drops into the tray. It says only: *%s*.", f.Name)
	r.say("The *penny* drops out again underneath. He never keeps them.")
	r.score("fortune", 5)
}

func (r *Run) newspaper() {
	p := r.Town.Paper
	if p == nil {
		r.say("The rack is empty. Nothing has happened yet.")
		return
	}
	for _, i := range p.Items[:min(3, len(p.Items))] {
		r.say("• %s. %s", strings.ToUpper(i.Head), i.Text)
	}
	if len(p.Poem) == 3 {
		r.say("At the bottom, a poem: *%s* / *%s* / *%s*", p.Poem[0].Name, p.Poem[1].Name, p.Poem[2].Name)
	}
}

// finale runs the film at last. It is cut from things this person has really finished, and what they wrote about them.
func (r *Run) finale() {
	if r.at() != "lamp" {
		r.say("Not here.")
		return
	}
	n := r.g.Reels()
	if n < len(reels) {
		r.say("The *projector* has room for seven reels. You have %s. It would run, and stop in the middle, and leave somebody sitting there. You know a place full of those.", map[bool]string{true: "none", false: fmt.Sprint(n)}[n == 0])
		return
	}
	first := !r.is("lit")
	r.set("lit", "1")
	r.score("light", 50)
	c := &Cue{Kind: "film", Seed: r.g.ID, Name: "The last film", Told: []string{}}
	var xs []core.Thing
	for _, x := range r.Things {
		if x.Done && !x.Heavy && x.Kind != model.Music {
			xs = append(xs, x)
		}
	}
	slices.SortFunc(xs, func(a, b core.Thing) int { return b.Nights - a.Nights })
	xs = xs[:min(len(xs), 24)]
	xs = mixed(xs, r.g.ID, "film")
	xs = xs[:min(len(xs), 9)]
	for _, x := range xs {
		if r.Can(x.Key, "clip") {
			c.Reel = append(c.Reel, x.Key)
		}
	}
	if x := r.tune("film"); x != nil {
		c.Key = x.Key
	}
	for _, e := range r.Evenings {
		if e.Line != "" {
			c.Told = append(c.Told, long(e.Day)+". "+e.Line)
		}
	}
	d := seed(r.g.ID, "told")
	d.Shuffle(len(c.Told), func(i, j int) { c.Told[i], c.Told[j] = c.Told[j], c.Told[i] })
	c.Told = c.Told[:min(6, len(c.Told))]
	r.cue = c
	if first {
		r.say("You thread the seven reels, one after another, and it turns out that they were always one. There is no switch. You just stop holding the wheel.")
		r.say("The light goes out over the water. It goes over the beach, and the pier with all its letters, and the hotel, and as it crosses the street every window it touches comes on: %s.", r.windows())
		r.say("It is not a very good film. It has no story to speak of. There is a door, and a train, and somebody reading, and the sea, and somebody waiting, and a song, and between them, for a second each, a hundred evenings, and you were in all of them.")
		r.say("At the end it says, in pencil, on the film itself: “Could not decide about the ending. Left it running.”")
		r.say("*The lighthouse is lit.* It will stay lit. You can see it from everywhere, even from outside of this.")
		r.say("(Down at the *boathouse* somebody has seen it too, and is getting a boat ready.)")
		return
	}
	r.say("You run it again. It is a little different. They always are.")
}

func (r *Run) windows() string {
	var ns []string
	for i := len(r.Evenings) - 1; i >= 0 && len(ns) < 5; i -= 1 + len(r.Evenings)/7 {
		if n := q(r.Evenings[i].Name); !slices.Contains(ns, n) {
			ns = append(ns, n)
		}
	}
	if len(ns) == 0 {
		return "dark ones, all of them, waiting, which is also something"
	}
	return and(ns)
}

// Moon is the real one.
func Moon(t time.Time) (float64, string) {
	d := t.Sub(time.Date(2000, 1, 6, 18, 14, 0, 0, time.UTC)).Hours() / 24 / 29.530588853
	p := d - math.Floor(d)
	return p, []string{"new", "a thin crescent, growing", "a half, growing", "nearly full", "full", "a little past full", "a half, going", "a thin crescent, going"}[int(p*8+.5)%8]
}
