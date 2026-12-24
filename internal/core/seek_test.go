package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSeek(t *testing.T) {
	h := t.TempDir()
	put := func(p string) {
		os.MkdirAll(filepath.Dir(filepath.Join(h, p)), 0o755)
		os.WriteFile(filepath.Join(h, p), nil, 0o600)
	}
	put("disk/media/library/movies/Charade (1963)/Charade.mkv")
	put("disk/media/library/tv/Lucy/s01e01.mkv")
	put("elsewhere/movies/other.mkv") // right name, wrong files
	put("disk/backup/tv/Lucy/s01e01.mkv")
	seen := map[string][]string{"/data/library/movies": {"Charade (1963)/Charade.mkv", "Gone/gone.mkv"}, "/data/library/tv": {"Lucy/s01e01.mkv"}, "/data/library/music": {"a/b.flac"}}
	got := seek([]string{h}, seen)
	if got["/data/library/movies"] != h+"/disk/media/library/movies" {
		t.Error("movies", got)
	}
	if got["/data/library/tv"] != "" {
		t.Error("a backup looks the same, so it must not guess", got)
	}
	if got["/data/library/music"] != "" {
		t.Error("nothing holds these", got)
	}
	os.RemoveAll(h + "/disk/backup")
	os.Symlink(h+"/disk/media/library/tv", h+"/elsewhere/tv")
	if got = seek([]string{h, h + "/disk"}, seen); got["/data/library/tv"] != h+"/disk/media/library/tv" {
		t.Error("tv", got)
	}
	if m := sameTail("/data/library/movies", h+"/disk/media/library/movies"); m.Remote != "/data" || m.Local != h+"/disk/media" {
		t.Error(m)
	}
}
