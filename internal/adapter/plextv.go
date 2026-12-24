package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Signing in with Plex. The person signs in on Plex's own page; nobody types a password here. Plex then hands over a token,
// which stays on this machine and is never given to a page.
var (
	PlexTV   = "https://plex.tv/api/v2"
	PlexPage = "https://app.plex.tv/auth"
)

// PlexPin is a slip that waits for somebody to sign in.
type PlexPin struct {
	ID   int64
	Code string
}

// PlexServer is a server the account may use. Its token is for that server.
type PlexServer struct {
	Machine string `json:"machine"`
	Name    string `json:"name"`
	Owned   bool   `json:"owned"`
	Token   string `json:"-"`
	Ways    []Way  `json:"-"`
}

// Way is one address a server says it has.
type Way struct {
	URI, Address string
	Port         int
	Local, Relay bool
}

var plexNet = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func plexTV(ctx context.Context, method, path, me, token string, v any) error {
	q, err := http.NewRequestWithContext(ctx, method, PlexTV+path, nil)
	if err != nil {
		return err
	}
	q.Header.Set("Accept", "application/json")
	q.Header.Set("X-Plex-Product", "Outtakarr")
	q.Header.Set("X-Plex-Device-Name", "Outtakarr")
	q.Header.Set("X-Plex-Client-Identifier", me)
	if token != "" {
		q.Header.Set("X-Plex-Token", token)
	}
	r, err := plexNet.Do(q)
	if err != nil {
		return errors.New("plex.tv could not be reached from this machine")
	}
	defer r.Body.Close()
	switch {
	case r.StatusCode == 404 || r.StatusCode == 410:
		return ErrSlip
	case r.StatusCode == 429:
		return errors.New("Plex asks to slow down. Try again in a minute")
	case r.StatusCode/100 != 2:
		return fmt.Errorf("plex.tv answered with %d", r.StatusCode)
	case v == nil:
		return nil
	}
	if json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(v) != nil {
		return errors.New("plex.tv said something that could not be read")
	}
	return nil
}

// ErrSlip is a sign-in that waited too long.
var ErrSlip = errors.New("that sign-in ran out. Start it again")

// PlexAsk starts a sign-in. The person goes to the address it gives.
func PlexAsk(ctx context.Context, me string) (p PlexPin, page string, err error) {
	if err = plexTV(ctx, "POST", "/pins?strong=true", me, "", &p); err != nil {
		return p, "", err
	}
	if p.ID == 0 || p.Code == "" {
		return p, "", errors.New("plex.tv said something that could not be read")
	}
	q := url.Values{"clientID": {me}, "code": {p.Code}, "context[device][product]": {"Outtakarr"}}
	return p, PlexPage + "#?" + q.Encode(), nil
}

// PlexToken is empty until they have signed in.
func PlexToken(ctx context.Context, me string, p PlexPin) (string, error) {
	var r struct{ AuthToken *string }
	if err := plexTV(ctx, "GET", "/pins/"+strconv.FormatInt(p.ID, 10), me, "", &r); err != nil || r.AuthToken == nil {
		return "", err
	}
	return *r.AuthToken, nil
}

// PlexWho is the number plex.tv knows somebody by. Servers know everybody but their owner by the same one.
func PlexWho(ctx context.Context, me, token string) (string, error) {
	var r struct{ ID int64 }
	if err := plexTV(ctx, "GET", "/user", me, token, &r); err != nil {
		return "", err
	}
	if r.ID == 0 {
		return "", errors.New("plex.tv did not say who that is")
	}
	return strconv.FormatInt(r.ID, 10), nil
}

// PlexForget makes a token worthless once it is no longer needed.
func PlexForget(ctx context.Context, me, token string) error {
	return plexTV(ctx, "DELETE", "/users/signout", me, token, nil)
}

// PlexServers lists the servers of an account. It asks plex.tv and none of the servers.
func PlexServers(ctx context.Context, me, token string) ([]PlexServer, error) {
	var rs []struct {
		Name, Provides, ClientIdentifier, AccessToken string
		Owned                                         bool
		Connections                                   []Way
	}
	if err := plexTV(ctx, "GET", "/resources?includeHttps=1", me, token, &rs); err != nil {
		return nil, err
	}
	out := []PlexServer{}
	for _, r := range rs {
		if slices.Contains(strings.Split(r.Provides, ","), "server") && r.ClientIdentifier != "" && r.AccessToken != "" {
			out = append(out, PlexServer{r.ClientIdentifier, r.Name, r.Owned, r.AccessToken, r.Connections})
		}
	}
	slices.SortStableFunc(out, func(a, b PlexServer) int {
		if a.Owned != b.Owned {
			if a.Owned {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

// Reach finds an address where the server answers from here, the nearest first. Each has to say it is that very server
// before it is trusted with the token, and a token only goes over plain http when it does not leave this machine.
func (p PlexServer) Reach(ctx context.Context) (string, error) {
	var near, home, away []string
	for _, w := range p.Ways {
		if w.Relay {
			continue
		}
		if w.Port > 0 && w.Local {
			near = append(near, "http://127.0.0.1:"+strconv.Itoa(w.Port))
		}
		u, err := url.Parse(w.URI)
		if err != nil || u.Host == "" {
			continue
		}
		if ip := net.ParseIP(u.Hostname()); u.Scheme != "https" && !(u.Scheme == "http" && ip != nil && ip.IsLoopback()) {
			continue
		}
		if w.Local {
			home = append(home, "https://"+u.Host)
		} else {
			away = append(away, "https://"+u.Host)
		}
		if u.Scheme == "http" {
			near = append(near, "http://"+u.Host)
		}
	}
	near = append(near, "http://127.0.0.1:32400")
	all, seen := slices.Concat(near, home, away), map[string]bool{}
	for _, a := range all {
		if seen[a] || ctx.Err() != nil {
			continue
		}
		seen[a] = true
		try, stop := context.WithTimeout(ctx, 5*time.Second)
		q, err := http.NewRequestWithContext(try, "GET", a+"/identity", nil)
		if err == nil {
			q.Header.Set("Accept", "application/json")
			var r *http.Response
			if r, err = plexNet.Do(q); err == nil {
				var b struct {
					MediaContainer struct{ MachineIdentifier string }
				}
				err = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&b)
				r.Body.Close()
				if err == nil && b.MediaContainer.MachineIdentifier == p.Machine {
					stop()
					return a, nil
				}
			}
		}
		stop()
	}
	return "", fmt.Errorf("%s belongs to that account, but it does not answer from this machine. Is it running? If you know an address that works from here, type it in below", p.Name)
}
