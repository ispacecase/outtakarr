package adapter

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	reg(Kind{ID: "tmdb", Name: "Streaming services (TMDB)", Family: "extra", Fields: []string{"apiKey"}, URL: "https://api.themoviedb.org", Hint: "Shows which titles are also on the streaming services you pay for. It needs a free key from themoviedb.org: Settings, API. Which titles you have is sent to TMDB as numbers, one at a time.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) {
			if k := c.Secret["apiKey"]; len(k) > 40 { // the long kind of key goes in a header, the short kind in the address
				r.Header.Set("Authorization", "Bearer "+k)
			}
		}
		return &tmdb{x}
	}})
}

// Offer is one streaming service that has a title as part of a subscription. Renting and buying do not count.
type Offer struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Streaming says where else a title can be watched.
type Streaming interface {
	// Offers is nil when TMDB does not know the title.
	Offers(ctx context.Context, kind, tmdb string) ([]Offer, error)
	// Services lists what exists in the chosen country.
	Services(ctx context.Context) ([]Offer, error)
}

type tmdb struct{ *client }

func (t *tmdb) ask(ctx context.Context, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	if k := t.c.Secret["apiKey"]; len(k) <= 40 {
		q.Set("api_key", k)
	}
	return t.get(ctx, path, q, out)
}

func (t *tmdb) country() string {
	if c := strings.ToUpper(t.c.Options["country"]); len(c) == 2 {
		return c
	}
	return "US"
}

func (t *tmdb) Services(ctx context.Context) ([]Offer, error) {
	seen := map[int]bool{}
	var out []Offer
	for _, k := range []string{"movie", "tv"} {
		var r struct {
			Results []struct {
				ID   int    `json:"provider_id"`
				Name string `json:"provider_name"`
			}
		}
		if err := t.ask(ctx, "/3/watch/providers/"+k, url.Values{"watch_region": {t.country()}}, &r); err != nil {
			return nil, err
		}
		for _, x := range r.Results {
			if !seen[x.ID] {
				seen[x.ID] = true
				out = append(out, Offer{x.ID, x.Name})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func (t *tmdb) Probe(ctx context.Context) (Probe, error) {
	ss, err := t.Services(ctx)
	if err != nil {
		return Probe{}, err
	}
	if len(ss) == 0 {
		return Probe{}, errors.New("no streaming services are known for " + t.country())
	}
	return Probe{Product: "TMDB", Can: map[string]string{"streaming": "yes"}, Choices: ss, Notes: []string{strconv.Itoa(len(ss)) + " streaming services are known in " + t.country() + ". The data comes from JustWatch, through TMDB."}}, nil
}

// Fetch has nothing to list. Titles are looked up one by one, and only the ones you have.
func (t *tmdb) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	return &model.Snapshot{}, nil
}

func (t *tmdb) Offers(ctx context.Context, kind, id string) ([]Offer, error) {
	k := map[string]string{model.Movie: "movie", model.Show: "tv"}[kind]
	if _, err := strconv.Atoi(id); err != nil || k == "" {
		return nil, nil
	}
	type off struct {
		ID   int    `json:"provider_id"`
		Name string `json:"provider_name"`
	}
	var r struct {
		Results map[string]struct{ Flatrate, Free, Ads []off }
	}
	err := t.ask(ctx, "/3/"+k+"/"+id+"/watch/providers", nil, &r)
	if Missing(err) {
		return nil, nil
	}
	out := []Offer{}
	c := r.Results[t.country()]
	for _, o := range append(append(c.Flatrate, c.Free...), c.Ads...) {
		out = append(out, Offer{o.ID, o.Name})
	}
	return out, err
}
