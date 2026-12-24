package adapter

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// A service Reclaimarr does not know can still join in by saying what it holds in one plain document. A bridge
// answers with that document at an address; an import is the same document, or a table, as a file.
// docs/adding-a-service.md describes it.

func init() {
	reg(Kind{ID: "bridge", Name: "Bridge", Family: "extra", Holds: true, Fields: []string{"apiKey"}, URL: "http://localhost:9000", Hint: "For a program Reclaimarr does not know: the address of a small bridge that describes it. The guide for adding a service explains the format.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) {
			if k := c.Secret["apiKey"]; k != "" {
				r.Header.Set("Authorization", "Bearer "+k)
			}
		}
		return &bridge{x}
	}})
	reg(Kind{ID: "file", Name: "Import a file", Family: "extra", Holds: true, Fields: []string{"file"}, Hint: "A CSV or JSON file with watch history, downloads or requests from a program Reclaimarr does not know. It is only read. Bring a newer file whenever you like.", New: func(c Conn) Adapter { return imported{c} }})
}

type document struct {
	Product, Version string
	Can              []string // stop, remove
	Jobs             []model.Job
	Items            []model.Item
	Users            []model.User
	Requests         []model.Request
}

// snapshot checks a document and makes it this connection's own. Nothing half-understood is let through.
func (d *document) snapshot(conn string) (*model.Snapshot, error) {
	s := &model.Snapshot{Jobs: d.Jobs, Items: d.Items, Users: d.Users, Requests: d.Requests, ReadOnly: true}
	for _, c := range d.Can {
		if c == "remove" {
			s.ReadOnly = false
		}
	}
	seen := map[string]bool{}
	var bad error
	check := func(what string, n int, id string) {
		if k := what + "|" + id; bad == nil && (id == "" || seen[k]) {
			bad = fmt.Errorf("%s number %d has no id of its own", what, n+1)
		} else {
			seen[k] = true
		}
	}
	kind := func(what string, n int, k string) {
		switch k {
		case model.Movie, model.Show, model.Music, model.Book, model.Other:
		default:
			if bad == nil {
				bad = fmt.Errorf("%s number %d has the kind “%s”; use movie, show, music, book or other", what, n+1, k)
			}
		}
	}
	for i := range s.Jobs {
		s.Jobs[i].Conn = conn
		check("download", i, s.Jobs[i].ID)
	}
	who := map[string]bool{}
	for i := range s.Users {
		s.Users[i].Conn = conn
		check("user", i, s.Users[i].ID)
		who[s.Users[i].ID] = true
	}
	for i := range s.Items {
		it := &s.Items[i]
		it.Conn = conn
		check("item", i, it.ID)
		kind("item", i, it.Kind)
		for u := range it.Watch {
			if !who[u] && bad == nil {
				bad = fmt.Errorf("item number %d was watched by “%s”, who is not in the list of users", i+1, u)
			}
		}
	}
	for i := range s.Requests {
		s.Requests[i].Conn = conn
		check("request", i, s.Requests[i].ID)
		kind("request", i, s.Requests[i].Kind)
		if st := states[strings.ToLower(s.Requests[i].Status)]; st != "" {
			s.Requests[i].Status = st
		} else if bad == nil { // a word nobody knows must not quietly end what a request protects
			bad = fmt.Errorf("request number %d has the status “%s”; use pending, approved, available, declined or failed", i+1, s.Requests[i].Status)
		}
	}
	if !s.ReadOnly {
		s.Unproven = "a bridge cannot prove that it keeps the files"
	}
	return s, bad
}

var states = map[string]string{"": "approved", "pending": "pending", "waiting": "pending", "requested": "pending", "approved": "approved", "processing": "approved", "available": "available", "completed": "available", "done": "available", "declined": "declined", "denied": "declined", "rejected": "declined", "failed": "failed"}

func (d *document) notes() []string {
	return []string{fmt.Sprintf("It describes %d downloads, %d titles, %d people and %d requests.", len(d.Jobs), len(d.Items), len(d.Users), len(d.Requests))}
}

func read(b []byte) (*document, error) {
	d := &document{}
	j := json.NewDecoder(bytes.NewReader(b))
	j.DisallowUnknownFields() // a misspelled name would otherwise just be a fact that goes missing
	if err := j.Decode(d); err != nil {
		return nil, fmt.Errorf("it does not follow the format: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return d, nil
}

type bridge struct{ *client }

func (b *bridge) doc(ctx context.Context) (*document, *model.Snapshot, error) {
	x, _, err := b.do(ctx, req{path: ""})
	if err != nil {
		return nil, nil, err
	}
	d, err := read(x)
	if err == nil && d.Product == "" {
		err = errors.New("it does not say which program it speaks for")
	}
	if err != nil {
		return nil, nil, err
	}
	s, err := d.snapshot(b.c.ID)
	return d, s, err
}

func (b *bridge) Probe(ctx context.Context) (Probe, error) {
	d, s, err := b.doc(ctx)
	if err != nil {
		return Probe{}, err
	}
	return Probe{Product: d.Product, Version: d.Version, Can: map[string]string{"read": "yes", "remove downloads": map[bool]string{true: "no, it only informs", false: "yes"}[s.ReadOnly]}, Notes: d.notes(), Sample: sample(s)}, nil
}

func sample(s *model.Snapshot) (out []string) {
	for i := range s.Items {
		if len(out) < 5 && len(s.Items[i].Paths) > 0 {
			out = append(out, s.Items[i].Paths[0])
		}
	}
	for i := range s.Jobs {
		if len(out) < 10 && len(s.Jobs[i].Files) > 0 {
			out = append(out, s.Jobs[i].Files[0].Path)
		}
	}
	return
}

func (b *bridge) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	_, s, err := b.doc(ctx)
	return s, err
}

func (b *bridge) Job(ctx context.Context, id string) (*model.Job, error) {
	s, err := b.Fetch(ctx, nil)
	if err != nil {
		return nil, err
	}
	for i := range s.Jobs {
		if s.Jobs[i].ID == id {
			return &s.Jobs[i], nil
		}
	}
	return nil, nil
}

func (b *bridge) StopJob(ctx context.Context, id string) error { return b.act(ctx, "stop", id, false) }

func (b *bridge) RemoveJob(ctx context.Context, id string, data bool) error {
	if !data && !pinned(ctx) {
		return errors.New("a bridge cannot prove that it keeps the files, so they have to be held first")
	}
	return b.act(ctx, "remove", id, data)
}

func (b *bridge) act(ctx context.Context, what, id string, data bool) error {
	d, _, err := b.doc(ctx)
	if err != nil {
		return err
	}
	for _, c := range d.Can {
		if c == what {
			return b.send(ctx, "POST", "/"+what, nil, map[string]any{"id": id, "files": data}, nil)
		}
	}
	return ErrUnsupported
}

type imported struct{ c Conn }

func (f imported) doc() (d *document, err error) {
	b := bytes.TrimPrefix(bytes.TrimSpace([]byte(f.c.Secret["file"])), []byte("\ufeff"))
	switch {
	case len(b) == 0:
		return nil, errors.New("choose a file first")
	case b[0] == '{':
		return read(b)
	case b[0] == '[':
		return nil, errors.New("a JSON file starts with { and names what it lists; see the guide for adding a service")
	}
	return table(b)
}

func (f imported) Probe(ctx context.Context) (Probe, error) {
	d, err := f.doc()
	if err != nil {
		return Probe{}, err
	}
	s, err := d.snapshot(f.c.ID)
	if err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "The file", Version: "", Can: map[string]string{"read": "yes"}, Notes: d.notes(), Sample: sample(s)}
	lost := 0
	for _, i := range s.Items {
		if len(i.Paths) == 0 && len(i.IDs) == 0 && len(i.ShowIDs) == 0 {
			lost++
		}
	}
	if lost > 0 {
		p.Notes = append(p.Notes, fmt.Sprintf("%d of them have only a name. A name alone is no proof of which title is meant, so those are left out. Add a column with the file's path, or a tmdb, imdb or tvdb number.", lost))
	}
	return p, nil
}

func (f imported) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	d, err := f.doc()
	if err != nil {
		return nil, err
	}
	return d.snapshot(f.c.ID)
}

// columns are the names a table may use for each thing, as other programs' exports spell them.
var columns = map[string]string{
	"type": "type", "what": "type", "kind": "kind", "media type": "kind", "title type": "kind",
	"title": "title", "name": "title", "full title": "title", "year": "year", "release year": "year",
	"path": "path", "file": "path", "location": "path", "folder": "path",
	"user": "user", "username": "user", "friendly name": "user", "requested by": "user", "person": "user",
	"watched": "watched", "played": "watched", "percent": "percent", "percent complete": "percent", "progress": "percent",
	"date": "date", "watched at": "date", "watched date": "date", "last watched": "date", "requested at": "date",
	"tmdb": "tmdb", "tmdb id": "tmdb", "tmdbid": "tmdb", "imdb": "imdb", "imdb id": "imdb", "const": "imdb", "tvdb": "tvdb", "tvdb id": "tvdb",
	"season": "season", "season number": "season", "episode": "episode", "episode number": "episode",
	"size": "size", "ratio": "ratio", "state": "state", "status": "state",
}

// table reads a CSV. Each row is a viewing, a download or a request; without a column that says so, it is a viewing.
func table(b []byte) (*document, error) {
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord, r.TrimLeadingSpace = -1, true
	line, _, _ := bytes.Cut(b, []byte("\n"))
	if n := bytes.Count(line, []byte(";")); n > bytes.Count(line, []byte(",")) {
		r.Comma = ';'
	} else if bytes.Count(line, []byte("\t")) > bytes.Count(line, []byte(",")) {
		r.Comma = '\t'
	}
	head, err := r.Read()
	if err != nil {
		return nil, errors.New("the first line should name the columns")
	}
	at := map[string]int{}
	for i, h := range head {
		h = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(h, "_", " ")))
		if c := columns[h]; c != "" {
			if _, ok := at[c]; !ok {
				at[c] = i
			}
		}
	}
	has := func(c string) bool { _, ok := at[c]; return ok }
	if !has("title") && !has("path") && !has("tmdb") && !has("imdb") && !has("tvdb") {
		return nil, errors.New("no column is called title, path, tmdb, imdb or tvdb, so nothing says what each line is about")
	}
	d := &document{Product: "A table"}
	items, users := map[string]int{}, map[string]bool{}
	for n := 2; ; n++ {
		row, err := r.Read()
		if err == io.EOF {
			return d, nil
		}
		if err != nil {
			return nil, fmt.Errorf("line %d cannot be read: %v", n, errors.Unwrap(err))
		}
		g := func(c string) string {
			if i, ok := at[c]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}
		if strings.Join(row, "") == "" {
			continue
		}
		wrong := func(c, want string) error {
			return fmt.Errorf("line %d: %s is “%s”, which is not %s", n, c, g(c), want)
		}
		num := func(c string) (*float64, error) {
			t := strings.TrimSuffix(g(c), "%")
			if t == "" {
				return nil, nil
			}
			v, err := strconv.ParseFloat(t, 64)
			if err != nil || v < 0 {
				return nil, wrong(c, "a number")
			}
			return &v, nil
		}
		ids := map[string]string{}
		for _, c := range []string{"tmdb", "imdb", "tvdb"} {
			if v := g(c); v != "" {
				ids[c] = v
			}
		}
		var when *time.Time
		if v := g("date"); v != "" {
			if when = date(v); when == nil {
				return nil, wrong("date", "a date like 2026-12-24")
			}
		}
		year, err := num("year")
		if err != nil {
			return nil, err
		}
		season, err := num("season")
		if err != nil {
			return nil, err
		}
		episode, err := num("episode")
		if err != nil {
			return nil, err
		}
		kind := map[string]string{"": "", "movie": "movie", "film": "movie", "show": "show", "tv": "show", "episode": "show", "tvepisode": "show", "tv episode": "show", "tvseries": "show", "tv series": "show", "series": "show", "music": "music", "track": "music", "book": "book"}[strings.ToLower(g("kind"))]
		if kind == "" {
			kind = map[bool]string{true: model.Show, false: model.Movie}[season != nil]
		}
		user := g("user")
		if user == "" {
			user = "me"
		}
		id := "line " + strconv.Itoa(n)
		what := strings.ToLower(g("type"))
		if x := strings.ReplaceAll(what, " ", ""); columnsKind[x] != "" { // some exports call the kind of title its type
			kind, what = columnsKind[x], ""
		}
		switch what {
		case "download", "torrent", "usenet":
			size, err := num("size")
			if err != nil {
				return nil, err
			}
			ratio, err := num("ratio")
			if err != nil {
				return nil, err
			}
			if g("path") == "" {
				return nil, fmt.Errorf("line %d: a download needs the path of its folder or file", n)
			}
			j := model.Job{ID: id, Name: g("title"), Dir: g("path"), Ratio: ratio, State: g("state"), Complete: true, Usenet: what == "usenet", Size: 1}
			if size != nil && *size > 0 {
				j.Size = int64(*size)
			}
			if j.Name == "" {
				j.Name = path.Base(j.Dir)
			}
			d.Jobs = append(d.Jobs, j) // its files are not listed, so everything under its path is left alone
		case "request":
			if len(ids) == 0 {
				return nil, fmt.Errorf("line %d: a request needs a tmdb, imdb or tvdb number", n)
			}
			q := model.Request{ID: id, Kind: kind, IDs: ids, Title: g("title"), User: user, Name: user, Status: g("state"), At: when}
			if season != nil {
				q.Groups = []string{fmt.Sprintf("Season %.0f", *season)}
			}
			d.Requests = append(d.Requests, q)
			if !users[user] {
				users[user] = true
				d.Users = append(d.Users, model.User{ID: user, Name: user})
			}
		case "", "watched", "watch", "viewing", "play":
			pct, err := num("percent")
			if err != nil {
				return nil, err
			}
			w := model.Watch{Last: when, Percent: pct}
			switch strings.ToLower(g("watched")) {
			case "yes", "true", "1", "y", "x":
				w.Played = model.P(true)
			case "no", "false", "0", "n":
				w.Played = model.P(false)
			case "":
				if pct != nil {
					w.Played = model.P(*pct >= 90)
				} else if when != nil { // a dated line in a list of things watched
					w.Played = model.P(true)
				}
			default:
				return nil, wrong("watched", "yes or no")
			}
			it := model.Item{Kind: kind, Name: g("title"), IDs: ids, Watch: map[string]model.Watch{}}
			if year != nil {
				it.Year = int(*year)
			}
			if p := g("path"); p != "" {
				it.Paths, it.Sizes = []string{p}, []int64{0}
			}
			if kind == model.Show && season != nil && episode != nil {
				it.Show, it.UnitKey, it.Group = it.Name, fmt.Sprintf("S%02.0fE%02.0f", *season, *episode), fmt.Sprintf("Season %.0f", *season)
				it.ShowIDs, it.IDs = ids, nil
			}
			k := fmt.Sprint(it.Paths, ids, it.UnitKey, strings.ToLower(it.Name), it.Year)
			i, ok := items[k]
			if !ok {
				i, it.ID = len(d.Items), id
				items[k] = i
				d.Items = append(d.Items, it)
			}
			if !users[user] {
				users[user] = true
				d.Users = append(d.Users, model.User{ID: user, Name: user})
			}
			d.Items[i].Watch[user] = later(d.Items[i].Watch[user], w)
		default:
			return nil, wrong("type", "watched, download or request")
		}
	}
}

var columnsKind = map[string]string{"movie": "movie", "film": "movie", "show": "show", "tv": "show", "episode": "show", "tvepisode": "show", "tvseries": "show", "series": "show"}

// later joins two lines about the same person and title: seen once is seen.
func later(a, b model.Watch) model.Watch {
	if a.Last != nil && (b.Last == nil || a.Last.After(*b.Last)) {
		b.Last = a.Last
	}
	if a.Played != nil && (*a.Played || b.Played == nil) {
		b.Played = a.Played
	}
	if a.Percent != nil && (b.Percent == nil || *a.Percent > *b.Percent) {
		b.Percent = a.Percent
	}
	return b
}

func date(s string) *time.Time {
	for _, f := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02 15:04", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil {
			return &t
		}
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil && n > 1e8 {
		return unix(n)
	}
	return nil
}
