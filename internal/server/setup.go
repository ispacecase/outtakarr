package server

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/find"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/notify"
	"github.com/ispacecase/outtakarr/internal/store"
)

// setup is everything the guided setup and the settings page need beyond plain settings.
func (s *Server) setup() map[string]route {
	return map[string]route{
		// find programs by their own settings files in the owner's home folder. Keys stay here; the page only hears that there is one.
		"POST find": {Admin, func(c *call) (any, error) {
			if s.Open {
				return []find.Found{}, nil
			}
			home, err := os.UserHomeDir()
			if err != nil {
				return nil, err
			}
			fs := find.All(c.Context(), home)
			out := []find.Found{}
			for _, f := range fs {
				k := adapter.Find(f.Kind)
				if k == nil || slices.ContainsFunc(s.E.Conns(), func(c adapter.Conn) bool {
					return c.Kind == f.Kind && (f.Folder != "" && filepath.Clean(c.Options["folder"]) == f.Folder || f.Folder == "" && place(c.URL) == place(f.URL))
				}) {
					continue
				}
				f.Name, f.Hint = k.Name, k.Hint
				for _, n := range k.Fields {
					if n == "folder" || n == "web" {
						continue
					}
					if (n != "user" || f.Seen && f.User == "") && f.Secret[n] == "" && !(k.ID == "rtorrent") {
						f.Needs = append(f.Needs, n)
					}
				}
				out = append(out, f)
			}
			return out, nil
		}},
		"POST find/take": {Admin, func(c *call) (any, error) {
			var x struct {
				ID, Name string
				Secret   map[string]string
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if s.Open {
				return nil, bad("the demo connects to nothing real")
			}
			home, _ := os.UserHomeDir()
			for _, f := range find.All(c.Context(), home) {
				if f.ID != x.ID {
					continue
				}
				for k, v := range x.Secret {
					if v != "" {
						if k == "user" {
							f.User = v
							continue
						}
						f.Secret[k] = v
					}
				}
				k := adapter.Conn{Kind: f.Kind, Name: x.Name, URL: f.URL, User: f.User, Secret: f.Secret}
				if f.Folder != "" {
					k.Options = map[string]string{"folder": f.Folder}
				}
				if err := s.tidy(&k); err != nil {
					return nil, err
				}
				a, err := s.E.Make(k)
				if err != nil {
					return nil, err
				}
				ctx, stop := context.WithTimeout(c.Context(), 20*time.Second)
				defer stop()
				p, err := a.Probe(ctx)
				if err != nil {
					return nil, err
				}
				if err := s.E.SaveConn(k); err != nil {
					return nil, err
				}
				go s.syncOne(k.ID)
				k.Secret = masked(k.Secret)
				return map[string]any{"conn": k, "probe": p}, nil
			}
			return nil, bad("it is not there any more")
		}},
		"GET places": {Admin, func(c *call) (any, error) { return s.E.Places(), nil }},
		"POST place": {Admin, func(c *call) (any, error) {
			var x struct{ Path string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if err := s.E.Take(c.Context(), x.Path); err != nil {
				return nil, bad("%s", err)
			}
			go s.E.SyncAll(context.Background())
			return ok, nil
		}},
		"POST approve": {Admin, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			s.E.Approve(c.Context(), x.ID)
			go s.E.SyncAll(context.Background())
			return ok, nil
		}},
		// whether each program's paths line up with the chosen folders
		"GET matches": {Admin, func(c *call) (any, error) {
			type m struct {
				ID    string             `json:"id"`
				Name  string             `json:"name"`
				Paths []core.FolderMatch `json:"paths"`
			}
			out := []m{}
			for _, k := range s.E.Conns() {
				if ps := s.E.Sample(k.ID); len(ps) > 0 {
					out = append(out, m{k.ID, k.Name, s.E.MatchPaths(k, ps)})
				}
			}
			return out, nil
		}},
		"GET hosts": {Admin, func(c *call) (any, error) { return s.E.Hosts(), nil }},
		"POST host": {Admin, func(c *call) (any, error) {
			var x struct{ ID, Name, URL, Key string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if s.Open {
				return nil, bad("the demo reaches no other machine")
			}
			if x.Name = strings.TrimSpace(x.Name); x.Name == "" {
				return nil, bad("give the machine a name")
			}
			for _, h := range s.E.Hosts() { // the same machine again is that machine, perhaps with a new key
				if x.ID == "" && h.URL == strings.TrimSpace(x.URL) {
					x.ID = h.ID
				}
			}
			if x.ID == "" {
				x.ID = strings.Trim(slug.ReplaceAllString(strings.ToLower(x.Name), "-"), "-") + "-" + core.NewID()[16:20]
			}
			h := core.HostConf{ID: x.ID, Name: x.Name, URL: strings.TrimSpace(x.URL), Secret: map[string]string{"key": strings.TrimSpace(x.Key)}}
			return s.E.Hosts(), s.E.SaveHost(c.Context(), h)
		}},
		"POST host/drop": {Admin, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			return ok, s.E.DropHost(x.ID)
		}},
		"GET people": {Admin, func(c *call) (any, error) { // every account every program knows, to group into people
			type acct struct {
				Key    string `json:"key"`
				Name   string `json:"name"`
				In     string `json:"in"`
				Family string `json:"family"`
				Person string `json:"person,omitempty"` // the same person, as the services themselves say
			}
			out := []acct{}
			for _, x := range s.E.Lib().W.Sources {
				if x.Snap == nil {
					continue
				}
				seen := map[string]bool{}
				for _, u := range x.Snap.Users {
					seen[u.ID] = true
					out = append(out, acct{Key: u.Key(), Name: u.Name, In: x.Name, Family: x.Family})
				}
				for _, r := range x.Snap.Requests {
					if r.User != "" && !seen[r.User] {
						seen[r.User] = true
						out = append(out, acct{Key: r.Conn + "|" + r.User, Name: r.Name, In: x.Name, Family: x.Family})
					}
				}
			}
			for i := range out {
				out[i].Person = s.E.Linked(out[i].Key)
			}
			return map[string]any{"accounts": out, "people": s.E.Settings().People}, nil
		}},
		"GET notices": {Admin, func(c *call) (any, error) {
			ls := s.E.Letters()
			return map[string]any{"kinds": notify.Kinds, "letters": ls[:min(len(ls), 30)]}, nil
		}},
		"POST notice/test": {Admin, func(c *call) (any, error) {
			var x struct{ ID string }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if s.Open {
				return nil, bad("the demo sends nothing")
			}
			for _, d := range s.E.Settings().Notify {
				if d.ID == x.ID {
					return ok, notify.Send(c.Context(), d.Kind, d.Opt, d.Secret, notify.Message{ID: core.NewID(), At: time.Now(), Event: "test", Title: "Outtakarr can reach you here", Text: "This is a test. Nothing was removed."})
				}
			}
			return nil, bad("save it first")
		}},
		"GET proposals": {Viewer, func(c *call) (any, error) {
			ps, set := s.E.Proposals(), s.E.Settings().Automatic
			ps = ps[:min(len(ps), 50)]
			if c.Who.Level < Operator {
				ps = slices.DeleteFunc(ps, func(p core.Proposal) bool { return p.State != "waiting" })
				for i := range ps {
					ps[i].Why = ""
					for j := range ps[i].Picks {
						ps[i].Picks[j].Why, ps[i].Picks[j].Score = nil, 0
					}
				}
			}
			doubt := ""
			if set.Mode != "manual" && c.Who.Level >= Operator {
				doubt = s.E.Doubt()
			}
			return map[string]any{"mode": set.Mode, "stop": set.Stop, "doubt": doubt, "list": ps}, nil
		}},
		"POST answer": {Operator, func(c *call) (any, error) {
			var x struct {
				ID   string
				Keep []string
				Off  bool
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			p, err := s.E.Answer(x.ID, x.Keep, x.Off, c.Who.Name)
			if err != nil {
				return nil, err
			}
			until := s.E.Clock().Add(90 * 24 * time.Hour)
			for _, k := range x.Keep { // or it would be proposed again tomorrow
				if d := s.E.Lib().Detail(k); d != nil {
					m := core.Mark{ID: core.NewID(), Kind: "keep", Row: k, Name: d.Row.Title, Why: "spared from an automatic cleanup", By: c.Who.Name, At: s.E.Clock(), Until: &until}
					s.E.DB.Put("mark", m.ID, m)
				}
			}
			s.E.Rebuild()
			return p, nil
		}},
		"POST stop": {Operator, func(c *call) (any, error) { // anybody trusted with cleanups may stop them; starting again takes an admin
			var x struct{ On bool }
			if err := c.into(&x); err != nil {
				return nil, err
			}
			if !x.On && c.Who.Level < Admin {
				return nil, fail{403, "only an admin can let automatic cleanup go on", nil}
			}
			return ok, s.E.Change(func(set *core.Settings) error { set.Automatic.Stop = x.On; return nil })
		}},
		"POST end": {Operator, func(c *call) (any, error) { // how long a request lasts
			var x struct {
				Request string
				At      *time.Time
			}
			if err := c.into(&x); err != nil {
				return nil, err
			}
			var err error
			if x.At == nil {
				err = s.E.DB.Del("end", x.Request)
			} else {
				err = s.E.DB.Put("end", x.Request, core.EndDate{Request: x.Request, At: *x.At})
			}
			s.E.Rebuild()
			return ok, err
		}},
		"GET share": {Admin, s.share}, "POST share": {Admin, s.adopt},
	}
}

func (s *Server) syncOne(id string) { s.E.Sync(context.Background(), id); s.E.Rebuild() }

// Shared is a setup somebody else can use: how things are decided, and nothing about whose they are.
type Shared struct {
	Outtakarr int                `json:"outtakarr"`
	Was       int                `json:"reclaimarr,omitempty"` // files from before the app was renamed
	Programs  []string           `json:"programs"`
	Protect   core.Protect       `json:"protect"`
	Seeding   []core.SeedRule    `json:"seeding"`
	Keep      []core.KeepRule    `json:"keep"`
	Weights   map[string]float64 `json:"weights"`
	BinDays   int                `json:"binDays"`
	Views     []core.View        `json:"views"`
	Rules     []core.AutoRule    `json:"automatic"`
}

func (s *Server) share(c *call) (any, error) {
	set := s.E.Settings()
	o := Shared{Outtakarr: 1, Programs: []string{}, Protect: set.Protect, Seeding: []core.SeedRule{}, Keep: []core.KeepRule{}, Weights: set.Weights, BinDays: set.BinDays, Views: []core.View{}, Rules: []core.AutoRule{}}
	for _, k := range s.E.Conns() {
		o.Programs = append(o.Programs, k.Kind)
	}
	sort.Strings(o.Programs)
	o.Programs = slices.Compact(o.Programs)
	for _, r := range set.Seeding {
		if r.Tracker == "" { // which trackers somebody uses is their own business
			o.Seeding = append(o.Seeding, r)
		}
	}
	for _, r := range set.Keep {
		if !mine(&r.Filter) {
			o.Keep = append(o.Keep, r)
		}
	}
	for _, v := range set.Views {
		if !mine(v.Filter) {
			o.Views = append(o.Views, v)
		}
	}
	for _, r := range set.Automatic.Rules {
		if r.Pool = ""; !mine(&r.Filter) {
			o.Rules = append(o.Rules, r)
		}
	}
	c.W.Header().Set("Content-Disposition", `attachment; filename="outtakarr-setup.json"`)
	return o, nil
}

// mine says whether a filter names something private: a person, a tracker, a program or a drive.
func mine(f *core.Filter) bool {
	if f == nil {
		return false
	}
	for _, g := range append(append([]core.Filter{}, f.All...), f.Any...) {
		if mine(&g) {
			return true
		}
	}
	if _, text := f.Value.(string); text {
		return slices.Contains([]string{"watchedBy", "requester", "protectedBy", "tracker", "client", "pool", "category", "title", "manager"}, f.Field)
	}
	return false
}

func (s *Server) adopt(c *call) (any, error) {
	var x Shared
	d := json.NewDecoder(http.MaxBytesReader(c.W, c.Body, 1<<20))
	if err := d.Decode(&x); err != nil || max(x.Outtakarr, x.Was) != 1 {
		return nil, bad("that is not a shared Outtakarr setup")
	}
	if err := x.Protect.Check(); err != nil {
		return nil, bad("%s", err)
	}
	if x.BinDays < 0 || x.BinDays > 3650 {
		return nil, bad("that setup has a strange number of days for the recycle bin")
	}
	err := s.E.Change(func(set *core.Settings) error { return s.merge(set, x) })
	return map[string]any{"programs": x.Programs, "keep": len(x.Keep), "rules": len(x.Rules)}, err
}

// merge takes over somebody else's way of doing things. It can make this one more careful, never less.
func (s *Server) merge(set *core.Settings, x Shared) error {
	p, q := &set.Protect, x.Protect
	p.Favorites, p.Watching, p.Requests = p.Favorites || q.Favorites, p.Watching || q.Watching, p.Requests || q.Requests
	p.WatchingDays, p.RareSeeders, set.BinDays = max(p.WatchingDays, q.WatchingDays), max(p.RareSeeders, q.RareSeeders), max(set.BinDays, x.BinDays)
	if len(x.Weights) > 0 {
		set.Weights = x.Weights
	}
	for _, r := range x.Keep {
		if err := r.Filter.Check(); err != nil {
			return err
		}
		r.ID = core.NewID()
		set.Keep = append(set.Keep, r)
	}
	// Their sharing rule is not taken over: having none is the most careful state, so only the owner can write one.
	for _, v := range x.Views {
		if err := v.Filter.Check(); err != nil {
			return err
		}
		if !slices.ContainsFunc(set.Views, func(q core.View) bool { return q.Name == v.Name }) {
			v.ID = core.NewID()
			set.Views = append(set.Views, v)
		}
	}
	for _, r := range x.Rules { // they need a drive and a decision, so they arrive switched off
		if err := r.Filter.Check(); err != nil {
			return err
		}
		r.ID, r.Off, r.Pool = core.NewID(), true, ""
		set.Automatic.Rules = append(set.Automatic.Rules, r)
	}
	return nil
}

// asks are the open wishes to keep something.
func (s *Server) asks() []core.Mark {
	ms, _ := store.All[core.Mark](s.E.DB, "mark")
	out := []core.Mark{}
	for _, m := range ms {
		if m.Kind == "ask" {
			out = append(out, m)
		}
	}
	return out
}

var _ = model.Clean
