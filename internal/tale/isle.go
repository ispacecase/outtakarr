package tale

import (
	"embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Islands are plain text files, so that anybody who can write can add one. docs/islands.md says how.
//
//go:embed islands/*.txt
var shipped embed.FS

type Isle struct {
	ID, Name, By string
	Likes        []string // kinds and motifs it suits
	Land         string   // the room the boat lands in
	Rooms        map[string]*isleRoom
	Order        []string
}

type isleRoom struct {
	Name, Text     string
	Ways, See      map[string]string
	Folk           map[string][]string
	Ask, Thanks    string
	Gift, GiftLook string
}

var isleKey = regexp.MustCompile(`^[a-z][a-z' -]{0,30}$`)

// unseen finds what a terminal or a page would obey and nobody can see.
var unseen = regexp.MustCompile(`[\x00-\x08\x0b\x0c\x0e-\x1f\x7f-\x{9f}\x{200e}\x{200f}\x{202a}-\x{202e}\x{2066}-\x{2069}]`)

// ReadIsle understands one island, or says which line it could not make sense of.
func ReadIsle(id, s string) (*Isle, error) {
	if unseen.MatchString(s) || strings.ToValidUTF8(s, "") != s {
		return nil, fmt.Errorf("there are characters in it that cannot be seen; save it as plain text (UTF-8)")
	}
	x := &Isle{ID: id, Rooms: map[string]*isleRoom{}}
	var at *isleRoom
	for n, l := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		no := func(why string) (*Isle, error) { return nil, fmt.Errorf("line %d: %s", n+1, why) }
		two := func(cut string) (string, string, bool) {
			a, b, ok := strings.Cut(strings.TrimSpace(strings.TrimPrefix(l, cut)), ":")
			return strings.ToLower(strings.TrimSpace(a)), strings.TrimSpace(b), ok && strings.TrimSpace(a) != "" && strings.TrimSpace(b) != ""
		}
		switch {
		case l == "" || strings.HasPrefix(l, "//"):
		case strings.HasPrefix(l, "== "):
			k, name, ok := two("==")
			if !ok || !isleKey.MatchString(k) || x.Rooms[k] != nil {
				return no("a place needs a short name of its own in small letters, a colon, and what it is called")
			}
			at = &isleRoom{Name: name, Ways: map[string]string{}, See: map[string]string{}, Folk: map[string][]string{}}
			x.Rooms[k] = at
			x.Order = append(x.Order, k)
			if x.Land == "" {
				x.Land = k
			}
		case at == nil && strings.HasPrefix(l, "# "):
			x.Name = strings.TrimSpace(l[2:])
		case at == nil:
			k, v, ok := two("")
			switch {
			case ok && k == "by":
				x.By = v
			case ok && k == "likes":
				for _, w := range strings.Split(v, ",") {
					x.Likes = append(x.Likes, strings.TrimSpace(w))
				}
			default:
				return no("before the first place there is only a name, “by” and “likes”")
			}
		case strings.HasPrefix(l, "> "):
			d, to, ok := two(">")
			if !ok || !slices.Contains(compass, d) || at.Ways[d] != "" {
				return no("a way out is a direction, a colon, and the short name of a place")
			}
			at.Ways[d] = to
		case strings.HasPrefix(l, "? "):
			k, v, ok := two("?")
			if !ok {
				return no("something to look at is a name, a colon, and what they see")
			}
			at.See[k] = v
		case strings.HasPrefix(l, "@ "):
			k, v, ok := two("@")
			if !ok {
				return no("somebody to talk to is a name, a colon, and what they say")
			}
			for _, w := range strings.Split(v, " | ") {
				at.Folk[k] = append(at.Folk[k], strings.TrimSpace(w))
			}
		case strings.HasPrefix(l, "! "):
			if at.Ask = l[2:]; !strings.Contains(at.Ask, "{ask}") {
				return no("the question needs {ask} where the riddle goes")
			}
		case strings.HasPrefix(l, "* "):
			at.Thanks = l[2:]
		case strings.HasPrefix(l, "~ "):
			k, v, ok := two("~")
			if !ok || where[k] != "" || k == "ticket" {
				return no("a gift is a name, a colon, and what it is like; it cannot be called what something in town is called")
			}
			at.Gift, at.GiftLook = k, v
		default:
			at.Text = strings.TrimSpace(at.Text + "\n" + l)
		}
	}
	asks := 0
	seen, todo := map[string]bool{x.Land: true}, []string{x.Land}
	for len(todo) > 0 && x.Land != "" {
		r := x.Rooms[todo[0]]
		todo = todo[1:]
		for _, to := range r.Ways {
			if x.Rooms[to] == nil {
				return nil, fmt.Errorf("a way out of “%s” goes to “%s”, which is not there", r.Name, to)
			}
			if !seen[to] {
				seen[to] = true
				todo = append(todo, to)
			}
		}
		if r.Text == "" {
			return nil, fmt.Errorf("“%s” has nothing written about it", r.Name)
		}
		if r.Ask != "" {
			if asks++; r.Thanks == "" || r.Gift == "" {
				return nil, fmt.Errorf("“%s” asks something, so it needs a * line for afterwards and a ~ line for the gift", r.Name)
			}
		}
	}
	switch {
	case x.Name == "":
		return nil, fmt.Errorf("the first line should be # and the name of the island")
	case len(x.Rooms) == 0:
		return nil, fmt.Errorf("there is no place on it yet; one starts with ==")
	case len(seen) != len(x.Rooms):
		return nil, fmt.Errorf("there is a place on it that nobody can get to")
	case asks != 1:
		return nil, fmt.Errorf("an island needs exactly one place with a ! line, and this has %d", asks)
	}
	return x, nil
}

var isles = func() (out []*Isle) {
	fs, _ := shipped.ReadDir("islands")
	for _, f := range fs {
		b, _ := shipped.ReadFile("islands/" + f.Name())
		if x, err := ReadIsle(strings.TrimSuffix(f.Name(), ".txt"), string(b)); err == nil { // a test complains about the others
			out = append(out, x)
		}
	}
	return out
}()

func (w *World) isle(id string) *Isle {
	for _, x := range slices.Concat(isles, w.Isles) {
		if x.ID == id {
			return x
		}
	}
	return nil
}
