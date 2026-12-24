package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ispacecase/outtakarr/internal/core"
	"github.com/ispacecase/outtakarr/internal/store"
)

// A database from before the new name keeps everything, and is left alone while the old program still runs.
func TestSettingsMoveAlong(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("PATH", "")
	from, to := share(oldName), share(name)
	db, err := store.Open(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Put("bin", "x", core.BinItem{ID: "x", State: "here", Bin: "/m/.reclaimarr-recycle/x/a.mkv"}); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if err := os.Rename(filepath.Join(from, store.File), filepath.Join(from, store.OldFile)); err != nil {
		t.Fatal(err)
	}
	h := &home{dir: from}
	k, err := h.lock()
	if err != nil {
		t.Fatal(err)
	}
	if err := moveIn(); err != nil || exists(to) || dataDir() != from {
		t.Fatal("moved away under a running program:", err, dataDir())
	}
	k.Close()
	if err := moveIn(); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(to, store.File)) || exists(filepath.Join(to, store.OldFile)) || !isLink(from) || dataDir() != to {
		t.Fatal("not moved")
	}
	if db, err = store.Open(to); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if b := (&core.Engine{DB: db}).Bin(); len(b) != 1 || b[0].Bin != "/m/.reclaimarr-recycle/x/a.mkv" {
		t.Fatal("the recycle bin was forgotten", b)
	}
	if err := moveIn(); err != nil { // again: nothing left to do
		t.Fatal(err)
	}
}
