package core

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/model"
	"github.com/ispacecase/reclaimarr/internal/store"
)

// Elsewhere is where a title can also be streamed, as last heard. It is a comfort, never a reason: being on a
// streaming service protects nothing and allows nothing.
type Elsewhere struct {
	ID     string          `json:"id"` // movie:603
	At     time.Time       `json:"at"`
	Offers []adapter.Offer `json:"offers"`
}

const offerDays = 7 // services change their line-up about monthly

func elseKey(t *T) string {
	if id := t.IDs["tmdb"]; id != "" && !t.Priv && (t.Kind == model.Movie || t.Kind == model.Show) {
		return t.Kind + ":" + id
	}
	return ""
}

// Elsewhere looks up, a few at a time, the titles that are really here. Private titles are never asked about.
func (e *Engine) Elsewhere(ctx context.Context) {
	for _, c := range e.Conns() {
		s, ok := e.Adapter(c.ID).(adapter.Streaming)
		if !ok || c.Off {
			continue
		}
		have, asked := e.elsewhere(), 0
		for _, t := range e.Lib().Ts {
			k := elseKey(t)
			if k == "" || len(t.Objs) == 0 || e.Clock().Sub(have[k].At) < offerDays*24*time.Hour {
				continue
			}
			kind, id, _ := strings.Cut(k, ":")
			o, err := s.Offers(ctx, kind, id)
			if err != nil {
				e.fail(c, err)
				break
			}
			e.DB.Put("elsewhere", k, Elsewhere{k, e.Clock(), o})
			if asked++; asked == 500 { // the rest next time
				break
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(50 * time.Millisecond):
			}
		}
		if asked > 0 {
			e.rebuild()
		}
		return
	}
}

func (e *Engine) elsewhere() map[string]Elsewhere {
	out := map[string]Elsewhere{}
	xs, _ := store.All[Elsewhere](e.DB, "elsewhere")
	for _, x := range xs {
		out[x.ID] = x
	}
	return out
}

// paid is what is known, narrowed to the services the owner says they pay for.
func (e *Engine) paid() map[string][]string {
	mine := map[string]bool{}
	for _, c := range e.Conns() {
		if c.Kind == "tmdb" && !c.Off {
			for _, s := range strings.Split(c.Options["services"], ",") {
				mine[s] = s != ""
			}
		}
	}
	if len(mine) == 0 {
		return nil
	}
	out := map[string][]string{}
	for k, x := range e.elsewhere() {
		for _, o := range x.Offers {
			if mine[strconv.Itoa(o.ID)] {
				out[k] = append(out[k], o.Name)
			}
		}
	}
	return out
}
