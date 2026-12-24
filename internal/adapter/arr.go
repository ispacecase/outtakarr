package adapter

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

// The managers share one ancestry. What differs is written down here, per program.
type flavor struct {
	product  string // what system/status must say
	api      string
	kind     string
	title    string // resource: movie, series, artist, author
	idParam  string // movieId, seriesId...
	file     string // moviefile, episodefile...
	unit     string // episode, track; empty when a title is one thing
	group    string // album, book
	exclude  string
	foreign  []string // id fields to keep: our name, their field
	rescan   string
	rescanID string
	search   string
	private  bool
}

var flavors = map[string]flavor{
	"radarr":    {"Radarr", "/api/v3", model.Movie, "movie", "movieId", "moviefile", "", "", "exclusions", []string{"tmdb", "tmdbId", "imdb", "imdbId"}, "RescanMovie", "movieId", "MoviesSearch", false},
	"sonarr":    {"Sonarr", "/api/v3", model.Show, "series", "seriesId", "episodefile", "episode", "", "importlistexclusion", []string{"tvdb", "tvdbId", "imdb", "imdbId", "tmdb", "tmdbId"}, "RescanSeries", "seriesId", "EpisodeSearch", false},
	"lidarr":    {"Lidarr", "/api/v1", model.Music, "artist", "artistId", "trackfile", "track", "album", "importlistexclusion", []string{"mbid", "foreignArtistId"}, "RescanFolders", "", "AlbumSearch", false},
	"readarr":   {"Readarr", "/api/v1", model.Book, "author", "authorId", "bookfile", "", "book", "importlistexclusion", []string{"goodreads", "foreignAuthorId"}, "RescanFolders", "", "BookSearch", false},
	"whisparr":  {"Whisparr", "/api/v3", model.Show, "series", "seriesId", "episodefile", "episode", "", "importlistexclusion", []string{"tpdb", "tvdbId"}, "RescanSeries", "seriesId", "EpisodeSearch", true},
	"whisparr3": {"Whisparr", "/api/v3", model.Movie, "movie", "movieId", "moviefile", "", "", "exclusions", []string{"tmdb", "tmdbId", "stash", "foreignId"}, "RescanMovie", "movieId", "MoviesSearch", true},
}

func init() {
	for _, k := range [][3]string{{"radarr", "Radarr", "7878"}, {"sonarr", "Sonarr", "8989"}, {"lidarr", "Lidarr", "8686"}, {"readarr", "Readarr", "8787"}, {"whisparr", "Whisparr (series version)", "6969"}, {"whisparr3", "Whisparr (movie version)", "6969"}} {
		f := flavors[k[0]]
		reg(Kind{ID: k[0], Name: k[1], Family: "manager", BlocksOnlyRemoved: k[0] == "readarr", Fields: []string{"apiKey"}, URL: "http://localhost:" + k[2], Hint: "Its address, and the API key from Settings, General.", New: func(c Conn) Adapter {
			x := newClient(c)
			x.auth = func(r *http.Request) { r.Header.Set("X-Api-Key", c.Secret["apiKey"]) }
			return &arr{client: x, f: f}
		}})
	}
}

type arr struct {
	*client
	f flavor
}

func (a *arr) p(format string, v ...any) string { return a.f.api + "/" + fmt.Sprintf(format, v...) }

func (a *arr) Probe(ctx context.Context) (Probe, error) {
	var s struct{ AppName, InstanceName, Version string }
	if err := a.get(ctx, a.p("system/status"), nil, &s); err != nil {
		return Probe{}, err
	}
	if s.AppName == "" {
		s.AppName = s.InstanceName
	}
	if !strings.EqualFold(s.AppName, a.f.product) {
		return Probe{}, fmt.Errorf("this is %s, not %s", s.AppName, a.f.product)
	}
	if a.f.product == "Whisparr" { // two programs share the name
		if v3 := strings.HasPrefix(s.Version, "3."); v3 != (a.f.title == "movie") {
			return Probe{}, fmt.Errorf("this is Whisparr %s, which is the %s version; choose that kind instead", s.Version, map[bool]string{true: "movie", false: "series"}[v3])
		}
	}
	p := Probe{Product: s.AppName, Version: s.Version, Can: map[string]string{"read": "yes", "stop monitoring": "yes", "remove title": "yes", "keep from being added again": "yes", "swap for a smaller version": "yes"}}
	var roots []struct{ Path string }
	if err := a.get(ctx, a.p("rootfolder"), nil, &roots); err != nil {
		return p, err
	}
	for _, r := range roots {
		p.Sample = append(p.Sample, r.Path)
	}
	return p, nil
}

type num string // ids arrive as numbers or text

func (n *num) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "null" || s == "0" {
		s = ""
	}
	*n = num(s)
	return nil
}

type arrFile struct {
	ID, MovieID, SeriesID num
	AlbumID, BookID       num
	Path                  string
	Size                  int64
	DateAdded, Edition    string
	Quality               struct {
		Quality struct {
			Name       string
			Resolution int
		}
	}
	Languages []struct{ Name string }
	MediaInfo *struct {
		AudioLanguages, Subtitles, RunTime, Resolution string
	}
}

func (f *arrFile) model() model.MFile {
	m := model.MFile{ID: string(f.ID), Path: f.Path, Size: f.Size, Quality: f.Quality.Quality.Name, Resolution: f.Quality.Quality.Resolution, Edition: f.Edition, AddedAt: iso(f.DateAdded)}
	if i := f.MediaInfo; i != nil {
		m.Audio, m.Subs = langs(i.AudioLanguages), langs(i.Subtitles)
		secs := 0.0
		for _, x := range strings.Split(i.RunTime, ":") {
			v, err := strconv.ParseFloat(x, 64)
			if err != nil {
				secs = 0
				break
			}
			secs = secs*60 + v
		}
		m.Runtime = secs
		if _, h, ok := strings.Cut(i.Resolution, "x"); ok && m.Resolution == 0 {
			m.Resolution, _ = strconv.Atoi(h)
		}
	}
	return m
}

func (a *arr) title(raw json.RawMessage) (model.Title, *arrFile, error) {
	var t struct {
		ID                                      num
		Title, ArtistName, AuthorName, Overview string
		Genres                                  []string
		Year                                    int
		Monitored                               *bool
		Path                                    string
		QualityProfileID                        int
		MovieFile                               *arrFile
		Collection                              struct{ Title string }
	}
	var m map[string]json.RawMessage
	if err := decode(raw, &t); err != nil {
		return model.Title{}, nil, err
	}
	decode(raw, &m)
	if t.ID == "" {
		return model.Title{}, nil, errors.New("a title came back without its id")
	}
	out := model.Title{Conn: a.c.ID, ID: string(t.ID), Kind: a.f.kind, Name: t.Title + t.ArtistName + t.AuthorName, Year: t.Year, Monitored: t.Monitored, Folder: t.Path, ProfileID: t.QualityProfileID, IDs: map[string]string{}, Private: a.f.private}
	if !a.f.private {
		out.Motifs = motif.Of(out.Name, t.Overview, t.Genres...)
		out.Gist = model.Gist(t.Overview)
		out.Ties = model.Tie(model.Tie(nil, "genre", t.Genres...), "set", t.Collection.Title)
		if a.f.kind == model.Music || a.f.kind == model.Book {
			out.Ties = model.Tie(out.Ties, "by", t.ArtistName, t.AuthorName)
		}
	}
	for i := 0; i < len(a.f.foreign); i += 2 {
		var n num
		if json.Unmarshal(m[a.f.foreign[i+1]], &n); n != "" {
			out.IDs[a.f.foreign[i]] = string(n)
		}
	}
	return out, t.MovieFile, nil
}

// fill adds units and files to a title.
func (a *arr) fill(ctx context.Context, t *model.Title) error {
	q := url.Values{a.f.idParam: {t.ID}}
	var files []arrFile
	if err := a.get(ctx, a.p("%s", a.f.file), q, &files); err != nil {
		return err
	}
	byFile := map[string][]string{}
	switch a.f.product {
	case "Sonarr", "Whisparr":
		if a.f.unit == "" {
			break
		}
		var es []struct {
			ID, EpisodeFileID           num
			SeasonNumber, EpisodeNumber int
			Title, ReleaseDate          string
			Monitored                   bool
		}
		if err := a.get(ctx, a.p("episode"), q, &es); err != nil {
			return err
		}
		for _, e := range es {
			key := fmt.Sprintf("S%02dE%02d", e.SeasonNumber, e.EpisodeNumber)
			if e.ReleaseDate != "" {
				key = e.ReleaseDate
			}
			t.Units = append(t.Units, model.Unit{ID: string(e.ID), Key: key, Name: e.Title, Group: fmt.Sprintf("Season %d", e.SeasonNumber), GroupID: strconv.Itoa(e.SeasonNumber), Monitored: model.P(e.Monitored)})
			byFile[string(e.EpisodeFileID)] = append(byFile[string(e.EpisodeFileID)], string(e.ID))
		}
	case "Lidarr":
		var as []struct {
			ID, ForeignAlbumID num
			Title, ReleaseDate string
			Monitored          bool
		}
		if err := a.get(ctx, a.p("album"), q, &as); err != nil {
			return err
		}
		alb := map[string]int{}
		for i, x := range as {
			alb[string(x.ID)] = i
		}
		var ts []struct {
			ID, AlbumID, TrackFileID num
			Title, TrackNumber       string
			MediumNumber             int
		}
		if err := a.get(ctx, a.p("track"), q, &ts); err != nil {
			return err
		}
		for _, x := range ts {
			i, ok := alb[string(x.AlbumID)]
			if !ok {
				return errors.New("a track belongs to an album that was not listed")
			}
			t.Units = append(t.Units, model.Unit{ID: string(x.ID), Key: fmt.Sprintf("%d-%s", max(x.MediumNumber, 1), pad(x.TrackNumber)), Name: x.Title, Group: as[i].Title, GroupID: string(x.AlbumID), Monitored: model.P(as[i].Monitored)})
			byFile[string(x.TrackFileID)] = append(byFile[string(x.TrackFileID)], string(x.ID))
		}
	case "Readarr":
		var bs []struct {
			ID        num
			Title     string
			Monitored bool
		}
		if err := a.get(ctx, a.p("book"), q, &bs); err != nil {
			return err
		}
		for _, b := range bs {
			t.Units = append(t.Units, model.Unit{ID: string(b.ID), Key: b.Title, Name: b.Title, Group: b.Title, GroupID: string(b.ID), Monitored: model.P(b.Monitored)})
		}
		for _, f := range files {
			byFile[string(f.ID)] = []string{string(f.BookID)}
		}
	}
	t.Files = nil
	for i := range files {
		m := files[i].model()
		m.Units = byFile[m.ID]
		t.Files = append(t.Files, m)
	}
	return nil
}

func pad(s string) string {
	if len(s) == 1 {
		return "0" + s
	}
	return s
}

func (a *arr) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	var raws []json.RawMessage
	if err := a.get(ctx, a.p("%s", a.f.title), nil, &raws); err != nil {
		return nil, err
	}
	s := &model.Snapshot{Titles: make([]model.Title, len(raws))}
	for i, r := range raws {
		t, f, err := a.title(r)
		if err != nil {
			return nil, err
		}
		if f != nil {
			t.Files = []model.MFile{f.model()}
		}
		s.Titles[i] = t
	}
	if a.f.kind != model.Movie {
		if err := each(ctx, len(s.Titles), 4, func(i int) error { return a.fill(ctx, &s.Titles[i]) }); err != nil {
			return nil, err
		}
	}
	var ps []struct {
		ID    int
		Name  string
		Items []prItem
	}
	if err := a.get(ctx, a.p("qualityprofile"), nil, &ps); err != nil {
		return nil, err
	}
	for _, p := range ps {
		s.Profiles = append(s.Profiles, model.Profile{ID: p.ID, Name: p.Name, Max: maxRes(p.Items)})
	}
	var ds []struct {
		Path                  string
		FreeSpace, TotalSpace int64
	}
	if err := a.get(ctx, a.p("diskspace"), nil, &ds); err == nil {
		for _, d := range ds {
			s.Spaces = append(s.Spaces, model.Space{Path: d.Path, Free: d.FreeSpace, Total: d.TotalSpace})
		}
	}
	if err := a.queue(ctx, s); err != nil {
		return nil, err
	}
	return s, a.history(ctx, s)
}

type prItem struct {
	Allowed bool
	Quality *struct{ Resolution int }
	Items   []prItem
}

func maxRes(is []prItem) int {
	m := 0
	for _, i := range is {
		if i.Allowed && i.Quality != nil {
			m = max(m, i.Quality.Resolution)
		}
		if i.Allowed {
			for _, j := range i.Items {
				if j.Quality != nil {
					m = max(m, j.Quality.Resolution)
				}
			}
		}
	}
	return m
}

func (a *arr) queue(ctx context.Context, s *model.Snapshot) error {
	for page := 1; ; page++ {
		var q struct {
			TotalRecords int `need:"yes"`
			Records      []struct {
				ID                                          num
				MovieID, SeriesID, ArtistID, AuthorID       num
				Title, DownloadID, OutputPath, Status       string
				TrackedDownloadState, TrackedDownloadStatus string
				ErrorMessage                                string
				Sizeleft                                    float64
				StatusMessages                              []struct {
					Title    string
					Messages []string
				}
			}
		}
		v := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {"250"}, "includeUnknown" + map[string]string{"movie": "Movie", "series": "Series", "artist": "Artist", "author": "Author"}[a.f.title] + "Items": {"true"}}
		if err := a.get(ctx, a.p("queue"), v, &q); err != nil {
			return err
		}
		for _, r := range q.Records {
			i := model.QueueItem{Conn: a.c.ID, ID: string(r.ID), TitleID: string(r.MovieID + r.SeriesID + r.ArtistID + r.AuthorID), DownloadID: downloadID(r.DownloadID), Name: r.Title, Path: r.OutputPath, State: "downloading", Left: int64(r.Sizeleft)}
			switch strings.ToLower(r.TrackedDownloadState) {
			case "importpending", "importing", "imported":
				i.State = "importing"
			case "importblocked", "importfailed", "failed", "failedpending":
				i.State = "blocked"
			}
			if i.State == "importing" && strings.EqualFold(r.TrackedDownloadStatus, "warning") {
				i.State = "blocked"
			}
			for _, m := range r.StatusMessages {
				i.Messages = append(i.Messages, m.Messages...)
			}
			if r.ErrorMessage != "" {
				i.Messages = append(i.Messages, r.ErrorMessage)
			}
			for n := range i.Messages {
				i.Messages[n] = Redact(i.Messages[n])
			}
			s.Queue = append(s.Queue, i)
		}
		if len(s.Queue) >= q.TotalRecords {
			return nil
		}
		if len(q.Records) == 0 {
			return errors.New("the queue ended before it should have")
		}
	}
}

// freeleech reads what the indexer said about a release. No flag at all means it said nothing, not that it counted.
func freeleech(flags string) *bool {
	var out *bool
	for _, f := range strings.Split(strings.ToLower(flags), ",") {
		switch strings.TrimPrefix(strings.TrimSpace(f), "g_") {
		case "freeleech":
			return model.P(true)
		case "halfleech", "freeleech75", "freeleech25": // some of it counted
			out = model.P(false)
		}
	}
	return out
}

func (a *arr) history(ctx context.Context, s *model.Snapshot) error {
	for page := 1; page <= 8; page++ {
		var h struct {
			TotalRecords int `need:"yes"`
			Records      []struct {
				ID                                                                num
				MovieID, SeriesID, ArtistID, AuthorID, EpisodeID, TrackID, BookID num
				SourceTitle, EventType, DownloadID, Date                          string
				Data                                                              map[string]any
			}
		}
		if err := a.get(ctx, a.p("history"), url.Values{"page": {strconv.Itoa(page)}, "pageSize": {"250"}, "sortKey": {"date"}, "sortDirection": {"descending"}}, &h); err != nil {
			return err
		}
		for _, r := range h.Records {
			e := model.Event{Conn: a.c.ID, ID: string(r.ID), TitleID: string(r.MovieID + r.SeriesID + r.ArtistID + r.AuthorID), UnitID: string(r.EpisodeID + r.TrackID + r.BookID), DownloadID: downloadID(r.DownloadID), Name: r.SourceTitle, Type: "other"}
			if t := iso(r.Date); t != nil {
				e.At = *t
			}
			str := func(k string) string { v, _ := r.Data[k].(string); return v }
			t := strings.ToLower(r.EventType)
			switch {
			case t == "grabbed":
				e.Type, e.Free = "grabbed", freeleech(str("indexerFlags"))
			case strings.Contains(t, "imported") && !strings.Contains(t, "incomplete"):
				e.Type, e.From, e.To = "imported", str("droppedPath"), str("importedPath")
			case strings.HasSuffix(t, "filedeleted"):
				e.Type, e.Reason = "deleted", str("reason")
			case strings.Contains(t, "failed"):
				e.Type = "failed"
			}
			s.Events = append(s.Events, e)
		}
		if len(s.Events) >= h.TotalRecords {
			return nil
		}
		if len(h.Records) == 0 {
			return errors.New("the history ended before it should have")
		}
	}
	return nil
}

func (a *arr) Title(ctx context.Context, id string) (*model.Title, error) {
	b, err := a.Raw(ctx, id)
	if isCode(err, 404) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	t, _, err := a.title(b)
	if err != nil {
		return nil, err
	}
	if t.ID != id {
		return nil, errors.New("it answered about a different title")
	}
	return &t, a.fill(ctx, &t)
}

func (a *arr) Raw(ctx context.Context, id string) ([]byte, error) {
	if _, err := strconv.Atoi(id); err != nil {
		return nil, errors.New("exactly one title must be named")
	}
	b, _, err := a.do(ctx, req{path: a.p("%s/%s", a.f.title, id)})
	return b, err
}

// edit reads the full record, changes one part and writes it back, so nothing else is lost.
func (a *arr) edit(ctx context.Context, id string, f func(m map[string]any)) error {
	b, err := a.Raw(ctx, id)
	if err != nil {
		return err
	}
	var m map[string]any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		return errors.New("the answer could not be understood")
	}
	f(m)
	return a.send(ctx, "PUT", a.p("%s/%s", a.f.title, id), nil, m, nil)
}

func ints(ss []string) []int {
	out := []int{}
	for _, s := range ss {
		if n, err := strconv.Atoi(s); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func (a *arr) SetMonitored(ctx context.Context, t model.Title, units []string, on bool) error {
	if len(units) == 0 {
		return a.edit(ctx, t.ID, func(m map[string]any) { m["monitored"] = on })
	}
	pick, groups, left := map[string]bool{}, []string{}, map[string]int{}
	for _, u := range units {
		pick[u] = true
	}
	for _, u := range t.Units {
		if pick[u.ID] {
			groups = append(groups, u.GroupID)
		} else {
			left[u.GroupID]++
		}
	}
	groups = model.Uniq(groups)
	switch a.f.product {
	case "Lidarr", "Readarr": // these watch whole albums and books, not tracks
		for _, g := range groups {
			if left[g] > 0 {
				return fmt.Errorf("%s watches whole %ss, so part of one cannot be changed", a.f.product, a.f.group)
			}
		}
		return a.send(ctx, "PUT", a.p("%s/monitor", a.f.group), nil, map[string]any{a.f.group + "Ids": ints(groups), "monitored": on}, nil)
	}
	if err := a.send(ctx, "PUT", a.p("episode/monitor"), nil, map[string]any{"episodeIds": ints(units), "monitored": on}, nil); err != nil {
		return err
	}
	whole := map[string]bool{}
	for _, g := range groups {
		whole[g] = left[g] == 0
	}
	return a.edit(ctx, t.ID, func(m map[string]any) {
		ss, _ := m["seasons"].([]any)
		for _, s := range ss {
			if x, ok := s.(map[string]any); ok && whole[fmt.Sprint(x["seasonNumber"])] {
				x["monitored"] = on
			}
		}
	})
}

func (a *arr) exclusion(t model.Title) (string, any, map[string]any) {
	id := t.IDs[a.f.foreign[0]]
	n, _ := strconv.Atoi(id)
	switch a.f.title {
	case "movie":
		if a.f.product == "Whisparr" {
			f := t.IDs["stash"]
			if f == "" {
				f = id
			}
			return "foreignId", f, map[string]any{"foreignId": f, "movieTitle": t.Name, "movieYear": t.Year}
		}
		return "tmdbId", n, map[string]any{"tmdbId": n, "movieTitle": t.Name, "movieYear": t.Year}
	case "series":
		return "tvdbId", n, map[string]any{"tvdbId": n, "title": t.Name}
	case "artist":
		return "foreignId", id, map[string]any{"foreignId": id, "artistName": t.Name}
	}
	return "foreignId", id, map[string]any{"foreignId": id, "authorName": t.Name}
}

func (a *arr) Excluded(ctx context.Context, t model.Title) (bool, error) {
	k, v, _ := a.exclusion(t)
	var xs []map[string]any
	if err := a.get(ctx, a.p("%s", a.f.exclude), nil, &xs); err != nil {
		return false, err
	}
	for _, x := range xs {
		if f, ok := x[k].(float64); ok && f == float64(toInt(v)) && f != 0 {
			return true, nil
		}
		if s, ok := x[k].(string); ok && s != "" && s == fmt.Sprint(v) {
			return true, nil
		}
	}
	return false, nil
}

func toInt(v any) int { n, _ := v.(int); return n }

func (a *arr) Exclude(ctx context.Context, t model.Title) error {
	if ok, err := a.Excluded(ctx, t); ok || err != nil {
		return err
	}
	_, v, body := a.exclusion(t)
	if v == 0 || v == "" {
		return errors.New("the title has no outside id to block")
	}
	return a.send(ctx, "POST", a.p("%s", a.f.exclude), nil, body, nil)
}

func (a *arr) RemoveTitle(ctx context.Context, id string, block bool) error {
	if _, err := strconv.Atoi(id); err != nil {
		return errors.New("exactly one title must be named")
	}
	q := url.Values{"deleteFiles": {"false"}}
	if block {
		q.Set("addImportListExclusion", "true")
	}
	err := a.send(ctx, "DELETE", a.p("%s/%s", a.f.title, id), q, nil, nil)
	if isCode(err, 404) {
		return nil
	}
	return err
}

func (a *arr) command(ctx context.Context, name string, extra map[string]any) error {
	extra["name"] = name
	var c struct {
		ID              int
		Status, Message string
	}
	if err := a.send(ctx, "POST", a.p("command"), nil, extra, &c); err != nil {
		return err
	}
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); {
		if err := a.get(ctx, a.p("command/%d", c.ID), nil, &c); err != nil {
			return err
		}
		switch c.Status {
		case "completed":
			return nil
		case "failed", "aborted", "cancelled", "orphaned":
			return errors.New("it reported a failure: " + Redact(c.Message))
		}
		select {
		case <-time.After(700 * time.Millisecond):
		case <-ctx.Done():
			return Unsure{ctx.Err()}
		}
	}
	return Unsure{errors.New("it is still working on it")}
}

func (a *arr) Rescan(ctx context.Context, id string) error {
	m := map[string]any{}
	if a.f.rescanID != "" {
		n, _ := strconv.Atoi(id)
		m[a.f.rescanID] = n
	} else {
		var t struct{ Path string }
		b, err := a.Raw(ctx, id)
		if err != nil {
			return err
		}
		if err := decode(b, &t); err != nil {
			return err
		}
		m["folders"] = []string{t.Path}
	}
	return a.command(ctx, a.f.rescan, m)
}

func (a *arr) RemoveFile(ctx context.Context, id string) error {
	if _, err := strconv.Atoi(id); err != nil {
		return errors.New("exactly one file must be named")
	}
	err := a.send(ctx, "DELETE", a.p("%s/%s", a.f.file, id), nil, nil, nil)
	if isCode(err, 404) {
		return nil
	}
	return err
}

func (a *arr) PutBack(ctx context.Context, raw []byte) (string, error) {
	var m map[string]any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		return "", err
	}
	for _, k := range []string{"id", a.f.file, "movieFile", "movieFileId", "statistics", "added"} {
		delete(m, k)
	}
	m["addOptions"] = map[string]any{"searchForMovie": false, "searchForMissingEpisodes": false, "searchForMissingAlbums": false, "searchForMissingBooks": false, "monitor": map[string]string{"movie": "movieOnly", "series": "none"}[a.f.title]}
	if a.f.title == "artist" || a.f.title == "author" {
		m["addOptions"] = map[string]any{"monitor": "none"}
	}
	var out struct{ ID num }
	err := a.send(ctx, "POST", a.p("%s", a.f.title), nil, m, &out)
	return string(out.ID), err
}

func (a *arr) Queue(ctx context.Context) ([]model.QueueItem, error) {
	_ = a.send(ctx, "POST", a.p("command"), nil, map[string]any{"name": "RefreshMonitoredDownloads"}, nil) // it looks by itself too, only later
	var s model.Snapshot
	err := a.queue(ctx, &s)
	return s.Queue, err
}

func (a *arr) Unexclude(ctx context.Context, t model.Title) error {
	k, v, _ := a.exclusion(t)
	var xs []map[string]any
	if err := a.get(ctx, a.p("%s", a.f.exclude), nil, &xs); err != nil {
		return err
	}
	for _, x := range xs {
		f, _ := x[k].(float64)
		s, _ := x[k].(string)
		if f != 0 && f == float64(toInt(v)) || s != "" && s == fmt.Sprint(v) {
			return a.send(ctx, "DELETE", a.p("%s/%v", a.f.exclude, x["id"]), nil, nil, nil)
		}
	}
	return nil
}

// Art is the cover the manager already keeps. Those that list people instead of films keep it under another name.
func (a *arr) Art(ctx context.Context, id string) ([]byte, error) {
	where := map[string]string{"lidarr": "artist/", "readarr": "author/"}[a.c.Kind]
	b, _, err := a.do(ctx, req{path: a.p("mediacover/%s%s/poster.jpg", where, url.PathEscape(id))})
	return b, err
}

// downloadID writes a torrent's number the way torrent programs do. News servers' numbers mind their capitals and
// stay as they are.
func downloadID(id string) string {
	if _, err := hex.DecodeString(id); err == nil {
		return strings.ToLower(id)
	}
	return id
}
