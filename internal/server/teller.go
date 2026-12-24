package server

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/tale"
	"github.com/ispacecase/outtakarr/internal/teller"
)

// storyteller is one person's choice of model, on this machine only. The key is sealed, is never sent back to a
// browser, and never leaves for another copy of the app.
type storyteller struct {
	ID      string            `json:"id"`
	On      bool              `json:"on"`
	Company string            `json:"company"`
	URL     string            `json:"url,omitempty"`
	Model   string            `json:"model"`
	Secret  map[string]string `json:"secret,omitempty"`
}

// Switches are what this copy of the app may do. They stay with the copy.
type Switches struct {
	NoAI bool `json:"noAi"`
}

func (s *Server) switches() (x Switches) { s.E.DB.Get("here", "switches", &x); return x }

func (s *Server) told(me string) (x storyteller) { s.E.DB.Get("teller", me, &x); x.ID = me; return x }

func (s *Server) teller(me string) map[string]any {
	x := s.told(me)
	return map[string]any{"allowed": !s.switches().NoAI && !s.Open, "on": x.On, "company": x.Company, "url": x.URL, "model": x.Model, "key": len(x.Secret) > 0, "companies": teller.Companies}
}

func (s *Server) voice(x storyteller) teller.Teller {
	sec, _ := s.E.DB.Unseal(x.Secret["sealed"])
	return teller.Teller{Company: x.Company, URL: x.URL, Model: x.Model, Key: sec["key"]}
}

// tell asks the model what happens next. When there is none, or it fails, the game's own answer stands.
func (s *Server) tell(c *call, me string, w *tale.World, g *tale.Game, plain tale.Line, want bool) tale.Line {
	x := s.told(me)
	if !want || !x.On || s.switches().NoAI || s.Open {
		g.Keep(plain)
		return plain
	}
	ctx, stop := context.WithTimeout(c.Context(), 80*time.Second)
	defer stop()
	said, err := s.voice(x).Ask(ctx, tale.Rules, w.Brief(g, plain.In))
	var t tale.Told
	if err == nil && teller.Object(said, &t) != nil {
		t.Say, _ = json.Marshal(strings.TrimSpace(said)) // it forgot the form, but it did say something
	}
	if err != nil {
		plain.Out = append(plain.Out, "(The storyteller could not be reached: "+err.Error()+". The town goes on without.)")
		g.Keep(plain)
		return plain
	}
	return w.Tell(g, plain.In, &t)
}

func (s *Server) tellerRoutes() map[string]route {
	return map[string]route{
		"GET here": {Admin, func(c *call) (any, error) { return s.switches(), nil }},
		"POST here": {Admin, func(c *call) (any, error) {
			x := s.switches()
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.DB.Put("here", "switches", x)
		}},
		"POST teller": {Viewer, func(c *call) (any, error) {
			var x struct {
				On                       *bool
				Company, URL, Model, Key string
				Forget                   bool
			}
			me, err := c.mine()
			if err == nil {
				err = c.into(&x)
			}
			if err != nil {
				return nil, err
			}
			if s.Open {
				return nil, bad("the demo has no storyteller; it tells its own story")
			}
			t := s.told(me)
			if x.Forget {
				return ok, s.own(c.Who, "teller", nil)
			}
			if x.Company != "" {
				co := teller.Find(x.Company)
				if co == nil {
					return nil, bad("pick where the model comes from")
				}
				if co.Local && c.Who.Level < Admin { // or anybody could make this machine knock on doors inside the house
					return nil, fail{403, "only the owner can point this at an address inside the house", nil}
				}
				if x.Company != t.Company || co.Local && x.URL != t.URL {
					t.Secret = nil // a key is for one company, and is not to be shown to another
				}
				t.Company, t.URL = x.Company, ""
				if co.Local {
					t.URL = strings.TrimSpace(x.URL)
				}
			}
			if k := strings.TrimSpace(x.Key); k != "" {
				if len(k) > 1000 || strings.ContainsAny(k, " \r\n\t") {
					return nil, bad("that does not look like a key")
				}
				t.Secret = map[string]string{"sealed": s.E.DB.Seal(map[string]string{"key": k})}
			}
			if x.Model != "" {
				t.Model = x.Model
			}
			if x.On != nil {
				if *x.On && s.switches().NoAI {
					return nil, bad("the owner has turned this off for this copy of the app")
				}
				if *x.On && (t.Company == "" || t.Model == "") {
					return nil, bad("pick a company and a model first")
				}
				t.On = *x.On
			}
			if err := s.own(c.Who, "teller", t); err != nil {
				return nil, err
			}
			return s.teller(me), nil
		}},
		"POST teller/models": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			if s.switches().NoAI || s.Open {
				return nil, bad("this copy of the app does not use a model")
			}
			ms, err := s.voice(s.told(me)).Models(c.Context())
			if err != nil {
				return nil, fail{400, err.Error(), nil}
			}
			return ms, nil
		}},
		"POST switches": {Admin, func(c *call) (any, error) {
			x := s.switches()
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.DB.Put("here", "switches", x)
		}},
		"GET switches": {Viewer, func(c *call) (any, error) { return s.switches(), nil }},
	}
}
