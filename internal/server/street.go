package server

import (
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/core"
)

// whoever has a sign-in has a street. A tool with a token does not: nobody's evenings are for programs to collect.
func (c *call) mine() (string, error) {
	if c.Who.Login == "" {
		return "", fail{403, "evenings are only shown to the person they belong to, not to a tool with a token", nil}
	}
	return c.Who.Login, nil
}

// alone saves the ceremony where only one account watches and only one person signs in.
func (s *Server) alone(c *call) {
	if s.E.IsAway() { // who watches with what is known at home
		return
	}
	if a := s.E.Alone(); a != "" && c.Who.Level == Admin && c.Who.Login != "" && !s.Open && len(s.users()) == 1 {
		if l := s.E.LightOf(c.Who.Login); len(l.Accts) == 0 {
			s.E.Alight(c.Who.Login, a)
		}
	}
}

// housemates are the others who sign in here, by the name their evenings go under.
func (s *Server) housemates(login string) map[string]string {
	out := map[string]string{}
	if b := s.bond(); b != nil {
		maps.Copy(out, b.Mates)
		return out
	}
	for _, u := range s.users() {
		if k := strings.ToLower(u.Name); k != login {
			out[k] = u.Name
		}
	}
	if s.Open {
		out["ben"] = "Ben"
	}
	return out
}

func (s *Server) streetRoutes() map[string]route {
	return map[string]route{
		"GET street": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			s.alone(c)
			type acct struct {
				Key  string `json:"key"`
				Name string `json:"name"`
				In   string `json:"in"`
			}
			free := []acct{}
			for _, u := range s.E.Unlit() {
				n, _ := s.E.Conn(u.Conn)
				free = append(free, acct{u.Key(), u.Name, n.Name})
			}
			return map[string]any{"unlit": free, "street": s.E.Street(me, core.Zone(c.URL.Query().Get("zone"))), "house": s.housemates(me), "now": s.E.Clock(), "ver": s.E.Ver.Load(), "one": s.E.Alone() != "", "away": s.E.IsAway()}, nil
		}},
		"GET street/art": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			f := s.E.WorkArt(me, c.URL.Query().Get("work"))
			b, err := os.ReadFile(f)
			if at := s.bond(); at != nil && f != "" && err != nil {
				b, err = s.picture(c.Context(), at, "street/art?work="+url.QueryEscape(c.URL.Query().Get("work")), strings.TrimSuffix(filepath.Base(f), ".jpg"))
			}
			if f == "" || err != nil {
				return nil, fail{404, "no cover is known for this", nil}
			}
			c.W.Header().Set("Content-Type", "image/jpeg")
			c.W.Header().Set("Cache-Control", "private, no-cache") // it may stop being theirs to see
			c.W.Write(b)
			return nil, nil
		}},
		"POST street/dare": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			var x struct{ Account string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return s.E.Dare(me, x.Account)
		}},
		"POST street/share": {Viewer, func(c *call) (any, error) {
			var x struct{ To []string }
			me, err := c.mine()
			if err == nil {
				err = c.into(&x)
			}
			if err != nil {
				return nil, err
			}
			l, house := s.E.LightOf(me), s.housemates(me)
			if len(l.Accts) == 0 {
				return nil, bad("light your first window before you share")
			}
			l.To = []string{}
			for _, t := range x.To {
				if t != "*" && house[t] == "" {
					return nil, bad("there is nobody here by that name")
				}
				if !slices.Contains(l.To, t) {
					l.To = append(l.To, t)
				}
			}
			return ok, s.E.SaveLight(l)
		}},
		"POST street/evening": {Viewer, func(c *call) (any, error) {
			var x struct {
				ID      string
				Line    *string
				Private *bool
				Out     bool
			}
			me, err := c.mine()
			if err == nil {
				err = c.into(&x)
			}
			if err != nil {
				return nil, err
			}
			if x.Line != nil && len(*x.Line) > 400 {
				return nil, bad("that is more than one line")
			}
			return ok, s.E.Evening(me, x.ID, x.Line, x.Private, x.Out)
		}},
		"POST street/down": {Viewer, func(c *call) (any, error) {
			var x struct{ ID string }
			me, err := c.mine()
			if err == nil {
				err = c.into(&x)
			}
			if err != nil {
				return nil, err
			}
			return ok, s.E.TakeDown(me, x.ID)
		}},
		"POST trail":       {Viewer, s.trail},
		"POST trail/next":  {Viewer, s.trailNext},
		"POST trail/photo": {Viewer, s.trailPhoto},
		"GET trail/photo": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			b := s.E.Photo(me, c.URL.Query().Get("id"))
			if b == nil {
				return nil, fail{404, "there is no photo", nil}
			}
			c.W.Header().Set("Content-Type", "image/jpeg")
			c.W.Header().Set("Cache-Control", "private, no-cache")
			c.W.Write(b)
			return nil, nil
		}},
		"GET trail/find": {Viewer, func(c *call) (any, error) { // anything here or remembered, to put on a trail by hand
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			return s.E.FindWork(me, c.URL.Query().Get("q")), nil
		}},
	}
}

func (s *Server) trail(c *call) (any, error) {
	var x struct {
		core.Trail
		Out bool
	}
	me, err := c.mine()
	if err == nil {
		err = c.into(&x)
	}
	if err != nil {
		return nil, err
	}
	if x.Out {
		return ok, s.E.DropTrail(me, x.ID)
	}
	return s.E.SaveTrail(me, x.Trail)
}

func (s *Server) trailNext(c *call) (any, error) {
	var x struct {
		ID   string
		No   string // never this one, whatever the reason
		Many int
	}
	me, err := c.mine()
	if err == nil {
		err = c.into(&x)
	}
	if err != nil {
		return nil, err
	}
	if x.No != "" {
		if err := s.E.NotOnTrail(me, x.ID, x.No); err != nil {
			return nil, err
		}
	}
	return s.E.NextOnTrail(me, x.ID, min(max(x.Many, 1), 24))
}

func (s *Server) trailPhoto(c *call) (any, error) {
	var x struct {
		ID    string
		Photo []byte
	}
	me, err := c.mine()
	if err == nil {
		err = c.into(&x)
	}
	if err != nil {
		return nil, err
	}
	return ok, s.E.SavePhoto(me, x.ID, x.Photo)
}
