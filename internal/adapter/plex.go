package adapter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

func init() {
	reg(Kind{ID: "plex", Name: "Plex", Family: "player", Fields: []string{"token"}, URL: "http://localhost:32400", Hint: "Sign in on Plex's own page and choose your server. Outtakarr never sees your password.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) {
			r.Header.Set("Accept", "application/json")
			r.Header.Set("X-Plex-Client-Identifier", "outtakarr-"+c.ID)
			r.Header.Set("X-Plex-Product", "Outtakarr")
			if t := c.Secret["token"]; t != "" {
				r.Header.Set("X-Plex-Token", t)
			}
		}
		return &plex{client: x}
	}})
}

// plexOwner is the number a Plex server gives the person it belongs to. Everybody else has their plex.tv number.
const plexOwner = "1"

type plex struct{ *client }

type plexMeta struct {
	RatingKey, Type, Title, GrandparentTitle, GrandparentRatingKey, ParentTitle string
	Year, ViewCount                                                             int
	Index, ParentIndex                                                          *int
	ViewOffset, Duration, AddedAt, LastViewedAt, ViewedAt, AccountID            int64
	Summary                                                                     string
	Genre, Director, Role                                                       []struct{ Tag string }
	LibrarySectionID                                                            any
	Plain                                                                       string                `json:"guid"` // told apart from the next by its capital
	Guid                                                                        []struct{ ID string } `json:"Guid"`
	User                                                                        struct {
		ID    num
		Title string
	}
	Media []struct {
		Height int
		Part   []struct {
			File   string
			Size   int64
			Stream []struct {
				StreamType   int
				LanguageCode string
			}
		}
	}
}

type plexBox struct {
	MediaContainer struct {
		Size                                     int `need:"yes"`
		TotalSize                                int
		MachineIdentifier, Version, FriendlyName string
		Metadata                                 []plexMeta
		Directory                                []struct {
			Key, Type, Title, Agent string
			Location                []struct{ Path string }
		}
		Account []struct {
			ID   int64
			Name string
		}
	} `need:"yes"`
}

func (p *plex) box(ctx context.Context, path string, q url.Values) (b plexBox, err error) {
	return b, p.get(ctx, path, q, &b)
}

// all reads a list page by page and refuses one that ends early.
func (p *plex) all(ctx context.Context, path string, q url.Values) ([]plexMeta, error) {
	var out []plexMeta
	if q == nil {
		q = url.Values{}
	}
	for {
		q.Set("X-Plex-Container-Start", strconv.Itoa(len(out)))
		q.Set("X-Plex-Container-Size", "500")
		b, err := p.box(ctx, path, q)
		if err != nil {
			return nil, err
		}
		m := b.MediaContainer
		out = append(out, m.Metadata...)
		if total := max(m.TotalSize, m.Size); len(out) >= total {
			return out, nil
		}
		if len(m.Metadata) == 0 {
			return nil, errors.New("the library list ended before it should have")
		}
	}
}

func (p *plex) Probe(ctx context.Context) (Probe, error) {
	b, err := p.box(ctx, "/", nil)
	if err != nil {
		return Probe{}, err
	}
	m := b.MediaContainer
	if m.MachineIdentifier == "" {
		return Probe{}, errors.New("this does not look like a Plex server")
	}
	r := Probe{Product: "Plex", Version: m.Version, Can: map[string]string{"read": "yes", "live streams": "yes", "refresh part of the library": "yes", "favorites": "Plex does not have favorites that programs can read. Use Keep in Outtakarr instead."}}
	_, alone, err := p.people(ctx)
	if err != nil {
		return r, err
	}
	if alone {
		r.Can["watch history"] = "only what this one person watched, because the token is not the server owner's"
	} else {
		r.Can["watch history"] = "everything the owner watched, and what others finished as far back as Plex remembers"
	}
	ss, _, err := p.sections(ctx)
	for _, s := range ss {
		r.Sample = append(r.Sample, s.Paths...)
	}
	return r, err
}

func (p *plex) sections(ctx context.Context) ([]model.Section, map[string]string, error) {
	b, err := p.box(ctx, "/library/sections", nil)
	var out []model.Section
	kinds := map[string]string{}
	for _, d := range b.MediaContainer.Directory {
		s := model.Section{ID: d.Key, Name: d.Title}
		for _, l := range d.Location {
			s.Paths = append(s.Paths, l.Path)
		}
		out = append(out, s)
		kinds[d.Key] = d.Type
		if strings.HasSuffix(d.Agent, ".none") { // home videos
			kinds[d.Key] = "home"
		}
	}
	return out, kinds, err
}

// guest is somebody whose token this is, without the server being theirs. Plex does not say who, so they are known by the
// token: another one is another person.
func (p *plex) guest() string {
	h := sha256.Sum256([]byte("guest\x00" + p.c.Secret["token"]))
	return "guest-" + hex.EncodeToString(h[:6])
}

// mine puts what a guest watched under their own name and not under the owner's.
func (p *plex) mine(alone bool, it *model.Item) {
	if w, had := it.Watch[plexOwner]; had && alone {
		delete(it.Watch, plexOwner)
		it.Watch[p.guest()] = w
	}
}

// people lists the accounts. Only the owner may see them; anyone else's token speaks for that person alone.
func (p *plex) people(ctx context.Context) (us []model.User, alone bool, err error) {
	b, err := p.box(ctx, "/accounts", nil)
	if errors.Is(err, ErrAuth) {
		return []model.User{{Conn: p.c.ID, ID: p.guest(), Name: p.c.Name}}, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	for _, a := range b.MediaContainer.Account {
		if a.ID > 0 && (a.Name != "" || a.ID == 1) {
			n := a.Name
			if n == "" {
				n = "Owner of " + p.c.Name
			}
			us = append(us, model.User{Conn: p.c.ID, ID: strconv.FormatInt(a.ID, 10), Name: n})
		}
	}
	if len(us) == 0 {
		us = []model.User{{Conn: p.c.ID, ID: plexOwner, Name: "Owner of " + p.c.Name}}
	}
	return us, false, nil
}

func (p *plex) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	id, err := p.box(ctx, "/identity", nil)
	if err != nil {
		return nil, err
	}
	s := &model.Snapshot{Machine: id.MediaContainer.MachineIdentifier}
	us, alone, err := p.people(ctx)
	if err != nil {
		return nil, err
	}
	s.Users = us
	ss, kinds, err := p.sections(ctx)
	if err != nil {
		return nil, err
	}
	s.Sections = ss
	seen, past, err := p.seen(ctx, alone)
	if err != nil {
		return nil, err
	}
	for i := range past {
		past[i].Server = s.Machine
	}
	s.Past = past
	var mu sync.Mutex
	err = each(ctx, len(ss), 2, func(i int) error {
		k := kinds[ss[i].ID]
		t := map[string]string{"movie": "1", "home": "1", "show": "4", "artist": "10"}[k]
		if t == "" {
			return nil
		}
		at := "/library/sections/" + url.PathEscape(ss[i].ID) + "/all"
		ids, about := map[string]map[string]string{}, map[string]plexMeta{}
		if k == "show" {
			shows, err := p.all(ctx, at, url.Values{"type": {"2"}, "includeGuids": {"1"}})
			if err != nil {
				return err
			}
			for _, m := range shows {
				ids[m.RatingKey], about[m.RatingKey] = guids(m), m
			}
		}
		ms, err := p.all(ctx, at, url.Values{"type": {t}, "includeGuids": {"1"}})
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		for _, m := range ms {
			it := p.item(m, seen)
			p.mine(alone, &it)
			it.Section, it.ShowIDs = ss[i].ID, ids[m.GrandparentRatingKey]
			of := m
			if m.Type != "movie" {
				of = about[m.GrandparentRatingKey]
			}
			if of.RatingKey != "" {
				it.Motifs, it.Ties = of.motifs(), of.ties()
				it.Gist = model.Gist(of.Summary)
			}
			if k == "home" {
				it.Kind = model.Other
			}
			s.Items = append(s.Items, it)
		}
		return nil
	})
	return s, err
}

func (m plexMeta) motifs() []string {
	var gs []string
	for _, g := range m.Genre {
		gs = append(gs, g.Tag)
	}
	return motif.Of(m.Title, m.Summary, gs...)
}

func (m plexMeta) ties() []string {
	tags := func(x []struct{ Tag string }, n int) (out []string) {
		for _, t := range x[:min(n, len(x))] {
			out = append(out, t.Tag)
		}
		return out
	}
	out := model.Tie(model.Tie(model.Tie(nil, "genre", tags(m.Genre, 9)...), "by", tags(m.Director, 3)...), "with", tags(m.Role, 6)...)
	if m.Type == "artist" {
		out = model.Tie(out, "by", m.Title)
	}
	return out // collections are left out: people make those themselves, for all kinds of reasons
}

// play is one line of Plex's own history. It writes one when something was played to the end.
func (m plexMeta) play(conn, user string, at time.Time) model.Play {
	p := model.Play{Conn: conn, ItemID: m.RatingKey, User: user, At: at, Percent: model.P(100.0), Title: m.Title, Year: m.Year, Kind: model.Movie}
	switch m.Type {
	case "episode":
		p.Kind, p.Title, p.Year, p.UnitName = model.Show, m.GrandparentTitle, 0, m.Title
		if m.ParentIndex != nil && m.Index != nil {
			p.Unit = fmt.Sprintf("S%02dE%02d", *m.ParentIndex, *m.Index)
		}
	case "track":
		p.Kind, p.Title, p.Year, p.Unit, p.UnitName, p.Percent = model.Music, m.GrandparentTitle, 0, m.ParentTitle, m.ParentTitle, nil
	}
	return p
}

func guids(m plexMeta) map[string]string {
	out := map[string]string{}
	for _, g := range m.Guid {
		if k, v, ok := strings.Cut(g.ID, "://"); ok && (k == "tmdb" || k == "tvdb" || k == "imdb") {
			out[k] = v
		}
	}
	return out
}

func (p *plex) item(m plexMeta, seen map[string]map[string]time.Time) model.Item {
	it := model.Item{Conn: p.c.ID, ID: m.RatingKey, Name: m.Title, Year: m.Year, IDs: guids(m), Kind: model.Movie, Runtime: float64(m.Duration) / 1000, AddedAt: unix(m.AddedAt), Watch: map[string]model.Watch{}}
	switch m.Type {
	case "episode":
		it.Kind, it.Show, it.ShowID = model.Show, m.GrandparentTitle, m.GrandparentRatingKey
		if m.ParentIndex != nil && m.Index != nil {
			it.UnitKey, it.Group = fmt.Sprintf("S%02dE%02d", *m.ParentIndex, *m.Index), fmt.Sprintf("Season %d", *m.ParentIndex)
		}
	case "track":
		it.Kind, it.Show, it.ShowID, it.Group = model.Music, m.GrandparentTitle, m.GrandparentRatingKey, m.ParentTitle
	}
	for _, md := range m.Media {
		it.Resolution = max(it.Resolution, stdRes(md.Height))
		for _, f := range md.Part {
			it.Paths, it.Sizes = append(it.Paths, f.File), append(it.Sizes, f.Size)
			for _, s := range f.Stream {
				if s.StreamType == 2 {
					it.Audio = append(it.Audio, s.LanguageCode)
				}
			}
		}
	}
	it.Audio = langs(it.Audio...)
	played, pct := m.ViewCount > 0, 0.0
	if m.ViewOffset > 0 && m.Duration > 0 {
		pct = 100 * float64(m.ViewOffset) / float64(m.Duration)
	} else if played {
		pct = 100
	}
	it.Watch[plexOwner] = model.Watch{Played: &played, Percent: &pct, Last: unix(m.LastViewedAt)}
	for u, at := range seen[m.RatingKey] {
		if u != plexOwner { // Plex says when others finished something. That it says nothing proves nothing.
			it.Watch[u] = model.Watch{Played: model.P(true), Percent: model.P(100.0), Last: model.P(at)}
		}
	}
	return it
}

// seen is who finished what, from the server's own history: item, account, last time.
func (p *plex) seen(ctx context.Context, alone bool) (map[string]map[string]time.Time, []model.Play, error) {
	out, past := map[string]map[string]time.Time{}, []model.Play{}
	if alone {
		return out, nil, nil
	}
	ms, err := p.all(ctx, "/status/sessions/history/all", url.Values{"sort": {"viewedAt:desc"}})
	if err != nil {
		return nil, nil, err
	}
	for _, m := range ms {
		u := strconv.FormatInt(m.AccountID, 10)
		if out[m.RatingKey] == nil {
			out[m.RatingKey] = map[string]time.Time{}
		}
		if t := unix(m.ViewedAt); t != nil && t.After(out[m.RatingKey][u]) {
			out[m.RatingKey][u] = *t
		}
		if t := unix(m.ViewedAt); t != nil {
			past = append(past, m.play(p.c.ID, u, *t))
		}
	}
	return out, past, nil
}

func (p *plex) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	_, alone, err := p.people(ctx)
	if err != nil {
		return nil, err
	}
	seen, _, err := p.seen(ctx, alone)
	if err != nil {
		return nil, err
	}
	var out []model.Item
	for len(ids) > 0 {
		n := min(len(ids), 50)
		b, err := p.box(ctx, "/library/metadata/"+strings.Join(ids[:n], ","), url.Values{"includeGuids": {"1"}})
		if err != nil && !Missing(err) {
			return nil, err
		}
		for _, m := range b.MediaContainer.Metadata {
			it := p.item(m, seen)
			p.mine(alone, &it)
			out = append(out, it)
		}
		ids = ids[n:]
	}
	return out, nil
}

func (p *plex) Streams(ctx context.Context) ([]model.Stream, error) {
	b, err := p.box(ctx, "/status/sessions", nil)
	var out []model.Stream
	for _, m := range b.MediaContainer.Metadata {
		s := model.Stream{Conn: p.c.ID, ItemID: m.RatingKey, User: m.User.Title, UserID: string(m.User.ID)}
		if m.Duration > 0 {
			s.Percent = 100 * float64(m.ViewOffset) / float64(m.Duration)
		}
		for _, x := range m.Media {
			for _, f := range x.Part {
				s.Path = f.File
			}
		}
		out = append(out, s)
	}
	return out, err
}

// Refresh looks again at the folders the files were in, and never empties Plex's trash.
func (p *plex) Refresh(ctx context.Context, paths []string) error {
	ss, _, err := p.sections(ctx)
	if err != nil {
		return err
	}
	done := map[string]bool{}
	for _, f := range paths {
		for _, s := range ss {
			for _, r := range s.Paths {
				d := path.Dir(f)
				if !model.Under(f, r) || done[s.ID+d] {
					continue
				}
				done[s.ID+d] = true
				if _, _, err := p.do(ctx, req{path: "/library/sections/" + url.PathEscape(s.ID) + "/refresh", query: url.Values{"path": {d}}}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Art is the cover Plex shows for an item; for an episode or a track, that of its show or album.
func (p *plex) Art(ctx context.Context, id string) ([]byte, error) {
	var b struct {
		MediaContainer struct {
			Metadata []struct{ Thumb, GrandparentThumb, ParentThumb, Type string }
		}
	}
	if err := p.get(ctx, "/library/metadata/"+url.PathEscape(id), nil, &b); err != nil || len(b.MediaContainer.Metadata) == 0 {
		return nil, err
	}
	m := b.MediaContainer.Metadata[0]
	t := m.Thumb
	if m.Type == "episode" && m.GrandparentThumb != "" {
		t = m.GrandparentThumb
	} else if m.Type == "track" && m.ParentThumb != "" {
		t = m.ParentThumb
	}
	if !strings.HasPrefix(t, "/library/") {
		return nil, nil
	}
	x, _, err := p.do(ctx, req{path: t})
	return x, err
}
