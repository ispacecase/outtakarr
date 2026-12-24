package helper

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ispacecase/reclaimarr/internal/fsx"
)

var bg = context.Background()

func TestHelperKeepsItsOwnLimits(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	media, photos, private := top+"/media", top+"/media/photos", top+"/private"
	for _, d := range []string{media, photos, private} {
		os.MkdirAll(d, 0o755)
		os.WriteFile(d+"/a.bin", bytes.Repeat([]byte("x"), 9000), 0o644)
	}
	os.Symlink(private, media+"/sneaky")
	s := &Server{Key: NewKey(), Allowed: []Allow{{Path: media}, {Path: photos, Look: true}}}
	var body, head = []byte{}, http.Header{}
	cut := false
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		head = r.Header.Clone()
		r.Body = io.NopCloser(bytes.NewReader(body))
		if cut {
			s.ServeHTTP(httptest.NewRecorder(), r)
			panic(http.ErrAbortHandler) // it was done, but the answer is lost
		}
		s.ServeHTTP(w, r)
	}))
	defer h.Close()
	roots := []fsx.Root{{ID: "m", Path: media}, {ID: "p", Path: private}, {ID: "s", Path: media + "/sneaky"}, {ID: "up", Path: media + "/../private"}, {ID: "all", Path: "/"}}
	m, _ := Dial(h.URL, s.Key, func() []fsx.Root { return roots })
	is, err := m.Info(bg)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range is {
		t.Logf("%-4s ok=%v %s", i.ID, i.OK, i.Problem)
		if strings.Contains(i.Problem, "not told to allow") == (i.ID == "m") {
			t.Error("wrong answer for", i.Path)
		}
		if i.ID == "m" {
			roots[0].Ident = i.Now
		}
	}
	es, err := m.Scan(bg, "m")
	if err != nil || len(es) < 2 {
		t.Fatal(err, es)
	}
	find := func(p string) fsx.Entry {
		ss, err := m.Stat(bg, []string{p})
		if err != nil || len(ss) != 1 {
			t.Fatal(err)
		}
		return ss[0].Entry
	}
	for _, p := range []string{private + "/a.bin", media + "/sneaky/a.bin", media + "/../private/a.bin", "/etc/passwd"} {
		ss, err := m.Stat(bg, []string{p})
		if err == nil && len(ss) > 0 && ss[0].Exists {
			t.Error("it saw", p)
		}
		if _, err := m.Discard(bg, fsx.Discard{Op: "op-x", Path: p, Permanent: true, Nlink: 1}); err == nil {
			t.Error("it removed", p)
		}
	}
	x := find(photos + "/a.bin")
	if _, err := m.Discard(bg, fsx.Discard{Op: "op-1", Path: x.Path, Want: x.ID, Nlink: 1}); !errors.Is(err, fsx.ErrProtected) && !errors.Is(err, fsx.ErrLookOnly) {
		t.Error("a look-only folder was changed", err)
	}
	x = find(media + "/a.bin")
	d := fsx.Discard{Op: "op-2", Path: x.Path, Want: x.ID, Nlink: 1, Permanent: true}
	s.Bin = true
	if _, err := m.Discard(bg, d); err == nil || !strings.Contains(err.Error(), "for good") {
		t.Error("never-delete was ignored", err)
	}
	d.Permanent = false
	cut = true
	_, err = m.Discard(bg, d)
	if u := (fsx.Unsure{}); !errors.As(err, &u) {
		t.Error("a lost answer has to be unsure", err)
	}
	cut = false
	o, err := m.Discard(bg, d) // asking again does not do it twice
	if err != nil || !o.Already || o.BinPath == "" {
		t.Error("the repeat went wrong", o, err)
	}
	if err := m.Purge(bg, fsx.Move{Op: "op-2", Bin: o.BinPath, Want: d.Want}); err == nil {
		t.Error("purged although never-delete is on")
	}
	if err := m.Restore(bg, fsx.Move{Op: "op-2", Bin: o.BinPath, Dest: x.Path, Want: d.Want}); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(x.Path); err != nil {
		t.Error("not put back")
	}

	// a stranger, a changed message and a repeated one
	if _, err := (&Remote{URL: m.URL, Key: NewKey(), Roots: m.Roots}).Info(bg); err == nil || !strings.Contains(err.Error(), "said no") {
		t.Error("a wrong key was accepted", err)
	}
	send := func(b []byte) int {
		r, _ := http.NewRequest("POST", m.URL, bytes.NewReader(b))
		r.Header = head.Clone()
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return a.StatusCode
	}
	m.Info(bg)
	b := body
	if c := send(b); c != 401 {
		t.Error("a repeated message was accepted", c)
	}
	if c := send(bytes.Replace(b, []byte("info"), []byte("scan"), 1)); c != 401 {
		t.Error("a changed message was accepted", c)
	}
	if bytes.Contains(b, []byte(s.Key)) || strings.Contains(strings.Join(head.Values("X-Sign"), ""), s.Key) {
		t.Error("the key itself travelled")
	}
}

// A helper that comes back with another disk mounted where the media was is not believed, and nothing is removed.
func TestHelperComesBackWithAnotherDisk(t *testing.T) {
	top, _ := filepath.EvalSymlinks(t.TempDir())
	media := top + "/media"
	os.MkdirAll(media, 0o755)
	os.WriteFile(media+"/a.bin", []byte("mine"), 0o644)
	s := &Server{Key: NewKey(), Allowed: []Allow{{Path: media}}}
	h := httptest.NewServer(s)
	roots := []fsx.Root{{ID: "m", Path: media}}
	at := h.URL
	m, _ := Dial(at, s.Key, func() []fsx.Root { return roots })
	is, err := m.Info(bg)
	if err != nil {
		t.Fatal(err)
	}
	roots[0].Ident = is[0].Now
	es, err := m.Scan(bg, "m")
	if err != nil || len(es) == 0 {
		t.Fatal(err)
	}
	st, _ := m.Stat(bg, []string{media + "/a.bin"})
	h.Close() // out of reach
	if _, err := m.Scan(bg, "m"); err == nil {
		t.Fatal("a helper that is gone gave an answer")
	}
	if _, err := m.Discard(bg, fsx.Discard{Op: "op-1", Path: media + "/a.bin", Want: st[0].ID, Nlink: 1}); err == nil {
		t.Fatal("removed through a helper that is gone")
	}
	os.Rename(media, top+"/unplugged")
	os.MkdirAll(media, 0o755)
	os.WriteFile(media+"/a.bin", []byte("else"), 0o644) // the same name, on what is now another disk
	h = httptest.NewServer(&Server{Key: s.Key, Allowed: s.Allowed})
	defer h.Close()
	m, _ = Dial(h.URL, s.Key, func() []fsx.Root { return roots })
	if is, err = m.Info(bg); err != nil || is[0].OK {
		t.Fatal("another disk passed for the old one", err, is)
	}
	t.Log(is[0].Problem)
	if es, err := m.Scan(bg, "m"); err == nil {
		t.Fatal("it was read as if nothing had happened", es)
	}
	if _, err := m.Discard(bg, fsx.Discard{Op: "op-2", Path: media + "/a.bin", Want: st[0].ID, Nlink: 1}); err == nil {
		t.Fatal("a file on the other disk was removed")
	}
	if b, _ := os.ReadFile(media + "/a.bin"); string(b) != "else" {
		t.Fatal("it was touched")
	}
}
