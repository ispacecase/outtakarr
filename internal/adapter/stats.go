package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/ispacecase/reclaimarr/internal/model"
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
	RecordsFiltered int
	Data            []struct {
		RowID     json.Number `json:"row_id"`
		RatingKey json.Number `json:"rating_key"`
		UserID    json.Number `json:"user_id"`
		User      string      `json:"friendly_name"`
		Stopped   int64       `json:"stopped"`
		Date      int64       `json:"date"`
		Percent   float64     `json:"percent_complete"`
		Watched   float64     `json:"watched_status"`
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
			s.Plays = append(s.Plays, model.Play{Conn: t.c.ID, ID: r.RowID.String(), Server: id, ItemID: r.RatingKey.String(), User: u, Name: r.User, At: *at, Percent: &pct})
		}
		if start += len(p.Data); start >= p.RecordsFiltered {
			return s, nil
		} else if len(p.Data) == 0 {
			return nil, errors.New("the history ended before it should have")
		}
	}
}

type jellystat struct{ *client }

type jellystatRow struct {
	ID, UserID, UserName, NowPlayingItemID, ServerID, ActivityDateInserted string
	EpisodeID                                                              *string
	PlaybackDuration                                                       json.Number // seconds
	Results                                                                []jellystatRow
}

func (j *jellystat) page(ctx context.Context, n, size int) (rows []jellystatRow, pages int, err error) {
	var r struct {
		Pages   *int
		Results []jellystatRow
	}
	if err = j.get(ctx, "/api/getHistory", url.Values{"page": {strconv.Itoa(n)}, "size": {strconv.Itoa(size)}, "sort": {"ActivityDateInserted"}, "desc": {"false"}}, &r); err == nil && r.Pages == nil {
		err = errors.New("the answer was not a history")
	}
	if err != nil {
		return nil, 0, err
	}
	return r.Results, *r.Pages, nil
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
				s.Plays = append(s.Plays, p)
			}
		}
		if n >= pages || len(rows) == 0 {
			return s, nil
		}
	}
}
