package core

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/model"
)

// Place is a folder the connected programs talk about, so the owner can say yes to it instead of typing it.
type Place struct {
	Path  string   `json:"path"`
	For   string   `json:"for"` // library, downloads
	By    []string `json:"by"`
	Here  bool     `json:"here"` // it exists on this machine under that name
	Known bool     `json:"known"`
	Near  string   `json:"near,omitempty"` // where it really is, when the programs know it by another name

	conns []string
}

// Places reads the folders out of what the programs already said.
func (e *Engine) Places() []Place {
	l := e.Lib()
	m := map[string]*Place{}
	inside := map[string][]string{} // some of the files each program sees, by program
	add := func(p, use string, by *Source) {
		if p = model.Clean(p); strings.Count(p, "/") < 2 && p != "/data" && p != "/media" {
			return
		}
		x := m[p]
		if x == nil {
			i, err := os.Stat(p)
			x = &Place{Path: p, For: use, Here: err == nil && i.IsDir() && !e.Demo}
			m[p] = x
		}
		if x.For != use {
			x.For = "both"
		}
		x.By, x.conns = model.Uniq(append(x.By, by.Name)), model.Uniq(append(x.conns, by.ID))
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil || s.Host != "local" {
			continue
		}
		var jobs []string
		see := func(p string) {
			if p, ok := model.Translate(s.Mappings, p); ok && len(inside[s.ID]) < 5000 {
				inside[s.ID] = append(inside[s.ID], p)
			}
		}
		for i := range s.Snap.Jobs {
			j := &s.Snap.Jobs[i]
			d := j.Dir
			if len(j.Files) > 0 {
				see(j.Files[0].Path)
				if d == "" || d == j.Files[0].Path {
					d = path.Dir(j.Files[0].Path)
				}
			}
			if e := path.Ext(d); len(e) == 4 && strings.TrimSuffix(path.Base(d), e) == j.Name { // some name the file itself
				d = path.Dir(d)
			}
			if d != "" && path.Base(d) == j.Name { // its own folder, inside the one we are after
				d = path.Dir(d)
			}
			if d, ok := model.Translate(s.Mappings, d); ok && d != "/" {
				jobs = append(jobs, d)
			}
		}
		for _, d := range tops(jobs) {
			add(d, "downloads", s)
		}
		var lib []string
		for i := range s.Snap.Titles {
			if d, ok := model.Translate(s.Mappings, s.Snap.Titles[i].Folder); ok && d != "/" {
				lib = append(lib, path.Dir(d))
			}
			if fs := s.Snap.Titles[i].Files; len(fs) > 0 {
				see(fs[0].Path)
			}
		}
		for _, x := range s.Snap.Sections {
			for _, p := range x.Paths {
				if d, ok := model.Translate(s.Mappings, p); ok {
					lib = append(lib, d)
				}
			}
		}
		if len(s.Snap.Sections) == 0 { // a bridge only names files; a library is what holds the titles' own folders
			for i := range s.Snap.Items {
				for _, p := range s.Snap.Items[i].Paths {
					see(p)
					if d, ok := model.Translate(s.Mappings, path.Dir(path.Dir(p))); ok && d != "/" {
						lib = append(lib, d)
					}
				}
			}
		}
		for _, d := range tops(lib) {
			add(d, "library", s)
		}
	}
	seen := map[string][]string{}
	for p, x := range m {
		for _, id := range x.conns {
			for _, f := range inside[id] {
				if !x.Here && !e.Demo && len(seen[p]) < 12 && f != p && model.Under(f, p) {
					seen[p] = append(seen[p], strings.TrimPrefix(f, p+"/"))
				}
			}
		}
	}
	if len(seen) > 0 {
		for p, near := range e.seek(seen) {
			m[p].Near = near
		}
	}
	var out []Place
	for p, x := range m {
		for _, r := range l.W.Roots {
			x.Known = x.Known || model.Under(p, r.Path) || x.Near != "" && model.Under(x.Near, r.Path)
		}
		inside := false
		for q := range m {
			inside = inside || q != p && model.Under(p, q)
		}
		if !inside {
			out = append(out, *x)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// Take adds a suggested folder, and teaches the programs that know it by another name what this machine calls it.
func (e *Engine) Take(ctx context.Context, p string) error {
	for _, x := range e.Places() {
		if x.Path != p || !x.Here && x.Near == "" {
			continue
		}
		dir := x.Path
		if x.Near != "" {
			dir = x.Near
			rule := sameTail(x.Path, x.Near)
			for _, id := range x.conns {
				if c, ok := e.Conn(id); ok && !slices.Contains(c.Mappings, rule) {
					c.Mappings = append(c.Mappings, rule)
					if err := e.SaveConn(c); err != nil {
						return err
					}
				}
			}
		}
		id := ""
		err := e.Change(func(s *Settings) error {
			if !slices.ContainsFunc(s.Roots, func(r fsx.Root) bool { return r.Host == "local" && model.Under(dir, r.Path) }) {
				id = NewID()
				s.Roots = append(s.Roots, fsx.Root{ID: id, Host: "local", Label: path.Base(dir), Path: dir, Purpose: x.For})
			}
			return nil
		})
		if err == nil && id != "" {
			e.Approve(ctx, id)
		}
		return err
	}
	return errors.New("that folder is not there any more")
}

// tops finds the few folders that together hold all the given ones, going up only as far as really needed.
func tops(ds []string) []string {
	ds = model.Uniq(ds)
	for {
		var out []string
		for _, d := range ds {
			if !under(d, ds) {
				out = append(out, d)
			}
		}
		if len(out) <= 3 {
			return out
		}
		deep := 0
		for _, d := range out {
			deep = max(deep, strings.Count(d, "/"))
		}
		if deep <= 2 {
			return out
		}
		for i, d := range out {
			if strings.Count(d, "/") == deep {
				out[i] = path.Dir(d)
			}
		}
		ds = model.Uniq(out)
	}
}

func under(d string, ds []string) bool {
	for _, x := range ds {
		if x != d && model.Under(d, x) {
			return true
		}
	}
	return false
}

// Approve remembers exactly which folder the owner agreed to, so an empty mount in its place is noticed later.
func (e *Engine) Approve(ctx context.Context, id string) {
	seen := e.look(ctx)
	e.Change(func(s *Settings) error {
		for i := range s.Roots {
			for _, r := range seen {
				if r.ID == id && s.Roots[i].ID == id && r.Now != "" {
					s.Roots[i].Ident = r.Now
				}
			}
		}
		return nil
	})
}

// Sample is a few file paths as a program says them.
func (e *Engine) Sample(id string) (out []string) {
	e.mu.RLock()
	s := e.snaps[id]
	e.mu.RUnlock()
	if s == nil {
		return nil
	}
	add := func(p string) bool {
		if p != "" {
			out = append(out, p)
		}
		return len(out) < 3
	}
	for i := range s.Jobs {
		if fs := s.Jobs[i].Files; len(fs) > 0 && s.Jobs[i].Complete && !add(fs[0].Path) {
			return
		}
	}
	for i := range s.Titles {
		if fs := s.Titles[i].Files; len(fs) > 0 && !add(fs[0].Path) {
			return
		}
	}
	for i := range s.Items {
		if ps := s.Items[i].Paths; len(ps) > 0 && !add(ps[0]) {
			return
		}
	}
	return
}

// Linked is another account the services themselves say belongs to the same person, such as a request account
// that was made by signing in with a media server account.
func (e *Engine) Linked(key string) string {
	for _, s := range e.Lib().W.Sources {
		if s.Snap == nil {
			continue
		}
		for _, u := range s.Snap.Users {
			for kind, id := range u.Links {
				for _, o := range e.Lib().W.Sources {
					if o.Snap == nil || o.Kind != kind {
						continue
					}
					for _, w := range o.Snap.Users {
						if w.ID == id && (u.Key() == key || w.Key() == key) {
							return w.Key()
						}
					}
				}
			}
		}
	}
	return ""
}
