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

// Lighting the lighthouse is where the game begins to go on for ever. From then on there is always another island, made
// for a title nobody has sailed for yet, and new things on the shelves are the first the boat makes for. When every
// title has had its island the boat starts again, and no crossing comes out like an earlier one.

type voyage struct {
	n       int
	isle    *Isle
	a, b, c core.Thing
	ask     string
	is      []string // the names that will do
	among   []core.Thing
	cue     *Cue
	room    string
}

func (r *Run) sail() {
	if !r.is("lit") {
		r.say("“Not in the dark,” says the *boatman*. “I'd never find the way back. There used to be a light.” He looks out at the *lighthouse* for longer than he meant to.")
		return
	}
	if n := r.num("voyage"); n > 0 && r.g.F[fmt.Sprintf("isle:%d:done", n)] == "" && r.isle(strings.Split(r.g.F[fmt.Sprint("isle:", n)], "\n")[0]) != nil {
		r.ashore(n) // nobody has been helped there yet
		return
	}
	n := r.num("voyage") + 1
	var had = map[string]int{}
	was := []string{}
	for i := 1; i < n; i++ {
		p := strings.Split(r.g.F[fmt.Sprint("isle:", i)], "\n")
		was = append(was, p[0])
		if len(p) > 1 {
			had[p[1]]++
		}
	}
	var xs []core.Thing
	for _, x := range r.Things {
		if x.Key != "" && !x.Heavy {
			xs = append(xs, x)
		}
	}
	if len(xs) == 0 {
		r.say("“Where to?” says the *boatman*. You look at your shelves together. “We'll wait until there's something on them,” he says. “It's what we steer by.”")
		return
	}
	xs = mixed(xs, r.g.ID, "voyage", n)
	new := func(x core.Thing) int {
		if x.Added != nil && r.Now.Sub(*x.Added) < 21*24*time.Hour {
			return 1
		}
		return 0
	}
	slices.SortStableFunc(xs, func(a, b core.Thing) int {
		if d := had[a.Key] - had[b.Key]; d != 0 {
			return d
		}
		return new(b) - new(a)
	})
	a := xs[0]
	all := mixed2(slices.Concat(isles, r.Isles), r.g.ID, "isle", n)
	fit := func(i *Isle) (s int) {
		if slices.Contains(i.Likes, a.Kind) {
			s += 2
		}
		for _, m := range a.Motifs {
			if slices.Contains(i.Likes, m) {
				s += 3
			}
		}
		if j := slices.Index(was[max(0, len(was)-len(all)+2):], i.ID); j >= 0 {
			s -= 20
		}
		return s
	}
	slices.SortStableFunc(all, func(x, y *Isle) int { return fit(y) - fit(x) })
	keys := []string{all[0].ID, a.Key}
	for _, d := range r.doors(a.Key) {
		keys = append(keys, d.to.Key)
	}
	for _, x := range xs[1:] {
		if len(keys) < 4 && !slices.Contains(keys, x.Key) {
			keys = append(keys, x.Key)
		}
	}
	r.set("voyage", fmt.Sprint(n))
	r.set(fmt.Sprint("isle:", n), strings.Join(keys[:min(4, len(keys))], "\n"))
	if new(a) == 1 {
		r.say("“Something's come in lately,” says the *boatman*. “%s. That'll have made an island.” He says it as if everybody knew that.", q(a.Name))
	}
	r.ashore(n)
}

// back sails to an island that is on the chart already.
func (r *Run) back2(name string) {
	name = bare(strings.TrimPrefix(strings.TrimPrefix(name, "back "), "to "))
	for i := r.num("voyage"); i > 0 && r.is("lit"); i-- {
		if v := r.voyage(i); v != nil && named(v.isle.Name, name) {
			r.ashore(i)
			return
		}
	}
	r.say("“That's not on the *chart*,” says the boatman. “Not yet.” (*Sail* by itself goes somewhere new.)")
}

func mixed2[T any](xs []T, by ...any) []T {
	out := slices.Clone(xs)
	seed(by...).Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

func (r *Run) ashore(n int) {
	v := r.voyage(n)
	if v == nil {
		r.say("“Funny,” says the *boatman*. “It was here.” Islands do that, when what they were made of has gone.")
		return
	}
	w := seed(r.g.ID, "crossing", n, r.num("moves"))
	r.say([]string{
		"The boat goes out past the lighthouse. The light comes over you, and again, and after a while you notice that you have been steering by the dark parts.",
		"It is a small engine with a big opinion of itself. The town goes down behind you until it is only the light.",
		"Nobody talks. The boatman hums something you nearly know. Then there is a shape ahead that was not there before.",
		"There is fog, and then there is an island in it, looking as if you had walked in without knocking.",
		"You ask how far it is. “It's as far as that,” says the boatman, and it is.",
	}[w.IntN(5)])
	r.set("at", fmt.Sprintf("isle:%d:%s", n, v.isle.Land))
	r.look(true)
}

// voyage works out an island again from the little that was written down about it.
func (r *Run) voyage(n int) *voyage {
	p := strings.Split(r.g.F[fmt.Sprint("isle:", n)], "\n")
	v := &voyage{n: n, isle: r.isle(p[0])}
	if v.isle == nil {
		return nil
	}
	var xs []core.Thing
	for _, k := range p[1:] {
		if x := r.key(k); x != nil {
			xs = append(xs, *x)
		}
	}
	if len(xs) == 0 {
		return nil
	}
	for len(xs) < 3 {
		xs = append(xs, xs[0])
	}
	v.a, v.b, v.c = xs[0], xs[1], xs[2]
	return v
}

func (r *Run) here() *voyage {
	p := strings.SplitN(r.at(), ":", 3)
	if len(p) != 3 || p[0] != "isle" {
		return nil
	}
	n := 0
	fmt.Sscan(p[1], &n)
	v := r.voyage(n)
	if v == nil || v.isle.Rooms[p[2]] == nil {
		return nil
	}
	v.room = p[2]
	return v
}

func (v *voyage) fill(s string) string {
	return strings.NewReplacer("{A}", "*"+v.a.Name+"*", "{B}", "*"+v.b.Name+"*", "{C}", "*"+v.c.Name+"*", "{ask}", v.ask).Replace(s)
}

func (r *Run) island(v *voyage) {
	if r.lamplight() {
		return
	}
	m := v.isle.Rooms[v.room]
	for _, p := range strings.Split(v.fill(m.Text), "\n") {
		r.say(p)
	}
	if v.room == v.isle.Land {
		r.say("The *boat* is waiting. (*Sail* to go home.)")
	}
	if m.Ask == "" {
		return
	}
	if r.g.F[fmt.Sprintf("isle:%d:done", v.n)] != "" {
		return
	}
	r.riddle(v)
	r.say(v.fill(m.Ask))
	r.cue = v.cue
}

// riddle asks something about the player's own shelves. Which sort depends on what they have, and on the crossing.
func (r *Run) riddle(v *voyage) {
	d := seed(r.g.ID, "riddle", v.n)
	var xs []core.Thing
	for _, x := range r.Things {
		if x.Key != "" && !x.Heavy && x.Key != v.a.Key && words(x.Name) != words(v.a.Name) {
			xs = append(xs, x)
		}
	}
	xs = mixed(xs, r.g.ID, "among", v.n)
	some := func(ok func(core.Thing) bool) (out []core.Thing) {
		had := map[string]bool{}
		for _, x := range xs {
			if ok(x) && !had[words(x.Name)] && len(out) < min(2+v.n/6, 5) {
				had[words(x.Name)] = true
				out = append(out, x)
			}
		}
		return out
	}
	a := v.a
	v.is = []string{a.Name}
	among := func(o []core.Thing) string {
		v.among = append(slices.Clone(o), a)
		return titles(mixed(v.among, r.g.ID, "order", v.n))
	}
	kind := map[string]string{model.Movie: "film", model.Show: "show", model.Music: "music", model.Book: "book"}[a.Kind]
	var can []func() bool
	add := func(f func() bool) { can = append(can, f) }
	add(func() bool { // the letters the wind took
		if len([]rune(a.Name)) < 6 {
			return false
		}
		v.ask = fmt.Sprintf("All that is left of it is this: %s.", holes(a.Name, fmt.Sprint(r.g.ID, v.n)))
		return true
	})
	add(func() bool { // the first letters
		ws := strings.Fields(words(a.Name))
		o := some(func(x core.Thing) bool { return true })
		if len(ws) < 3 || len(o) < 2 {
			return false
		}
		s := ""
		for _, w := range ws {
			s += strings.ToUpper(string([]rune(w)[:1])) + ". "
		}
		v.ask = fmt.Sprintf("It was monogrammed: %s It is a %s, if that helps.", s, kind)
		return true
	})
	add(func() bool { // stirred
		ws := strings.Fields(words(a.Name))
		i := 0
		for j, w := range ws {
			if len(w) > len(ws[i]) {
				i = j
			}
		}
		if len(ws) == 0 || len(ws[i]) < 5 {
			return false
		}
		rs := []rune(ws[i])
		d.Shuffle(len(rs), func(i, j int) { rs[i], rs[j] = rs[j], rs[i] })
		if string(rs) == ws[i] {
			return false
		}
		ws[i] = string(rs)
		v.ask = fmt.Sprintf("The letters got wet. It says “%s” now.", upper1(strings.Join(ws, " ")))
		return true
	})
	add(func() bool { // which came first
		o := some(func(x core.Thing) bool { return x.Year > 0 && x.Year != a.Year })
		if a.Year == 0 || len(o) < 2 {
			return false
		}
		v.ask = fmt.Sprintf("Which of these came first: %s?", among(o))
		x := slices.MinFunc(v.among, func(x, y core.Thing) int { return x.Year - y.Year })
		v.is = nil
		for _, y := range v.among {
			if y.Year == x.Year {
				v.is = append(v.is, y.Name)
			}
		}
		return true
	})
	add(func() bool { // the longest
		o := some(func(x core.Thing) bool { return x.Kind == model.Movie && x.Minutes > 0 && x.Minutes != a.Minutes })
		if a.Kind != model.Movie || a.Minutes == 0 || len(o) < 2 {
			return false
		}
		v.ask = fmt.Sprintf("Which of these would keep somebody in their seat the longest: %s?", among(o))
		x := slices.MaxFunc(v.among, func(x, y core.Thing) int { return x.Minutes - y.Minutes })
		v.is = nil
		for _, y := range v.among {
			if y.Minutes == x.Minutes {
				v.is = append(v.is, y.Name)
			}
		}
		return true
	})
	add(func() bool { // a description
		o := some(func(x core.Thing) bool { return x.Kind == a.Kind })
		if len(o) < 2 || len(a.Motifs) == 0 && a.Year == 0 {
			return false
		}
		v.ask = fmt.Sprintf("This much is known: %s. It is one of %s.", r.clue(a), among(o))
		return true
	})
	add(func() bool { // what two things share
		for _, x := range r.doors(a.Key) {
			o := some(func(y core.Thing) bool { _, n := link(&a, &y); return n == 0 && y.Key != x.to.Key })
			if len(o) < 2 {
				continue
			}
			v.among = append(o, *x.to)
			v.is = []string{x.to.Name}
			why := x.why
			for _, m := range a.Motifs {
				if why == marks(m) {
					why = "with " + motif.Name(m) + " in both"
				}
			}
			why = strings.NewReplacer("with a brass plate: ", "with the same person behind both: ", "that was never really a wall: ", "and they were always one story: ", "with a star on it: ", "with the same face in both: ", " scratched into it", " on both").Replace(why)
			v.ask = fmt.Sprintf("Something belongs next to %s, %s. Is it %s?", q(a.Name), why, titles(mixed(v.among, r.g.ID, "beside", v.n)))
			return true
		}
		return false
	})
	add(func() bool { // why it checked in
		o := some(func(x core.Thing) bool { return x.Kind == a.Kind })
		if len(o) < 2 || a.Gist == "" {
			return false
		}
		v.ask = fmt.Sprintf("There is a page torn out of the hotel register. Under reason for stay it says: “%s” Is it %s?", hides(a.Gist, a.Name), among(o))
		return true
	})
	add(func() bool { // whose line it is
		o := some(func(x core.Thing) bool { return x.Kind == a.Kind })
		if len(o) < 2 || !a.Done || r.Line == nil {
			return false
		}
		s := r.Line(a.Key, fmt.Sprint(r.g.ID, v.n))
		if s == "" {
			return false
		}
		v.ask = fmt.Sprintf("Somebody said it here once, and it has been going round ever since: “%s” Is it from %s?", hides(s, a.Name), among(o))
		return true
	})
	media := func(what, say string) func() bool {
		return func() bool {
			o := some(func(x core.Thing) bool { return x.Kind == a.Kind })
			if len(o) < 2 || !r.Can(a.Key, what) || what == "clip" && !a.Done {
				return false
			}
			v.ask = fmt.Sprintf(say, among(o))
			v.cue = &Cue{Kind: what, Key: a.Key, Seed: fmt.Sprint(r.g.ID, v.n), Say: "If you would rather have it in words: " + r.clue(a) + "."}
			return true
		}
	}
	for range 2 { // these are the best ones
		add(media("song", "It goes like this. Is it %s?"))
		add(media("clip", "It looks like this. Is it %s?"))
		add(media("page", "There is only this page. Is it %s?"))
	}
	for _, i := range d.Perm(len(can)) {
		if v.cue, v.among = nil, nil; can[i]() {
			return
		}
	}
	v.is, v.among = []string{a.Name}, nil
	v.ask = fmt.Sprintf("It is %s, and %s.", map[string]string{model.Movie: "a film", model.Show: "a show", model.Music: "music", model.Book: "a book"}[a.Kind], r.clue(a))
}

// isleSay answers what somebody says on an island, and says whether it had anything to do with it.
func (r *Run) isleSay(said string) bool {
	v := r.here()
	if v == nil {
		return false
	}
	if r.dark() && r.inLamplight() {
		return false
	}
	m := v.isle.Rooms[v.room]
	k := fmt.Sprintf("isle:%d:done", v.n)
	if m.Ask == "" || r.is(k) {
		return false
	}
	r.riddle(v)
	for _, n := range v.is {
		if named(n, said) {
			r.set(k, "1")
			r.set("isles", fmt.Sprint(r.num("isles")+1))
			for _, p := range strings.Split(v.fill(m.Thanks), "\n") {
				r.say(p)
			}
			g := m.Gift
			for i := 2; r.is("in:" + g); i++ {
				g = fmt.Sprintf("%s %d", m.Gift, i)
			}
			r.set("in:"+g, "you")
			r.set("what:"+g, m.GiftLook)
			r.say("You have a *%s*.", g)
			switch r.num("isles") {
			case 1:
				r.say("(There is another island after this one. There always is. When something new comes onto your shelves, the boat will make for it first.)")
			case 10, 25, 50, 100, 200:
				r.say("(That is %d islands. The map at the boathouse has had to be put on a bigger wall.)", r.num("isles"))
			}
			return true
		}
	}
	for _, x := range v.among {
		if named(x.Name, said) {
			r.say("There is a pause of the sort people leave when they don't want to say no. Not that one.")
			return true
		}
	}
	if r.thing(said) != nil {
		r.say("They try it, quietly, to hear how it sounds. No. But you can see that they'd like that one too.")
		return true
	}
	return false
}

func (r *Run) isleSee(obj string) bool {
	v := r.here()
	if v == nil {
		return false
	}
	m := v.isle.Rooms[v.room]
	hit := func(k string) bool {
		return k == obj || k+"s" == obj || strings.TrimSuffix(k, "s") == obj || len(obj) > 3 && (strings.Contains(" "+obj+" ", " "+k+" ") || strings.Contains(" "+k+" ", " "+obj+" "))
	}
	for _, k := range keysOf(m.See) {
		if hit(k) {
			r.say(v.fill(m.See[k]))
			return true
		}
	}
	for _, k := range keysOf(m.Folk) {
		if hit(k) {
			r.say("They have noticed you noticing. You could *talk to the %s*.", k)
			return true
		}
	}
	if v.room == v.isle.Land && strings.Contains(obj, "boat") {
		r.say("It is where you left it. The boatman has got his feet up, and is reading %s upside down.", q(v.b.Name))
		return true
	}
	return false
}

func (r *Run) isleTalk(who string) bool {
	v := r.here()
	if v == nil {
		return false
	}
	m := v.isle.Rooms[v.room]
	fs := keysOf(m.Folk)
	for _, k := range fs {
		if who == "" || len(fs) == 1 || strings.Contains(who, k) || strings.Contains(k, who) {
			var ls []string
			for _, l := range m.Folk[k] {
				ls = append(ls, v.fill(l))
			}
			r.pick(fmt.Sprintf("%d:%s", v.n, k), ls...)
			return true
		}
	}
	return false
}

// boathouse is where the boat lies, and where the town keeps what it knows about leaving and coming back. It says what
// happened and nothing about it. Nobody here is thanked for letting go, or teased for keeping.
func (r *Run) boathouse() {
	r.say("Tar, rope, and a slip going down into the water. A *boatman* is painting a name on a boat, slowly. On a shelf lies the harbour *ledger*. A lamp is lit over the *moorings*, and in the dry, at the back, stand some old *trunks*.")
	switch n := r.num("isles"); {
	case !r.is("lit"):
		r.say("“She's sound,” says the boatman, of the boat. “It's the dark I don't like.”")
	case n == 0:
		r.say("“Well, *look* at that,” says the boatman. He means the light. “I could take you anywhere, now. Shall we *sail*?”")
	default:
		r.say("On the wall is a *chart* with %d island%s on it, and a great deal of blue. “*Sail*?” says the boatman.", n, map[bool]string{false: "s"}[n == 1])
	}
}

func (r *Run) boatSee(obj string) bool {
	h := r.Harbour
	switch {
	case strings.Contains(obj, "ledger"):
		if h == nil || len(h.Left) == 0 {
			r.say("Ruled, and dated, and empty so far. “Nothing's gone out,” says the boatman. He might be talking about the weather.")
			return true
		}
		r.say("What went, and when. That is all it says:")
		for _, x := range h.Left[:min(8, len(h.Left))] {
			s := fmt.Sprintf("• %s. %s", x.At.In(r.Now.Location()).Format("2 January 2006"), x.Name)
			if x.Part {
				s += ", one copy of it"
			}
			if x.By != "" {
				s += ". Seen off by " + x.By
			}
			r.say(s + ".")
		}
	case strings.Contains(obj, "mooring") || strings.Contains(obj, "lamp") && r.at() == "boathouse" || obj == "boats":
		if h == nil || len(h.Back) == 0 {
			r.say("Rings in the wall, with room at every one. The lamp is lit in any case. It is lit so that they can see it from out there.")
			return true
		}
		r.say("Boats that went out and came home. Each has its name on, freshly painted:")
		for _, x := range h.Back[:min(8, len(h.Back))] {
			r.say("• %s. Out %s, home %s.", x.Name, x.At.In(r.Now.Location()).Format("2 January 2006"), x.Home.In(r.Now.Location()).Format("2 January 2006"))
		}
		r.say("“You find out what a thing is when you go and get it back,” says the boatman, and paints.")
	case strings.Contains(obj, "trunk"):
		if h == nil || len(h.Kept) == 0 {
			r.say("Empty trunks, with good locks. They are not in any hurry.")
			return true
		}
		var ns []string
		for _, x := range h.Kept[:min(6, len(h.Kept))] {
			ns = append(ns, x.Name)
		}
		r.say("Things that have been here a long time: %s. Somebody has put lavender in. Still here, still yours.", and(ns))
	case strings.Contains(obj, "chart") || strings.Contains(obj, "map"):
		n := 0
		for i := r.num("voyage"); i > 0 && n < 12; i-- {
			if v := r.voyage(i); v != nil {
				n++
				r.say("• *%s*, where they knew about %s.", v.isle.Name, q(v.a.Name))
			}
		}
		if n == 0 {
			r.say("It is blue all over. “That's all sea, that is,” says the boatman. “As far as we know.”")
		}
	case strings.Contains(obj, "boatman") || strings.Contains(obj, "man"):
		r.say("He has painted the same boat every winter, and has never once said it needed it.")
	case strings.Contains(obj, "boat"):
		r.say("The name on it isn't finished. It says %s so far.", q(string([]rune(strings.ToUpper(r.Town.Pier.Title + "THE"))[:3])))
	default:
		return false
	}
	return true
}
