// Package helper lets Reclaimarr reach files on another machine. The machine's owner decides there, on its own
// command line, which folders may be seen and what may happen in them. Whatever the other side asks for, those
// limits hold, on top of the same checks every local file gets.
package helper

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/press"
)

type Allow struct {
	Path string `json:"path"` // where it really is, with every link followed
	Look bool   `json:"look"` // only look, change nothing
}

type Server struct {
	Key     string
	Allowed []Allow
	Bin     bool // the recycle bin may be used, but nothing is ever deleted for good
	mu      sync.Mutex
	seen    map[string]time.Time
}

type call struct {
	Do    string          `json:"do"`
	Roots []fsx.Root      `json:"roots"`
	Args  json.RawMessage `json:"args,omitempty"`
}

type reply struct {
	Out    json.RawMessage `json:"out,omitempty"`
	Err    string          `json:"err,omitempty"`
	Known  int             `json:"known,omitempty"` // which of the shared errors it is, counted from 1
	Unsure bool            `json:"unsure,omitempty"`
}

var shared = []error{fsx.ErrChanged, fsx.ErrGone, fsx.ErrOutside, fsx.ErrProtected, fsx.ErrLookOnly, fsx.ErrSymlink, fsx.ErrOccupied, fsx.ErrRoot, fsx.ErrOtherDisk, fsx.ErrDiffer}

const drift = 2 * time.Minute

// Every message is signed with the key, both ways, so the key itself never travels and nobody in between can
// change, repeat or invent one.
func sign(key string, parts ...string) string {
	h := hmac.New(sha256.New, []byte(key))
	for _, p := range parts {
		fmt.Fprintf(h, "%d:", len(p))
		io.WriteString(h, p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func NewKey() string { b := make([]byte, 32); rand.Read(b); return hex.EncodeToString(b) }

func under(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimRight(dir, "/")+"/")
}

// limit keeps only the folders the owner of this machine allowed, and never makes one freer than it was allowed.
func (s *Server) limit(rs []fsx.Root) (out []fsx.Root) {
	for _, r := range rs {
		r.Path = filepath.Clean(r.Path)
		real, err := filepath.EvalSymlinks(r.Path) // judged by where it leads, not by what it is called
		if err != nil {
			continue
		}
		var best *Allow
		for i, a := range s.Allowed {
			if under(real, a.Path) && (best == nil || len(a.Path) > len(best.Path)) {
				best = &s.Allowed[i]
			}
		}
		if best == nil {
			continue
		}
		r.LookOnly = r.LookOnly || best.Look
		for _, a := range s.Allowed { // a look-only folder inside a freer one stays look-only
			if a.Look && a.Path != real && under(a.Path, real) {
				rel, _ := filepath.Rel(real, a.Path)
				r.Protected = append(r.Protected, rel)
			}
		}
		out = append(out, r)
	}
	return out
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" || r.URL.Path != "/fs" {
		http.NotFound(w, r)
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32<<20))
	stamp, nonce := r.Header.Get("X-Time"), r.Header.Get("X-Nonce")
	if err != nil || len(nonce) < 16 || !hmac.Equal([]byte(sign(s.Key, "ask", stamp, nonce, string(b))), []byte(r.Header.Get("X-Sign"))) {
		time.Sleep(300 * time.Millisecond)
		http.Error(w, "the key does not match", 401)
		return
	}
	n, _ := strconv.ParseInt(stamp, 10, 64)
	if d := time.Since(time.Unix(n, 0)); d > drift || d < -drift {
		http.Error(w, "the clocks of the two machines differ too much", 401)
		return
	}
	s.mu.Lock()
	if s.seen == nil {
		s.seen = map[string]time.Time{}
	}
	for k, t := range s.seen {
		if time.Since(t) > 2*drift {
			delete(s.seen, k)
		}
	}
	_, again := s.seen[nonce]
	s.seen[nonce] = time.Now()
	s.mu.Unlock()
	if again {
		http.Error(w, "that was asked before", 401)
		return
	}
	var c call
	if json.Unmarshal(b, &c) != nil {
		http.Error(w, "that could not be read", 400)
		return
	}
	var a reply
	if out, err := s.do(r.Context(), c); err != nil {
		var u fsx.Unsure
		a.Err, a.Unsure = err.Error(), errors.As(err, &u)
		for i, e := range shared {
			if errors.Is(err, e) {
				a.Known = i + 1
			}
		}
	} else {
		a.Out, _ = json.Marshal(out)
	}
	var z bytes.Buffer
	g := gzip.NewWriter(&z)
	json.NewEncoder(g).Encode(a)
	g.Close()
	w.Header().Set("X-Sign", sign(s.Key, "answer", nonce, z.String()))
	w.Write(z.Bytes())
}

func (s *Server) do(ctx context.Context, c call) (any, error) {
	roots := s.limit(c.Roots)
	l := &fsx.Local{Roots: func() []fsx.Root { return roots }}
	var x args
	if len(c.Args) > 0 {
		if err := json.Unmarshal(c.Args, &x); err != nil {
			return nil, errors.New("that could not be read")
		}
	}
	if s.Bin && (c.Do == "purge" || c.Do == "discard" && x.Discard.Permanent) {
		return nil, errors.New("the owner of that machine does not allow deleting for good")
	}
	change := func(p string) {
		log.Printf("%s %s", c.Do, p)
	}
	switch c.Do {
	case "info":
		is, err := l.Info(ctx)
		for _, r := range c.Roots {
			if !slices.ContainsFunc(roots, func(x fsx.Root) bool { return x.ID == r.ID }) {
				is = append(is, fsx.RootInfo{Root: r, Problem: "The helper on that machine was not told to allow this folder."})
			}
		}
		return is, err
	case "scan":
		return l.Scan(ctx, x.Root)
	case "stat":
		return l.Stat(ctx, x.Paths)
	case "discard":
		change(x.Discard.Path)
		return l.Discard(ctx, x.Discard)
	case "restore":
		change(x.Move.Dest)
		return nil, l.Restore(ctx, x.Move)
	case "purge":
		change(x.Move.Bin)
		return nil, l.Purge(ctx, x.Move)
	case "same":
		return l.Same(ctx, x.Pair)
	case "join":
		change(x.Pair.Other)
		return l.Join(ctx, x.Pair)
	case "hold":
		return l.Hold(ctx, x.Discard)
	case "tidy":
		return l.Tidy(ctx, x.Paths)
	case "studio":
		return l.Studio(ctx)
	case "taste":
		return l.Taste(ctx, x.Press)
	case "press":
		return l.Press(ctx, x.Press)
	case "steer":
		change(x.Press.Op + " " + x.Do)
		return nil, l.Steer(ctx, x.Press.Op, x.Do)
	case "trade":
		change(x.Pair.Other)
		return l.Trade(ctx, x.Pair)
	}
	return nil, errors.New("this helper is older than Reclaimarr; update it")
}

type args struct {
	Root    string      `json:"root,omitempty"`
	Paths   []string    `json:"paths,omitempty"`
	Discard fsx.Discard `json:"discard,omitzero"`
	Move    fsx.Move    `json:"move,omitzero"`
	Pair    fsx.Pair    `json:"pair,omitzero"`
	Press   fsx.Press   `json:"press,omitzero"`
	Do      string      `json:"do,omitempty"`
}

// Remote is the other end: the same operations, on a machine somewhere else.
type Remote struct {
	URL   string
	Key   string
	Roots func() []fsx.Root
}

func Dial(at, key string, roots func() []fsx.Root) (*Remote, error) {
	u, err := url.Parse(strings.TrimSpace(at))
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("the helper's address should look like http://localhost:8790")
	}
	return &Remote{URL: strings.TrimRight(u.String(), "/") + "/fs", Key: strings.TrimSpace(key), Roots: roots}, nil
}

var web = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (m *Remote) ask(ctx context.Context, do string, x args, changes bool, out any) error {
	in, _ := json.Marshal(x)
	b, _ := json.Marshal(call{do, m.Roots(), in})
	r, err := http.NewRequestWithContext(ctx, "POST", m.URL, bytes.NewReader(b))
	if err != nil {
		return err
	}
	stamp, nonce := strconv.FormatInt(time.Now().Unix(), 10), NewKey()[:32]
	r.Header.Set("X-Time", stamp)
	r.Header.Set("X-Nonce", nonce)
	r.Header.Set("X-Sign", sign(m.Key, "ask", stamp, nonce, string(b)))
	lost := func(err error) error { // it may have arrived and been done before the line went dead
		if changes {
			return fsx.Unsure{Err: err}
		}
		return err
	}
	a, err := web.Do(r)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if strings.Contains(err.Error(), "connection refused") { // it never arrived
			return errors.New("the helper on that machine is not running")
		}
		return lost(fmt.Errorf("the helper on that machine did not answer: %w", err))
	}
	defer a.Body.Close()
	z, err := io.ReadAll(io.LimitReader(a.Body, 1<<30))
	if err != nil {
		return lost(err)
	}
	if a.StatusCode == 401 {
		return errors.New("the helper said no: " + strings.TrimSpace(string(z)))
	}
	if a.StatusCode != 200 || !hmac.Equal([]byte(sign(m.Key, "answer", nonce, string(z))), []byte(a.Header.Get("X-Sign"))) {
		return lost(errors.New("the answer did not come from the helper"))
	}
	g, err := gzip.NewReader(bytes.NewReader(z))
	if err != nil {
		return lost(err)
	}
	var y reply
	if err := json.NewDecoder(g).Decode(&y); err != nil {
		return lost(err)
	}
	if y.Err != "" {
		err := errors.New(y.Err)
		if y.Known > 0 && y.Known <= len(shared) {
			err = shared[y.Known-1]
		}
		if y.Unsure {
			return fsx.Unsure{Err: err}
		}
		return err
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(y.Out, out)
}

func (m *Remote) Info(ctx context.Context) (o []fsx.RootInfo, err error) {
	return o, m.ask(ctx, "info", args{}, false, &o)
}
func (m *Remote) Scan(ctx context.Context, root string) (o []fsx.Entry, err error) {
	return o, m.ask(ctx, "scan", args{Root: root}, false, &o)
}
func (m *Remote) Stat(ctx context.Context, ps []string) (o []fsx.Stat, err error) {
	return o, m.ask(ctx, "stat", args{Paths: ps}, false, &o)
}
func (m *Remote) Discard(ctx context.Context, d fsx.Discard) (o fsx.Outcome, err error) {
	return o, m.ask(ctx, "discard", args{Discard: d}, true, &o)
}
func (m *Remote) Restore(ctx context.Context, x fsx.Move) error {
	return m.ask(ctx, "restore", args{Move: x}, true, nil)
}
func (m *Remote) Purge(ctx context.Context, x fsx.Move) error {
	return m.ask(ctx, "purge", args{Move: x}, true, nil)
}
func (m *Remote) Same(ctx context.Context, p fsx.Pair) (o bool, err error) {
	return o, m.ask(ctx, "same", args{Pair: p}, false, &o)
}
func (m *Remote) Join(ctx context.Context, p fsx.Pair) (o fsx.Outcome, err error) {
	return o, m.ask(ctx, "join", args{Pair: p}, true, &o)
}
func (m *Remote) Hold(ctx context.Context, d fsx.Discard) (o fsx.Outcome, err error) {
	return o, m.ask(ctx, "hold", args{Discard: d}, true, &o)
}
func (m *Remote) Tidy(ctx context.Context, ds []string) (o []string, err error) {
	return o, m.ask(ctx, "tidy", args{Paths: ds}, true, &o)
}
func (m *Remote) Studio(ctx context.Context) (o press.Studio, err error) {
	return o, m.ask(ctx, "studio", args{}, false, &o)
}
func (m *Remote) Taste(ctx context.Context, p fsx.Press) (o *press.Taste, err error) {
	return o, m.ask(ctx, "taste", args{Press: p}, false, &o)
}
func (m *Remote) Press(ctx context.Context, p fsx.Press) (o fsx.Pressed, err error) {
	return o, m.ask(ctx, "press", args{Press: p}, false, &o)
}
func (m *Remote) Steer(ctx context.Context, op, do string) error {
	return m.ask(ctx, "steer", args{Press: fsx.Press{Op: op}, Do: do}, true, nil)
}
func (m *Remote) Trade(ctx context.Context, p fsx.Pair) (o fsx.Outcome, err error) {
	return o, m.ask(ctx, "trade", args{Pair: p}, true, &o)
}

var _ fsx.FS = (*Remote)(nil)
