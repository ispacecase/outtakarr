package motif

import (
	"slices"
	"testing"
)

func TestOf(t *testing.T) {
	for _, x := range []struct {
		about string
		want  string
		heavy bool
	}{
		{"A keeper's last winter at a lighthouse on a rocky island.", "lighthouse", false},
		{"Two jewel thieves plan a heist aboard a moving train.", "trains", false},
		{"After the death of his young daughter, a man returns home to the lighthouse.", "", true},
		{"Following her divorce, a chef opens a small restaurant by the sea.", "", true},
		{"A concatenation of categories about cartons.", "", false}, // no cats in there
	} {
		ids := Of("Untitled", x.about)
		h := slices.Contains(ids, Heavy)
		if h != x.heavy || x.want != "" && !slices.Contains(ids, x.want) || x.want == "" && !h && len(ids) > 0 {
			t.Errorf("%q: %v heavy=%v", x.about, ids, h)
		}
	}
	seen := map[string]bool{}
	for _, m := range All {
		if seen[m.ID] || m.Name == "" {
			t.Error("twice or nameless:", m.ID)
		}
		seen[m.ID] = true
	}
}
