package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
)

// markRows lists every name a mark could have been put on that covers this scope: the thing itself and
// everything it is part of, and for a wide scope everything inside it.
func (l *Library) marksOn(kind string, s *Scope) []Mark {
	var out []Mark
	seen := map[string]bool{}
	add := func(row string) {
		for _, m := range l.marks[row] {
			if m.Kind == kind && !seen[m.ID] {
				seen[m.ID] = true
				out = append(out, m)
			}
		}
	}
	ts := []*T{}
	if s.T != nil {
		ts = append(ts, s.T)
	}
	for _, j := range s.Jobs {
		add("j:" + j.Key())
	}
	for _, o := range s.Objs {
		add("f:" + o.Key)
		for _, t := range o.Ts {
			ts = addT(ts, t)
		}
	}
	for _, t := range ts {
		for k := range t.Keys {
			add("t:" + k)
			for _, u := range t.Units {
				if t == s.T && !has(s.Units, u) && !s.Whole {
					continue
				}
				if t != s.T && !touches(u, s.Objs) {
					continue
				}
				add("g:" + k + sep + u.Group)
				add("u:" + k + sep + u.Group + sep + u.Key)
			}
		}
	}
	return out
}

func has(us []*UnitN, u *UnitN) bool {
	for _, x := range us {
		if x == u {
			return true
		}
	}
	return false
}

func touches(u *UnitN, os []*Obj) bool {
	for _, a := range u.Objs {
		for _, b := range os {
			if a == b {
				return true
			}
		}
	}
	return false
}

// freeleech goes by the owner's mark, then by what the tracker said when a manager fetched it.
func (l *Library) freeleech(j *JobN) Tri {
	for _, m := range l.marks["j:"+j.Key()] {
		if m.Kind == "freeleech" {
			return Yes
		}
		if m.Kind == "notfree" {
			return No
		}
	}
	if j.Freeleech == nil && j.Got != nil {
		return triP(j.Got.Free)
	}
	return triP(j.Freeleech)
}

// someone is all that is said when the one who needs it has not chosen to share what they watch.
var someone = Reason{"someone", "somebody here still needs it"}

// protections lists every reason this must not be cleaned up. Any one is enough.
func (l *Library) protections(s *Scope, r *Row) []Reason {
	var out []Reason
	p := l.W.Set.Protect
	for _, m := range l.marksOn("keep", s) {
		t := "kept by " + m.By
		if m.Why != "" {
			t += ": " + m.Why
		}
		if m.Until != nil {
			t += ", until " + m.Until.Format("2 Jan 2006")
		}
		out = append(out, Reason{"keep", t})
	}
	seen, key := map[string]bool{}, ""
	if s.T != nil {
		key = s.T.Key
	}
	items := []*model.Item{}
	for _, g := range l.itemsOf(s) {
		items = append(items, g...)
	}
	for _, o := range s.Objs { // also what shares the same file but was not chosen
		for _, x := range o.Paths {
			items = append(items, x.Items...)
		}
	}
	cut := l.W.Now.Add(-time.Duration(p.WatchingDays) * 24 * time.Hour)
	for _, it := range items {
		if seen[it.Conn+it.ID] {
			continue
		}
		seen[it.Conn+it.ID] = true
		if p.Favorites && len(it.Fav) > 0 {
			for _, u := range it.Fav {
				if l.W.House.sees(it.Conn+"|"+u, key) {
					out = one(out, Reason{"favorite", "a favorite of " + l.userNames(it.Conn, []string{u})})
				} else {
					out = one(out, someone)
				}
			}
		}
		if p.Watching {
			for uid, w := range it.Watch {
				if w.Percent != nil && *w.Percent > 2 && *w.Percent < 90 && triP(w.Played) != Yes && (w.Last == nil || w.Last.After(cut)) {
					if !l.W.House.sees(it.Conn+"|"+uid, key) {
						out = one(out, someone)
						continue
					}
					out = one(out, Reason{"watching", fmt.Sprintf("%s is part way through (%.0f%%)", l.userNames(it.Conn, []string{uid}), *w.Percent)})
				}
			}
		}
	}
	if p.Returns {
		for _, a := range sortedKeys(l.W.Back[key]) {
			if l.W.House.sees(a, key) {
				out = one(out, Reason{"returns", "it comes back " + l.W.Back[key][a]})
			} else {
				out = one(out, someone)
			}
		}
	}
	for conn, ss := range l.W.Streams {
		for _, st := range ss {
			if l.streaming(conn, st, s) {
				if st.User != "" && l.W.House.sees(conn+"|"+st.UserID, key) {
					out = one(out, Reason{"playing", st.User + " is " + doing(s) + " it right now"})
				} else {
					out = one(out, Reason{"playing", "it is being " + did(s) + " right now"})
				}
			}
		}
	}
	if s.T != nil {
		for _, q := range s.T.Reqs {
			if !l.reqFits(q, s) {
				continue
			}
			k := is4K(s)
			switch q.Status {
			case "pending", "approved":
				if k != Unknown && (k == Yes) != q.Is4K {
					continue // the request is for the other edition
				}
				if q.Status == "pending" || p.Requests {
					out = one(out, Reason{"request", q.Name + "'s request for it is still " + map[string]string{"pending": "waiting for an answer", "approved": "being fulfilled"}[q.Status]})
				}
			case "available":
				if k != Unknown && (k == Yes) != q.Is4K {
					continue
				}
				e, ok := l.W.Ends[q.Key()]
				if p.Requests && r != nil && l.reqSeen(q, r.full) == No && !(ok && !e.After(l.W.Now)) {
					t := q.Name + " asked for it and has not " + did(s) + " it yet"
					if l.reqSeen(q, r.Viewers) != No {
						t = "it was asked for, and somebody here still needs it"
					}
					out = one(out, Reason{"request", t})
				}
			}
		}
	}
	for _, j := range s.Jobs {
		if p.RareSeeders > 0 && !j.Usenet && j.Seeders != nil && *j.Seeders <= p.RareSeeders {
			out = one(out, Reason{"rare", fmt.Sprintf("only %d others share this torrent", *j.Seeders)})
		}
		if j.Busy {
			out = one(out, Reason{"busy", "it is still being " + map[string]string{"checking": "checked or moved", "processing": "unpacked"}[j.State] + map[bool]string{true: "downloaded"}[j.State == "downloading"]})
		}
	}
	for _, src := range l.W.Sources {
		if src.Snap == nil {
			continue
		}
		for _, q := range src.Snap.Queue {
			if q.State != "importing" && q.State != "downloading" {
				continue
			}
			for _, j := range s.Jobs {
				if strings.EqualFold(q.DownloadID, j.ID) {
					out = one(out, Reason{"busy", src.Name + " is still importing it"})
				}
			}
		}
	}
	if r != nil {
		for _, k := range l.W.Set.Keep {
			if k.Off || k.Kind != "" && k.Kind != r.Kind || k.Filter.empty() {
				continue
			}
			for _, x := range l.ruleRows(k.Level, s, r) {
				switch k.Filter.Test(x) {
				case Yes:
					out = one(out, Reason{"rule", "your rule: " + k.Name})
				case Unknown:
					out = one(out, Reason{"rule", "your rule “" + k.Name + "” cannot be checked, so it is kept"})
				}
			}
		}
	}
	return out
}

// ruleRows finds the rows of the rule's level that this scope covers or sits in.
func (l *Library) ruleRows(level string, s *Scope, r *Row) []*Row {
	if level == "" {
		level = "title"
	}
	if r.Level == level || s.T == nil {
		return []*Row{r}
	}
	mk := func(key string) *Row {
		x := l.Scope(key)
		if x == nil {
			return r
		}
		return l.facts(level, x)
	}
	switch level {
	case "title":
		return []*Row{mk("t:" + s.T.Key)}
	case "group", "unit":
		var out []*Row
		seen := map[string]bool{}
		us := s.Units
		if s.Job != nil {
			for _, u := range s.T.Units {
				if touches(u, s.Objs) {
					us = append(us, u)
				}
			}
		}
		for _, u := range us {
			k := "g:" + s.T.Key + sep + u.Group
			if level == "unit" {
				k = "u:" + s.T.Key + sep + u.Group + sep + u.Key
			}
			if !seen[k] && len(u.Objs) > 0 {
				seen[k] = true
				out = append(out, mk(k))
			}
		}
		if out == nil {
			return []*Row{r}
		}
		return out
	}
	return []*Row{r}
}

// facts is a row without its protections, so a keep rule can look at it without going in circles.
func (l *Library) facts(level string, s *Scope) *Row {
	w := *l.W
	w.Set.Keep, w.Set.Protect = nil, Protect{}
	c := *l
	c.W = &w
	return c.row(level, s)
}

func one(rs []Reason, r Reason) []Reason {
	for _, x := range rs {
		if x == r {
			return rs
		}
	}
	return append(rs, r)
}

func (l *Library) userNames(conn string, ids []string) string {
	var out []string
	if s := l.W.source(conn); s != nil && s.Snap != nil {
		for _, u := range s.Snap.Users {
			for _, id := range ids {
				if u.ID == id {
					out = append(out, u.Name)
				}
			}
		}
	}
	if len(out) == 0 {
		return "someone"
	}
	return strings.Join(out, ", ")
}

func (l *Library) streaming(conn string, st model.Stream, s *Scope) bool {
	src := l.W.source(conn)
	for _, o := range s.Objs {
		for _, p := range o.Paths {
			for _, i := range p.Items {
				if i.Conn == conn && i.ID == st.ItemID {
					return true
				}
			}
			if st.Path != "" && src != nil {
				if x, _ := model.Translate(src.Mappings, st.Path); x == p.Path && src.Host == p.Host {
					return true
				}
			}
		}
	}
	return false
}

// seedOK checks one download against the rule of every tracker it is on.
func (l *Library) seedOK(j *JobN) (Tri, string) {
	if j.Usenet {
		return Yes, ""
	}
	for _, m := range l.marks["j:"+j.Key()] {
		if m.Kind == "waive" {
			return Yes, "you let this one off its rule"
		}
	}
	if !j.Complete && j.Downloaded != nil && *j.Downloaded == 0 {
		return Yes, "nothing was ever downloaded"
	}
	ts := j.Trackers
	if len(ts) == 0 {
		ts = []string{""}
	}
	out, why := Yes, ""
	for _, t := range ts {
		r := l.ruleFor(t)
		name := t
		if name == "" {
			name = "downloads without a known tracker"
		}
		if r == nil {
			return Unknown, "no seeding rule covers " + name + " yet; set one in Settings, even if it is “no rule”"
		}
		ok, w := r.check(j)
		if ok < out {
			out, why = ok, w+" ("+name+")"
		}
	}
	return out, why
}

func (l *Library) ruleFor(tracker string) *SeedRule {
	var best *SeedRule
	for i := range l.W.Set.Seeding {
		r := &l.W.Set.Seeding[i]
		if r.Tracker == "" || tracker == r.Tracker || strings.HasSuffix(tracker, "."+r.Tracker) {
			if best == nil || len(r.Tracker) > len(best.Tracker) {
				best = r
			}
		}
	}
	return best
}

func (r *SeedRule) check(j *JobN) (Tri, string) {
	if r.None || r.MinRatio == nil && r.MinHours == nil {
		return Yes, ""
	}
	var ts []Tri
	var ws []string
	if r.MinRatio != nil {
		switch {
		case j.Ratio == nil:
			ts, ws = append(ts, Unknown), append(ws, "its ratio is unknown")
		default:
			ts, ws = append(ts, tri(*j.Ratio >= *r.MinRatio)), append(ws, fmt.Sprintf("ratio %.2f of %.2f", *j.Ratio, *r.MinRatio))
		}
	}
	if r.MinHours != nil {
		switch {
		case j.SeedSecs == nil:
			ts, ws = append(ts, Unknown), append(ws, "its seeding time is unknown")
		default:
			ts, ws = append(ts, tri(float64(*j.SeedSecs)/3600 >= *r.MinHours)), append(ws, fmt.Sprintf("seeded %.1f of %.1f days", float64(*j.SeedSecs)/86400, *r.MinHours/24))
		}
	}
	out := ts[0]
	for _, t := range ts[1:] {
		if r.Both {
			out = min(out, t)
		} else {
			out = max(out, t)
		}
	}
	word := " or "
	if r.Both {
		word = " and "
	}
	return out, "its seeding rule is not met: " + strings.Join(ws, word)
}

func did(s *Scope) string {
	if s.T == nil {
		return "played"
	}
	return s.T.done()
}

func doing(s *Scope) string {
	return map[string]string{"read": "reading", "played": "playing", "listened to": "listening to"}[did(s)]
}
