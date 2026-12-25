package adapter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/motif"
)

func init() {
	mk := func(emby bool) func(Conn) Adapter {
		return func(c Conn) Adapter {
			x := newClient(c)
			x.auth = func(r *http.Request) {
				if emby {
					r.Header.Set("X-Emby-Token", c.Secret["apiKey"])
				} else {
					r.Header.Set("Authorization", `MediaBrowser Client="Outtakarr", Device="Outtakarr", DeviceId="outtakarr", Version="1", Token="`+c.Secret["apiKey"]+`"`)
				}
			}
			return &mb{client: x, emby: emby}
		}
	}
	reg(Kind{ID: "jellyfin", Name: "Jellyfin", Family: "player", Fields: []string{"apiKey"}, URL: "http://localhost:8096", Hint: "Its address, and an API key made in Dashboard, API Keys.", New: mk(false)})
	reg(Kind{ID: "emby", Name: "Emby", Family: "player", Fields: []string{"apiKey"}, URL: "http://localhost:8096", Hint: "Its address, and an API key made in Settings, Advanced, API Keys.", New: mk(true)})
}

type mb struct {
	*client
	emby bool
}

func (m *mb) Probe(ctx context.Context) (Probe, error) {
	var s struct{ ServerName, Version, ProductName string }
	if err := m.get(ctx, "/System/Info", nil, &s); err != nil {
		return Probe{}, err
	}
	if s.Version == "" {
		return Probe{}, errors.New("this does not look like a media server")
	}
	if jf := strings.Contains(s.ProductName, "Jellyfin"); jf == m.emby {
		return Probe{}, errors.New("this is the other one: Jellyfin and Emby are separate choices")
	}
	p := Probe{Product: map[bool]string{true: "Emby", false: "Jellyfin"}[m.emby], Version: s.Version, Can: map[string]string{"read": "yes", "watch history": "yes", "live streams": "yes", "refresh part of the library": "yes"}}
	ss, err := m.sections(ctx)
	for _, x := range ss {
		p.Sample = append(p.Sample, x.Paths...)
	}
	return p, err
}

func (m *mb) sections(ctx context.Context) ([]model.Section, error) {
	var vs []struct {
		Name, ItemId string
		Locations    []string
	}
	err := m.get(ctx, "/Library/VirtualFolders", nil, &vs)
	var out []model.Section
	for _, v := range vs {
		out = append(out, model.Section{ID: v.ItemId, Name: v.Name, Paths: v.Locations})
	}
	return out, err
}

type mbItem struct {
	Id, Name, Type, Path, DateCreated                          string
	ProductionYear                                             int
	Overview                                                   string
	Genres                                                     []string
	People                                                     []struct{ Name, Type string }
	SeriesName, SeriesId, SeasonId, SeasonName, Album, AlbumId string
	AlbumArtist                                                string
	Artists                                                    []string
	ParentIndexNumber, IndexNumber                             *int
	RunTimeTicks                                               int64
	ProviderIds                                                map[string]string
	MediaSources                                               []struct {
		Path         string
		Size         int64
		MediaStreams []struct {
			Type, Language string
			Height         int
		}
	}
	UserData *struct {
		PlayedPercentage      float64
		PlaybackPositionTicks int64
		Played, IsFavorite    bool
		LastPlayedDate        string
	}
}

func provider(in map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range in {
		k = strings.ToLower(k)
		k = map[string]string{"musicbrainzartist": "mbid", "musicbrainzalbumartist": "mbid", "goodreads": "goodreads"}[k] + map[bool]string{true: k}[k == "tmdb" || k == "tvdb" || k == "imdb"]
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func (m *mb) items(ctx context.Context, user, types string, ids ...string) ([]mbItem, error) {
	var all []mbItem
	for {
		var r struct {
			Items            []mbItem `need:"yes"`
			TotalRecordCount int
		}
		q := url.Values{"userId": {user}, "Recursive": {"true"}, "IncludeItemTypes": {types}, "EnableUserData": {"true"}, "Fields": {"Path,ProviderIds,MediaSources,DateCreated,UserDataLastPlayedDate,UserDataPlayCount,ProductionYear"}, "StartIndex": {strconv.Itoa(len(all))}, "Limit": {"500"}, "SortBy": {"DateCreated,SortName"}, "EnableTotalRecordCount": {"true"}, "IsMissing": {"false"}}
		if types == described {
			q.Set("Fields", "Overview,Genres,People")
		}
		if len(ids) > 0 {
			q.Set("Ids", strings.Join(ids, ","))
		}
		p := "/Items"
		if m.emby {
			p = "/Users/" + user + "/Items"
		}
		if err := m.get(ctx, p, q, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Items...)
		if len(all) >= r.TotalRecordCount {
			return all, nil
		}
		if len(r.Items) == 0 {
			return nil, errors.New("the library list ended before it should have")
		}
	}
}

func (m *mb) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	var id struct{ Id string }
	err := m.get(ctx, "/System/Info", nil, &id)
	if err != nil {
		return nil, err
	}
	s := &model.Snapshot{Machine: id.Id}
	if s.Sections, err = m.sections(ctx); err != nil {
		return nil, err
	}
	return s, m.read(ctx, s, nil)
}

const described = "Movie,Series,Book,AudioBook"

type told struct {
	motifs, ties []string
	gist         string
	books        int // in a series of them
}

func (x mbItem) ties() []string {
	out, cast := model.Tie(nil, "genre", x.Genres...), 0
	for _, p := range x.People {
		switch p.Type {
		case "Director", "Creator", "Author":
			out = model.Tie(out, "by", p.Name)
		case "Actor":
			if cast++; cast <= 6 {
				out = model.Tie(out, "with", p.Name)
			}
		}
	}
	return out
}

// about reads what films, shows and books are about. Not everybody may see every library, so it goes on asking until
// somebody adds nothing new.
func (m *mb) about(ctx context.Context, us []struct{ Id, Name string }, only []string) (map[string]told, error) {
	out := map[string]told{}
	if only != nil {
		return out, nil
	}
	for _, u := range us {
		had := len(out)
		is, err := m.items(ctx, u.Id, described)
		if err != nil {
			return nil, err
		}
		for _, x := range is {
			if _, ok := out[x.Id]; !ok {
				out[x.Id] = told{motifs: motif.Of(x.Name, x.Overview, x.Genres...), ties: x.ties(), gist: model.Gist(x.Overview)}
			}
		}
		if had > 0 && len(out) == had {
			break
		}
	}
	return out, nil
}

func (m *mb) Recheck(ctx context.Context, ids []string) ([]model.Item, error) {
	s := &model.Snapshot{}
	for len(ids) > 0 { // long addresses are refused, so ask in parts
		n := min(len(ids), 50)
		if err := m.read(ctx, s, ids[:n]); err != nil {
			return nil, err
		}
		ids = ids[n:]
	}
	return s.Items, nil
}

func (m *mb) read(ctx context.Context, s *model.Snapshot, only []string) error {
	var us []struct{ Id, Name string }
	if err := m.get(ctx, "/Users", nil, &us); err != nil {
		return err
	}
	byID := map[string]*model.Item{}
	var order []string
	var mu sync.Mutex
	for _, u := range us {
		if only != nil {
			break
		}
		s.Users = append(s.Users, model.User{Conn: m.c.ID, ID: u.Id, Name: u.Name})
	}
	about, err := m.about(ctx, us, only)
	if err != nil {
		return err
	}
	err = each(ctx, len(us), 3, func(i int) error {
		uid := us[i].Id
		// favourites and ids of the parents, so a favourite show protects its episodes
		ps, err := m.items(ctx, uid, "Series,Season,MusicAlbum,MusicArtist")
		if err != nil {
			return err
		}
		fav, ids := map[string]bool{}, map[string]map[string]string{}
		for _, p := range ps {
			fav[p.Id] = p.UserData != nil && p.UserData.IsFavorite
			ids[p.Id] = provider(p.ProviderIds)
		}
		is, err := m.items(ctx, uid, "Movie,Episode,Audio,AudioBook,Book,MusicVideo,Video", only...)
		if err != nil {
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		for _, x := range is {
			it := byID[x.Id]
			if it == nil {
				it = &model.Item{Conn: m.c.ID, ID: x.Id, Name: x.Name, Year: x.ProductionYear, IDs: provider(x.ProviderIds), Runtime: float64(x.RunTimeTicks) / 1e7, AddedAt: iso(x.DateCreated), Watch: map[string]model.Watch{}, Kind: model.Other}
				switch x.Type {
				case "Movie":
					it.Kind = model.Movie
				case "Episode":
					it.Kind, it.Show, it.ShowID, it.ShowIDs = model.Show, x.SeriesName, x.SeriesId, ids[x.SeriesId]
					if x.ParentIndexNumber != nil && x.IndexNumber != nil {
						it.UnitKey = fmt.Sprintf("S%02dE%02d", *x.ParentIndexNumber, *x.IndexNumber)
						it.Group = fmt.Sprintf("Season %d", *x.ParentIndexNumber)
					}
				case "Audio":
					if x.AlbumArtist == "" && len(x.Artists) > 0 {
						x.AlbumArtist = x.Artists[0]
					}
					it.Kind, it.Show, it.Group, it.ShowID = model.Music, x.AlbumArtist, x.Album, x.AlbumId
				case "Book", "AudioBook":
					it.Kind = model.Book
				}
				of := about[x.Id]
				if it.Kind == model.Show {
					of = about[x.SeriesId]
				}
				it.Gist = of.gist
				if it.Motifs, it.Ties = of.motifs, of.ties; it.Kind == model.Music {
					it.Ties = model.Tie(it.Ties, "by", x.AlbumArtist)
				}
				for _, ms := range x.MediaSources {
					it.Paths = append(it.Paths, ms.Path)
					it.Sizes = append(it.Sizes, ms.Size)
					for _, st := range ms.MediaStreams {
						if st.Type == "Video" {
							it.Resolution = max(it.Resolution, stdRes(st.Height))
						}
						if st.Type == "Audio" {
							it.Audio = append(it.Audio, st.Language)
						}
					}
				}
				it.Audio = langs(it.Audio...)
				if len(it.Paths) == 0 && x.Path != "" {
					it.Paths, it.Sizes = []string{x.Path}, []int64{0}
				}
				byID[x.Id] = it
				order = append(order, x.Id)
			}
			if d := x.UserData; d != nil {
				w := model.Watch{Played: &d.Played, Last: iso(d.LastPlayedDate)}
				pct := d.PlayedPercentage
				if pct == 0 && d.PlaybackPositionTicks > 0 && x.RunTimeTicks > 0 {
					pct = 100 * float64(d.PlaybackPositionTicks) / float64(x.RunTimeTicks)
				}
				if d.Played && pct == 0 {
					pct = 100
				}
				w.Percent = &pct
				it.Watch[uid] = w
				if d.IsFavorite || fav[x.SeriesId] || fav[x.SeasonId] || fav[x.AlbumId] {
					it.Fav = append(it.Fav, uid)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, id := range order {
		s.Items = append(s.Items, *byID[id])
	}
	return nil
}

func stdRes(h int) int {
	for _, r := range []int{480, 576, 720, 1080, 2160} {
		if h <= r+r/20 {
			return r
		}
	}
	return h
}

func (m *mb) Streams(ctx context.Context) ([]model.Stream, error) {
	var ss []struct {
		UserName, UserId string
		NowPlayingItem   *struct {
			Id, Path     string
			RunTimeTicks int64
		}
		PlayState struct{ PositionTicks int64 }
	}
	if err := m.get(ctx, "/Sessions", nil, &ss); err != nil {
		return nil, err
	}
	var out []model.Stream
	for _, s := range ss {
		if s.NowPlayingItem != nil {
			x := model.Stream{Conn: m.c.ID, ItemID: s.NowPlayingItem.Id, Path: s.NowPlayingItem.Path, User: s.UserName, UserID: s.UserId}
			if t := s.NowPlayingItem.RunTimeTicks; t > 0 {
				x.Percent = 100 * float64(s.PlayState.PositionTicks) / float64(t)
			}
			out = append(out, x)
		}
	}
	return out, nil
}

func (m *mb) Refresh(ctx context.Context, paths []string) error {
	var us []map[string]string
	for _, p := range paths {
		us = append(us, map[string]string{"Path": p, "UpdateType": "Deleted"})
	}
	return m.send(ctx, "POST", "/Library/Media/Updated", nil, map[string]any{"Updates": us}, nil)
}

// Art is the cover the media server shows for an item.
func (m *mb) Art(ctx context.Context, id string) ([]byte, error) {
	b, _, err := m.do(ctx, req{path: "/Items/" + url.PathEscape(id) + "/Images/Primary", query: url.Values{"maxWidth": {"600"}, "quality": {"90"}, "format": {"Jpg"}}})
	return b, err
}
