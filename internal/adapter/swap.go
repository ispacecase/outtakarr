package adapter

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// Swapper gets one exact release for something a manager already has, and puts it in the old one's place.
//
// Asking a manager for a smaller version by changing its quality settings does not work: it refuses to import
// anything it does not call an upgrade, even what it fetched itself. So the release is picked by the owner, and
// placed with the same command a person uses to import by hand.
type Swapper interface {
	Releases(ctx context.Context, t model.Title, units []string) ([]model.Release, error)
	Grab(ctx context.Context, r model.Release) error
	// Arrived lists what a finished download holds, matched to the title's units. Nothing is changed.
	Arrived(ctx context.Context, t model.Title, download string) ([]model.MFile, error)
	// Place touches only the units named, whatever else the download holds. For a film it places one file.
	Place(ctx context.Context, t model.Title, download string, units []string) error
}

var seasonOf = regexp.MustCompile(`^S(\d+)E`)

func (a *arr) Releases(ctx context.Context, t model.Title, units []string) ([]model.Release, error) {
	q, want := url.Values{a.f.idParam: {t.ID}}, map[string]bool{}
	for _, u := range units {
		want[u] = true
	}
	groups, seasons := []string{}, []string{}
	for _, u := range t.Units {
		if want[u.ID] {
			groups = append(groups, u.GroupID)
			if m := seasonOf.FindStringSubmatch(u.Key); m != nil {
				seasons = append(seasons, m[1])
			}
		}
	}
	groups, seasons = model.Uniq(groups), model.Uniq(seasons)
	pack := false
	switch {
	case a.f.title == "movie":
	case a.f.title == "series" && len(units) == 1:
		q = url.Values{"episodeId": units}
	case a.f.title == "series" && len(seasons) == 1:
		n, _ := strconv.Atoi(seasons[0])
		q.Set("seasonNumber", strconv.Itoa(n))
		pack = true
	case a.f.title != "series" && len(groups) == 1:
		q.Set(a.f.group+"Id", groups[0])
	default:
		return nil, errors.New("choose one " + map[string]string{"series": "season or episode", "artist": "album", "author": "book"}[a.f.title] + " at a time")
	}
	var rs []struct {
		GUID                              string
		IndexerID                         int
		Indexer, Title, Edition, Protocol string
		Size                              int64
		Seeders                           *int
		FullSeason, DownloadAllowed       bool
		MappedMovieID, MappedSeriesID     num
		Rejections                        []string
		Languages                         []struct{ Name string }
		Quality                           struct {
			Quality struct {
				Name       string
				Resolution int
			}
		}
	}
	if err := a.get(ctx, a.p("release"), q, &rs); err != nil {
		return nil, err
	}
	out := []model.Release{}
	for _, r := range rs {
		if m := string(r.MappedMovieID + r.MappedSeriesID); !r.DownloadAllowed || r.Size <= 0 || m != "" && m != t.ID || pack && !r.FullSeason {
			continue
		}
		x := model.Release{Conn: a.c.ID, ID: r.GUID, Indexer: r.IndexerID, From: r.Indexer, Title: r.Title, Size: r.Size, Quality: r.Quality.Quality.Name, Resolution: r.Quality.Quality.Resolution, Edition: r.Edition, Usenet: r.Protocol == "usenet", Seeders: r.Seeders}
		for _, l := range r.Languages {
			if l.Name != "" && l.Name != "Unknown" {
				x.Langs = append(x.Langs, langs(l.Name)...)
			}
		}
		for _, why := range r.Rejections {
			if w := strings.ToLower(why); strings.Contains(w, "blocklist") || strings.Contains(w, "wrong") || strings.Contains(w, "unknown") || strings.Contains(w, "sample") {
				x.Doubt = Redact(why)
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func (a *arr) Grab(ctx context.Context, r model.Release) error {
	return a.send(ctx, "POST", a.p("release"), nil, map[string]any{"guid": r.ID, "indexerId": r.Indexer}, nil)
}

func (a *arr) arrivals(ctx context.Context, t model.Title, download string) ([]model.MFile, []map[string]any, error) {
	if download == "" {
		return nil, nil, errors.New("the download is not known yet")
	}
	if _, err := hex.DecodeString(download); err == nil { // a torrent's; news servers' own numbers mind their capitals
		download = strings.ToUpper(download)
	}
	var raw []json.RawMessage
	if err := a.get(ctx, a.p("manualimport"), url.Values{"downloadId": {download}, "filterExistingFiles": {"false"}}, &raw); err != nil {
		return nil, nil, err
	}
	var fs []model.MFile
	var sends []map[string]any
	for _, b := range raw {
		var x struct {
			Path, FolderName, ReleaseGroup, ReleaseType string
			Size                                        int64
			IndexerFlags                                int
			AlbumReleaseID                              int
			Quality                                     json.RawMessage
			Languages                                   json.RawMessage
			Movie, Series, Artist, Author               *struct{ ID num }
			Album, Book                                 *struct {
				ID       num
				Editions []struct {
					ForeignEditionID string
					Monitored        bool
				}
			}
			Episodes, Tracks []struct{ ID num }
			Rejections       []struct{ Reason string }
		}
		if err := decode(b, &x); err != nil {
			return nil, nil, err
		}
		sample := false
		for _, r := range x.Rejections {
			sample = sample || strings.Contains(strings.ToLower(r.Reason), "sample")
		}
		who := x.Movie
		for _, y := range []*struct{ ID num }{x.Series, x.Artist, x.Author} {
			if y != nil {
				who = y
			}
		}
		if sample || who == nil || string(who.ID) != t.ID {
			continue
		}
		n, _ := strconv.Atoi(t.ID)
		m := map[string]any{"path": x.Path, a.f.idParam: n, "quality": x.Quality, "downloadId": download, "indexerFlags": x.IndexerFlags}
		if x.FolderName != "" {
			m["folderName"] = x.FolderName
		}
		if x.ReleaseGroup != "" {
			m["releaseGroup"] = x.ReleaseGroup
		}
		if len(x.Languages) > 0 {
			m["languages"] = x.Languages
		}
		f := model.MFile{Path: x.Path, Size: x.Size}
		var q struct {
			Quality struct {
				Name       string
				Resolution int
			}
		}
		if json.Unmarshal(x.Quality, &q) == nil {
			f.Quality, f.Resolution = q.Quality.Name, q.Quality.Resolution
		}
		parts := x.Episodes
		switch a.f.title {
		case "series":
			m["releaseType"] = x.ReleaseType
		case "artist":
			parts = x.Tracks
			if x.Album == nil {
				continue
			}
			g, _ := strconv.Atoi(string(x.Album.ID))
			m["albumId"], m["albumReleaseId"], m["disableReleaseSwitching"] = g, x.AlbumReleaseID, false
		case "author":
			if x.Book == nil {
				continue
			}
			g, _ := strconv.Atoi(string(x.Book.ID))
			m["bookId"], m["disableReleaseSwitching"] = g, false
			for _, e := range x.Book.Editions {
				if e.Monitored {
					m["foreignEditionId"] = e.ForeignEditionID
				}
			}
			for _, u := range t.Units {
				if u.GroupID == string(x.Book.ID) {
					f.Units = append(f.Units, u.ID)
				}
			}
		}
		for _, p := range parts {
			f.Units = append(f.Units, string(p.ID))
		}
		if a.f.unit != "" {
			if len(f.Units) == 0 {
				continue
			}
			m[a.f.unit+"Ids"] = ints(f.Units)
		}
		fs, sends = append(fs, f), append(sends, m)
	}
	return fs, sends, nil
}

func (a *arr) Arrived(ctx context.Context, t model.Title, download string) ([]model.MFile, error) {
	fs, _, err := a.arrivals(ctx, t, download)
	return fs, err
}

// Wanted narrows a download to the files that hold these units and nothing beyond them.
func Wanted(fs []model.MFile, units []string) (out []int) {
	if len(units) == 0 {
		best := -1
		for i, f := range fs {
			if best < 0 || f.Size > fs[best].Size {
				best = i
			}
		}
		if best >= 0 {
			out = []int{best}
		}
		return
	}
	in := map[string]bool{}
	for _, u := range units {
		in[u] = true
	}
	for i, f := range fs {
		all := len(f.Units) > 0
		for _, u := range f.Units {
			all = all && in[u]
		}
		if all {
			out = append(out, i)
		}
	}
	return
}

func (a *arr) Place(ctx context.Context, t model.Title, download string, units []string) error {
	fs, sends, err := a.arrivals(ctx, t, download)
	if err != nil {
		return err
	}
	var pick []map[string]any
	for _, i := range Wanted(fs, units) {
		pick = append(pick, sends[i])
	}
	if len(pick) == 0 {
		return errors.New("the download holds nothing that belongs to this title")
	}
	return a.command(ctx, "ManualImport", map[string]any{"files": pick, "importMode": "auto"}) // links it when the download goes on seeding
}
