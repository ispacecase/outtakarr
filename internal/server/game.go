package server

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/reel"
	"github.com/ispacecase/outtakarr/internal/tale"
	"github.com/ispacecase/outtakarr/internal/town"
)

// world hands the game what it may know, and nothing it could change anything with.
func (s *Server) world(ctx context.Context, me string, h *town.House, hands bool) *tale.World {
	t := h.Town()
	own, _ := Isles(s.Islands)
	w := &tale.World{Isles: own, Now: h.Now, Name: me, Things: h.Things, Town: t, Evenings: []tale.Evening{}}
	for _, p := range s.E.Street(me, h.Zone).Panes {
		if p.By == "" && !h.Hides(p.Name) {
			w.Evenings = append(w.Evenings, tale.Evening{Day: p.Day, Name: p.Name, Line: p.Line})
		}
	}
	w.Can = func(key, what string) bool {
		if key == "" {
			return false
		}
		if b := s.bond(); b != nil {
			return !b.Gone && !s.homeDown() && (what != "clip" || b.Tool) && len(s.E.Reals(me, key, what)) > 0
		}
		if what == "clip" && reel.Tool() == "" && !s.Open {
			return false
		}
		for _, r := range s.E.Reals(me, key, what) {
			if r.Path != "" || s.Open {
				return true
			}
		}
		return false
	}
	w.Page = func(key, seed string) string {
		if b := s.bond(); b != nil {
			return s.wordsFromHome(ctx, b, "page", key, seed)
		}
		l, err := s.leaf(ctx, me, key, seed)
		if err != nil || len(l.Text) == 0 {
			return ""
		}
		return strings.Join(l.Text, "\n")
	}
	w.Line = func(key, seed string) string {
		if b := s.bond(); b != nil {
			return s.wordsFromHome(ctx, b, "line", key, seed)
		}
		return s.line(ctx, me, key, seed)
	}
	w.Others = s.others(me, h.Now)
	w.Harbour = s.E.Harbour(me, hands)
	w.Harbour.Leave(h.Hides)
	w.Fits = func(n int) []town.Bill { return h.Fit(n, nil) }
	w.Fortune = func(q string) *town.Fortune { return h.Fortune(q, nil) }
	return w
}

// others are those who signed the guest book, for somebody who did.
func (s *Server) others(me string, now time.Time) (out []tale.Other) {
	if s.game(me).F["signed"] == "" {
		return nil
	}
	if s.E.IsAway() {
		s.E.DB.Get("here", "others", &out)
		return out
	}
	mates := s.housemates(me)
	for _, k := range slices.Sorted(maps.Keys(mates)) {
		if o := tale.Signed(mates[k], s.game(k), now); o != nil {
			out = append(out, *o)
		}
	}
	return out
}

func (s *Server) leaf(ctx context.Context, me, key, seed string) (*reel.Leaf, error) {
	rs := s.E.Reals(me, key, "page")
	if len(rs) == 0 {
		return nil, fail{404, "there is no page to show", nil}
	}
	r := rs[reel.Dice(seed, key).IntN(len(rs))]
	upto := .12 // nobody said how far they got, so nothing from further on
	if r.Runtime > 0 {
		upto = max(upto, r.Upto/r.Runtime)
	}
	upto = max(upto, r.Part)
	for _, x := range s.E.Things(me) {
		if x.Key == key && x.Done {
			upto = 1
		}
	}
	if r.Path == "" {
		return demoLeaf(r.Name)
	}
	return reel.Page(ctx, r.Path, seed, upto)
}

// line is something said in a film or an episode this person has seen to the end.
func (s *Server) line(ctx context.Context, me, key, seed string) string {
	if s.Open {
		return demoLine(key)
	}
	rs := slices.DeleteFunc(s.E.Reals(me, key, "clip"), func(r core.Real) bool { return r.Path == "" || r.Runtime <= 0 || r.Upto < r.Runtime*.9 })
	if len(rs) == 0 {
		return ""
	}
	r := rs[reel.Dice(seed, key).IntN(len(rs))]
	if q := reel.Say(ctx, r.Path, seed, r.Runtime*.75); q != nil { // the end is nobody's business, not even here
		return q.Text
	}
	return ""
}

func (s *Server) game(me string) *tale.Game {
	g := tale.New(me)
	s.E.DB.Get("game", me, g)
	return g
}

func (s *Server) play(c *call) (any, error) {
	var x struct {
		Line, Zone string
		AI         bool
	}
	me, err := c.mine()
	if err == nil {
		err = c.into(&x)
	}
	if err != nil {
		return nil, err
	}
	turn, _ := s.gaming.LoadOrStore(me, &sync.Mutex{})
	turn.(*sync.Mutex).Lock()
	defer turn.(*sync.Mutex).Unlock()
	g, w := s.game(me), s.world(c.Context(), me, s.visit(c, x.Zone), c.Who.Level >= Operator)
	w.Told = x.AI && s.told(me).On && !s.switches().NoAI && !s.Open
	l, ok := w.Do(g, x.Line)
	if !ok {
		l = s.tell(c, me, w, g, l, x.AI)
	}
	if err := s.own(c.Who, "game", g); err != nil {
		return nil, err
	}
	return map[string]any{"line": shown(l), "state": state(g)}, nil
}

// shown leaves out what would give a riddle away.
func shown(l tale.Line) tale.Line {
	if l.Cue != nil {
		q := *l.Cue
		q.Key, q.Seed = "", ""
		q.Reel = make([]string, len(l.Cue.Reel))
		l.Cue = &q
	}
	return l
}

func state(g *tale.Game) map[string]any {
	n, _ := strconv.Atoi(g.F["moves"])
	return map[string]any{"at": g.F["at"], "score": g.Score(), "reels": g.Reels(), "moves": n, "lit": g.F["lit"] != "", "sign": g.F["sign"], "carry": g.F["carry"]}
}

func (s *Server) visit(c *call, zone string) *town.House {
	h := town.Visit(s.E, c.Who.Login, core.Zone(zone))
	h.Save = func(kind string, doc any) error { return s.own(c.Who, kind, doc) }
	return h
}

// about is who else is out for a walk. Only those who signed the guest book, and only told to those who did.
func (s *Server) about(me string, now time.Time) []map[string]string {
	out := []map[string]string{}
	for _, o := range s.others(me, now) {
		if o.Place != "" {
			out = append(out, map[string]string{"name": o.Name, "at": o.Place})
		}
	}
	return out
}

func (s *Server) gameRoutes() map[string]route {
	return map[string]route{
		"GET town": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			s.alone(c)
			h := s.visit(c, c.URL.Query().Get("zone"))
			left := s.E.Harbour(me, c.Who.Level >= Operator)
			left.Leave(h.Hides)
			return map[string]any{"town": h.Town(), "harbour": left, "about": s.about(me, h.Now), "game": state(s.game(me)), "now": s.E.Clock(), "ver": s.E.Ver.Load(), "house": s.housemates(me)}, nil
		}},
		"GET game": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			g := s.game(me)
			log := []tale.Line{}
			for _, l := range g.Log {
				log = append(log, shown(l))
			}
			return map[string]any{"log": log, "state": state(g), "ai": s.teller(me)}, nil
		}},
		"POST game": {Viewer, s.play},
		"POST game/over": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			return ok, s.own(c.Who, "game", tale.New(me))
		}},
		"GET game/media": {Viewer, s.media},
		"POST town/cat": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			var x struct{ Place string }
			json.Unmarshal(b, &x)
			return ok, h.PutCat(x.Place)
		})},
		"POST town/flat": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			var x struct {
				ID          string
				Put         *town.Stuff
				Out         bool
				Over, Paint string
				Lamp        *bool
			}
			if err := json.Unmarshal(b, &x); err != nil {
				return nil, bad("that was not understood")
			}
			if x.Over != "" || x.Paint != "" || x.Lamp != nil {
				return ok, h.Decorate(x.Over, x.Paint, x.Lamp)
			}
			if x.Out {
				x.Put = nil
			} else if x.Put == nil {
				return nil, bad("there is nothing to put down")
			}
			return ok, h.Put(x.ID, x.Put)
		})},
		"POST town/letter": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			var x struct {
				town.Letter
				Away bool
			}
			if err := json.Unmarshal(b, &x); err != nil {
				return nil, bad("that was not understood")
			}
			if x.Away {
				return ok, h.Aside(x.ID)
			}
			return ok, h.Send(x.Letter, s.housemates(h.Login))
		})},
		"GET town/shop": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) { return h.Shop(string(b)), nil })},
		"GET town/shelf": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			type one struct {
				Key  string `json:"key"`
				Name string `json:"name"`
				Year int    `json:"year,omitempty"`
				Kind string `json:"kind"`
			}
			out := []one{}
			for _, x := range h.All {
				if k := x.Key; slices.Contains(h.Pick.Out, k) || slices.Contains(h.Pick.Out, x.Work) {
					out = append(out, one{k, x.Name, x.Year, x.Kind})
				}
			}
			return map[string]any{"places": h.Places(), "pick": h.Pick, "left": out, "n": len(h.Things), "all": len(h.All)}, nil
		})},
		"POST town/shelf": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			var p town.Pick
			if err := json.Unmarshal(b, &p); err != nil {
				return nil, bad("that was not understood")
			}
			return ok, h.Choose(p)
		})},
		"POST town/fit": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			var x struct {
				Minutes   int
				Row, Work string
			}
			json.Unmarshal(b, &x)
			return h.Fit(min(max(x.Minutes, 1), 1200), h.Find(x.Row, x.Work)), nil
		})},
		"POST town/ask": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			var x struct{ Q, Row, Work string }
			json.Unmarshal(b, &x)
			f := h.Fortune(x.Q, h.Find(x.Row, x.Work))
			if f == nil {
				return nil, bad("he has nothing to go on yet")
			}
			return f, nil
		})},
		"GET town/paper": {Viewer, s.townDo(func(h *town.House, b []byte) (any, error) {
			if p := h.Issue(string(b)); p != nil {
				return p, nil
			}
			return nil, fail{404, "that issue is not kept", nil}
		})},
	}
}

func (s *Server) townDo(f func(*town.House, []byte) (any, error)) func(*call) (any, error) {
	return func(c *call) (any, error) {
		_, err := c.mine()
		if err != nil {
			return nil, err
		}
		var b json.RawMessage
		if c.Method == http.MethodGet {
			b = []byte(c.URL.Query().Get("id"))
		} else if err := c.into(&b); err != nil {
			return nil, err
		}
		x, err := f(s.visit(c, c.URL.Query().Get("zone")), b)
		if _, is := err.(fail); err != nil && !is {
			err = fail{400, err.Error(), nil}
		}
		return x, err
	}
}

// media sends what belongs to one line of the game, or to one title, off the drive. Reading is all it can do.
func (s *Server) media(c *call) (any, error) {
	me, err := c.mine()
	if err != nil {
		return nil, err
	}
	q := c.URL.Query()
	kind, key, seed := q.Get("kind"), strings.TrimPrefix(q.Get("row"), "t:"), q.Get("seed")
	if id := q.Get("line"); id != "" {
		var cue *tale.Cue
		for _, l := range s.game(me).Log {
			if l.ID == id {
				cue = l.Cue
			}
		}
		if cue == nil {
			return nil, fail{404, "there is nothing to play here", nil}
		}
		key, seed = cue.Key, cue.Seed
		if cue.Kind != "film" {
			kind = cue.Kind
		} else if n, err := strconv.Atoi(q.Get("n")); err == nil && n >= 0 && n < len(cue.Reel) {
			kind, key = "clip", cue.Reel[n]
		} else {
			kind = "song"
		}
	}
	var t *core.Thing
	for _, x := range s.E.Things(me) {
		if x.Key == key && key != "" {
			t = &x
		}
	}
	if t == nil {
		return nil, fail{404, "that is not here", nil}
	}
	if b := s.bond(); b != nil {
		return nil, s.fromHome(c, b, kind, key, seed)
	}
	if kind == "page" {
		l, err := s.leaf(c.Context(), me, key, seed)
		if err != nil {
			return nil, fail{404, err.Error(), nil}
		}
		return l, nil
	}
	rs := s.E.Reals(me, key, kind)
	if len(rs) == 0 {
		return nil, fail{404, "there is no file to play", nil}
	}
	r := rs[reel.Dice(seed, key).IntN(len(rs))]
	c.W.Header().Set("Cache-Control", "private, no-store")
	switch kind {
	case "song":
		if r.Path == "" {
			return nil, demoSong(c, t.Name)
		}
		if err := reel.Song(c.W, c.Request, r.Path); err != nil {
			return nil, fail{404, err.Error(), nil}
		}
		return nil, nil
	case "clip":
		if r.Path == "" {
			return nil, fail{404, "the demo has covers but no films", nil}
		}
		at, long := scene(rs, &r, t, seed)
		b, err := reel.Clip(c.Context(), r.Path, at, long)
		if err != nil {
			return nil, fail{404, err.Error(), nil}
		}
		c.W.Header().Set("Content-Type", "video/mp4")
		c.W.Header().Set("Content-Length", fmt.Sprint(len(b)))
		c.W.Write(b)
		return nil, nil
	}
	return nil, bad("nobody knows how to play that")
}

// scene picks a moment this person has already seen. When nobody knows how far they got, it stays in the first minutes.
func scene(rs []core.Real, r *core.Real, t *core.Thing, seed string) (at, long float64) {
	d := reel.Dice(seed, t.Name, "scene")
	if t.Kind == model.Show { // an episode they have seen, if there is one
		var had []core.Real
		for _, x := range rs {
			if x.Upto > 0 && x.Upto >= x.Runtime*.9 {
				had = append(had, x)
			}
		}
		if len(had) > 0 {
			*r = had[d.IntN(len(had))]
		}
	}
	end := r.Upto
	if t.Done && t.Kind == model.Movie {
		end = max(end, r.Runtime*.72) // and still not the ending, for whoever is sitting next to them
	} else if end >= r.Runtime {
		end = r.Runtime * .72
	}
	long = 14
	if end < 60 {
		end = min(180, max(r.Runtime*.04, 30))
	}
	return min(20, end/4) + d.Float64()*max(0, end-long-min(20, end/4)), long
}
