package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/ispacecase/outtakarr/internal/model"
)

// Tautulli and Jellystat remember who watched what for longer than the media server does. What they say is laid
// over the media server it is about, which is recognized by the server's own number, so nobody has to choose it.

func init() {
	reg(Kind{ID: "tautulli", Name: "Tautulli", Family: "extra", Fields: []string{"apiKey"}, URL: "http://localhost:8181", Hint: "Its address, and the API key from Settings, Web Interface. It adds what it remembers to the Plex server it watches, so connect that too.", New: func(c Conn) Adapter { return &tautulli{newClient(c)} }})
	reg(Kind{ID: "jellystat", Name: "Jellystat", Family: "extra", Fields: []string{"apiKey"}, URL: "http://localhost:3000", Hint: "Its address, and an API key made in Settings, API Keys. It adds what it remembers to the Jellyfin server it watches, so connect that too.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) { r.Header.Set("x-api-token", c.Secret["apiKey"]) }
		return &jellystat{x}
	}})
}

type tautulli struct{ *client }

func (t *tautulli) ask(ctx context.Context, cmd string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	q.Set("cmd", cmd)
	q.Set("apikey", t.c.Secret["apiKey"])
	var r struct {
		Response struct {
			Result  string
			Message *string
			Data    json.RawMessage
		}
	}
	b, _, err := t.do(ctx, req{path: "/api/v2", query: q})
	if err != nil {
		if isCode(err, 400) { // how it answers a wrong key
			return ErrAuth
		}
		return err
	}
	if err := decode(b, &r); err != nil {
		return err
	}
	if r.Response.Result != "success" {
		m := "it answered " + strconv.Quote(r.Response.Result)
		if r.Response.Message != nil {
			m = Redact(*r.Response.Message)
		}
		if m == "Invalid apikey" {
			return ErrAuth
		}
		return errors.New(m)
	}
	return decode(r.Response.Data, out)
}

func (t *tautulli) server(ctx context.Context) (string, error) {
	var v struct {
		Identifier string `json:"pms_identifier"`
	}
	err := t.ask(ctx, "get_server_info", nil, &v)
	return v.Identifier, err
}

type tautulliPage struct {
	RecordsFiltered int `need:"yes"`
	Data            []struct {
		RowID     json.Number `json:"row_id"`
		RatingKey json.Number `json:"rating_key"`
		UserID    json.Number `json:"user_id"`
		User      string      `json:"friendly_name"`
		Stopped   int64       `json:"stopped"`
		Date      int64       `json:"date"`
		Percent   float64     `json:"percent_complete"`
		Watched   float64     `json:"watched_status"`
		Started   int64       `json:"started"`
		Type      string      `json:"media_type"`
		Title     string      `json:"title"`
		Parent    string      `json:"parent_title"`
		Grand     string      `json:"grandparent_title"`
		Year      num         `json:"year"`
		Season    num         `json:"parent_media_index"`
		Episode   num         `json:"media_index"`
	}
}

func (t *tautulli) history(ctx context.Context, start, n int) (p tautulliPage, err error) {
	return p, t.ask(ctx, "get_history", url.Values{"grouping": {"0"}, "include_activity": {"0"}, "order_column": {"date"}, "order_dir": {"asc"}, "start": {strconv.Itoa(start)}, "length": {strconv.Itoa(n)}}, &p)
}

func (t *tautulli) Probe(ctx context.Context) (Probe, error) {
	var v struct {
		Version string `json:"tautulli_version"`
	}
	if err := t.ask(ctx, "get_tautulli_info", nil, &v); err != nil {
		return Probe{}, err
	}
	h, err := t.history(ctx, 0, 1)
	return Probe{Product: "Tautulli", Version: v.Version, Can: map[string]string{"watch history": "yes"}, Notes: []string{fmt.Sprintf("It remembers %d viewings.", h.RecordsFiltered)}}, err
}

func (t *tautulli) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	id, err := t.server(ctx)
	if err != nil {
		return nil, err
	}
	var us []struct {
		UserID json.Number `json:"user_id"`
		Admin  json.Number `json:"is_admin"`
	}
	if err := t.ask(ctx, "get_users", nil, &us); err != nil {
		return nil, err
	}
	owner := map[string]bool{}
	for _, u := range us {
		owner[u.UserID.String()] = u.Admin == "1"
	}
	s := &model.Snapshot{}
	for start := 0; ; {
		p, err := t.history(ctx, start, 1000)
		if err != nil {
			return nil, err
		}
		for _, r := range p.Data {
			u := r.UserID.String()
			if owner[u] {
				u = plexOwner
			}
			pct := r.Percent
			if r.Watched == 1 { // by its own setting, which may count the end credits as the end
				pct = max(pct, 100)
			}
			at := unix(max(r.Stopped, r.Date))
			if at == nil {
				continue
			}
			p := model.Play{Conn: t.c.ID, ID: r.RowID.String(), Server: id, ItemID: r.RatingKey.String(), User: u, Name: r.User, At: *at, Percent: &pct, Start: unix(max(r.Started, r.Date)), Title: r.Title, Kind: model.Movie}
			p.Year, _ = strconv.Atoi(string(r.Year))
			switch r.Type {
			case "episode":
				p.Kind, p.Title, p.UnitName, p.Year = model.Show, r.Grand, r.Title, 0
				p.Unit = unitKey(string(r.Season), string(r.Episode))
			case "track":
				p.Kind, p.Title, p.Unit, p.UnitName, p.Year = model.Music, r.Grand, r.Parent, r.Parent, 0
			}
			s.Plays = append(s.Plays, p)
		}
		if start += len(p.Data); start >= p.RecordsFiltered {
			return s, nil
		} else if len(p.Data) == 0 {
			return nil, errors.New("the history ended before it should have")
		}
	}
}

func unitKey(season, episode string) string {
	s, err := strconv.Atoi("0" + season)
	n, err2 := strconv.Atoi(episode)
	if err != nil || err2 != nil {
		return ""
	}
	return fmt.Sprintf("S%02dE%02d", s, n)
}

type jellystat struct{ *client }

type jellystatRow struct {
	ID, UserID, UserName, NowPlayingItemID, ServerID, ActivityDateInserted string
	NowPlayingItemName                                                     string
	SeriesName                                                             *string
	SeasonNumber, EpisodeNumber                                            num
	EpisodeID                                                              *string
	PlaybackDuration                                                       json.Number // seconds
	Results                                                                []jellystatRow
}

func (j *jellystat) page(ctx context.Context, n, size int) (rows []jellystatRow, pages int, err error) {
	var r struct {
		Pages   int            `need:"yes"`
		Results []jellystatRow `need:"yes"`
	}
	if err = j.get(ctx, "/api/getHistory", url.Values{"page": {strconv.Itoa(n)}, "size": {strconv.Itoa(size)}, "sort": {"ActivityDateInserted"}, "desc": {"false"}}, &r); err != nil {
		return nil, 0, err
	}
	return r.Results, r.Pages, nil
}

func (j *jellystat) Probe(ctx context.Context) (Probe, error) {
	_, n, err := j.page(ctx, 1, 1)
	return Probe{Product: "Jellystat", Can: map[string]string{"watch history": "yes"}, Notes: []string{fmt.Sprintf("It remembers who watched %d things.", n)}}, err
}

func (j *jellystat) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	s := &model.Snapshot{}
	seen := map[string]bool{}
	for n := 1; ; n++ {
		rows, pages, err := j.page(ctx, n, 500)
		if err != nil {
			return nil, err
		}
		for _, r := range rows { // someone who watched a title more than once is one row, with the viewings inside it
			each := r.Results
			if len(each) == 0 {
				each = []jellystatRow{r}
			}
			for _, x := range each {
				at := iso(x.ActivityDateInserted)
				if at == nil || seen[x.ID] {
					continue
				}
				seen[x.ID] = true
				p := model.Play{Conn: j.c.ID, ID: x.ID, Server: x.ServerID, ItemID: x.NowPlayingItemID, User: x.UserID, Name: x.UserName, At: *at}
				p.Secs, _ = x.PlaybackDuration.Float64()
				if x.EpisodeID != nil && *x.EpisodeID != "" {
					p.ItemID = *x.EpisodeID
				}
				p.Title, p.Kind = x.NowPlayingItemName, model.Movie // whether its date is the beginning or the end is not certain
				if x.SeriesName != nil && *x.SeriesName != "" {
					p.Title, p.UnitName, p.Kind, p.Unit = *x.SeriesName, x.NowPlayingItemName, model.Show, unitKey(string(x.SeasonNumber), string(x.EpisodeNumber))
				}
				s.Plays = append(s.Plays, p)
			}
		}
		if n >= pages || len(rows) == 0 {
			return s, nil
		}
	}
}
