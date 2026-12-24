package tale

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

// The hotel bar keeps a stool for everybody who turns up on these shelves again and again. The stools are empty and
// stay that way: these are real people, and the game does not put words into their mouths.

type stool struct {
	name string
	in   []core.Thing
	made bool
}

func (r *Run) stools() (out []stool) {
	by := map[string]*stool{}
	for _, x := range r.Things {
		if x.Key == "" {
			continue
		}
		for _, t := range x.Ties {
			k, v, _ := strings.Cut(t, ":")
			if k != "by" && k != "with" {
				continue
			}
			if by[v] == nil {
				by[v] = &stool{name: v}
			}
			if s := by[v]; !slices.ContainsFunc(s.in, func(y core.Thing) bool { return y.Key == x.Key }) {
				s.in, s.made = append(s.in, x), s.made || k == "by"
			}
		}
	}
	for _, k := range keysOf(by) {
		out = append(out, *by[k])
	}
	slices.SortStableFunc(out, func(a, b stool) int { return len(b.in) - len(a.in) })
	few := 2
	if len(out) > 0 && len(out[0].in) < 2 { // a shelf of single things, or of books by different people
		few = 1
	}
	out = slices.DeleteFunc(out, func(s stool) bool { return len(s.in) < few })
	return out[:min(len(out), 7)]
}

func (r *Run) bar() {
	ss := r.stools()
	r.say("Dark wood, low lamps, and a *barman* polishing the same glass he was polishing the first time you came in, if there was a first time. Behind the bottles is a *mirror* with the whole room in it, slightly better lit.")
	if len(ss) == 0 {
		r.say("The stools have little brass plates on them, all blank. “Early days,” says the barman.")
		return
	}
	var ns []string
	for _, s := range ss {
		ns = append(ns, "*"+s.name+"*")
	}
	r.say("Each stool has a brass plate. They are for people who are upstairs more than once: %s. All of them are empty, and all of them are kept.", and(ns))
	r.say("One at the end says *yours*.")
}

func (r *Run) barSee(obj string) bool {
	if r.at() != "bar" {
		return false
	}
	switch {
	case strings.Contains(obj, "barman"):
		r.say("He has the look of somebody who has heard the ending of everything and told nobody.")
		return true
	case strings.Contains(obj, "mirror"):
		r.say("In the mirror every stool is taken. You turn round, and there is only the barman, and the door just closing.")
		return true
	case strings.Contains(obj, "yours") || obj == "my stool":
		r.say("It is exactly the right height. Somebody has worn a small groove in the footrail, and your shoe fits it.")
		return true
	case strings.Contains(obj, "glass"):
		r.say("Very clean by now.")
		return true
	}
	for _, s := range r.stools() {
		if named(s.name, obj) {
			r.say("%s is upstairs %s: in %s.", s.name, map[bool]string{true: "once", false: fmt.Sprintf("%d times", len(s.in))}[len(s.in) == 1], titles(s.in[:min(6, len(s.in))]))
			var not []core.Thing
			for _, x := range s.in {
				if x.Kind != model.Music && !x.Done && x.Last == nil && !x.Heavy {
					not = append(not, x)
				}
			}
			if len(not) > 0 && len(not) < len(s.in) {
				r.say("“You've not been up to %s,” says the barman, to the glass. “I only mention it.”", q(not[0].Name))
			}
			return true
		}
	}
	return false
}

func (r *Run) barTalk() bool {
	if r.at() != "bar" {
		return false
	}
	ss := r.stools()
	says := []string{
		"“People think it's the talking,” says the barman. “It's mostly the glasses.”",
		"“They don't come in,” he says. “You keep the stool anyway. That's what the stool's for.”",
		"“You can sit at the end as long as you like. Nobody's ever been asked to leave from there.”",
	}
	if len(ss) > 0 {
		s := ss[r.num("moves")%len(ss)]
		says = append(says, fmt.Sprintf("“%s, now,” he says, and nods at the stool. “%s upstairs. You must have meant it, one of those times.”", s.name, map[bool]string{true: "Once", false: fmt.Sprintf("%d times", len(s.in))}[len(s.in) == 1]))
	}
	if q := r.overheard(); q != nil {
		says = append(says, fmt.Sprintf("“There was somebody in earlier,” he says, “kept saying the same thing. ‘%s’ Wouldn't say who it was from.” He looks at you as if you might.", q.text))
		r.set("heard", q.x.Key)
	}
	r.say(says[r.num("moves")%len(says)])
	return true
}

type heard struct {
	text string
	x    core.Thing
}

// overheard is a real line out of something this player has finished.
func (r *Run) overheard() *heard {
	if r.Line == nil {
		return nil
	}
	n := 0
	for _, x := range mixed2(r.Things, r.g.ID, "overheard", r.Now.Format("2006-01-02")) {
		if x.Key == "" || !x.Done || x.Heavy || x.Kind != model.Movie && x.Kind != model.Show {
			continue
		}
		if s := r.Line(x.Key, r.Now.Format("0102")); s != "" {
			return &heard{s, x}
		}
		if n++; n > 3 { // looking for one takes time
			break
		}
	}
	return nil
}

// hides takes the words of a title out of a sentence about it.
func hides(s, title string) string {
	ws := map[string]bool{}
	for _, w := range strings.Fields(words(title)) {
		if len(w) > 2 && !articles[w] {
			ws[w] = true
		}
	}
	out := strings.Fields(s)
	for i, w := range out {
		if k := words(w); ws[k] || ws[strings.TrimSuffix(k, "s")] {
			out[i] = strings.Repeat("_", max(3, len([]rune(k))))
		}
	}
	return strings.Join(out, " ")
}
