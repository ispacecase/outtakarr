package town

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
)

// Volume is a book, a comic or a record standing in its shop, as worn as this person has made it.
type Volume struct {
	Poster
	By   string  `json:"by,omitempty"`
	Size int64   `json:"size,omitempty"`
	N    int     `json:"n,omitempty"`    // how many evenings they spent with it
	Done bool    `json:"done,omitempty"` // to the end
	Part float64 `json:"part,omitempty"` // or this far
}

// Shop is everything of one kind, by whoever made it.
func (h *House) Shop(kind string) []Volume {
	out := []Volume{}
	if kind != model.Book && kind != model.Music {
		return out
	}
	for _, x := range h.Here {
		if x.Kind != kind {
			continue
		}
		v := Volume{Poster: poster(x), By: by(x), Size: x.Size, N: x.Nights, Done: x.Done, Part: x.Part}
		out = append(out, v)
	}
	last := func(s string) string { // under S for Stoker
		if f := strings.Fields(s); len(f) > 0 {
			return strings.ToLower(f[len(f)-1])
		}
		return ""
	}
	bare := func(s string) string {
		s = strings.ToLower(s)
		for _, a := range []string{"the ", "a ", "an "} {
			s = strings.TrimPrefix(s, a)
		}
		return s
	}
	slices.SortStableFunc(out, func(a, b Volume) int {
		return cmp.Or(cmp.Compare(last(a.By), last(b.By)), cmp.Compare(a.By, b.By), cmp.Compare(bare(a.Name), bare(b.Name)))
	})
	return out
}

func by(x core.Thing) string {
	for _, t := range x.Ties {
		if n, ok := strings.CutPrefix(t, "by:"); ok {
			return n
		}
	}
	return ""
}
