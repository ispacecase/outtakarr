package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/store"
)

// A backup taken here and put back somewhere else is the same setup, passwords included, and what was in the way is kept.
func TestBackupThereAndBack(t *testing.T) {
	d := t.TempDir()
	a, b, file := filepath.Join(d, "a"), filepath.Join(d, "b"), filepath.Join(d, "x.tar.gz")
	open := func(dir string) (*store.DB, *core.Engine) {
		t.Helper()
		db, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		e, err := core.NewEngine(db)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Load(t.Context()); err != nil {
			t.Fatal(err)
		}
		return db, e
	}
	db, e := open(a)
	two := 2.0
	if err := e.Change(func(s *core.Settings) error {
		s.BinDays, s.Seeding = 9, []core.SeedRule{{Tracker: "one.example", MinRatio: &two}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.SaveConn(adapter.Conn{ID: "q", Kind: "qbittorrent", Name: "Q", URL: "http://127.0.0.1:1", Secret: map[string]string{"password": "made-up-word"}}); err != nil {
		t.Fatal(err)
	}
	text := func(s core.Settings) string {
		b, _ := json.Marshal(s)
		return strings.ReplaceAll(string(b), "[]", "null")
	}
	want := text(e.Settings())
	db.Close()
	raw, _ := os.ReadFile(filepath.Join(a, "reclaimarr.db"))
	if strings.Contains(string(raw), "made-up-word") {
		t.Fatal("the password lies open in the database")
	}
	if err := backup([]string{"--data", a, file}); err != nil {
		t.Fatal(err)
	}
	if i, _ := os.Stat(file); i.Mode().Perm() != 0o600 {
		t.Fatal("others can read the backup", i.Mode())
	}
	db, _ = open(b) // something is already there
	db.Close()
	if err := restore([]string{"--data", b, file}); err != nil {
		t.Fatal(err)
	}
	db, e = open(b)
	if got := text(e.Settings()); got != want {
		t.Fatalf("settings differ:\n%s\n%s", got, want)
	}
	if cs := e.Conns(); len(cs) != 1 || cs[0].Secret["password"] != "made-up-word" {
		t.Fatal("the connection did not survive")
	}
	db.Close()
	if old, _ := filepath.Glob(b + ".before-*"); len(old) != 1 {
		t.Fatal("what was there before is gone")
	}
	// damaged, foreign and newer files change nothing
	good, _ := os.ReadFile(file)
	for n, x := range map[string][]byte{"cut": good[:len(good)/2], "foreign": []byte("hello")} {
		p := filepath.Join(d, n)
		os.WriteFile(p, x, 0o600)
		if restore([]string{"--data", b, p}) == nil {
			t.Fatal(n, "was accepted")
		}
	}
	x, _ := sql.Open("sqlite", filepath.Join(a, "reclaimarr.db"))
	x.Exec("pragma user_version=99")
	x.Close()
	if _, err := store.Open(a); err == nil || !strings.Contains(err.Error(), "newer version") {
		t.Fatal("data from a newer version was opened:", err)
	}
	db, e = open(b)
	defer db.Close()
	if text(e.Settings()) != want {
		t.Fatal("a refused restore changed something")
	}
}
