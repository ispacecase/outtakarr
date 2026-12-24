package demo

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// A manager with something smaller on offer. A download takes one look at the queue to arrive.

func (s mg) Releases(_ context.Context, t model.Title, units []string) ([]model.Release, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	size, f := int64(0), model.MFile{}
	for _, x := range t.Files {
		if len(units) == 0 || len(x.Units) > 0 && slices.Contains(units, x.Units[0]) {
			size += x.Size
			f = x
		}
	}
	n := strings.ReplaceAll(t.Name, " ", ".")
	some, few := 41, 3
	one := func(id, name, q string, size int64, res int, langs []string, seeds *int) model.Release {
		return model.Release{Conn: s.id, ID: id + t.ID, Indexer: 1, From: "Demo index", Title: n + name, Size: size, Quality: q, Resolution: res, Edition: f.Edition, Langs: langs, Seeders: seeds}
	}
	return []model.Release{
		one("a", ".2160p.BluRay.REMUX-DEMO", "Remux-2160p", size*3, 2160, f.Audio, &few),
		one("b", ".1080p.WEB-DL.x265-DEMO", "WEBDL-1080p", size*2/5, 1080, f.Audio, &some),
		one("c", ".720p.WEB-DL.x264-DEMO", "WEBDL-720p", size/5, 720, []string{"eng"}, &few),
	}, s.up()
}

func (s mg) Grab(_ context.Context, r model.Release) error {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("grab", r.Title); err != nil {
		return err
	}
	s.w.Coming = append(s.w.Coming, model.QueueItem{Conn: s.id, ID: r.ID, TitleID: r.ID[1:], DownloadID: "dl" + r.ID, Name: r.Title, State: "downloading"})
	s.w.Offers["dl"+r.ID] = r
	return s.w.After["grab"]
}

func (s mg) Queue(context.Context) ([]model.QueueItem, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	out := []model.QueueItem{}
	for i := range s.w.Coming {
		if s.w.Coming[i].Conn == s.id {
			out = append(out, s.w.Coming[i])
			s.w.Coming[i].State = "importing"
		}
	}
	return out, s.up()
}

func (s mg) Arrived(_ context.Context, t model.Title, id string) ([]model.MFile, error) {
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	r, ok := s.w.Offers[id]
	if !ok || len(t.Files) == 0 {
		return nil, errors.New("no such download")
	}
	old := t.Files[0]
	f := model.MFile{ID: "new" + old.ID, Path: path.Dir(old.Path) + "/" + r.Title + ".mkv", Size: r.Size, Quality: r.Quality, Resolution: r.Resolution, Units: old.Units, Runtime: old.Runtime, Audio: old.Audio}
	if s.w.Poor {
		f.Audio = []string{"eng"}
	}
	return []model.MFile{f}, s.up()
}

func (s mg) Place(ctx context.Context, t model.Title, id string, _ []string) error {
	fs, err := s.Arrived(ctx, t, id)
	if err != nil {
		return err
	}
	s.w.mu.Lock()
	defer s.w.mu.Unlock()
	if err := s.w.call("place", t.Name); err != nil {
		return err
	}
	f, old := fs[0], t.Files[0]
	s.w.Disk.Add(f.Path, f.Path, f.Size)
	s.w.Disk.drop(old.Path)
	for i := range s.w.TitlesL {
		if x := &s.w.TitlesL[i]; x.ID == t.ID && x.Conn == s.id {
			x.Files = []model.MFile{f}
		}
	}
	for i := range s.w.ItemsL {
		if x := &s.w.ItemsL[i]; len(x.Paths) == 1 && x.Paths[0] == old.Path {
			x.Paths, x.Sizes, x.Resolution, x.Audio, x.Runtime = []string{f.Path}, []int64{f.Size}, f.Resolution, f.Audio, f.Runtime
		}
	}
	s.w.Coming = slices.DeleteFunc(s.w.Coming, func(q model.QueueItem) bool { return q.DownloadID == id })
	return s.w.After["place"]
}
