package tale

import (
	"embed"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The Two Readings are Cody Ellis's own and are not under this program's license; see readings/NOTICE.txt. They are
// played exactly as written. Nothing here may shorten them, change them, or give them to a model.
//
//go:embed readings/part-1.txt readings/part-2.txt
var readings embed.FS

const reading = "two-readings"

var nights = [2][]string{pages("readings/part-1.txt"), pages("readings/part-2.txt")}

var (
	heading = regexp.MustCompile(`^[IVX]+\. `)
	turn    = regexp.MustCompile(`^(And |Then |At length )?the young man(, watching,)? (said|asked)|^At length the young man|^The young man (said|asked)|^So the young man asked`)
)

func pages(f string) (out []string) {
	b, _ := readings.ReadFile(f)
	for _, p := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// part ends where the young man speaks next, or at a good place to draw breath. It always ends somewhere.
func part(ps []string, from int) int {
	n := 0
	for i := from; i < len(ps); i++ {
		if i > from && !heading.MatchString(ps[i-1]) && (heading.MatchString(ps[i]) || turn.MatchString(ps[i]) || n > 1900) {
			return i
		}
		n += len(ps[i])
	}
	return len(ps)
}

func (r *Run) inLamplight() bool {
	v := r.here()
	return v != nil && v.isle.ID == reading && v.room == "room"
}

// dark is the second night. Nobody is told of it.
func (r *Run) dark() bool {
	t, err := time.Parse(time.RFC3339, r.g.F["night:1"])
	return err == nil && !r.is("night:2") && r.Now.Sub(t) >= 8*24*time.Hour
}

// lamp answers for the room with one lamp, and says whether it did.
func (r *Run) lamp(low string) bool {
	if !r.inLamplight() {
		return false
	}
	w := strings.Fields(low + " .")[0]
	at, err := strconv.Atoi(r.g.F["night:at"])
	which := map[bool]int{false: 0, true: 1}[r.is("night:1")]
	if err == nil { // in the middle of it
		if slices.Contains([]string{"stand", "leave", "out", "go", "exit", "quit", "sail", "up"}, w) {
			r.set("night:mark", strconv.Itoa(at)) // the chair is kept
			r.set("night:at", "")
			r.say("You stand up. The chair stays as it is, pulled out.")
			return true
		}
		r.tell(which, at)
		return true
	}
	sits := w == "sit" || low == "take a seat" || low == "take the chair" || low == "take chair"
	switch {
	case r.dark():
		lights := (w == "light" || w == "turn" || w == "use" || w == "relight") && (strings.Contains(low, "lamp") || strings.Contains(low, "light")) || r.is("night:mark") && sits
		if lights {
			r.resume(1)
		} else if d := dir(low); d == "out" || w == "leave" || w == "sail" || w == "score" || w == "help" || w == "i" || w == "inventory" {
			return false
		} else {
			r.say("It is too dark in here for that.")
		}
		return true
	case r.is("night:2"):
		if sits {
			r.say("You sit for a while, by the lamp. The door is open.")
			return true
		}
		if d := dir(low); d == "" && (w == "talk" || w == "ask" || strings.Contains(low, "man") || strings.Contains(low, "face")) {
			r.say("There is nobody in the other chair. It has the look of a chair that somebody only just got up from.")
			return true
		}
	case sits && r.is("night:1"):
		r.say("You sit down again. Neither of you says anything. It is an easy sort of quiet.")
		return true
	case sits:
		r.resume(0)
		return true
	case !r.is("night:1") && strings.Contains(low, "face") && (w == "look" || w == "examine" || w == "x"):
		r.say("He is sitting a little back from the light. You can't quite see it.")
		return true
	}
	return false
}

func (r *Run) resume(which int) {
	at, err := strconv.Atoi(r.g.F["night:mark"])
	if err != nil || at < 0 || at >= len(nights[which]) {
		at = 0
	}
	r.set("night:mark", "")
	r.tell(which, at)
}

func (r *Run) tell(which, from int) {
	ps := nights[which]
	to := part(ps, min(max(from, 0), len(ps)))
	if from == 0 { // the first question belongs to the first breath only when there is nothing before it
		to = part(ps, 0)
	}
	for _, p := range ps[from:to] {
		if heading.MatchString(p) {
			p = "## " + p
		}
		r.out = append(r.out, p) // never through say, which would read a percent sign
	}
	r.own = true
	if to < len(ps) {
		r.set("night:at", strconv.Itoa(to))
		if turn.MatchString(ps[to]) || heading.MatchString(ps[to]) {
			r.out = append(r.out, "(*Ask*.)")
		} else {
			r.out = append(r.out, "(*Listen*.)")
		}
		return
	}
	r.set("night:at", "")
	r.set("night:"+strconv.Itoa(which+1), r.Now.UTC().Format(time.RFC3339))
	r.out = append(r.out, "The Two Readings, Part "+[]string{"I", "II"}[which]+". © 2026 Cody Ellis. All rights reserved.")
	if v := r.here(); which == 0 && v != nil && !r.is("in:piece of glass") {
		r.set("in:piece of glass", "you")
		r.set("what:piece of glass", v.isle.Rooms["room"].GiftLook)
	}
}

// lamplight is what the room looks like once it has been sat in.
func (r *Run) lamplight() bool {
	switch {
	case !r.inLamplight():
		return false
	case r.dark():
		r.say("It is dark. There is a table, and there are two chairs, and a lamp that nobody has lit.")
		return true
	case r.is("night:2"):
		r.say("The lamp is burning. There are two chairs, and nobody in them, and the door is open.")
		return true
	}
	return false
}
