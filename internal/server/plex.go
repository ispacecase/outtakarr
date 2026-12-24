package server

import (
	"context"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
)

// slip is one sign-in with Plex that is under way. It is only ever in memory, and belongs to the session that began it.
//
// It is for connecting a server and nothing else. It must never prove which viewer somebody is: whoever starts a sign-in can
// send its address to another person, and would be taken for them once they agree.
type slip struct {
	pin     adapter.PlexPin
	token   string
	servers []adapter.PlexServer
	until   time.Time
}

type slips struct {
	sync.Mutex
	m map[string]*slip
}

func (s *slips) of(session string) *slip {
	s.Lock()
	defer s.Unlock()
	for k, x := range s.m {
		if time.Now().After(x.until) {
			delete(s.m, k)
		}
	}
	return s.m[session]
}

func (s *slips) put(session string, x *slip) {
	s.Lock()
	defer s.Unlock()
	if s.m == nil {
		s.m = map[string]*slip{}
	}
	if x == nil {
		delete(s.m, session)
	} else {
		s.m[session] = x
	}
}

// plexName is what this copy calls itself at Plex, so it is one device in their list however often they sign in.
func (s *Server) plexName() string {
	var x struct{ ID string }
	if s.E.DB.Get("here", "plex", &x) != nil || x.ID == "" {
		x.ID = "outtakarr-" + secret()[:16]
		s.E.DB.Put("here", "plex", x)
	}
	return x.ID
}

func (s *Server) plexRoutes() map[string]route {
	// the token, once they have signed in on Plex's page
	token := func(c *call) (*slip, error) {
		x := s.plexing.of(c.Who.Session)
		if x == nil {
			return nil, bad("%s", adapter.ErrSlip)
		}
		if x.token == "" {
			t, err := adapter.PlexToken(c.Context(), s.plexName(), x.pin)
			if err != nil {
				return nil, bad("%s", err)
			}
			x.token = t
		}
		return x, nil
	}
	return map[string]route{
		"POST plex/start": {Admin, func(c *call) (any, error) {
			if s.Open {
				return nil, bad("the demo connects to nothing real")
			}
			if c.Who.Session == "" {
				return nil, bad("sign in here in a browser first")
			}
			p, page, err := adapter.PlexAsk(c.Context(), s.plexName())
			if err != nil {
				return nil, bad("%s", err)
			}
			s.plexing.put(c.Who.Session, &slip{pin: p, until: time.Now().Add(20 * time.Minute)})
			return map[string]string{"page": page}, nil
		}},
		// which servers that account has. Nothing is asked of any of them until one is chosen
		"POST plex/servers": {Admin, func(c *call) (any, error) {
			x, err := token(c)
			if err != nil || x.token == "" {
				return map[string]bool{"waiting": true}, err
			}
			if x.servers == nil {
				if x.servers, err = adapter.PlexServers(c.Context(), s.plexName(), x.token); err != nil {
					return nil, bad("%s", err)
				}
			}
			return map[string]any{"servers": x.servers}, nil
		}},
		"POST plex/take": {Admin, func(c *call) (any, error) {
			var q struct{ Machine, ID string }
			if err := c.into(&q); err != nil {
				return nil, err
			}
			x := s.plexing.of(c.Who.Session)
			if x == nil {
				return nil, bad("%s", adapter.ErrSlip)
			}
			for _, p := range x.servers {
				if p.Machine != q.Machine {
					continue
				}
				ctx, stop := context.WithTimeout(c.Context(), 45*time.Second)
				defer stop()
				at, err := p.Reach(ctx)
				if err != nil {
					return nil, bad("%s", err)
				}
				k := adapter.Conn{Kind: "plex", Name: p.Name, URL: at, Secret: map[string]string{"token": p.Token}}
				if old, had := s.E.Conn(q.ID); had && old.Kind == "plex" { // signing in again keeps what was set up
					if was := s.E.Machine(old.ID); was != "" && was != p.Machine {
						return nil, bad("%s is another server than %s was. Add it as a new one, so nobody's evenings get mixed up", p.Name, old.Name)
					}
					secret := map[string]string{"token": p.Token}
					if place(old.URL) == place(at) { // a password for something in front of it goes nowhere else
						secret["proxyPassword"] = old.Secret["proxyPassword"]
					} else {
						delete(old.Options, "proxyUser")
					}
					old.URL, old.Secret = at, secret
					k = old
				}
				if err := s.tidy(&k); err != nil {
					return nil, err
				}
				a, err := s.E.Make(k)
				if err != nil {
					return nil, err
				}
				r, err := a.Probe(ctx)
				if err != nil {
					return nil, err
				}
				if err := s.E.SaveConn(k); err != nil {
					return nil, err
				}
				s.plexing.put(c.Who.Session, nil)
				go s.syncOne(k.ID)
				k.Secret = masked(k.Secret)
				return map[string]any{"conn": k, "probe": r}, nil
			}
			return nil, bad("that server is not on the list any more")
		}},
	}
}
