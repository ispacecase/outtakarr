package server

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ispacecase/outtakarr/internal/tale"
)

// IsleMost is how long one island may be.
const IsleMost = 64 << 10

// Isles reads the islands somebody keeps in a folder of their own, and says what is wrong with the others.
func Isles(dir string) (out []*tale.Isle, wrong []error) {
	fs, _ := os.ReadDir(dir)
	for _, f := range fs {
		if len(out) == 200 || !f.Type().IsRegular() || !strings.HasSuffix(f.Name(), ".txt") {
			continue
		}
		if i, err := f.Info(); err != nil || i.Size() > IsleMost {
			wrong = append(wrong, fmt.Errorf("%s is too long for an island", f.Name()))
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		var x *tale.Isle
		if err == nil {
			x, err = tale.ReadIsle("own/"+strings.TrimSuffix(f.Name(), ".txt"), string(b))
		}
		if err != nil {
			wrong = append(wrong, fmt.Errorf("%s: %w", f.Name(), err))
			continue
		}
		out = append(out, x)
	}
	return
}
