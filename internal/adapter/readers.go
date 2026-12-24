package adapter

import (
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

// Programs for people who read and listen: Audiobookshelf, Kavita and Komga. They are media servers like any other;
// a series of comics is kept together the way a show is, and every other book is a title of its own.

const onlyMe = "only for the person whose key this is; it does not say what others have read, so for them that stays unknown"

func init() {
	reg(Kind{ID: "audiobookshelf", Name: "Audiobookshelf", Family: "player", Shelf: "books", Fields: []string{"apiKey"}, URL: "http://localhost:13378", Hint: "Its address, and an API key an administrator made in Settings, API Keys. Its books are read; its podcasts are left alone.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+c.Secret["apiKey"]) }
		return &abs{x}
	}})
	reg(Kind{ID: "kavita", Name: "Kavita", Family: "player", Shelf: "books", Fields: []string{"apiKey"}, URL: "http://localhost:5000", Hint: "Its address, and the key an administrator finds in Kavita under Settings, Account, API Key or Auth Keys.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) { r.Header.Set("x-api-key", c.Secret["apiKey"]) }
		return &kavita{x}
	}})
	reg(Kind{ID: "komga", Name: "Komga", Family: "player", Shelf: "books", Fields: []string{"apiKey"}, URL: "http://localhost:25600", Hint: "Its address, and an API key an administrator made in My Account, API Keys.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) { r.Header.Set("X-API-Key", c.Secret["apiKey"]) }
		return &komga{x}
	}})
}

func milli(ms float64) *time.Time { return unix(int64(ms) / 1000) }

// under gives the sections that hold any of these paths, so that only those are read again.
func under(ss []model.Section, paths []string) (out []string) {
	for _, s := range ss {
		if slices.ContainsFunc(paths, func(p string) bool {
			return slices.ContainsFunc(s.Paths, func(r string) bool { return p == r || strings.HasPrefix(p, strings.TrimRight(r, "/")+"/") })
		}) {
			out = append(out, s.ID)
		}
	}
	return out
}

func only(is []model.Item, ids []string) (out []model.Item) {
	for _, i := range is {
		if slices.Contains(ids, i.ID) {
			out = append(out, i)
		}
	}
	return out
}

func firstYear(ss ...string) int {
	for _, s := range ss {
		if len(s) >= 4 {
			if y, err := strconv.Atoi(s[:4]); err == nil && y > 1000 && y < 3000 {
				return y
			}
		}
	}
	return 0
}

// ---- Audiobookshelf

type abs struct{ *client }

type absUser struct {
	ID            string `json:"id"`
	Username      string `json:"username"`
	MediaProgress []struct {
		LibraryItemID string  `json:"libraryItemId"`
		EpisodeID     *string `json:"episodeId"`
		Progress      float64 `json:"progress"`
		EbookProgress float64 `json:"ebookProgress"`
		IsFinished    bool    `json:"isFinished"`
		LastUpdate    float64 `json:"lastUpdate"`
	} `json:"mediaProgress" need:"yes"`
}

type absBook struct {
	ID        string  `json:"id" need:"yes"`
	LibraryID string  `json:"libraryId"`
	AddedAt   float64 `json:"addedAt"`
	IsMissing bool    `json:"isMissing"`
	Media     struct {
		Metadata struct {
			Title            string
			Authors          []struct{ Name string }
			Narrators        []string
			Series           []struct{ Name string }
			Genres           []string
			PublishedYear    string
			Description      string
			DescriptionPlain string
		}
		Duration   float64
		AudioFiles []struct{ Exclude bool }
	}
	LibraryFiles []struct {
		FileType string
		Metadata struct {
			Path string
			Size int64
		}
	} `json:"libraryFiles" need:"yes"`
}

func (a *abs) Probe(ctx context.Context) (Probe, error) {
	var s struct{ App, ServerVersion string }
	if err := a.get(ctx, "/status", nil, &s); err != nil {
		return Probe{}, err
	}
	if s.App != "audiobookshelf" {
		return Probe{}, errors.New("this does not look like Audiobookshelf")
	}
	p := Probe{Product: "Audiobookshelf", Version: s.ServerVersion, Can: map[string]string{"read": "yes", "listening history": "yes", "live streams": "yes", "refresh part of the library": "yes"}}
	us, err := a.users(ctx)
	if isCode(err, 403) {
		return p, errors.New("the key has to belong to an administrator, or it cannot say what everybody has listened to")
	} else if err != nil {
		return p, err
	}
	if len(us) == 0 {
		return p, errors.New("it names nobody who listens")
	}
	ss, pods, err := a.sections(ctx)
	for _, x := range ss {
		p.Sample = append(p.Sample, x.Paths...)
	}
	if pods > 0 {
		p.Notes = append(p.Notes, "Its podcasts are left alone.")
	}
	return p, err
}

func (a *abs) sections(ctx context.Context) (out []model.Section, pods int, err error) {
	var r struct {
		Libraries []struct {
			ID, Name, MediaType string
			Folders             []struct{ FullPath string }
		} `need:"yes"`
	}
	err = a.get(ctx, "/api/libraries", nil, &r)
	for _, l := range r.Libraries {
		if l.MediaType != "book" {
			pods++
			continue
		}
		s := model.Section{ID: l.ID, Name: l.Name}
		for _, f := range l.Folders {
			s.Paths = append(s.Paths, f.FullPath)
		}
		out = append(out, s)
	}
	return
}

func (a *abs) users(ctx context.Context) ([]absUser, error) {
	var r struct {
		Users []struct{ ID string } `need:"yes"`
	}
	if err := a.get(ctx, "/api/users", nil, &r); err != nil {
		return nil, err
	}
	out := make([]absUser, len(r.Users))
	return out, each(ctx, len(out), 4, func(i int) error {
		return a.get(ctx, "/api/users/"+url.PathEscape(r.Users[i].ID), nil, &out[i])
	})
}

func (a *abs) books(ctx context.Context, ids []string, us []absUser) ([]model.Item, error) {
	at := map[string]map[string]model.Watch{}
	for _, u := range us {
		for _, p := range u.MediaProgress {
			if p.EpisodeID != nil && *p.EpisodeID != "" {
				continue
			}
			if at[p.LibraryItemID] == nil {
				at[p.LibraryItemID] = map[string]model.Watch{}
			}
			pct := 100 * max(p.Progress, p.EbookProgress)
			if p.IsFinished {
				pct = 100
			}
			at[p.LibraryItemID][u.ID] = model.Watch{Played: model.P(p.IsFinished), Percent: &pct, Last: milli(p.LastUpdate)}
		}
	}
	var out []model.Item
	for len(ids) > 0 {
		n := min(50, len(ids))
		var r struct {
			LibraryItems []absBook `need:"yes"`
		}
		if err := a.send(ctx, "POST", "/api/items/batch/get", nil, map[string]any{"libraryItemIds": ids[:n]}, &r); err != nil {
			return nil, err
		}
		if len(r.LibraryItems) != n {
			return nil, errors.New("the library changed while it was being read")
		}
		ids = ids[n:]
		for _, b := range r.LibraryItems {
			if b.IsMissing {
				continue
			}
			m := b.Media.Metadata
			about := m.DescriptionPlain
			if about == "" {
				about = m.Description
			}
			it := model.Item{Conn: a.c.ID, ID: b.ID, Kind: model.Book, Name: m.Title, Year: firstYear(m.PublishedYear), Runtime: b.Media.Duration, AddedAt: milli(b.AddedAt), Section: b.LibraryID, Watch: map[string]model.Watch{}, Gist: model.Gist(plain(about))}
			if len(b.Media.AudioFiles) > 0 {
				it.Form = model.Audiobook
			}
			it.Ties = model.Tie(nil, "genre", subjects(m.Genres...)...)
			for _, x := range m.Authors {
				it.Ties = model.Tie(it.Ties, "by", x.Name)
			}
			it.Ties = model.Tie(it.Ties, "with", m.Narrators...)
			for _, x := range m.Series {
				it.Ties = model.Tie(it.Ties, "set", x.Name)
			}
			it.Motifs = motif.Of(m.Title, it.Gist, m.Genres...)
			for _, f := range b.LibraryFiles {
				if f.FileType == "audio" || f.FileType == "ebook" {
					it.Paths, it.Sizes = append(it.Paths, f.Metadata.Path), append(it.Sizes, f.Metadata.Size)
				}
			}
			for _, u := range us { // somebody it has nothing about has not begun
				w, ok := at[b.ID][u.ID]
				if !ok {
					w = model.Watch{Played: model.P(false), Percent: model.P(0.0)}
				}
				it.Watch[u.ID] = w
			}
			out = append(out, it)
		}
	}
	return out, nil
}

func (a *abs) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	ss, _, err := a.sections(ctx)
	if err != nil {
		return nil, err
	}
	us, err := a.users(ctx)
	if err != nil {
		return nil, err
	}
	s := &model.Snapshot{Machine: "own ids|" + a.c.ID, Sections: ss} // its people have ids no other server uses
	for _, u := range us {
		s.Users = append(s.Users, model.User{Conn: a.c.ID, ID: u.ID, Name: u.Username})
	}
	var ids []string
	for _, x := range ss {
		var r struct {
			Results []struct{ ID string } `need:"yes"`
			Total   int
		}
		if err := a.get(ctx, "/api/libraries/"+url.PathEscape(x.ID)+"/items", url.Values{"limit": {"0"}, "minified": {"1"}}, &r); err != nil {
			return nil, err
		}
		if len(r.Results) != r.Total {
			return nil, errors.New("the library list ended before it should have")
		}
		for _, b := range r.Results {
			ids = append(ids, b.ID)
		}
	}
	if s.Items, err = a.books(ctx, ids, us); err != nil {
		return nil, err
	}
	s.Past, err = a.past(ctx)
	return s, err
}

func (a *abs) past(ctx context.Context) (out []model.Play, err error) {
	for page := 0; page < 40; page++ {
		var r struct {
			NumPages int
			Sessions []struct {
				ID, UserID, LibraryItemID, MediaType, DisplayTitle string
				TimeListening, StartedAt, UpdatedAt                float64
				CurrentTime, Duration                              float64
				User                                               struct{ Username string }
			} `need:"yes"`
		}
		if err := a.get(ctx, "/api/sessions", url.Values{"itemsPerPage": {"100"}, "page": {strconv.Itoa(page)}, "sort": {"updatedAt"}, "desc": {"1"}}, &r); err != nil {
			return nil, err
		}
		for _, x := range r.Sessions {
			at := milli(x.UpdatedAt)
			if x.MediaType != "book" || at == nil {
				continue
			}
			p := model.Play{Conn: a.c.ID, ID: x.ID, ItemID: x.LibraryItemID, User: x.UserID, Name: x.User.Username, At: *at, Start: milli(x.StartedAt), Title: x.DisplayTitle, Kind: model.Book, Secs: x.TimeListening}
			if x.Duration > 0 {
				p.Percent = model.P(100 * x.CurrentTime / x.Duration)
			}
			out = append(out, p)
		}
		if page+1 >= r.NumPages {
			break
		}
	}
	return out, nil
}

func (a *abs) Streams(ctx context.Context) ([]model.Stream, error) {
	var r struct {
		OpenSessions []struct {
			UserID, LibraryItemID string
			CurrentTime, Duration float64
		} `need:"yes"`
	}
	if err := a.get(ctx, "/api/users/online", nil, &r); err != nil {
		return nil, err
	}
	var out []model.Stream
	for _, x := range r.OpenSessions {
		s := model.Stream{Conn: a.c.ID, ItemID: x.LibraryItemID, UserID: x.UserID}
		if x.Duration > 0 {
			s.Percent = 100 * x.CurrentTime / x.Duration
		}
		out = append(out, s)
	}
	return out, nil
}

func (a *abs) Refresh(ctx context.Context, paths []string) error {
	ss, _, err := a.sections(ctx)
	for _, id := range under(ss, paths) {
		if err == nil {
			err = a.send(ctx, "POST", "/api/libraries/"+url.PathEscape(id)+"/scan", nil, map[string]any{}, nil)
		}
	}
	return err
}

func (a *abs) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	us, err := a.users(ctx)
	if err != nil {
		return nil, err
	}
	return a.books(ctx, ids, us)
}

func (a *abs) Art(ctx context.Context, id string) ([]byte, error) {
	b, _, err := a.do(ctx, req{path: "/api/items/" + url.PathEscape(id) + "/cover", query: url.Values{"width": {"600"}, "format": {"jpeg"}}})
	return b, err
}

// ---- Komga

type komga struct{ *client }

type komgaBook struct {
	ID, SeriesID, SeriesTitle, LibraryID, Name, URL, Created string
	SizeBytes                                                int64
	Deleted, Oneshot                                         bool
	Media                                                    struct {
		MediaProfile, Status string
		PagesCount           int
	}
	Metadata struct {
		Title, Number, Summary, ReleaseDate string
		Authors                             []struct{ Name, Role string }
		Tags                                []string
	}
	ReadProgress *struct {
		Page         int
		Completed    bool
		ReadDate     string
		LastModified string
	}
}

type komgaUser struct{ ID, Email string }

func (k *komga) me(ctx context.Context) (me komgaUser, all []komgaUser, err error) {
	if err = k.get(ctx, "/api/v2/users/me", nil, &me); err != nil {
		return
	}
	if me.ID == "" {
		return me, nil, errors.New("this does not look like Komga")
	}
	err = k.get(ctx, "/api/v2/users", nil, &all)
	return
}

func (k *komga) Probe(ctx context.Context) (Probe, error) {
	_, _, err := k.me(ctx)
	if isCode(err, 403) {
		return Probe{}, errors.New("the key has to belong to an administrator, or it cannot say who else reads here")
	} else if err != nil {
		return Probe{}, err
	}
	var v struct{ Build struct{ Version string } }
	k.get(ctx, "/actuator/info", nil, &v)
	p := Probe{Product: "Komga", Version: v.Build.Version, Can: map[string]string{"read": "yes", "reading history": onlyMe, "refresh part of the library": "yes"}}
	ss, err := k.sections(ctx)
	for _, x := range ss {
		p.Sample = append(p.Sample, x.Paths...)
	}
	return p, err
}

func (k *komga) sections(ctx context.Context) (out []model.Section, err error) {
	var ls []struct{ ID, Name, Root string }
	err = k.get(ctx, "/api/v1/libraries", nil, &ls)
	for _, l := range ls {
		out = append(out, model.Section{ID: l.ID, Name: l.Name, Paths: []string{l.Root}})
	}
	return
}

func (k *komga) page(ctx context.Context, q url.Values, f any) (bs []komgaBook, total int, err error) {
	var r struct {
		Content       []komgaBook `need:"yes"`
		TotalElements int
	}
	err = k.send(ctx, "POST", "/api/v1/books/list", q, f, &r)
	return r.Content, r.TotalElements, err
}

func (k *komga) item(b komgaBook, me komgaUser, about map[string]told) model.Item {
	m := b.Metadata
	it := model.Item{Conn: k.c.ID, ID: b.ID, Kind: model.Book, Name: m.Title, Year: firstYear(m.ReleaseDate), AddedAt: iso(b.Created), Section: b.LibraryID, Paths: []string{b.URL}, Sizes: []int64{b.SizeBytes}, Gist: model.Gist(plain(m.Summary))}
	if it.Name == "" {
		it.Name = b.Name
	}
	it.Ties = model.Tie(nil, "genre", subjects(m.Tags...)...)
	for _, a := range m.Authors {
		if r := strings.ToLower(a.Role); r == "writer" || r == "author" || r == "penciller" {
			it.Ties = model.Tie(it.Ties, "by", a.Name)
		}
	}
	it.Motifs = motif.Of(it.Name, it.Gist, m.Tags...)
	if b.Media.MediaProfile == "DIVINA" {
		it.Form = model.Comic
		if !b.Oneshot {
			it.Show, it.ShowID, it.UnitKey, it.Group = b.SeriesTitle, "s:"+b.SeriesID, m.Number, "Issues"
			of := about[b.SeriesID]
			if of.gist != "" {
				it.Gist = of.gist
			}
			it.Motifs, it.Ties = model.Uniq(append(it.Motifs, of.motifs...)), model.Uniq(append(it.Ties, of.ties...))
		}
	} else if about[b.SeriesID].books > 1 { // Komga calls every folder a series, also one with a single book in it
		it.Ties = model.Tie(it.Ties, "set", b.SeriesTitle)
	}
	w := model.Watch{Played: model.P(false), Percent: model.P(0.0)}
	if p := b.ReadProgress; p != nil {
		w.Played, w.Last = &p.Completed, iso(p.ReadDate)
		if n := b.Media.PagesCount; p.Completed {
			w.Percent = model.P(100.0)
		} else if n > 0 {
			w.Percent = model.P(100 * float64(p.Page) / float64(n))
		} else {
			w.Percent = nil
		}
	}
	it.Watch = map[string]model.Watch{me.ID: w}
	return it
}

func (k *komga) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	me, all, err := k.me(ctx)
	if err != nil {
		return nil, err
	}
	s := &model.Snapshot{Machine: "own ids|" + k.c.ID} // the same goes for this one
	for _, u := range all {
		name, _, _ := strings.Cut(u.Email, "@")
		s.Users = append(s.Users, model.User{Conn: k.c.ID, ID: u.ID, Name: name})
	}
	if s.Sections, err = k.sections(ctx); err != nil {
		return nil, err
	}
	about, seen := map[string]told{}, 0
	for page := 0; ; page++ {
		var r struct {
			Content []struct {
				ID         string
				Name       string
				BooksCount int
				Metadata   struct {
					Title, Summary string
					Genres         []string
				}
				BooksMetadata struct {
					Summary string
					Authors []struct{ Name, Role string }
				}
			} `need:"yes"`
			TotalElements int
		}
		if err := k.send(ctx, "POST", "/api/v1/series/list", url.Values{"size": {"500"}, "page": {strconv.Itoa(page)}, "sort": {"createdDate,asc"}}, map[string]any{}, &r); err != nil {
			return nil, err
		}
		for _, x := range r.Content {
			sum := x.Metadata.Summary
			if sum == "" {
				sum = x.BooksMetadata.Summary
			}
			t := told{books: x.BooksCount, motifs: motif.Of(x.Metadata.Title, sum, x.Metadata.Genres...), ties: model.Tie(nil, "genre", subjects(x.Metadata.Genres...)...), gist: model.Gist(plain(sum))}
			for _, a := range x.BooksMetadata.Authors {
				if a.Role == "writer" {
					t.ties = model.Tie(t.ties, "by", a.Name)
				}
			}
			about[x.ID] = t
		}
		if seen += len(r.Content); seen >= r.TotalElements {
			break
		}
		if len(r.Content) == 0 {
			return nil, errors.New("the library list ended before it should have")
		}
	}
	for page, seen := 0, 0; ; page++ {
		bs, total, err := k.page(ctx, url.Values{"size": {"500"}, "page": {strconv.Itoa(page)}, "sort": {"createdDate,asc"}}, map[string]any{})
		if err != nil {
			return nil, err
		}
		for _, b := range bs {
			if !b.Deleted {
				s.Items = append(s.Items, k.item(b, me, about))
			}
		}
		if seen += len(bs); seen >= total {
			return s, nil
		}
		if len(bs) == 0 {
			return nil, errors.New("the library list ended before it should have")
		}
	}
}

// justNow is how long after a page was turned somebody is still taken to be reading, for programs that do not say.
const justNow = 20 * time.Minute

func (k *komga) Streams(ctx context.Context) ([]model.Stream, error) {
	var me komgaUser
	if err := k.get(ctx, "/api/v2/users/me", nil, &me); err != nil {
		return nil, err
	}
	bs, _, err := k.page(ctx, url.Values{"size": {"20"}, "sort": {"readProgress.lastModified,desc"}}, map[string]any{"condition": map[string]any{"readStatus": map[string]string{"operator": "is", "value": "IN_PROGRESS"}}})
	var out []model.Stream
	for _, b := range bs {
		if p := b.ReadProgress; p != nil {
			if t := iso(p.LastModified); t != nil && time.Since(*t) < justNow {
				out = append(out, model.Stream{Conn: k.c.ID, ItemID: b.ID, Path: b.URL, UserID: me.ID, Percent: 100 * float64(p.Page) / float64(max(1, b.Media.PagesCount))})
			}
		}
	}
	return out, err
}

func (k *komga) Refresh(ctx context.Context, paths []string) error {
	ss, err := k.sections(ctx)
	for _, id := range under(ss, paths) {
		if err == nil {
			err = k.send(ctx, "POST", "/api/v1/libraries/"+url.PathEscape(id)+"/scan", nil, nil, nil)
		}
	}
	return err
}

func (k *komga) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	var me komgaUser
	if err := k.get(ctx, "/api/v2/users/me", nil, &me); err != nil {
		return nil, err
	}
	out := make([]model.Item, len(ids))
	return out, each(ctx, len(ids), 4, func(i int) error {
		var b komgaBook
		if err := k.get(ctx, "/api/v1/books/"+url.PathEscape(ids[i]), nil, &b); err != nil {
			return err
		}
		out[i] = k.item(b, me, nil)
		return nil
	})
}

func (k *komga) Art(ctx context.Context, id string) ([]byte, error) {
	p := "/api/v1/books/" + url.PathEscape(id) + "/thumbnail"
	if s, ok := strings.CutPrefix(id, "s:"); ok {
		p = "/api/v1/series/" + url.PathEscape(s) + "/thumbnail"
	}
	b, _, err := k.do(ctx, req{path: p})
	return b, err
}

// ---- Kavita

type kavita struct{ *client }

type kavitaChapter struct {
	ID                                  int
	Range, Number, Title, TitleName     string
	Pages, PagesRead                    int
	LastReadingProgressUtc, ReleaseDate string
	CreatedUtc, Summary                 string
	IsSpecial                           bool
	Writers                             []struct{ Name string }
	Genres                              []struct{ Title string }
	Files                               []struct {
		FilePath string
		Bytes    int64
	}
}

type kavitaSeries struct {
	ID, LibraryID  int
	Name           string
	Pages          int
	LatestReadDate string
}

func (k *kavita) me(ctx context.Context) (id, name string, err error) {
	var u struct {
		ID       int
		Username string
	}
	if err = k.get(ctx, "/api/Account", nil, &u); err == nil && u.ID == 0 {
		err = errors.New("this does not look like Kavita")
	}
	return strconv.Itoa(u.ID), u.Username, err
}

func (k *kavita) Probe(ctx context.Context) (Probe, error) {
	if _, _, err := k.me(ctx); err != nil {
		return Probe{}, err
	}
	var v struct{ KavitaVersion string }
	if err := k.get(ctx, "/api/Server/server-info-slim", nil, &v); isCode(err, 403) {
		return Probe{}, errors.New("the key has to belong to an administrator, or it cannot say who else reads here")
	} else if err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "Kavita", Version: v.KavitaVersion, Can: map[string]string{"read": "yes", "reading history": onlyMe, "refresh part of the library": "yes"}}
	ss, _, err := k.sections(ctx)
	for _, x := range ss {
		p.Sample = append(p.Sample, x.Paths...)
	}
	return p, err
}

func (k *kavita) sections(ctx context.Context) (out []model.Section, comics map[int]bool, err error) {
	var ls []struct {
		ID, Type int
		Name     string
		Folders  []string
	}
	err, comics = k.get(ctx, "/api/Library/libraries", nil, &ls), map[int]bool{}
	for _, l := range ls {
		out = append(out, model.Section{ID: strconv.Itoa(l.ID), Name: l.Name, Paths: l.Folders})
		comics[l.ID] = l.Type != 2 && l.Type != 4 // 2 is books and 4 light novels; the rest is drawn
	}
	return
}

func (k *kavita) series(ctx context.Context, sort int, down bool, page, size int) (ss []kavitaSeries, err error) {
	err = k.send(ctx, "POST", "/api/Series/all-v2", url.Values{"PageNumber": {strconv.Itoa(page)}, "PageSize": {strconv.Itoa(size)}}, map[string]any{"statements": []any{}, "combination": 1, "limitTo": 0, "sortOptions": map[string]any{"isAscending": !down, "sortField": sort}}, &ss)
	return
}

func (k *kavita) books(ctx context.Context, s kavitaSeries, comic, lean bool, me string) ([]model.Item, error) {
	q := url.Values{"seriesId": {strconv.Itoa(s.ID)}}
	var d struct {
		Specials, Chapters, StorylineChapters []kavitaChapter
		Volumes                               []struct {
			Name     string
			Chapters []kavitaChapter
		} `need:"yes"`
	}
	if err := k.get(ctx, "/api/Series/series-detail", q, &d); err != nil {
		return nil, err
	}
	var m struct {
		Summary     string
		Genres      []struct{ Title string }
		Writers     []struct{ Name string }
		ReleaseYear int
	}
	if !lean {
		if err := k.get(ctx, "/api/Series/metadata", q, &m); err != nil {
			return nil, err
		}
	}
	var out []model.Item
	had := map[int]bool{}
	add := func(cs []kavitaChapter, vol string) {
		for _, c := range cs {
			if had[c.ID] || len(c.Files) == 0 {
				continue
			}
			had[c.ID] = true
			it := model.Item{Conn: k.c.ID, ID: fmt.Sprintf("%d/%d", s.ID, c.ID), Kind: model.Book, Year: firstYear(c.ReleaseDate), AddedAt: iso(c.CreatedUtc), Section: strconv.Itoa(s.LibraryID)}
			if it.Year < 1500 {
				it.Year = m.ReleaseYear
			}
			for _, f := range c.Files {
				it.Paths, it.Sizes = append(it.Paths, f.FilePath), append(it.Sizes, f.Bytes)
			}
			var gs, by []string
			for _, g := range append(m.Genres, c.Genres...) {
				gs = append(gs, g.Title)
			}
			for _, w := range append(m.Writers, c.Writers...) {
				by = append(by, w.Name)
			}
			sum := m.Summary
			if comic {
				it.Form, it.Show, it.ShowID, it.Group = model.Comic, s.Name, "s:"+strconv.Itoa(s.ID), "Issues"
				if vol != "" {
					it.Group = "Volume " + vol
				}
				if it.UnitKey = c.Range; c.IsSpecial || it.UnitKey == "" || strings.HasPrefix(it.UnitKey, "-") {
					it.UnitKey = "" // it goes by its name
				}
				if it.Name = c.TitleName; it.Name == "" {
					it.Name = strings.TrimSuffix(path.Base(c.Files[0].FilePath), path.Ext(c.Files[0].FilePath))
				}
			} else {
				if it.Name = c.TitleName; it.Name == "" || strings.EqualFold(it.Name, s.Name) {
					it.Name = s.Name
				} else {
					it.Ties = model.Tie(it.Ties, "set", s.Name)
				}
				if c.Summary != "" {
					sum = c.Summary
				}
			}
			it.Ties = model.Uniq(model.Tie(model.Tie(it.Ties, "genre", subjects(gs...)...), "by", by...))
			it.Gist = model.Gist(plain(sum))
			it.Motifs = motif.Of(it.Name, it.Gist, gs...)
			w := model.Watch{Played: model.P(c.Pages > 0 && c.PagesRead >= c.Pages), Percent: model.P(0.0), Last: iso(c.LastReadingProgressUtc)}
			if c.Pages > 0 {
				w.Percent = model.P(min(100, 100*float64(c.PagesRead)/float64(c.Pages)))
			}
			it.Watch = map[string]model.Watch{me: w}
			out = append(out, it)
		}
	}
	for _, v := range d.Volumes {
		name := v.Name
		if strings.HasPrefix(name, "-") || len(d.Volumes) == 1 && len(v.Chapters) == 1 {
			name = ""
		}
		add(v.Chapters, name)
	}
	add(d.Chapters, "")
	add(d.StorylineChapters, "")
	add(d.Specials, "")
	return out, nil
}

func (k *kavita) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	me, _, err := k.me(ctx)
	if err != nil {
		return nil, err
	}
	var v struct{ InstallID string }
	if err := k.get(ctx, "/api/Server/server-info-slim", nil, &v); err != nil {
		return nil, err
	}
	s := &model.Snapshot{}
	if v.InstallID != "" {
		s.Machine = "kavita|" + v.InstallID
	}
	var us []struct {
		ID       int
		Username string
	}
	if err := k.get(ctx, "/api/Users", nil, &us); err != nil {
		return nil, err
	}
	for _, u := range us {
		s.Users = append(s.Users, model.User{Conn: k.c.ID, ID: strconv.Itoa(u.ID), Name: u.Username})
	}
	ss, comics, err := k.sections(ctx)
	if err != nil {
		return nil, err
	}
	s.Sections = ss
	var all []kavitaSeries
	had := map[int]bool{}
	for page := 1; ; page++ {
		xs, err := k.series(ctx, 2, false, page, 200) // by when it was added, which does not shift while it is read
		if err != nil {
			return nil, err
		}
		n := 0
		for _, x := range xs {
			if !had[x.ID] {
				had[x.ID] = true
				all, n = append(all, x), n+1
			}
		}
		if len(xs) < 200 || n == 0 {
			break
		}
	}
	got := make([][]model.Item, len(all))
	var mu sync.Mutex
	err = each(ctx, len(all), 6, func(i int) error {
		is, err := k.books(ctx, all[i], comics[all[i].LibraryID], false, me)
		mu.Lock()
		got[i] = is
		mu.Unlock()
		return err
	})
	if err != nil {
		return nil, err
	}
	s.Items = slices.Concat(got...)
	return s, nil
}

func (k *kavita) Streams(ctx context.Context) ([]model.Stream, error) {
	me, _, err := k.me(ctx)
	if err != nil {
		return nil, err
	}
	xs, err := k.series(ctx, 7, true, 1, 20) // the last read first
	if err != nil {
		return nil, err
	}
	var out []model.Stream
	for _, x := range xs {
		if t := iso(x.LatestReadDate); t == nil || time.Since(*t) > 26*time.Hour { // that date is in the server's own time zone
			continue
		}
		is, err := k.books(ctx, x, false, true, me)
		if err != nil {
			return nil, err
		}
		for _, i := range is {
			if w := i.Watch[me]; w.Last != nil && time.Since(*w.Last) < justNow && !*w.Played {
				out = append(out, model.Stream{Conn: k.c.ID, ItemID: i.ID, Path: i.Paths[0], UserID: me, Percent: *w.Percent})
			}
		}
	}
	return out, nil
}

func (k *kavita) Refresh(ctx context.Context, paths []string) error {
	ss, _, err := k.sections(ctx)
	for _, id := range under(ss, paths) {
		if err == nil {
			err = k.send(ctx, "POST", "/api/Library/scan", url.Values{"libraryId": {id}}, map[string]any{}, nil)
		}
	}
	return err
}

func (k *kavita) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	me, _, err := k.me(ctx)
	if err != nil {
		return nil, err
	}
	of := map[string][]string{}
	for _, id := range ids {
		s, _, _ := strings.Cut(id, "/")
		of[s] = append(of[s], id)
	}
	var out []model.Item
	for s, want := range of {
		n, _ := strconv.Atoi(s)
		is, err := k.books(ctx, kavitaSeries{ID: n}, false, true, me)
		if err != nil {
			return nil, err
		}
		out = append(out, only(is, want)...)
	}
	return out, nil
}

func (k *kavita) Art(ctx context.Context, id string) ([]byte, error) {
	r := req{path: "/api/Image/chapter-cover"}
	if s, ok := strings.CutPrefix(id, "s:"); ok {
		r.path, r.query = "/api/Image/series-cover", url.Values{"seriesId": {s}}
	} else {
		_, c, _ := strings.Cut(id, "/")
		r.query = url.Values{"chapterId": {c}}
	}
	r.query.Set("apiKey", k.c.Secret["apiKey"])
	b, _, err := k.do(ctx, r)
	return b, err
}

var tags = regexp.MustCompile(`<[^>]*>`)

// plain takes the web page out of a description, which these programs keep in as it came.
func plain(s string) string {
	if !strings.ContainsAny(s, "<&") {
		return s
	}
	return strings.Join(strings.Fields(html.UnescapeString(tags.ReplaceAllString(s, " "))), " ")
}
