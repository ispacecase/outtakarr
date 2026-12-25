package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/tale"
	"github.com/ispacecase/outtakarr/internal/town"
)

// The island in the guide works, and one of somebody's own is found, while a broken one is named.
func TestOwnIslands(t *testing.T) {
	b, err := os.ReadFile("../../docs/islands.md")
	if err != nil {
		t.Fatal(err)
	}
	_, s, _ := strings.Cut(string(b), "```text\n")
	s, _, _ = strings.Cut(s, "```")
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "mine.txt"), []byte(s), 0o600)
	os.WriteFile(filepath.Join(d, "half.txt"), []byte("# Half\n"), 0o600)
	os.Symlink("mine.txt", filepath.Join(d, "link.txt"))
	os.WriteFile(filepath.Join(d, "sly.txt"), []byte(strings.Replace(s, "The Other", "The \x1b]52;c;x\x07", 1)), 0o600)
	is, wrong := Isles(d)
	if len(is) != 1 || is[0].ID != "own/mine" || len(wrong) != 2 {
		t.Fatal(is, wrong)
	}
	w := &tale.World{Now: time.Now(), Town: &town.Town{}, Can: func(string, string) bool { return false }, Things: []core.Thing{}, Isles: is}
	for i := range 20 {
		w.Things = append(w.Things, core.Thing{Key: fmt.Sprint("movie", i), Name: fmt.Sprint("Film ", i), Kind: model.Movie})
	}
	g := tale.New("i")
	w.Do(g, "")
	g.F["voyage"], g.F["isle:1"], g.F["at"] = "1", "own/mine\nmovie0\nmovie1\nmovie2", "isle:1:middle"
	if l, _ := w.Do(g, "look"); !strings.Contains(strings.Join(l.Out, " "), "girl") {
		t.Error(l.Out)
	}
	w.Isles = nil // taken away while somebody stands on it
	if l, _ := w.Do(g, "look"); len(l.Out) == 0 {
		t.Error("nowhere")
	}
}
