package adapter

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	for _, k := range [][2]string{{"seerr", "Seerr"}, {"overseerr", "Overseerr"}, {"jellyseerr", "Jellyseerr"}} {
		reg(Kind{ID: k[0], Name: k[1], Family: "requests", Fields: []string{"apiKey"}, URL: "http://localhost:5055", Hint: "Its address, and the API key from Settings, General.", New: func(c Conn) Adapter {
			x := newClient(c)
			x.auth = func(r *http.Request) { r.Header.Set("X-Api-Key", c.Secret["apiKey"]) }
			return &seerr{x, k[1]}
		}})
	}
}

// seerr reads who asked for what. It is only ever read: a request is never cancelled because a file went.
type seerr struct {
	*client
	name string
}

func (s *seerr) Probe(ctx context.Context) (Probe, error) {
	var v struct{ Version string }
	if err := s.get(ctx, "/api/v1/status", nil, &v); err != nil {
		return Probe{}, err
	}
	if v.Version == "" {
		return Probe{}, errors.New("this does not look like " + s.name)
	}
	n, err := s.page(ctx, "request", 1, func(seerrReq) {})
	if err != nil {
		return Probe{}, err
	}
	return Probe{Product: s.name, Version: v.Version, Can: map[string]string{"read": "yes"}, Notes: []string{fmt.Sprintf("It holds %d requests. They are only read, never changed.", n)}}, nil
}

type seerrUser struct {
	ID             int
	DisplayName    string
	Username       string
	PlexUsername   string
	PlexID         *int64
	JellyfinUserID *string
}

func (u seerrUser) name() string {
	for _, n := range []string{u.DisplayName, u.Username, u.PlexUsername} {
		if n != "" {
			return n
		}
	}
	return "account " + strconv.Itoa(u.ID)
}

type seerrReq struct {
	ID, Status int
	Type       string
	CreatedAt  string
	Is4k       bool
	Media      struct {
		TmdbID, TvdbID   int
		ImdbID           string
		Status, Status4k int
	}
	RequestedBy *seerrUser
	Seasons     []struct{ SeasonNumber int }
}

func (r seerrReq) status() string {
	st := r.Media.Status
	if r.Is4k {
		st = r.Media.Status4k
	}
	switch {
	case r.Status == 1:
		return "pending"
	case r.Status == 3:
		return "declined"
	case r.Status == 4:
		return "failed"
	case r.Status == 5 || st == 5:
		return "available"
	}
	return "approved"
}

func pages[T any](ctx context.Context, c *client, what string, most int, f func(T)) (int, error) {
	n := 0
	for {
		var r struct {
			PageInfo *struct{ Results int }
			Results  []T
		}
		if err := c.get(ctx, "/api/v1/"+what, url.Values{"take": {strconv.Itoa(min(most, 100))}, "skip": {strconv.Itoa(n)}, "sort": {map[bool]string{true: "created", false: "added"}[what == "user"]}}, &r); err != nil {
			return 0, err
		}
		if r.PageInfo == nil {
			return 0, errors.New("the answer was not a list of " + what + "s")
		}
		for _, x := range r.Results {
			f(x)
		}
		n += len(r.Results)
		if n >= r.PageInfo.Results || n >= most {
			return r.PageInfo.Results, nil
		}
		if len(r.Results) == 0 {
			return 0, errors.New("the list ended before it should have")
		}
	}
}

func (s *seerr) page(ctx context.Context, what string, most int, f func(seerrReq)) (int, error) {
	return pages(ctx, s.client, what, most, f)
}

func (s *seerr) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	out := &model.Snapshot{}
	const all = 1 << 30
	if _, err := pages(ctx, s.client, "user", all, func(u seerrUser) {
		x := model.User{Conn: s.c.ID, ID: strconv.Itoa(u.ID), Name: u.name(), Links: map[string]string{}}
		if u.PlexID != nil && *u.PlexID > 0 {
			x.Links["plex"] = strconv.FormatInt(*u.PlexID, 10)
			if u.ID == 1 { // set up by signing in as the owner, whom the server itself calls number one
				x.Links["plex"] = plexOwner
			}
		}
		if u.JellyfinUserID != nil && *u.JellyfinUserID != "" {
			x.Links["jellyfin"], x.Links["emby"] = *u.JellyfinUserID, *u.JellyfinUserID
		}
		out.Users = append(out.Users, x)
	}); err != nil {
		return nil, err
	}
	_, err := s.page(ctx, "request", all, func(r seerrReq) {
		q := model.Request{Conn: s.c.ID, ID: strconv.Itoa(r.ID), Kind: map[string]string{"movie": model.Movie, "tv": model.Show}[r.Type], IDs: map[string]string{}, Is4K: r.Is4k, Status: r.status(), At: iso(r.CreatedAt), Name: "somebody"}
		if r.Media.TmdbID > 0 {
			q.IDs["tmdb"] = strconv.Itoa(r.Media.TmdbID)
		}
		if r.Media.TvdbID > 0 {
			q.IDs["tvdb"] = strconv.Itoa(r.Media.TvdbID)
		}
		if r.Media.ImdbID != "" {
			q.IDs["imdb"] = r.Media.ImdbID
		}
		if r.RequestedBy != nil {
			q.User, q.Name = strconv.Itoa(r.RequestedBy.ID), r.RequestedBy.name()
		}
		for _, x := range r.Seasons {
			q.Groups = append(q.Groups, fmt.Sprintf("Season %d", x.SeasonNumber))
		}
		out.Requests = append(out.Requests, q)
	})
	return out, err
}
