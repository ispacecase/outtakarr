package core

import (
	"math"
	"sort"
	"time"

	"github.com/ispacecase/reclaimarr/internal/store"
)

// Trend is how one drive has been filling, one point a day.
type Trend struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	Points []store.Sample `json:"points"` // a is free, b is total
	Days   int            `json:"days"`   // how many days there is a reading for
	Daily  *int64         `json:"daily"`  // the usual change in what is used, a day; nothing until there is a week to go by
	Full   *time.Time     `json:"full"`   // when it runs out, if that goes on and is within two years
}

// Sent is how much one download program gives back for the room it takes.
type Sent struct {
	Name string  `json:"name"`
	Days int     `json:"days"`
	Up   int64   `json:"up"`   // uploaded in that time
	Kept int64   `json:"kept"` // what it holds, on average
	Each float64 `json:"each"` // sent per unit held, a month
}

const enough = 7 // days of readings before anything is foretold

func lastOfDay(ps []store.Sample) (out []store.Sample) {
	for _, p := range ps {
		if n := len(out); n > 0 && out[n-1].At.Truncate(24*time.Hour).Equal(p.At.Truncate(24*time.Hour)) {
			out[n-1] = p
		} else {
			out = append(out, p)
		}
	}
	return
}

// usual is the middle of the slopes between every pair of days. One big cleanup, or one big download, hardly moves
// it, which an average would not survive.
func usual(ps []store.Sample) float64 {
	var ss []float64
	for i := range ps {
		for j := i + 1; j < len(ps); j++ {
			if d := ps[j].At.Sub(ps[i].At).Hours() / 24; d > .5 {
				ss = append(ss, (float64(ps[j].B-ps[j].A)-float64(ps[i].B-ps[i].A))/d)
			}
		}
	}
	if len(ss) == 0 {
		return 0
	}
	sort.Float64s(ss)
	return ss[len(ss)/2]
}

func trend(ps []store.Sample, now time.Time) Trend {
	t := Trend{Points: lastOfDay(ps)}
	t.Days = len(t.Points)
	if t.Points == nil {
		t.Points = []store.Sample{}
	}
	near := t.Points[max(0, len(t.Points)-60):]
	if len(near) < enough {
		return t
	}
	rate := int64(math.Round(usual(near)))
	t.Daily = &rate
	if last := near[len(near)-1]; rate > 0 {
		if left := float64(last.A) / float64(rate); left < 730 {
			at := last.At.Add(time.Duration(left*24) * time.Hour)
			if at.Before(now) {
				at = now
			}
			t.Full = &at
		}
	}
	return t
}

func sent(ps []store.Sample) *Sent {
	ps = lastOfDay(ps)
	ps = ps[max(0, len(ps)-61):]
	if len(ps) < enough {
		return nil
	}
	s := &Sent{Days: len(ps)}
	for i, p := range ps {
		s.Kept += p.B / int64(len(ps))
		if i > 0 && p.A > ps[i-1].A { // a removed download takes its count with it, and that is not sending less
			s.Up += p.A - ps[i-1].A
		}
	}
	span := ps[len(ps)-1].At.Sub(ps[0].At).Hours() / 24
	if s.Kept == 0 || span <= 0 {
		return nil
	}
	s.Each = float64(s.Up) / float64(s.Kept) / span * 30
	return s
}

func (e *Engine) Trends() (space []Trend, up []Sent) {
	now := e.Clock()
	since := now.Add(-400 * 24 * time.Hour)
	space, up = []Trend{}, []Sent{}
	seen := map[string]bool{}
	for _, h := range e.Shelves() {
		if seen[h.Pool] {
			continue
		}
		seen[h.Pool] = true
		ps, _ := e.DB.Samples("space", h.Pool, since)
		t := trend(ps, now)
		t.ID, t.Name = h.Pool, h.Name
		space = append(space, t)
	}
	for _, s := range e.Lib().W.Sources {
		if s.Family != "downloads" {
			continue
		}
		ps, _ := e.DB.Samples("upload", s.ID, since)
		if x := sent(ps); x != nil {
			x.Name = s.Name
			up = append(up, *x)
		}
	}
	return
}
