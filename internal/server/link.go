package server

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"log"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/merge"
	"github.com/ispacecase/outtakarr/internal/reel"
	"github.com/ispacecase/outtakarr/internal/store"
	"github.com/ispacecase/outtakarr/internal/tale"
)

// Two copies that belong together. The one next to the files is home. A person signed in there makes a code, types it
// into the other copy, and from then on that copy is away: it asks home as that person, and never as anybody else.
// Home never calls the other one, so only one of them needs an address.

// forCopies is all that another copy may ask of home. Accounts, passwords, programs, folders and machines are not on it.
var forCopies = map[string]bool{}

func init() {
	for _, k := range []string{"GET me", "GET home", "GET tick", "POST rows", "GET fields", "GET detail", "POST whatif", "GET art", "GET street/art",
		"GET slim", "GET slim/offers", "GET press", "GET press/studio", "POST press/try", "POST preview/press", "POST press/begin", "POST press/pause", "POST press/off", "POST preview/shrink", "POST preview", "POST preview/bin", "POST preview/swap", "POST preview/join", "POST run", "GET ops", "GET op", "POST settle", "POST stop",
		"POST answer", "GET proposals", "GET bin", "GET trends", "GET trouble", "POST dismiss", "GET views", "POST views", "POST mark", "POST unmark", "POST suggest", "POST end", "POST sync",
		"GET settings", "POST settings", "POST how", "GET matches", "GET people",
		"GET street", "POST street/share", "POST street/dare", "POST town/letter", "POST town/cat", "GET game/media",
		"POST link/meet", "POST link/take", "POST link/give", "POST link/wish", "POST link/line", "GET wishes", "POST wish/no", "POST link/bye"} {
		forCopies[k] = true
	}
}

// looks are what is left of that for a copy that may only look: it sees everything, and keeps this person's own things
// together. Anything not named here is refused, so something new has to be let in on purpose.
var looks = map[string]bool{}

func init() {
	for k := range forCopies {
		looks[k] = strings.HasPrefix(k, "GET ")
	}
	for _, k := range []string{"POST rows", "POST whatif", "POST sync", "POST street/share", "POST street/dare", "POST town/letter", "POST town/cat",
		"POST link/meet", "POST link/take", "POST link/give", "POST link/line", "POST wish/no", "POST link/bye"} {
		looks[k] = true
	}
}

// homeFirst are asked at home, and answered from what is known here when home is out of reach.
var homeFirst = map[string]bool{"GET home": true, "POST rows": true, "GET detail": true, "POST whatif": true, "GET slim": true, "GET press": true, "GET ops": true, "GET op": true, "GET proposals": true, "GET bin": true, "GET trouble": true, "GET views": true, "GET trends": true, "GET wishes": true}

// deeds are small things somebody does that are kept and told at home later.
var deeds = map[string]bool{"POST mark": true, "POST town/letter": true, "POST town/cat": true, "POST dismiss": true}

// ours stay on the copy they were asked of.
func ours(k string) bool {
	_, p, _ := strings.Cut(k, " ")
	for _, x := range []string{"me", "first", "login", "logout", "password", "fields", "tick", "here", "tokens", "token", "token/drop", "users", "switches", "link", "art", "street", "town", "wish", "wish/no"} {
		if p == x {
			return true
		}
	}
	for _, x := range []string{"teller", "game", "link/", "trail", "town/", "street/"} {
		if strings.HasPrefix(p, x) {
			return p != "street/share" && p != "street/dare" && !deeds[k]
		}
	}
	return false
}

// bond is what the copy that is away knows about home.
type bond struct {
	URL    string            `json:"url"`
	Home   string            `json:"home"`  // which home, so it is noticed when another one answers there
	Name   string            `json:"name"`  // of the person there
	Login  string            `json:"login"` // of the person here
	Secret map[string]string `json:"secret"`
	Not    []string          `json:"not,omitempty"` // what they chose not to bring together
	Met    time.Time         `json:"met"`           // when everything was last the same on both
	Tool   bool              `json:"tool"`          // home can cut clips out of films
	Mates  map[string]string `json:"mates,omitempty"`
	Gone   bool              `json:"gone,omitempty"` // home does not know this copy any more
}

type copies struct {
	mu    sync.Mutex
	codes map[string]code // by fingerprint
	met   sync.Mutex      // one meeting at a time
	down  time.Time       // when home last did not answer
	err   string
	soon  chan struct{} // something was just done at home from here, so what is known here is old
}

type code struct {
	User, Hash string
	Until      time.Time
}

const codeFor = 15 * time.Minute

func (s *Server) bond() *bond {
	var b bond
	if s.E.DB.Get("here", "bond", &b) != nil || b.URL == "" {
		return nil
	}
	return &b
}

func (s *Server) homeID() string {
	id := ""
	if s.E.DB.Get("here", "id", &id) != nil || id == "" {
		id = core.NewID()
		s.E.DB.Put("here", "id", id)
	}
	return id
}

// linked is who a copy that is away speaks for: that person, as they are right now.
func (s *Server) linked(r *http.Request, x Session, u User) *who {
	if now := time.Now(); now.Sub(x.Seen) > time.Minute {
		s.owning.Lock()
		var y Session
		if s.E.DB.Get("link", x.ID, &y) == nil { // it may have been taken away this very moment
			y.Seen = now
			s.E.DB.Put("link", x.ID, y)
		}
		s.owning.Unlock()
	}
	w := &who{Name: u.Name, Role: u.Role, Person: u.Person, Level: roles[u.Role], Login: strings.ToLower(u.Name), hash: u.Hash, Copy: true}
	if u.Role != "admin" || x.Look && !looks[r.Method+" "+strings.TrimPrefix(r.URL.Path, "/api/")] {
		w.Level = 0
	}
	return w
}

// safeHome says whether a secret may travel to this address: over https, or without leaving the house.
func safeHome(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Scheme != "https" && u.Scheme != "http" {
		return nil, bad("that does not look like a code from the other copy")
	}
	if u.Fragment = ""; u.Scheme == "https" {
		return u, nil
	}
	h := u.Hostname()
	if a, err := netip.ParseAddr(h); h == "localhost" || err == nil && (a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || netip.MustParsePrefix("100.64.0.0/10").Contains(a)) {
		return u, nil
	}
	return nil, bad("%s is not a safe address for this: anybody on the way could read along. Open the other copy over https, or through a tunnel, and make the code there", u.Host)
}

var homes = &http.Client{
	Timeout:       5 * time.Minute,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, // the secret goes to home and nowhere else
	Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: 6 * time.Second}).DialContext, TLSHandshakeTimeout: 8 * time.Second,
		ResponseHeaderTimeout: 90 * time.Second, MaxIdleConnsPerHost: 8, IdleConnTimeout: 2 * time.Minute, ForceAttemptHTTP2: true},
}

var errOut = errors.New("home is out of reach right now")

// call asks home something. The answer has to be closed.
func (s *Server) ask(ctx context.Context, b *bond, method, path string, body io.Reader, more http.Header) (*http.Response, error) {
	sec, err := s.E.DB.Unseal(b.Secret["sealed"])
	if err != nil {
		return nil, err
	}
	r, err := http.NewRequestWithContext(ctx, method, b.URL+"/api/"+path, body)
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Copy "+sec["key"])
	for k, v := range more {
		r.Header[k] = v
	}
	x, err := homes.Do(r)
	if err == nil && (x.StatusCode >= 500 || x.StatusCode >= 300 && x.StatusCode < 400 || x.Header.Get("X-Outtakarr-Home") != b.Home) { // a web server in between, or another copy
		x.Body.Close()
		if err = errOut; x.StatusCode == 500 {
			err = errors.New("something went wrong at home; its log has more")
		}
	}
	s.copies.mu.Lock()
	defer s.copies.mu.Unlock()
	if s.copies.down, s.copies.err = (time.Time{}), ""; err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		s.copies.down, s.copies.err = time.Now(), errOut.Error()
		return nil, errOut
	}
	if x.StatusCode == 401 {
		x.Body.Close()
		b.Gone = true
		s.E.DB.Put("here", "bond", b)
		return nil, errOut
	}
	return x, nil
}

func (s *Server) homeDown() bool {
	s.copies.mu.Lock()
	defer s.copies.mu.Unlock()
	return time.Since(s.copies.down) < 20*time.Second
}

// tellHome sends v and reads the answer into out.
func (s *Server) tellHome(ctx context.Context, b *bond, path string, v, out any) error {
	j, err := json.Marshal(v)
	if err != nil {
		return err
	}
	x, err := s.ask(ctx, b, "POST", path, bytes.NewReader(j), http.Header{"X-Pack": {"1"}})
	if err != nil {
		return err
	}
	defer x.Body.Close()
	body := io.Reader(io.LimitReader(x.Body, 256<<20))
	if x.Header.Get("X-Pack") != "" {
		z, err := gzip.NewReader(body)
		if err != nil {
			return errOut
		}
		body = io.LimitReader(z, 1<<30)
	}
	if x.StatusCode != 200 {
		var e struct{ Error string }
		json.NewDecoder(body).Decode(&e)
		return fail{x.StatusCode, e.Error, nil}
	}
	return json.NewDecoder(body).Decode(out)
}

// across decides, on a copy that is away, whether something is answered here or at home.
func (s *Server) across(method, path string, rt route) route {
	k := method + " " + path
	if ours(k) {
		return rt
	}
	here := rt.f
	rt.f = func(c *call) (any, error) {
		b := s.bond()
		if b == nil || c.Who == nil {
			return here(c)
		}
		if c.Who.Login != b.Login {
			return nil, fail{403, "this copy belongs together with somebody else's", nil}
		}
		var body []byte
		if method != "GET" {
			var err error
			if body, err = io.ReadAll(http.MaxBytesReader(c.W, c.Body, 4<<20)); err != nil {
				return nil, bad("that request could not be read")
			}
		}
		again := func() *call {
			d := *c
			d.Request = c.Request.Clone(c.Context())
			d.Body = io.NopCloser(bytes.NewReader(body))
			return &d
		}
		if !b.Gone && !(homeFirst[k] && s.homeDown()) {
			ctx, stop := context.WithTimeout(c.Context(), map[bool]time.Duration{true: 12 * time.Second, false: 4 * time.Minute}[homeFirst[k]])
			defer stop()
			p := path
			if c.URL.RawQuery != "" {
				p += "?" + c.URL.RawQuery
			}
			x, err := s.ask(ctx, b, method, p, bytes.NewReader(body), nil)
			if err == nil {
				defer x.Body.Close()
				if deeds[k] && x.StatusCode == 200 {
					s.meet(c.Context()) // so it is here as well when the page looks again
				} else if method != "GET" && !homeFirst[k] && !strings.HasPrefix(path, "preview") {
					select {
					case s.copies.soon <- struct{}{}:
					default:
					}
				}
				for _, h := range []string{"Content-Type", "Content-Disposition"} {
					if v := x.Header.Get(h); v != "" {
						c.W.Header().Set(h, v)
					}
				}
				c.W.Header().Set("Cache-Control", "no-store")
				c.W.Header().Set("X-Outtakarr-As-Of", "now")
				c.W.WriteHeader(x.StatusCode)
				io.Copy(c.W, x.Body)
				return nil, nil
			}
		}
		switch {
		case homeFirst[k]:
			c.W.Header().Set("X-Outtakarr-As-Of", b.Met.Format(time.RFC3339))
			return here(again())
		case deeds[k]:
			out, err := here(again())
			if err != nil {
				return nil, err
			}
			id := core.NewID()
			return out, s.E.DB.Put("deed", id, deed{id, path, body, time.Now().UTC()})
		case k == "POST preview": // looked at with what is known here; saying yes to it is a wish
			var ch core.Choice
			if err := again().into(&ch); err != nil {
				return nil, err
			}
			p := s.planShow(s.E.Lib().Plan(ch))
			p.ID = "later"
			return map[string]any{"plan": p, "asOf": b.Met}, nil
		}
		if b.Gone {
			return nil, fail{503, "home does not know this copy any more. Put in a new code, in Settings", nil}
		}
		return nil, fail{503, "home is out of reach, and this has to happen there. Try again when it is back", nil}
	}
	return rt
}

type deed struct {
	ID   string          `json:"id"`
	Path string          `json:"path"`
	Body json.RawMessage `json:"body"`
	At   time.Time       `json:"at"`
}

func digest(m map[string]string) string {
	out := []string{}
	for k, v := range m {
		out = append(out, k+"\x00"+v)
	}
	slices.Sort(out)
	b, _ := json.Marshal(out)
	return core.Sum(b)
}

func sums(m map[string]core.Leaf) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = core.Sum(v.Body)
	}
	return out
}

// drawer is one kind of document as this person may have it from home.
func (s *Server) drawer(login, kind string) (map[string]core.Leaf, error) {
	if slices.Contains(core.Theirs, kind) {
		return s.E.Mine(login, kind)
	}
	return s.E.Show(login, kind)
}

func (s *Server) linkRoutes() map[string]route {
	own := func(f func(*call, string) (any, error)) func(*call) (any, error) { // the person on the page, or their other copy
		return func(c *call) (any, error) {
			me, err := c.mine()
			if err != nil {
				return nil, err
			}
			return f(c, me)
		}
	}
	copyOnly := func(f func(*call, string) (any, error)) route {
		return route{Admin, own(func(c *call, me string) (any, error) {
			if !c.Who.Copy {
				return nil, fail{403, "only another copy asks that", nil}
			}
			return f(c, me)
		})}
	}
	return map[string]route{
		// at home
		"GET link": {Admin, own(func(c *call, me string) (any, error) {
			if b := s.bond(); b != nil {
				s.copies.mu.Lock()
				defer s.copies.mu.Unlock()
				kept, _ := store.All[core.Wish](s.E.DB, "wished")
				ds, _ := store.All[deed](s.E.DB, "deed")
				return map[string]any{"away": true, "url": b.URL, "name": b.Name, "met": b.Met, "not": b.Not, "gone": b.Gone, "trouble": s.copies.err, "waiting": len(kept) + len(ds)}, nil
			}
			ls, _ := store.All[Session](s.E.DB, "link")
			ls = slices.DeleteFunc(ls, func(x Session) bool { return x.User != me })
			return map[string]any{"away": false, "copies": ls, "empty": s.bare() == nil}, nil
		})},
		"POST link/code": {Admin, own(func(c *call, me string) (any, error) {
			var x struct{ URL string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if s.Open || c.Who.Copy {
				return nil, bad("the demo has nothing to bring together")
			}
			if s.E.IsAway() {
				return nil, bad("this copy is away itself. Make the code on the one next to your files")
			}
			if s.E.LightOf(me).Given {
				return nil, bad("choose a password of your own first; somebody else set the one you have")
			}
			u, err := safeHome(x.URL)
			if err != nil {
				return nil, err
			}
			const letters = "23456789abcdefghjkmnpqrstuvwxyz"
			b := []byte{}
			for len(b) < 16 { // 79 bits, and it only lasts a quarter of an hour
				r := make([]byte, 1)
				if rand.Read(r); int(r[0]) < len(letters)*8 {
					b = append(b, letters[int(r[0])%len(letters)])
				}
			}
			t := string(b)
			s.copies.mu.Lock()
			defer s.copies.mu.Unlock()
			if s.copies.codes == nil {
				s.copies.codes = map[string]code{}
			}
			maps.DeleteFunc(s.copies.codes, func(_ string, c code) bool { return c.User == me || time.Now().After(c.Until) })
			s.copies.codes[print(t)] = code{me, c.Who.hash, time.Now().Add(codeFor)}
			return map[string]any{"code": u.String() + "#" + t[:4] + "-" + t[4:8] + "-" + t[8:12] + "-" + t[12:], "until": time.Now().Add(codeFor)}, nil
		})},
		"POST link/open": {0, func(c *call) (any, error) { // the other copy brings the code
			var x struct{ Code, Name string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if !s.g.try("link "+addr(c.Request), 60, time.Now()) { // the code itself cannot be guessed; this keeps the noise down
				return nil, fail{429, "too many tries; wait fifteen minutes", nil}
			}
			f := print(strings.ToLower(strings.ReplaceAll(strings.TrimSpace(x.Code), "-", "")))
			s.copies.mu.Lock()
			k, had := s.copies.codes[f]
			delete(s.copies.codes, f) // once
			s.copies.mu.Unlock()
			s.owning.Lock()
			defer s.owning.Unlock()
			u, there := s.user(k.User)
			if !had || time.Now().After(k.Until) || !there || u.Hash != k.Hash || roles[u.Role] < Operator {
				return nil, fail{403, "that code is not right, or it is too old. Make a new one at home", nil}
			}
			t := secret()
			name := []rune(strings.TrimSpace(x.Name))
			l := Session{ID: print(t), User: k.User, Name: string(name[:min(len(name), 60)]), Made: time.Now(), Seen: time.Now()}
			if err := s.E.DB.Put("link", l.ID, l); err != nil {
				return nil, err
			}
			return map[string]any{"key": t, "home": s.homeID(), "name": u.Name}, nil
		}},
		"POST link/copy": {Admin, own(func(c *call, me string) (any, error) { // change or end one
			var x struct {
				ID   string
				Look *bool
				Out  bool
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			s.owning.Lock()
			defer s.owning.Unlock()
			var l Session
			if s.E.DB.Get("link", x.ID, &l) != nil || l.User != me {
				return nil, fail{404, "there is no such copy", nil}
			}
			if x.Out {
				return ok, s.E.DB.Del("link", x.ID)
			}
			if x.Look != nil {
				l.Look = *x.Look
			}
			return ok, s.E.DB.Put("link", x.ID, l)
		})},
		"POST link/bye": copyOnly(func(c *call, me string) (any, error) {
			k, _ := strings.CutPrefix(c.Header.Get("Authorization"), "Copy ")
			return ok, s.E.DB.Del("link", print(k))
		}),
		"POST link/meet": copyOnly(func(c *call, me string) (any, error) {
			var x struct{ Sums map[string]string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			differ := map[string]map[string]string{}
			for k, was := range x.Sums {
				d, err := s.drawer(me, k)
				if err != nil {
					return nil, err
				}
				if m := sums(d); digest(m) != was {
					differ[k] = m
				}
			}
			return pack(c, map[string]any{"differ": differ, "now": time.Now().UTC(), "tool": reel.Tool() != "", "mates": s.housemates(me), "others": s.others(me, s.E.Clock())})
		}),
		"POST link/take": copyOnly(func(c *call, me string) (any, error) {
			var x struct {
				Kind string
				IDs  []string
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			d, err := s.drawer(me, x.Kind)
			if err != nil {
				return nil, err
			}
			out, n := []core.Leaf{}, 0
			for _, id := range x.IDs {
				if l, had := d[id]; had {
					if n += len(l.Body); n > 48<<20 && len(out) > 0 {
						break // the rest when it is asked for again
					}
					out = append(out, l)
				}
			}
			return pack(c, out)
		}),
		"POST link/give": copyOnly(func(c *call, me string) (any, error) {
			var l core.Leaf
			if err := json.NewDecoder(http.MaxBytesReader(c.W, c.Body, 12<<20)).Decode(&l); err != nil {
				return nil, bad("that request could not be read")
			}
			turn, _ := s.gaming.LoadOrStore(me, &sync.Mutex{}) // nobody is in the middle of a sentence
			turn.(*sync.Mutex).Lock()
			defer turn.(*sync.Mutex).Unlock()
			s.owning.Lock()
			defer s.owning.Unlock()
			if u, had := s.user(me); !had || u.Hash != c.Who.hash {
				return nil, fail{403, "sign in again", nil}
			}
			done, err := s.E.Keep(me, l)
			if done {
				s.E.Ver.Add(1)
			}
			return map[string]bool{"done": done}, err
		}),
		"POST link/wish": copyOnly(func(c *call, me string) (any, error) {
			var w core.Wish
			if err := c.into(&w); err != nil {
				return nil, err
			}
			if w.By, w.Name = me, c.Who.Name; w.ID == "" || len(w.ID) > 64 {
				return nil, bad("that is no wish")
			}
			return s.E.Grant(func() (*core.Plan, func() (*core.Op, error), error) {
				p, err := s.E.Preview(context.WithoutCancel(c.Context()), c.Who.Name, w.Choice)
				return p, func() (*core.Op, error) { return s.E.Run(context.WithoutCancel(c.Context()), c.Who.Name, p.ID) }, err
			}, w)
		}),
		"POST link/line": copyOnly(func(c *call, me string) (any, error) { // words out of a film or a book, for the game over there
			var x struct{ Key, Seed, What string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			out := ""
			if x.What == "page" {
				if l, err := s.leaf(c.Context(), me, x.Key, x.Seed); err == nil {
					out = strings.Join(l.Text, "\n")
				}
			} else {
				out = s.line(c.Context(), me, x.Key, x.Seed)
			}
			return map[string]string{"text": out}, nil
		}),
		"GET wishes": {Operator, own(func(c *call, me string) (any, error) {
			out := []core.Wish{}
			for _, k := range []string{"wish", "wished"} {
				ws, _ := store.All[core.Wish](s.E.DB, k)
				for _, w := range ws {
					if w.By == me && w.State != "no" && !(w.State == "done" && time.Since(w.At) > 48*time.Hour) {
						w.Knew, w.Gist = nil, ""
						out = append(out, w)
					}
				}
			}
			return out, nil
		})},
		"POST wish": {Operator, own(func(c *call, me string) (any, error) { // said yes to, while home was out of reach
			var ch core.Choice
			if err := c.into(&ch); err != nil {
				return nil, err
			}
			if !s.E.IsAway() {
				return nil, bad("this can happen right away here")
			}
			return s.E.WishFor(me, c.Who.Name, ch)
		})},
		"POST wish/no": {Operator, own(func(c *call, me string) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			var w core.Wish
			if s.E.DB.Get("wished", x.ID, &w) == nil && w.By == me {
				return ok, s.E.DB.Del("wished", x.ID)
			}
			if b := s.bond(); b != nil {
				if err := s.tellHome(c.Context(), b, "wish/no", x, &struct{}{}); err != nil {
					return nil, err
				}
				s.meet(c.Context())
				return ok, nil
			}
			if s.E.DB.Get("wish", x.ID, &w) != nil || w.By != me {
				return nil, fail{404, "there is no such wish", nil}
			}
			w.State = "no" // kept, so it cannot be brought again
			return ok, s.E.DB.Put("wish", w.ID, w)
		})},

		// away
		"POST link/join": {Admin, own(func(c *call, me string) (any, error) {
			var x struct{ Code, Name string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.join(c, me, x.Code, x.Name)
		})},
		"POST link/now": {Operator, own(func(c *call, me string) (any, error) { return ok, s.meet(c.Context()) })},
		"POST link/not": {Admin, own(func(c *call, me string) (any, error) {
			var x struct{ Not []string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			s.copies.met.Lock()
			defer s.copies.met.Unlock()
			b := s.bond()
			if b == nil {
				return nil, bad("this copy is on its own")
			}
			b.Not = slices.DeleteFunc(x.Not, func(k string) bool { return groups[k] == nil })
			return ok, s.E.DB.Put("here", "bond", b)
		})},
		"POST link/leave": {Admin, own(func(c *call, me string) (any, error) {
			s.copies.met.Lock()
			defer s.copies.met.Unlock()
			b := s.bond()
			if b == nil {
				return ok, nil
			}
			ctx, stop := context.WithTimeout(c.Context(), 10*time.Second)
			defer stop()
			err := s.tellHome(ctx, b, "link/bye", struct{}{}, &struct{}{})
			if e := s.E.LetGo(); e != nil {
				return nil, e
			}
			for _, k := range []string{"wished", "deed"} {
				ds, _ := s.E.DB.Raw(k)
				for id := range ds {
					s.E.DB.Del(k, id)
				}
			}
			if e := s.E.DB.Del("here", "bond"); e != nil { // last, so it is never without both
				return nil, e
			}
			s.E.Hold(false)
			if e := s.E.Start(context.WithoutCancel(c.Context())); e != nil {
				return nil, e
			}
			return map[string]bool{"told": err == nil}, nil
		})},
	}
}

func pack(c *call, v any) (any, error) {
	if c.Header.Get("X-Pack") == "" {
		return v, nil
	}
	c.W.Header().Set("Content-Type", "application/json; charset=utf-8")
	c.W.Header().Set("X-Pack", "gzip")
	z, _ := gzip.NewWriterLevel(c.W, gzip.BestSpeed)
	json.NewEncoder(z).Encode(v)
	return nil, z.Close()
}

// bare says why this copy cannot become one that is away, if it cannot.
func (s *Server) bare() error {
	switch {
	case s.Open:
		return bad("the demo cannot be joined to anything")
	case len(s.E.Conns()) > 0 || len(s.E.Settings().Roots) > 0:
		return bad("this copy already looks after programs or folders of its own. The copy that joins has to be a fresh one; make the code here instead, and put it in there")
	case len(s.users()) != 1:
		return bad("more than one person signs in here. The copy that joins belongs to one person")
	}
	return nil
}

func (s *Server) join(c *call, me, typed, name string) error {
	s.copies.met.Lock()
	defer s.copies.met.Unlock()
	was := s.bond()
	if was == nil {
		if err := s.bare(); err != nil {
			return err
		}
	} else if was.Login != me {
		return fail{403, "this copy belongs together with somebody else's", nil}
	}
	at, k, had := strings.Cut(strings.TrimSpace(typed), "#")
	if !had {
		return bad("a code has the address of the other copy in it, like https://box.example/outtakarr#ab12-cd34-ef56-gh78. Copy all of it")
	}
	u, err := safeHome(at)
	if err != nil {
		return err
	}
	if name = strings.TrimSpace(name); name == "" {
		if name, _ = os.Hostname(); name == "" {
			name = "Another copy"
		}
	}
	j, _ := json.Marshal(map[string]string{"code": k, "name": name})
	r, err := http.NewRequestWithContext(c.Context(), "POST", u.String()+"/api/link/open", bytes.NewReader(j))
	if err != nil {
		return bad("that does not look like a code from the other copy")
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Outtakarr", "1")
	x, err := homes.Do(r)
	if err != nil {
		return fail{502, "nothing answers at " + u.Host + ". Is the other copy running, and can this computer open that address?", nil}
	}
	defer x.Body.Close()
	var y struct{ Key, Home, Name, Error string }
	if json.NewDecoder(io.LimitReader(x.Body, 1<<16)).Decode(&y) != nil || x.StatusCode == 200 && (y.Key == "" || y.Home == "") {
		return fail{502, "something else than Outtakarr answers at " + u.Host, nil}
	}
	if x.StatusCode != 200 {
		return fail{400, y.Error, nil}
	}
	if y.Home == s.homeID() {
		return bad("that is a code of this very copy. Put it in on the other one")
	}
	b := &bond{URL: u.String(), Home: y.Home, Name: y.Name, Login: me, Secret: map[string]string{"sealed": s.E.DB.Seal(map[string]string{"key": y.Key})}}
	if was != nil && was.Home == b.Home && was.Name == b.Name {
		b.Not, b.Met = was.Not, was.Met
	} else { // somebody else, or somewhere else: nothing was ever the same on both
		ds, _ := s.E.DB.Raw("agreed")
		for id := range ds {
			s.E.DB.Del("agreed", id)
		}
	}
	s.E.Hold(true)
	if err := s.E.DB.Put("here", "bond", b); err != nil {
		return err
	}
	return s.gather(c.Context(), b)
}

// groups are what a person can choose to keep apart, in words of theirs.
var groups = map[string][]string{"game": {"game", "flat", "shelf"}, "evenings": {"trail", "photo", "night", "down"}}

// meet brings both copies together, if there are two.
func (s *Server) meet(ctx context.Context) error {
	s.copies.met.Lock()
	defer s.copies.met.Unlock()
	b := s.bond()
	if b == nil {
		return nil
	}
	if b.Gone {
		return fail{503, "home does not know this copy any more. Put in a new code", nil}
	}
	return s.gather(ctx, b)
}

type agreed struct {
	Sum  string          `json:"sum"`
	Body json.RawMessage `json:"body,omitempty"`
}

func (s *Server) gather(ctx context.Context, b *bond) error {
	// What was done here while home was away goes first, so it is in what comes back.
	ds, _ := store.All[deed](s.E.DB, "deed")
	slices.SortFunc(ds, func(x, y deed) int { return x.At.Compare(y.At) })
	for _, d := range ds {
		err := s.tellHome(ctx, b, d.Path, d.Body, &json.RawMessage{})
		var f fail
		if err != nil && !errors.As(err, &f) {
			return err
		} else if err != nil { // home said no, and will again
			log.Printf("home did not take %s from %s: %v", d.Path, d.At.Format(time.RFC3339), err)
		}
		s.E.DB.Del("deed", d.ID)
	}
	have := map[string]map[string]string{}
	mine, all := map[string]map[string]core.Leaf{}, map[string]string{}
	for _, k := range core.Shown {
		have[k] = s.E.HaveShown(k)
		all[k] = digest(have[k])
	}
	apart := map[string]bool{}
	for _, g := range b.Not {
		for _, k := range groups[g] {
			apart[k] = true
		}
	}
	var r struct {
		Differ map[string]map[string]string
		Now    time.Time
		Tool   bool
		Mates  map[string]string
		Others []tale.Other
	}
	if err := s.tellHome(ctx, b, "link/meet", map[string]any{"sums": all}, &r); err != nil {
		return err
	}
	if r.Mates[b.Login] != "" {
		return bad("somebody else at home is called %s, like you are here, and then nobody could tell you apart. Give this copy's account another name", b.Login)
	}
	changed := false
	for _, k := range core.Shown {
		at, differs := r.Differ[k]
		if !differs {
			continue
		}
		want := []string{}
		for id, h := range at {
			if have[k][id] != h {
				want = append(want, id)
			}
		}
		slices.Sort(want)
		ls, err := s.fetch(ctx, b, k, want)
		if err != nil {
			return err
		}
		if err := s.E.TakeIn(b.Login, k, at, ls); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		if err := s.E.LookAgain(); err != nil {
			return err
		}
	}
	// What the person made is brought together here. Trails come before their photos.
	all = map[string]string{}
	for _, k := range core.Theirs {
		if apart[k] {
			continue
		}
		var err error
		if mine[k], err = s.E.Mine(b.Login, k); err != nil {
			return err
		}
		all[k] = digest(sums(mine[k]))
	}
	r.Differ = nil
	if err := s.tellHome(ctx, b, "link/meet", map[string]any{"sums": all}, &r); err != nil {
		return err
	}
	skew := time.Until(r.Now)
	for _, k := range core.Theirs {
		at, differs := r.Differ[k]
		if apart[k] {
			continue
		}
		if !differs {
			for id, l := range mine[k] {
				s.agree(k, id, l.Body)
			}
			continue
		}
		if err := s.weave(ctx, b, k, mine[k], at, skew); err != nil {
			return err
		}
	}
	// And last what they wished for, now that both know the same.
	ws, _ := store.All[core.Wish](s.E.DB, "wished")
	slices.SortFunc(ws, func(x, y core.Wish) int { return x.At.Compare(y.At) })
	for _, w := range ws {
		var o core.Wish
		w.At = w.At.Add(skew) // by home's clock
		if err := s.tellHome(ctx, b, "link/wish", w, &o); err != nil {
			var f fail
			if !errors.As(err, &f) {
				return err
			}
			o = w
			o.State, o.Why = "waiting", f.Text
		}
		if err := errors.Join(s.E.DB.Put("wish", o.ID, o), s.E.DB.Del("wished", w.ID)); err != nil {
			return err
		}
	}
	s.E.DB.Put("here", "others", r.Others)
	b.Met, b.Tool, b.Mates = time.Now().UTC(), r.Tool, r.Mates
	return s.E.DB.Put("here", "bond", b)
}

func (s *Server) fetch(ctx context.Context, b *bond, kind string, want []string) (out []core.Leaf, err error) {
	for len(want) > 0 {
		var ls []core.Leaf
		if err := s.tellHome(ctx, b, "link/take", map[string]any{"kind": kind, "ids": want[:min(len(want), 2000)]}, &ls); err != nil {
			return nil, err
		}
		got := map[string]bool{}
		for _, l := range ls {
			got[l.ID] = true
		}
		n := len(want)
		if len(ls) == 0 { // gone since a moment ago
			want = want[min(len(want), 2000):]
		} else {
			last := slices.Index(want, ls[len(ls)-1].ID)
			want = want[last+1:]
		}
		if out = append(out, ls...); len(want) >= n {
			return nil, errors.New("home gave an odd answer")
		}
	}
	return out, nil
}

func (s *Server) agree(kind, id string, body []byte) {
	key := kind + "|" + id
	var was agreed
	s.E.DB.Get("agreed", key, &was)
	if sum := core.Sum(body); body == nil {
		s.E.DB.Del("agreed", key)
	} else if was.Sum != sum {
		if kind == "photo" { // never changes, so there is nothing to compare it with
			body = nil
		}
		s.E.DB.Put("agreed", key, agreed{sum, body})
	}
}

// weave brings one kind of what the person made together. at is what home has, by id.
func (s *Server) weave(ctx context.Context, b *bond, kind string, mine map[string]core.Leaf, at map[string]string, skew time.Duration) error {
	ids := map[string]bool{}
	for id := range mine {
		ids[id] = true
	}
	want := []string{}
	for id, sum := range at {
		if ids[id] = true; core.Sum(mine[id].Body) != sum {
			want = append(want, id)
		}
	}
	slices.Sort(want)
	ls, err := s.fetch(ctx, b, kind, want)
	if err != nil {
		return err
	}
	there := map[string]core.Leaf{}
	for _, l := range ls {
		there[l.ID] = l
	}
	give := func(l core.Leaf) (bool, error) {
		var r struct{ Done bool }
		l.At = l.At.Add(skew)
		err := s.tellHome(ctx, b, "link/give", l, &r)
		var f fail
		if errors.As(err, &f) { // home will not have this one, and the others need not wait for it
			log.Printf("home did not take a %s: %s", kind, f.Text)
			return false, nil
		}
		return r.Done, err
	}
	hold := func(l core.Leaf) (bool, error) { // write it down here, unless it changed in the meantime
		s.owning.Lock()
		defer s.owning.Unlock()
		return s.E.Agree(b.Login, l)
	}
	for id := range ids {
		l := mine[id]
		h, r := core.Sum(l.Body), at[id]
		var base agreed
		s.E.DB.Get("agreed", kind+"|"+id, &base)
		t := there[id]
		switch {
		case h == r:
			s.agree(kind, id, l.Body)
		case r == base.Sum: // only here
			if done, err := give(core.Leaf{Kind: kind, ID: id, At: l.At, Body: l.Body, Was: r}); err != nil {
				return err
			} else if done {
				s.agree(kind, id, l.Body)
			}
		case r != "" && core.Sum(t.Body) != r:
			continue // it changed again this very moment; next time
		case h == base.Sum: // only there
			t.Kind, t.ID, t.At, t.Was = kind, id, t.At.Add(-skew), h
			if done, err := hold(t); err != nil {
				return err
			} else if done {
				s.agree(kind, id, t.Body)
			}
		default:
			m, err := both(kind, base.Body, l, t, skew)
			if err != nil {
				log.Printf("a %s could not be brought together: %v", kind, err)
				continue
			}
			now := l.At
			if t.At.Add(-skew).After(now) {
				now = t.At.Add(-skew)
			}
			done, err := hold(core.Leaf{Kind: kind, ID: id, At: now, Body: m, Was: h})
			if err != nil {
				return err
			}
			if done {
				s.agree(kind, id, t.Body)
				if core.Sum(m) == r {
					continue
				}
				if done, err = give(core.Leaf{Kind: kind, ID: id, At: now, Body: m, Was: r}); err != nil {
					return err
				} else if done {
					s.agree(kind, id, m)
				}
			}
		}
	}
	return nil
}

// both is one document that changed on both sides.
func both(kind string, base []byte, here, there core.Leaf, skew time.Duration) ([]byte, error) {
	if kind == "night" { // an evening somebody took out stays out
		for _, l := range []core.Leaf{here, there} {
			var n core.Night
			if json.Unmarshal(l.Body, &n) == nil && n.Gone {
				return l.Body, nil
			}
		}
	}
	return merge.Docs(base, here.Body, there.Body, here.At.After(there.At.Add(-skew)))
}

// Stay keeps two copies together for as long as the program runs.
func (s *Server) Stay(ctx context.Context) {
	for hurry := 0; ; hurry-- {
		if b := s.bond(); b != nil && !b.Gone {
			if err := s.meet(ctx); err != nil && err != errOut {
				log.Printf("bringing both copies together: %v", err)
			}
		}
		wait := 30 * time.Second
		if hurry > 0 { // a cleanup takes a moment, so look a few times
			wait = 3 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-s.copies.soon:
			hurry = 4
			time.Sleep(time.Second)
		case <-time.After(wait):
		}
	}
}

// Belong has to be called before the engine starts.
func (s *Server) Belong() {
	s.copies.soon = make(chan struct{}, 1)
	s.E.Hold(s.bond() != nil)
}

// fromHome passes something out of a file on, a piece at a time, without keeping any of it.
func (s *Server) fromHome(c *call, b *bond, kind, key, seed string) error {
	q := url.Values{"kind": {kind}, "row": {"t:" + key}, "seed": {seed}}
	h := http.Header{}
	for _, k := range []string{"Range", "If-Range"} {
		if v := c.Header.Get(k); v != "" {
			h.Set(k, v)
		}
	}
	x, err := s.ask(c.Context(), b, "GET", "game/media?"+q.Encode(), nil, h)
	if err != nil {
		return fail{503, "the files are at home, and home is out of reach", nil}
	}
	defer x.Body.Close()
	for _, k := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "Cache-Control"} {
		if v := x.Header.Get(k); v != "" {
			c.W.Header().Set(k, v)
		}
	}
	c.W.WriteHeader(x.StatusCode)
	io.Copy(c.W, x.Body)
	return nil
}

func (s *Server) wordsFromHome(ctx context.Context, b *bond, what, key, seed string) string {
	if b.Gone || s.homeDown() {
		return ""
	}
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	var r struct{ Text string }
	if s.tellHome(ctx, b, "link/line", map[string]string{"key": key, "seed": seed, "what": what}, &r) != nil {
		return ""
	}
	return r.Text
}

// cover is one that is here already, or that home has.
func (s *Server) cover(c *call, key string) ([]byte, error) {
	b := s.bond()
	if b == nil {
		return s.E.Cover(c.Context(), key)
	}
	if f, err := os.ReadFile(s.E.ArtFile(key)); err == nil {
		return f, nil
	}
	return s.picture(c.Context(), b, "art?row="+url.QueryEscape("t:"+key), s.E.ArtID(key))
}

// picture asks home for a cover once, and keeps it.
func (s *Server) picture(ctx context.Context, b *bond, path, id string) ([]byte, error) {
	none := errors.New("no cover is known for this")
	if b.Gone || s.homeDown() {
		return nil, none
	}
	x, err := s.ask(ctx, b, "GET", path, nil, nil)
	if err != nil {
		return nil, none
	}
	defer x.Body.Close()
	f, err := io.ReadAll(io.LimitReader(x.Body, 4<<20))
	if err != nil || x.StatusCode != 200 {
		return nil, none
	}
	return f, s.E.Paint(id, f)
}
