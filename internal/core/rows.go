package core

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
)

// Fields lists what can be shown, sorted and filtered, with its type.
var Fields = map[string]string{"title": "text", "kind": "text", "year": "number", "size": "bytes", "back": "bytes", "watchedAll": "yesno", "watchedAny": "yesno", "watchedBy": "text", "percent": "number", "lastWatched": "days", "ratio": "number", "uploaded": "bytes", "age": "days", "seeded": "days", "idle": "days", "seeders": "number", "tracker": "text", "quality": "text", "resolution": "number", "manager": "text", "status": "text", "requester": "text", "requesterWatched": "yesno", "requestEnded": "yesno", "links": "number", "protected": "yesno", "protectedBy": "text", "freeleech": "yesno", "pool": "text", "copies": "number", "client": "text", "category": "text", "state": "text", "audio": "text", "score": "number", "ready": "yesno", "episodes": "number", "added": "days"}

type Reason struct {
	Code string `json:"code"`
	Text string `json:"text"`
}

type Row struct {
	Key       string     `json:"key"`
	Level     string     `json:"level"`
	Title     string     `json:"title"`
	Name      string     `json:"name"`
	Sub       string     `json:"sub,omitempty"`
	Kind      string     `json:"kind"`
	Form      string     `json:"form,omitempty"` // of a book: audiobook or comic
	Year      int        `json:"year,omitempty"`
	Size      int64      `json:"size"`
	Back      *int64     `json:"back"`
	All       *bool      `json:"watchedAll"`
	Any       *bool      `json:"watchedAny"`
	Viewers   []Viewer   `json:"viewers,omitempty"`
	Private   bool       `json:"private,omitempty"` // somebody here has not said that these eyes may know
	Percent   *float64   `json:"percent"`
	LastSeen  *time.Time `json:"lastWatched"`
	Ratio     *float64   `json:"ratio"`
	Uploaded  *int64     `json:"uploaded"`
	Done      *time.Time `json:"done"`
	Seeded    *float64   `json:"seeded"` // days, by the client's own count
	Active    *time.Time `json:"active"`
	Added     *time.Time `json:"added"`
	Seeders   *int       `json:"seeders"`
	Trackers  []string   `json:"trackers,omitempty"`
	Quality   []string   `json:"quality,omitempty"`
	Res       int        `json:"resolution,omitempty"`
	Managers  []string   `json:"managers,omitempty"`
	Status    string     `json:"status"` // watched for, not watched for, partly, no manager
	Requester []string   `json:"requester,omitempty"`
	ReqSeen   *bool      `json:"requesterWatched"`
	ReqEnded  *bool      `json:"requestEnded"`
	Links     *int       `json:"links"`
	Copies    int        `json:"copies"`
	Held      []string   `json:"held,omitempty"` // what still holds the data: download, library, other, unseen
	Reasons   []Reason   `json:"reasons,omitempty"`
	Free      *bool      `json:"freeleech"`
	Pools     []string   `json:"pools,omitempty"`
	Clients   []string   `json:"clients,omitempty"`
	Category  []string   `json:"category,omitempty"`
	State     []string   `json:"state,omitempty"`
	Audio     []string   `json:"audio,omitempty"`
	Episodes  int        `json:"episodes,omitempty"`
	Score     float64    `json:"score"`
	ScoreWhy  []Reason   `json:"scoreWhy,omitempty"`
	Elsewhere []string   `json:"elsewhere,omitempty"` // streaming services the owner pays for
	Ready     *bool      `json:"ready"`               // nothing protects it and its seeding rules are met
	now       time.Time
	s         *Scope
	full      []Viewer // everyone, whoever is looking
	played    bool     // a media server has it, so it can be played
}

type Viewer struct {
	ID      string     `json:"id"`
	Name    string     `json:"name"`
	Watched *bool      `json:"watched"`
	Percent *float64   `json:"percent,omitempty"`
	Last    *time.Time `json:"last,omitempty"`
	accts   []string
	some    Tri // played at least part of it
}

func (r *Row) Field(f string) (any, bool) {
	days := func(t *time.Time) (any, bool) {
		if t == nil {
			return nil, false
		}
		return r.now.Sub(*t).Hours() / 24, true
	}
	b := func(p *bool) (any, bool) {
		if p == nil {
			return nil, false
		}
		return *p, true
	}
	list := func(s []string) (any, bool) { return s, len(s) > 0 }
	switch f {
	case "title":
		return r.Title + " " + r.Name + " " + r.Sub, true
	case "kind":
		return r.Kind, true
	case "year":
		return float64(r.Year), r.Year > 0
	case "size":
		return float64(r.Size), r.Size > 0
	case "back":
		if r.Back == nil {
			return nil, false
		}
		return float64(*r.Back), true
	case "watchedAll":
		return b(r.All)
	case "watchedAny":
		return b(r.Any)
	case "watchedBy":
		var out []string
		for _, v := range r.Viewers {
			if v.Watched != nil && *v.Watched {
				out = append(out, v.Name)
			}
		}
		return out, r.Any != nil
	case "percent":
		if r.Percent == nil {
			return nil, false
		}
		return *r.Percent, true
	case "lastWatched":
		return days(r.LastSeen)
	case "ratio":
		if r.Ratio == nil {
			return nil, false
		}
		return *r.Ratio, true
	case "uploaded":
		if r.Uploaded == nil {
			return nil, false
		}
		return float64(*r.Uploaded), true
	case "age":
		return days(r.Done)
	case "added":
		return days(r.Added)
	case "seeded":
		if r.Seeded == nil {
			return nil, false
		}
		return *r.Seeded, true
	case "idle":
		return days(r.Active)
	case "seeders":
		if r.Seeders == nil {
			return nil, false
		}
		return float64(*r.Seeders), true
	case "tracker":
		return list(r.Trackers)
	case "quality":
		return list(r.Quality)
	case "resolution":
		return float64(r.Res), r.Res > 0
	case "manager":
		return list(r.Managers)
	case "status":
		return r.Status, true
	case "requester":
		return list(r.Requester)
	case "requesterWatched":
		return b(r.ReqSeen)
	case "requestEnded":
		return b(r.ReqEnded)
	case "links":
		if r.Links == nil {
			return nil, false
		}
		return float64(*r.Links), true
	case "copies":
		return float64(r.Copies), true
	case "protected":
		return len(r.Reasons) > 0, true
	case "protectedBy":
		var out []string
		for _, x := range r.Reasons {
			out = append(out, x.Code)
		}
		return out, true
	case "freeleech":
		return b(r.Free)
	case "pool":
		return list(r.Pools)
	case "client":
		return list(r.Clients)
	case "category":
		return list(r.Category)
	case "state":
		return list(r.State)
	case "audio":
		return list(r.Audio)
	case "score":
		return r.Score, true
	case "elsewhere":
		return list(r.Elsewhere)
	case "episodes":
		return float64(r.Episodes), r.Episodes > 0
	case "ready":
		return b(r.Ready)
	}
	return nil, false
}

// watch answers, per person, whether everything in the scope was watched. Unknown stays unknown.
func (l *Library) watch(items [][]*model.Item) (vs []Viewer) {
	for _, p := range l.people {
		if !p.Counts {
			continue
		}
		v := Viewer{ID: p.ID, Name: p.Name, some: No}
		for _, a := range p.Accounts {
			conn, _, _ := strings.Cut(a, "|")
			if s := l.W.source(conn); s != nil && s.Family == "player" {
				v.accts = append(v.accts, a)
			}
		}
		st := Yes
		sum, n := 0.0, 0
		for _, group := range items { // each group is one episode, seen on any server
			g := No
			known := false
			top := 0.0
			hasPct := false
			for _, it := range group {
				for _, a := range p.Accounts {
					conn, uid, _ := strings.Cut(a, "|")
					if conn != it.Conn {
						continue
					}
					w, ok := it.Watch[uid]
					played := Unknown
					if ok {
						played = triP(w.Played)
						if w.Percent != nil {
							top, hasPct = max(top, *w.Percent), true
						}
						if w.Last != nil && (v.Last == nil || w.Last.After(*v.Last)) {
							v.Last = w.Last
						}
					}
					for _, pl := range l.plays[it.Conn+"|"+it.ID] {
						if pl.User != uid {
							continue
						}
						if v.Last == nil || pl.At.After(*v.Last) {
							v.Last = model.P(pl.At)
						}
						if pl.Percent != nil && *pl.Percent >= 85 || it.Runtime > 0 && pl.Secs >= .85*it.Runtime {
							played = Yes
						}
					}
					if played == Yes {
						g = Yes
					}
					known = known || played != Unknown
				}
			}
			if g != Yes && !known {
				g = Unknown
			}
			st = min(st, g)
			v.some = max(v.some, g)
			if hasPct {
				sum += top
				n++
			}
		}
		if len(items) == 0 {
			st = Unknown
		}
		v.Watched = st.ptr()
		if n > 0 {
			v.Percent = model.P(sum / float64(n))
		}
		vs = append(vs, v)
	}
	return vs
}

func (l *Library) itemsOf(s *Scope) [][]*model.Item {
	var out [][]*model.Item
	if s.T != nil && len(s.T.Units) > 0 && s.Job == nil {
		for _, u := range s.Units {
			if len(u.Objs) > 0 {
				out = append(out, u.Items)
			}
		}
		return out
	}
	seen := map[*model.Item]bool{}
	group := map[*T]*[]*model.Item{}
	for _, o := range s.Objs {
		for _, p := range o.Paths {
			for _, i := range p.Items {
				if seen[i] {
					continue
				}
				seen[i] = true
				if i.Kind == model.Movie && len(o.Ts) > 0 { // copies of one movie on two servers are one viewing
					g := group[o.Ts[0]]
					if g == nil {
						g = &[]*model.Item{}
						group[o.Ts[0]] = g
					}
					*g = append(*g, i)
				} else {
					out = append(out, []*model.Item{i})
				}
			}
		}
	}
	if s.T != nil && s.Whole && len(out) == 0 && len(group) == 0 { // known by id only
		if len(s.T.Items) > 0 {
			out = append(out, s.T.Items)
		}
	}
	for t, g := range group {
		for _, i := range t.Items { // an imported viewing may know the title by its number only
			if len(i.Paths) == 0 {
				*g = append(*g, i)
			}
		}
		out = append(out, *g)
	}
	return out
}

func (l *Library) row(level string, s *Scope) *Row {
	r := &Row{Key: s.Row, Level: level, Kind: model.Other, now: l.W.Now, s: s}
	if t := s.T; t != nil {
		r.Title, r.Kind, r.Form, r.Year = t.Name, t.Kind, t.form(), t.Year
		r.Elsewhere = l.W.Paid[elseKey(t)]
	}
	switch level {
	case "group":
		r.Name = s.Group
	case "unit":
		if s.Unit == nil { // a film is its own only part
			break
		}
		if r.Name = s.Unit.Name; s.T.Kind != model.Book {
			r.Sub = s.Unit.Key
		}
	case "file":
		r.Name = base(s.Obj.Paths[0].Path)
	case "job":
		r.Name = s.Job.Name
	}
	back, sure := int64(0), true
	links := 0
	pools, quality, audio, clients, cats, states, trackers, held := []string{}, []string{}, []string{}, []string{}, []string{}, []string{}, []string{}, map[string]bool{}
	for _, o := range s.Objs {
		r.Size += o.Size
		if !o.Known {
			if !allMissing(o) {
				sure = false
			}
		} else {
			links = max(links, int(o.Nlink))
			pools = append(pools, l.poolName(o.Pool))
			switch n := o.names(nil); {
			case uint64(n) == o.Nlink:
				back += o.Alloc
			case uint64(n) > o.Nlink:
				sure = false
			default:
				held["unseen"] = true
			}
		}
		media := false
		for _, p := range o.Paths {
			held[l.role(p)] = true
			for _, f := range p.Files {
				media = true
				quality = append(quality, f.F.Quality)
				r.Res = max(r.Res, f.F.Resolution)
				audio = append(audio, f.F.Audio...)
				if f.F.AddedAt != nil && (r.Added == nil || f.F.AddedAt.Before(*r.Added)) {
					r.Added = f.F.AddedAt
				}
			}
			for _, i := range p.Items {
				media = true
				r.Res = max(r.Res, i.Resolution)
				audio = append(audio, i.Audio...)
				if i.AddedAt != nil && (r.Added == nil || i.AddedAt.Before(*r.Added)) {
					r.Added = i.AddedAt
				}
			}
		}
		if media {
			r.Copies++
		}
	}
	if len(s.Objs) > 0 {
		if sure {
			r.Back = &back
		}
		if links > 0 {
			r.Links = &links
		}
	} else {
		r.Back = model.P(int64(0))
	}
	for _, k := range []string{"download", "library", "both", "other", "unseen"} {
		if held[k] {
			r.Held = append(r.Held, k)
		}
	}
	var up int64
	upKnown, ratioKnown, seedKnown, doneKnown, seedersKnown, actKnown := true, true, true, true, true, true
	free := Unknown
	for i, j := range s.Jobs {
		clients, cats, states, trackers = append(clients, j.Src.Name), append(cats, j.Category), append(states, j.State), append(trackers, j.Trackers...)
		if j.Usenet {
			ratioKnown, seedKnown, upKnown, seedersKnown = false, false, false, false
		}
		if j.Uploaded != nil {
			up += *j.Uploaded
		} else {
			upKnown = false
		}
		if j.Ratio == nil {
			ratioKnown = false
		} else if r.Ratio == nil || *j.Ratio < *r.Ratio {
			r.Ratio = j.Ratio
		}
		if j.SeedSecs == nil {
			seedKnown = false
		} else if d := float64(*j.SeedSecs) / 86400; r.Seeded == nil || d < *r.Seeded {
			r.Seeded = &d
		}
		if j.DoneAt == nil {
			doneKnown = false
		} else if r.Done == nil || j.DoneAt.After(*r.Done) {
			r.Done = j.DoneAt
		}
		if j.ActiveAt == nil {
			actKnown = false
		} else if r.Active == nil || j.ActiveAt.After(*r.Active) {
			r.Active = j.ActiveAt
		}
		if j.Seeders == nil {
			seedersKnown = false
		} else if r.Seeders == nil || *j.Seeders < *r.Seeders {
			r.Seeders = j.Seeders
		}
		f := l.freeleech(j)
		if i == 0 {
			free = f
		} else if f != free {
			free = Unknown
		}
	}
	if len(s.Jobs) == 0 || !upKnown {
	} else {
		r.Uploaded = &up
	}
	if !ratioKnown {
		r.Ratio = nil
	}
	if !seedKnown {
		r.Seeded = nil
	}
	if !doneKnown {
		r.Done = nil
	}
	if !actKnown {
		r.Active = nil
	}
	if !seedersKnown {
		r.Seeders = nil
	}
	if len(s.Jobs) == 0 { // without a download, age is time since it was added
		r.Done = r.Added
	}
	r.Free = free.ptr()
	r.Pools, r.Quality, r.Audio, r.Clients, r.Category, r.State, r.Trackers = model.Uniq(pools), model.Uniq(quality), model.Uniq(audio), model.Uniq(clients), model.Uniq(cats), model.Uniq(states), model.Uniq(trackers)
	r.Status = l.status(s)
	if s.T != nil {
		for _, ref := range s.T.Refs {
			r.Managers = append(r.Managers, l.W.name(ref.Conn))
		}
		r.Managers = model.Uniq(r.Managers)
		for _, u := range s.Units {
			if len(u.Objs) > 0 {
				r.Episodes++
			}
		}
	}
	items := l.itemsOf(s)
	r.s, r.full, r.played = s, l.watch(items), len(items) > 0
	l.look(r, l.W.House)
	r.Reasons = l.protections(s, r)
	seed := Yes
	for _, j := range s.Jobs {
		ok, _ := l.seedOK(j)
		seed = min(seed, ok)
	}
	if len(r.Reasons) > 0 {
		seed = No
	}
	r.Ready = seed.ptr()
	return r
}

func allMissing(o *Obj) bool {
	for _, p := range o.Paths {
		if !p.Missing {
			return false
		}
	}
	return true
}

func base(p string) string { return p[strings.LastIndex(p, "/")+1:] }

func (l *Library) poolName(p string) string {
	var ls, dl []string // a drive is known by what is kept on it; the downloads next to it go without saying
	for _, r := range l.W.Roots {
		if r.Host+"/"+r.Pool != p {
			continue
		}
		if r.Purpose == "downloads" {
			dl = append(dl, r.Label)
		} else {
			ls = append(ls, r.Label)
		}
	}
	if len(ls) == 0 {
		ls = dl
	}
	ls = model.Uniq(ls)
	if n := len(ls); n > 1 {
		return strings.Join(ls[:n-1], ", ") + " and " + ls[n-1]
	}
	return strings.Join(ls, "")
}

// role says what a place on disk is for.
func (l *Library) role(p *Path) string {
	lib := len(p.Files) > 0 || len(p.Items) > 0
	switch {
	case lib && len(p.Jobs) > 0:
		return "both"
	case lib:
		return "library"
	case len(p.Jobs) > 0:
		return "download"
	}
	if r := rootFor(l.W, p.Host, p.Path); r != nil {
		switch r.Purpose {
		case "library":
			return "library"
		case "downloads":
			return "download"
		}
	}
	return "other"
}

func (l *Library) status(s *Scope) string {
	if s.T == nil || len(s.T.Refs) == 0 {
		return "no manager"
	}
	on, off := 0, 0
	add := func(b *bool) {
		if b == nil {
			return
		}
		if *b {
			on++
		} else {
			off++
		}
	}
	units := 0
	for _, u := range s.Units {
		for _, r := range u.Refs {
			units++
			if r.T.Monitored != nil && !*r.T.Monitored {
				off++
				continue
			}
			add(r.U.Monitored)
		}
	}
	if units == 0 {
		for _, r := range s.T.Refs {
			add(r.Monitored)
		}
	}
	switch {
	case on > 0 && off > 0:
		return "partly"
	case on > 0:
		return "monitored"
	case off > 0:
		return "not monitored"
	}
	return "unknown"
}

func (l *Library) reqFits(rq *model.Request, s *Scope) bool {
	if len(rq.Groups) > 0 && len(s.Units) > 0 && !s.Whole {
		hit := false
		for _, g := range rq.Groups {
			for _, u := range s.Units {
				hit = hit || u.Group == g
			}
		}
		if !hit {
			return false
		}
	}
	return true
}

// is4K says whether a scope holds the 4K edition, so a 4K request is never tied to the 1080p file.
func is4K(s *Scope) Tri {
	hi, lo := false, false
	for _, o := range s.Objs {
		for _, p := range o.Paths {
			res := 0
			for _, f := range p.Files {
				res = max(res, f.F.Resolution)
			}
			for _, i := range p.Items {
				res = max(res, i.Resolution)
			}
			if res >= 2160 {
				hi = true
			} else if res > 0 {
				lo = true
			}
		}
	}
	switch {
	case hi && lo:
		return Unknown
	case hi:
		return Yes
	case lo:
		return No
	}
	return Unknown
}

func (l *Library) reqs(r *Row, s *Scope) {
	if s.T == nil {
		return
	}
	r.Requester = nil
	seen, ended := Yes, Unknown
	for _, q := range s.T.Reqs {
		if !l.reqFits(q, s) || q.Status == "declined" {
			continue
		}
		if k := is4K(s); k != Unknown && (k == Yes) != q.Is4K {
			continue
		}
		r.Requester = append(r.Requester, q.Name)
		seen = min(seen, l.reqSeen(q, r.Viewers))
		if e, ok := l.W.Ends[q.Key()]; ok {
			ended = tri(!e.After(l.W.Now))
		}
	}
	if len(r.Requester) > 0 {
		r.Requester = model.Uniq(r.Requester)
		r.ReqSeen = seen.ptr()
		r.ReqEnded = ended.ptr()
	}
}

// reqSeen needs the owner to have tied the requesting account to a viewer; names are not proof.
func (l *Library) reqSeen(q *model.Request, vs []Viewer) Tri {
	for _, p := range l.people {
		for _, a := range p.Accounts {
			if a == q.Conn+"|"+q.User {
				for _, v := range vs {
					if v.ID == p.ID {
						return triP(v.Watched)
					}
				}
			}
		}
	}
	return Unknown
}

func (l *Library) score(r *Row) {
	w := l.W.Set.Weights
	add := func(k string, frac float64, text string) {
		if p := w[k] * math.Max(0, math.Min(1, frac)); p > 0 {
			r.Score += p
			r.ScoreWhy = append(r.ScoreWhy, Reason{k, fmt.Sprintf("+%.0f %s", p, text)})
		}
	}
	did := "seen"
	if r.Kind == model.Book && r.Form != model.Audiobook {
		did = "read"
	} else if r.Kind == model.Book || r.Kind == model.Music {
		did = "heard"
	}
	if r.All != nil && *r.All {
		add("watched", 1, "everyone has "+did+" it")
	} else if r.Any != nil && *r.Any {
		add("watched", 0.2, "some have "+did+" it")
	}
	if r.Active != nil {
		d := r.now.Sub(*r.Active).Hours() / 24
		add("idle", d/60, "nothing shared for "+days(r.now.Sub(*r.Active)))
	}
	add("size", math.Log10(1+float64(r.Size)/1e9)/2, "for its size")
	if r.Done != nil {
		d := r.now.Sub(*r.Done).Hours() / 24
		old := days(r.now.Sub(*r.Done)) + " old"
		if d < 1 {
			old = "added today"
		}
		add("age", d/365, old)
	}
	if r.Ratio != nil {
		add("ratio", *r.Ratio/3, fmt.Sprintf("ratio %.2f", *r.Ratio))
	}
	if r.Seeders != nil {
		add("seeders", float64(*r.Seeders)/20, fmt.Sprintf("%d others share it", *r.Seeders))
	}
	if len(r.Elsewhere) > 0 {
		add("elsewhere", 1, "also on "+strings.Join(r.Elsewhere, " and "))
	}
	r.Score = math.Round(r.Score*10) / 10
}

// Rows lists one level of the library, worked out once per build.
func (l *Library) Rows(level string) []*Row {
	if l.eyes != nil {
		c := *l
		c.eyes = nil
		return l.through(c.Rows(level), *l.eyes)
	}
	if r, ok := l.rows[level]; ok {
		return r
	}
	out := []*Row{}
	add := func(k string) {
		if s := l.Scope(k); s != nil {
			out = append(out, l.row(level, s))
		}
	}
	switch level {
	case "job":
		for _, j := range l.Jobs {
			add("j:" + j.Key())
		}
	case "file":
		for _, k := range sortedKeys(l.Objs) {
			o := l.Objs[k]
			for _, p := range o.Paths {
				if (len(p.Files) > 0 || len(p.Items) > 0 || len(p.Jobs) > 0) && !p.Missing {
					add("f:" + k)
					break
				}
			}
		}
	default:
		for _, t := range l.Ts {
			switch {
			case level == "title" || len(t.Units) == 0:
				if len(t.Objs) > 0 || len(t.Jobs) > 0 || level == "title" {
					add("t:" + t.Key)
				}
			case level == "group":
				seen := map[string]bool{}
				for _, u := range t.Units {
					if !seen[u.Group] && len(u.Objs) > 0 {
						seen[u.Group] = true
						add("g:" + t.Key + sep + u.Group)
					}
				}
			case level == "unit":
				for _, u := range t.Units {
					if len(u.Objs) > 0 {
						add("u:" + t.Key + sep + u.Group + sep + u.Key)
					}
				}
			}
		}
	}
	l.rows[level] = out
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Sort orders rows by a field. Unknown values always go last, whichever direction.
func Sort(rs []*Row, field string, desc bool) {
	if field == "" {
		field = "title"
	}
	type kv struct {
		v  any
		ok bool
		r  *Row
	}
	ks := make([]kv, len(rs))
	for i, r := range rs {
		v, ok := r.Field(field)
		if field == "title" {
			v = strings.ToLower(strings.TrimPrefix(strings.TrimPrefix(r.Title, "The "), "A ") + "\x00" + r.Sub + "\x00" + r.Name)
		}
		if x, is := v.([]string); is {
			v = strings.ToLower(strings.Join(x, ","))
			ok = ok && len(x) > 0
		}
		ks[i] = kv{v, ok, r}
	}
	less := func(a, b any) int {
		switch x := a.(type) {
		case float64:
			y := b.(float64)
			if x < y {
				return -1
			} else if x > y {
				return 1
			}
		case string:
			return strings.Compare(x, b.(string))
		case bool:
			if x != b.(bool) {
				if x {
					return 1
				}
				return -1
			}
		}
		return 0
	}
	sort.SliceStable(ks, func(i, j int) bool {
		a, b := ks[i], ks[j]
		if a.ok != b.ok {
			return a.ok
		}
		if a.ok {
			if c := less(a.v, b.v); c != 0 {
				return (c < 0) != desc
			}
		}
		return a.r.Key < b.r.Key
	})
	for i := range ks {
		rs[i] = ks[i].r
	}
}
