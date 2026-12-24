package core

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// A program in a container says "/data/library/movies" for a folder this machine calls something else. Reclaimarr
// knows which files that program sees in there, so it can look for the folder that really holds them.

// Usual is where media tends to live, next to the user's own home folder.
var Usual = []string{"/mnt", "/media", "/srv", "/data", "/storage", "/volume1", "/volume2", "/home"}

// sought remembers the last search, since the page asks again while it waits.
type sought struct {
	sync.Mutex
	key string
	got map[string]string
}

func (e *Engine) seek(seen map[string][]string) map[string]string {
	e.sought.Lock()
	defer e.sought.Unlock()
	if k := fmt.Sprint(seen); k != e.sought.key {
		e.sought.key, e.sought.got = k, seek(e.Seek, seen)
	}
	return e.sought.got
}

const seekDirs = 40000 // enough for any sane machine, and it stops a strange one from taking all day

// seek finds, for every far folder, the local one that holds the most of its known files. seen holds paths inside it.
func seek(from []string, seen map[string][]string) map[string]string {
	byName := map[string][]string{}
	for p := range seen {
		byName[path.Base(p)] = append(byName[path.Base(p)], p)
	}
	found, best, left := map[string]string{}, map[string]int{}, seekDirs
	done := map[string]bool{}
	var walk func(d string, deep int)
	walk = func(d string, deep int) {
		if left--; left < 0 || done[d] {
			return
		}
		done[d] = true
		for _, p := range byName[path.Base(d)] {
			n := 0
			for _, f := range seen[p] {
				if i, err := os.Lstat(filepath.Join(d, f)); err == nil && i.Mode().IsRegular() {
					n++
				}
			}
			switch {
			case n > best[p]:
				best[p], found[p] = n, d
			case n > 0 && n == best[p] && !sameDir(d, found[p]):
				found[p] = "" // a copy, such as a backup, looks just like it: only the owner can say which
			}
		}
		if deep == 0 {
			return
		}
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), "@") && e.Name() != "node_modules" { // links are never followed
				walk(filepath.Join(d, e.Name()), deep-1)
			}
		}
	}
	for _, d := range from {
		walk(filepath.Clean(d), 6)
	}
	return found
}

func sameDir(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// sameTail turns two names of one folder into the shortest rule that explains both: /data/tv and /mnt/disk/tv
// differ only in /data and /mnt/disk.
func sameTail(far, near string) model.Mapping {
	for path.Base(far) == path.Base(near) && strings.Count(far, "/") > 1 && strings.Count(near, "/") > 1 {
		far, near = path.Dir(far), path.Dir(near)
	}
	return model.Mapping{Remote: far, Local: near}
}
