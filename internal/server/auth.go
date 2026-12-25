package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/crypto/bcrypt"

	"github.com/ispacecase/outtakarr/internal/store"
)

const (
	Viewer   = 1
	Operator = 2
	Admin    = 3
)

var roles = map[string]int{"viewer": Viewer, "operator": Operator, "admin": Admin}

type User struct {
	Name   string `json:"name"`
	Role   string `json:"role"`
	Hash   string `json:"hash,omitempty"`
	Person string `json:"person,omitempty"` // which viewer they are, so they can see their own requests
}

// Session is a signed-in browser, or a token for another tool. Only a fingerprint of the secret is stored.
type Session struct {
	ID    string    `json:"id"`
	User  string    `json:"user"`
	Name  string    `json:"name,omitempty"` // tokens only
	Role  string    `json:"role,omitempty"` // tokens only
	Seen  time.Time `json:"seen,omitzero"`  // links only: when the other copy was last here
	Look  bool      `json:"look,omitempty"` // links only: it may look, and not clean up
	Until time.Time `json:"until"`
	Made  time.Time `json:"made"`
}

func secret() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func print(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

// gate slows down guessing: per address and per name.
type gate struct {
	mu sync.Mutex
	m  map[string][]time.Time
}

// try counts an attempt before it is made, so many at once cannot slip past the limit together.
func (g *gate) try(k string, n int, now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.m) > 10000 {
		g.m = map[string][]time.Time{}
	}
	keep := g.m[k][:0]
	for _, t := range g.m[k] {
		if now.Sub(t) < 15*time.Minute {
			keep = append(keep, t)
		}
	}
	if len(keep) >= n {
		g.m[k] = keep
		return false
	}
	g.m[k] = append(keep, now)
	return true
}

func (g *gate) forget(k string) { g.mu.Lock(); delete(g.m, k); g.mu.Unlock() }

type who struct {
	Name, Role, Person string
	Login              string // whose evenings are theirs; empty for a tool with a token
	Level              int
	Session            string
	hash               string // of the password that let them in
	Copy               bool   // it is their other copy that asks
}

func (s *Server) users() []User { us, _ := store.All[User](s.E.DB, "user"); return us }

func (s *Server) user(name string) (User, bool) {
	var u User
	return u, s.E.DB.Get("user", strings.ToLower(name), &u) == nil
}

func (s *Server) saveUser(u User, password string) error {
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" || len(u.Name) > 60 || strings.ContainsFunc(u.Name, unicode.IsControl) {
		return errors.New("give this person a name")
	}
	if strings.Contains(u.Name, "|") {
		return errors.New("a name cannot have a | in it")
	}
	if roles[u.Role] == 0 {
		return errors.New("choose viewer, operator or admin")
	}
	if password != "" {
		if len(password) < 10 || len(password) > 72 {
			return errors.New("use a password of 10 to 72 characters")
		}
		h, err := bcrypt.GenerateFromPassword([]byte(password), 11)
		if err != nil {
			return err
		}
		u.Hash = string(h)
	}
	if u.Hash == "" {
		return errors.New("a password is needed")
	}
	s.owning.Lock()
	defer s.owning.Unlock()
	return s.E.DB.Put("user", strings.ToLower(u.Name), u)
}

// own writes down something of the person who is asking. It asks once more who that is, because an answer from an AI
// can take a minute, and in that minute the name may have gone to somebody else. Nothing to write takes it away.
func (s *Server) own(w *who, kind string, doc any) error {
	s.owning.Lock()
	defer s.owning.Unlock()
	if u, had := s.user(w.Login); !s.Open && (!had || u.Hash != w.hash) {
		return fail{403, "sign in again", nil}
	}
	if doc == nil {
		return s.E.DB.Del(kind, w.Login)
	}
	return s.E.DB.Put(kind, w.Login, doc)
}

func (s *Server) who(r *http.Request) *who {
	if s.Open {
		return &who{Name: "you", Role: "admin", Level: Admin, Login: "you"}
	}
	tok, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	kind := "token"
	if t, copy := strings.CutPrefix(r.Header.Get("Authorization"), "Copy "); copy {
		tok, kind = t, "link"
	} else if !bearer {
		c, err := r.Cookie(s.cookie(r))
		if err != nil { // signed in before the app was renamed
			c, err = r.Cookie("reclaimarr")
		}
		if err != nil {
			return nil
		}
		tok, kind = c.Value, "session"
	}
	var x Session
	if s.E.DB.Get(kind, print(tok), &x) != nil || kind == "session" && time.Now().After(x.Until) {
		return nil
	}
	u, ok := s.user(x.User)
	if !ok {
		return nil
	}
	if kind == "link" {
		return s.linked(r, x, u)
	}
	w := &who{Name: u.Name, Role: u.Role, Person: u.Person, Level: roles[u.Role], Session: x.ID, hash: u.Hash}
	if kind == "session" {
		w.Login = strings.ToLower(u.Name)
	}
	if kind == "token" { // never more than the person who made it
		w.Name = u.Name + " (" + x.Name + ")"
		if n := roles[x.Role]; n < w.Level {
			w.Level, w.Role = n, x.Role
		}
	}
	return w
}

func (s *Server) https(r *http.Request) bool {
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		return true
	}
	u, err := url.Parse(s.Address) // some web servers do not say how somebody came in, but this address is always https
	return err == nil && u.Scheme == "https" && (r.Host == u.Host || r.Header.Get("X-Forwarded-Host") == u.Host || r.Header.Get("Origin") == "https://"+u.Host)
}

// Word is the answer to a question only the right copy can give.
func Word(proof, nonce string) string {
	m := hmac.New(sha256.New, []byte(proof))
	m.Write([]byte(nonce))
	return hex.EncodeToString(m.Sum(nil))
}

// fromAfar is somebody on the internet itself: not this machine, the house, or a private network.
func fromAfar(r *http.Request) bool {
	a, err := netip.ParseAddr(addr(r))
	if err != nil {
		return true
	}
	a = a.Unmap()
	return !a.IsLoopback() && !a.IsPrivate() && !a.IsLinkLocalUnicast() && !tailnet.Contains(a)
}

// known is the web server in front of us. What a request says about itself does not count, but
// while “outtakarr open” is asking its question, whoever brings that exact question may introduce itself.
func (s *Server) known(r *http.Request) bool {
	if n := r.URL.Query().Get("try"); r.Method == "GET" && n != "" && strings.HasSuffix(r.URL.Path, "/healthz") && s.Asking != nil && s.Asking(n) {
		return true
	}
	t := s.Trust.Load()
	a, err := netip.ParseAddr(addr(r))
	return t != nil && err == nil && *t == a.Unmap()
}

var tailnet = netip.MustParsePrefix("100.64.0.0/10")

func (s *Server) cookie(r *http.Request) string { return "outtakarr" }

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, u User) error {
	t := secret()
	x := Session{ID: print(t), User: strings.ToLower(u.Name), Made: time.Now(), Until: time.Now().Add(30 * 24 * time.Hour)}
	if err := s.E.DB.Put("session", x.ID, x); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookie(r), Value: t, Path: s.Base + "/", MaxAge: 30 * 86400, HttpOnly: true, Secure: s.https(r), SameSite: http.SameSiteStrictMode})
	return nil
}

func (s *Server) dropSessions(user, except string) {
	for _, k := range []string{"session", "token", "link"} {
		xs, _ := store.All[Session](s.E.DB, k)
		for _, x := range xs {
			if x.User == strings.ToLower(user) && x.ID != except {
				s.E.DB.Del(k, x.ID)
			}
		}
	}
}

func addr(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

// ownPage says whether a change came from our own page. Other sites cannot add this header, and the origin is
// checked as well. Tools using a token do not carry cookies, so nobody can borrow them.
func (s *Server) ownPage(r *http.Request) bool {
	if a := r.Header.Get("Authorization"); strings.HasPrefix(a, "Bearer ") || strings.HasPrefix(a, "Copy ") {
		return true
	}
	if r.Header.Get("X-Outtakarr") == "" && r.Header.Get("X-Reclaimarr") == "" { // the second is from before the app was renamed
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		if err != nil {
			return false
		}
		if a, err := url.Parse(s.Address); err == nil && a.Host != "" && u.Scheme == a.Scheme && u.Host == a.Host {
			return true // a web server in between may call us by another name
		}
		host := r.Host
		if f := r.Header.Get("X-Forwarded-Host"); f != "" {
			return u.Host == host || u.Host == f
		}
		return u.Host == host
	}
	return true
}

var dummy, _ = bcrypt.GenerateFromPassword([]byte("nobody has this one"), 11)

func (s *Server) login(w http.ResponseWriter, r *http.Request, name, password string) error {
	now, ip, who := time.Now(), "ip:"+addr(r), "name:"+strings.ToLower(name)
	if !s.g.try(ip, 30, now) || !s.g.try(who, 8, now) {
		return errors.New("too many tries; wait fifteen minutes")
	}
	u, ok := s.user(name)
	h := []byte(u.Hash)
	if !ok {
		h = dummy
	}
	s.hashing <- struct{}{} // checking a password is slow on purpose, so only a few at a time
	defer func() { <-s.hashing }()
	if bcrypt.CompareHashAndPassword(h, []byte(password)) != nil || !ok {
		return errors.New("that name and password do not match")
	}
	s.g.forget(ip)
	s.g.forget(who)
	return s.signIn(w, r, u)
}

// Reset gives an existing person a new password and signs them out everywhere. Only the command line offers it, to
// somebody who can read the database anyway.
func (s *Server) Reset(name, password string) error {
	u, ok := s.user(name)
	if !ok {
		var have []string
		for _, u := range s.users() {
			have = append(have, u.Name)
		}
		return errors.New("there is nobody called " + name + "; there is: " + strings.Join(have, ", "))
	}
	if password == "" {
		return errors.New("the password is empty")
	}
	s.E.Dim(u.Name)
	if err := s.saveUser(u, password); err != nil {
		return err
	}
	s.dropSessions(u.Name, "")
	s.E.Dim(u.Name) // and whatever was still being written just now
	return nil
}
