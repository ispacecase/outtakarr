package tale

import (
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
)

// One house can have several people in it, each with a town of their own. Nobody meets anybody until both have signed
// the guest book at the hotel, and then only this much: whose lamp is where out of doors, what they called the shop,
// and what they put in a bottle. Never which room they are in, because a room is a title.
type Other struct {
	Name    string
	Place   string // a street or a shop, or nothing when they are somewhere that would say too much
	Lit     bool
	Sign    string
	Bottles map[string]string // by id
}

// Signed is what one game shows to the others, or nothing at all.
func Signed(name string, g *Game, now time.Time) *Other {
	if g.F["signed"] == "" {
		return nil
	}
	o := &Other{Name: name, Lit: g.F["lit"] != "", Sign: g.F["sign"], Bottles: map[string]string{}}
	if len(g.Log) > 0 && now.Sub(g.Log[len(g.Log)-1].At) < 20*time.Minute && places[g.F["at"]].name != "" {
		o.Place = g.F["at"]
	}
	for k, v := range g.F {
		if id, ok := strings.CutPrefix(k, "bottle:"); ok && v != "" {
			o.Bottles[id] = v
		}
	}
	return o
}

func (r *Run) sign() {
	switch {
	case r.at() != "lobby":
		r.say("There is a guest book for that, at the hotel.")
	case r.is("signed"):
		r.set("signed", "")
		r.say("You rule a neat line through your name. “As you like,” says the porter, and means it. Nobody in the house can see you about the town now.")
	default:
		r.set("signed", "1")
		r.say("You write your name. The porter blots it. From now on others in the house who have signed can see your lamp when you are out in the town, and what you put in a *bottle*. Not which room you are in. Not what you have watched. *Sign* again to cross it out.")
	}
}

func (r *Run) lamps() {
	if !r.is("signed") {
		return
	}
	for _, o := range r.Others {
		if o.Place == r.at() {
			r.own = true
			r.say("%s is here. That is, there is a small warm lamp here that is theirs. It seems glad.", o.Name)
		}
	}
	switch r.at() {
	case "beach":
		if o, _, _ := r.washed(); o != nil {
			r.say("There is a *bottle* at the edge of the water, with something in it.")
		}
	case "passage":
		for _, o := range r.Others {
			if o.Sign != "" {
				r.own = true
				r.say("In %s's town the shop is called %s. You can see it if you half close your eyes.", o.Name, q(o.Sign))
			}
		}
	}
}

func (r *Run) washed() (*Other, string, string) {
	for i, o := range r.Others {
		for _, id := range keys(o.Bottles) {
			if !r.is("found:" + id) {
				return &r.Others[i], id, o.Bottles[id]
			}
		}
	}
	return nil, "", ""
}

func (r *Run) bottle(raw string) {
	low := strings.ToLower(raw)
	i := strings.Index(low, "bottle")
	said := ""
	if i >= 0 {
		said = strings.TrimSpace(strings.TrimLeft(raw[min(len(raw), i+6):], " :,"))
	}
	writes := slices.Contains([]string{"write", "put", "send", "throw", "say"}, strings.Fields(low + " x")[0])
	if !writes {
		if r.at() == "beach" && r.is("signed") {
			if o, id, text := r.washed(); o != nil {
				r.set("found:"+id, "1")
				r.own = true // somebody in the house wrote it, to somebody in the house
				r.say("You work the cork out. It is from %s. “%s”", o.Name, text)
				return
			}
		}
		r.say("Empty, apart from the sound of the sea, a size too small. (You could *write bottle:* and then whatever you like, and throw it in.)")
		return
	}
	if !slices.Contains([]string{"beach", "pier", "end", "promenade", "boathouse"}, r.at()) {
		r.say("You would need to be near the water.")
		return
	}
	if !r.is("signed") {
		r.say("You could. But nobody would know who it was from: you have not signed the *guest book* at the hotel.")
		return
	}
	if said == "" {
		r.say("What should it say? *Write bottle:* and then the words.")
		return
	}
	if rs := []rune(said); len(rs) > 240 {
		said = string(rs[:240])
	}
	r.set("bottle:"+core.NewID()[:10], said)
	r.say("You push the cork in and throw it as far as you can. It goes %s. Whoever signed the book will find it on the beach, one of these days.", []string{"further than you would have thought", "about four metres, and then has a think, and goes", "up, and glints, and then is part of the sea"}[r.num("moves")%3])
}
