package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/store"
)

const kept = "•••" // what the page is given in place of a saved secret

func masked(m map[string]string) map[string]string {
	o := map[string]string{}
	for k, v := range m {
		if v != "" {
			o[k] = kept
		}
	}
	return o
}

// unmask puts saved secrets back, unless the address moved: a password is never sent somewhere new by itself.
func unmask(now, old map[string]string, same bool) (map[string]string, error) {
	o := map[string]string{}
	for k, v := range now {
		if v == kept {
			if !same {
				return nil, bad("the address changed, so enter the password or key again")
			}
			v = old[k]
		}
		if v != "" {
			o[k] = v
		}
	}
	return o, nil
}

func place(u string) string {
	x, err := url.Parse(u)
	if err != nil {
		return u
	}
	return x.Scheme + "://" + x.Host
}

var slug = regexp.MustCompile(`[^a-z0-9]+`)

func (s *Server) conn(c *call) (adapter.Conn, error) {
	var k adapter.Conn
	if err := c.into(&k); err != nil {
		return k, err
	}
	kind := adapter.Find(k.Kind)
	if kind == nil {
		return k, bad("choose which program this is")
	}
	old, had := s.E.Conn(k.ID)
	if k.ID != "" && !had {
		return k, bad("that connection does not exist any more")
	}
	if k.URL = strings.TrimSpace(k.URL); k.URL != "" && !strings.Contains(k.URL, "://") && !strings.HasPrefix(k.URL, "unix:") {
		k.URL = guess(k.Kind, k.URL)
	}
	if slices.Contains(kind.Fields, "folder") {
		if err := s.shelf(&k); err != nil {
			return k, err
		}
	}
	if kind.URL == "" { // a file has no address
		k.URL = ""
	} else if x, err := url.Parse(k.URL); err != nil || x.Host == "" && x.Scheme != "unix" {
		return k, bad("the address should look like %s", kind.URL)
	} else if x.User != nil {
		return k, bad("put the user name and password in their own boxes, not in the address")
	}
	sec, err := unmask(k.Secret, old.Secret, had && place(old.URL) == place(k.URL))
	if err != nil {
		return k, err
	}
	k.Secret = sec
	return k, s.tidy(&k)
}

// shelf checks a folder of books: here, and inside one the owner has allowed.
func (s *Server) shelf(k *adapter.Conn) error {
	p := strings.TrimSpace(k.Options["folder"])
	if !filepath.IsAbs(p) {
		return bad("the folder should be a full path, like /home/you/books")
	}
	k.Options["folder"], k.Host, k.Mappings = filepath.Clean(p), "local", nil
	if w := strings.TrimSpace(k.Options["web"]); w == "" {
		delete(k.Options, "web")
	} else {
		k.Options["web"] = filepath.Clean(w)
	}
	real, err := filepath.EvalSymlinks(k.Options["folder"])
	if err != nil {
		return bad("that folder cannot be read from here")
	}
	for _, r := range s.E.Lib().W.Roots {
		if at, err := filepath.EvalSymlinks(r.Path); err == nil && r.Host == "local" && (real == at || strings.HasPrefix(real, strings.TrimRight(at, "/")+"/")) {
			return nil
		}
	}
	return bad("allow that folder first, under Folders. Outtakarr looks nowhere else")
}

// tidy fills in what a new connection may leave out.
func (s *Server) tidy(k *adapter.Conn) error {
	kind := adapter.Find(k.Kind)
	if kind == nil {
		return bad("choose which program this is")
	}
	if k.Host == "" {
		k.Host = "local"
	}
	if k.Name = strings.TrimSpace(k.Name); k.Name == "" {
		k.Name = kind.Name
	}
	if k.ID == "" {
		base := strings.Trim(slug.ReplaceAllString(strings.ToLower(k.Name), "-"), "-")
		if base == "" {
			base = k.Kind
		}
		k.ID = base
		for i := 2; ; i++ {
			if _, used := s.E.Conn(k.ID); !used {
				break
			}
			k.ID = base + "-" + strconv.Itoa(i)
		}
	}
	return nil
}

func (s *Server) admin() map[string]route {
	return map[string]route{
		"GET kinds": {Operator, func(c *call) (any, error) { return adapter.Kinds, nil }},
		"GET conns": {Admin, func(c *call) (any, error) {
			out := []adapter.Conn{}
			for _, k := range s.E.Conns() {
				k.Secret = masked(k.Secret)
				out = append(out, k)
			}
			return out, nil
		}},
		"POST conn": {Admin, func(c *call) (any, error) {
			k, err := s.conn(c)
			if err != nil {
				return nil, err
			}
			if err := s.E.SaveConn(k); err != nil {
				return nil, err
			}
			go s.syncOne(k.ID)
			k.Secret = masked(k.Secret)
			return k, nil
		}},
		"POST conn/test": {Admin, func(c *call) (any, error) {
			k, err := s.conn(c)
			if err != nil {
				return nil, err
			}
			a, err := s.E.Make(k)
			if err != nil {
				return nil, err
			}
			ctx, stop := context.WithTimeout(c.Context(), 30*time.Second)
			defer stop()
			p, err := a.Probe(ctx)
			if err != nil {
				return nil, err
			}
			return map[string]any{"probe": p, "folders": s.match(k, p.Sample)}, nil
		}},
		"POST conn/drop": {Admin, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.DropConn(x.ID)
		}},
		"GET settings": {Admin, func(c *call) (any, error) {
			x := s.E.Settings()
			ns := append([]core.Destination{}, x.Notify...)
			for i := range ns {
				ns[i].Secret = masked(ns[i].Secret)
			}
			x.Notify = ns
			return map[string]any{"settings": x, "roots": s.E.Lib().W.Roots, "trackers": s.trackers(), "users": s.accounts()}, nil
		}},
		"POST settings": {Admin, s.saveSettings},
		"POST how": {Admin, func(c *call) (any, error) { // what every cleanup starts from
			var x core.How
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if err := x.Usable(); err != nil {
				return nil, bad("%s", err)
			}
			return x, s.E.Change(func(set *core.Settings) error { set.How = x; return nil })
		}},
		"POST views": {Operator, func(c *call) (any, error) {
			var vs []core.View
			if err := c.into(&vs); err != nil {
				return nil, err
			}
			for i := range vs {
				if err := vs[i].Filter.Check(); err != nil {
					return nil, err
				}
				if vs[i].ID == "" {
					vs[i].ID = core.NewID()
				}
			}
			return vs, s.E.Change(func(x *core.Settings) error { x.Views = vs; return nil })
		}},
		"GET views": {Viewer, func(c *call) (any, error) { return s.E.Settings().Views, nil }},
		"POST folders": {Admin, func(c *call) (any, error) { // look around for a folder to add
			var x struct{ Path string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if s.Open {
				return map[string]any{"path": "/demo", "folders": []string{"downloads", "library"}}, nil
			}
			if x.Path == "" {
				x.Path, _ = os.UserHomeDir()
			}
			p := filepath.Clean("/" + x.Path)
			es, err := os.ReadDir(p)
			if err != nil {
				return nil, bad("that folder cannot be opened")
			}
			out := []string{}
			for _, e := range es {
				if t, err := os.Stat(filepath.Join(p, e.Name())); err == nil && t.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					out = append(out, e.Name())
				}
			}
			sort.Strings(out)
			return map[string]any{"path": p, "folders": out}, nil
		}},
		"GET users": {Admin, func(c *call) (any, error) { return s.accounts(), nil }},
		"POST user": {Admin, func(c *call) (any, error) {
			var x struct {
				User
				Password string `json:"password"`
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			x.Name = strings.TrimSpace(x.Name)
			old, had := s.user(x.Name)
			x.Hash = old.Hash
			if had && old.Role == "admin" && x.Role != "admin" && s.admins() < 2 {
				return nil, bad("there must always be one admin")
			}
			other := !had || x.Password != "" && !strings.EqualFold(old.Name, c.Who.Name)
			if other {
				s.E.Dim(x.Name) // from here on somebody else knows this password
			}
			if err := s.saveUser(x.User, x.Password); err != nil {
				return nil, err
			}
			if had && (x.Password != "" || old.Role != x.Role) {
				keep := ""
				if strings.EqualFold(old.Name, c.Who.Name) {
					keep = c.Who.Session
				}
				s.dropSessions(old.Name, keep)
			}
			if !had {
				s.dropSessions(x.Name, "") // of somebody who once had this name
			}
			if other {
				s.E.Dim(x.Name) // and whatever was still being written just now
			}
			return s.accounts(), nil
		}},
		"POST user/drop": {Admin, func(c *call) (any, error) {
			var x struct{ Name string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			x.Name = strings.TrimSpace(x.Name) // once, so everything below is about the same person
			u, had := s.user(x.Name)
			if had && u.Role == "admin" && s.admins() < 2 {
				return nil, bad("there must always be one admin")
			}
			s.dropSessions(x.Name, "")
			s.owning.Lock()
			err := s.E.DB.Del("user", strings.ToLower(x.Name))
			s.owning.Unlock()
			s.E.Dim(x.Name)
			s.E.Forget(x.Name)
			return ok, err
		}},
		"GET tokens": {Admin, func(c *call) (any, error) {
			ts, err := store.All[Session](s.E.DB, "token")
			return ts, err
		}},
		"POST token": {Admin, func(c *call) (any, error) {
			var x struct{ Name, Role string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if x.Name = strings.TrimSpace(x.Name); x.Name == "" || roles[x.Role] == 0 {
				return nil, bad("give it a name and say what it may do")
			}
			if s.Open {
				return nil, bad("the demo has no accounts, so it has no tokens either")
			}
			name, _, _ := strings.Cut(c.Who.Name, " (")
			t := "rcl_" + secret()
			k := Session{ID: print(t), User: strings.ToLower(name), Name: x.Name, Role: x.Role, Made: time.Now()}
			return map[string]string{"token": t}, s.E.DB.Put("token", k.ID, k)
		}},
		"POST token/drop": {Admin, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.DB.Del("token", x.ID)
		}},
	}
}

func (s *Server) admins() (n int) {
	for _, u := range s.users() {
		if u.Role == "admin" {
			n++
		}
	}
	return
}

func (s *Server) accounts() []User {
	us := s.users()
	out := []User{}
	for _, u := range us {
		u.Hash = ""
		out = append(out, u)
	}
	return out
}

func (s *Server) trackers() []string {
	seen := map[string]bool{}
	for _, x := range s.E.Lib().W.Sources {
		if x.Snap != nil {
			for i := range x.Snap.Jobs {
				for _, t := range x.Snap.Jobs[i].Trackers {
					seen[t] = true
				}
			}
		}
	}
	out := []string{}
	for t := range seen {
		out = append(out, t)
	}
	sort.Strings(out)
	return out
}

// over lays what a page sent on top of what there was. Parts it does not mention stay. Lists are replaced whole:
// reading a list straight into the old one would leave pieces of the old entries behind in the new.
func over[T any](old T, c *call) (x T, err error) {
	var was, sent map[string]any
	b, err := json.Marshal(old)
	if err != nil {
		return x, err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	d.Decode(&was)
	if err := c.into(&sent); err != nil {
		return x, err
	}
	b, _ = json.Marshal(lay(was, sent))
	if json.Unmarshal(b, &x) != nil {
		return x, bad("that request could not be read")
	}
	return x, nil
}

func lay(was, sent map[string]any) map[string]any {
	for k, v := range sent {
		for w := range was { // big and small letters are the same to the settings, so they are here
			if strings.EqualFold(w, k) {
				k = w
			}
		}
		a, ok := was[k].(map[string]any)
		b, also := v.(map[string]any)
		if ok && also && k != "weights" { // a weight that is gone from the list is meant to be gone
			v = lay(a, b)
		}
		was[k] = v
	}
	return was
}

func (s *Server) saveSettings(c *call) (any, error) {
	old := s.E.Settings()
	base := old
	base.Rev = -1 // a page that does not say which version it read is told apart
	x, err := over(base, c)
	if err != nil {
		return nil, err
	}
	if c.Who.Copy { // what it may touch, and who it writes to, is only decided at home
		x.Roots, x.Notify = old.Roots, old.Notify
	}
	if err := x.Protect.Check(); err != nil {
		return nil, bad("%s", err)
	}
	if err := x.How.Usable(); err != nil {
		return nil, bad("%s", err)
	}
	byID := map[string]core.Destination{}
	for _, d := range old.Notify {
		byID[d.ID] = d
	}
	for i := range x.Notify {
		d := &x.Notify[i]
		o, had := byID[d.ID]
		same := had && o.Kind == d.Kind
		for k, v := range d.Opt {
			same = same && (o.Opt[k] == v || k != "url" && k != "server" && k != "port")
		}
		sec, err := unmask(d.Secret, o.Secret, same)
		if err != nil {
			return nil, err
		}
		d.Secret = sec
		if d.ID == "" {
			d.ID = core.NewID()
		}
	}
	was := map[string]fsx.Root{}
	for _, r := range old.Roots {
		was[r.ID] = r
	}
	for i := range x.Roots {
		r := &x.Roots[i]
		if r.Host == "" {
			r.Host = "local"
		}
		if s.Open && r.Host != "demo" {
			return nil, bad("the demo can never use a real folder")
		}
		if p := filepath.Clean(r.Path); !filepath.IsAbs(p) || p == "/" {
			return nil, bad("a folder needs its full path, and cannot be the whole machine")
		} else {
			r.Path = p
		}
		if r.Label = strings.TrimSpace(r.Label); r.Label == "" {
			r.Label = filepath.Base(r.Path)
		}
		if r.ID == "" {
			r.ID = core.NewID()
		}
		if o := was[r.ID]; o.Path != r.Path || o.Host != r.Host {
			r.Ident = "" // approve it afresh
		}
	}
	for _, k := range x.Keep {
		if err := k.Filter.Check(); err != nil {
			return nil, err
		}
	}
	for i := range x.Automatic.Rules {
		r := &x.Automatic.Rules[i]
		if err := r.Filter.Check(); err != nil {
			return nil, err
		}
		if r.ID == "" {
			r.ID = core.NewID()
		}
	}
	if x.BinDays < 0 || x.BinDays > 3650 || x.SyncMins < 1 || x.SyncMins > 1440 {
		return nil, bad("days in the recycle bin must be 0 to 3650, and minutes between refreshes 1 to 1440")
	}
	err = s.E.Change(func(now *core.Settings) error {
		if now.Rev != old.Rev || x.Rev >= 0 && x.Rev != now.Rev {
			return fail{409, "these settings were changed somewhere else a moment ago, so this page was reading old ones; look again and repeat your change", nil}
		}
		x.Automatic.Stop, x.Views = now.Automatic.Stop, now.Views // these have their own doors, so saving anything else never touches them
		*now = x
		return nil
	})
	if err != nil {
		return nil, err
	}
	moved := false
	for _, r := range x.Roots { // an admin just named this folder, and that is the approval
		if was[r.ID].Path != r.Path || was[r.ID].Host != r.Host {
			s.E.Approve(c.Context(), r.ID)
			moved = true
		}
	}
	if moved {
		go s.E.SyncAll(context.Background())
	}
	return map[string]any{"rev": s.E.Settings().Rev}, nil
}

// match checks whether the paths a program reports can be found in the chosen folders, and if not, what to map.
func (s *Server) match(k adapter.Conn, sample []string) []core.FolderMatch {
	return s.E.MatchPaths(k, sample)
}

// guess fills in how to speak to an address typed without it. A name out on the internet gets https, so that a
// password never travels in the open just because somebody left out the first part.
func guess(kind, addr string) string {
	u, err := url.Parse("//" + addr)
	if err != nil {
		return "https://" + addr
	}
	host := u.Hostname()
	near := !strings.ContainsAny(host, ".:") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan")
	if ip := net.ParseIP(host); ip != nil {
		near = ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	switch {
	case kind == "rtorrent" && near && u.Port() != "" && u.Path == "":
		return "scgi://" + addr
	case near:
		return "http://" + addr
	}
	return "https://" + addr
}
