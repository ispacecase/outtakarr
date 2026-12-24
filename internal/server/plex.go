package server

import (
	"context"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
)

// slip is one sign-in with Plex that is under way. It is only ever in memory, and belongs to the login that began it.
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

func (s *slips) of(login string) *slip {
	s.Lock()
	defer s.Unlock()
	for k, x := range s.m {
		if time.Now().After(x.until) {
			delete(s.m, k)
		}
	}
	return s.m[login]
}

func (s *slips) put(login string, x *slip) {
	s.Lock()
	defer s.Unlock()
	if s.m == nil {
		s.m = map[string]*slip{}
	}
	if x == nil {
		delete(s.m, login)
	} else {
		s.m[login] = x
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
		if _, err := c.mine(); err != nil {
			return nil, err
		}
		x := s.plexing.of(c.Who.Login)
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
		"POST plex/start": {Viewer, func(c *call) (any, error) {
			if s.Open {
				return nil, bad("the demo connects to nothing real")
			}
			if _, err := c.mine(); err != nil {
				return nil, err
			}
			p, page, err := adapter.PlexAsk(c.Context(), s.plexName())
			if err != nil {
				return nil, bad("%s", err)
			}
			s.plexing.put(c.Who.Login, &slip{pin: p, until: time.Now().Add(20 * time.Minute)})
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
			x := s.plexing.of(c.Who.Login)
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
					old.URL, old.Secret = at, map[string]string{"token": p.Token, "proxyPassword": old.Secret["proxyPassword"]}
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
				s.plexing.put(c.Who.Login, nil)
				go s.syncOne(k.ID)
				k.Secret = masked(k.Secret)
				return map[string]any{"conn": k, "probe": r}, nil
			}
			return nil, bad("that server is not on the list any more")
		}},
		// a person shows which account is theirs. The token is only used for that, and thrown away
		"POST plex/me": {Viewer, func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			x, err := token(c)
			if err != nil || x.token == "" {
				return map[string]bool{"waiting": true}, err
			}
			s.plexing.put(c.Who.Login, nil)
			defer func(t string) {
				go func() {
					ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
					defer stop()
					adapter.PlexForget(ctx, s.plexName(), t)
				}()
			}(x.token)
			who, err := adapter.PlexWho(c.Context(), s.plexName(), x.token)
			if err != nil {
				return nil, bad("%s", err)
			}
			ps, err := adapter.PlexServers(c.Context(), s.plexName(), x.token)
			if err != nil {
				return nil, bad("%s", err)
			}
			known := []core.Proof{}
			for _, p := range ps {
				known = append(known, core.Proof{Machine: p.Machine, Acct: who, Owner: p.Owned})
			}
			n, err := s.E.Proven(me, known)
			if err != nil {
				return nil, bad("%s", err)
			}
			return map[string]int{"lit": n}, nil
		}},
	}
}
