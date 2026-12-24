package fsx

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

var bg = context.Background()

type lab struct {
	*testing.T
	dir string
	l   *Local
	rs  []Root
}

func newLab(t *testing.T) *lab {
	x := &lab{T: t, dir: t.TempDir()}
	x.rs = []Root{{ID: "r", Path: x.dir + "/media"}}
	os.MkdirAll(x.dir+"/media/dl", 0o755)
	os.MkdirAll(x.dir+"/media/lib/A", 0o755)
	os.MkdirAll(x.dir+"/outside", 0o755)
	x.l = &Local{Roots: func() []Root { return x.rs }}
	i, _ := x.l.Info(bg)
	x.rs[0].Ident = i[0].Now
	return x
}
func (x *lab) p(s string) string { return x.dir + "/" + s }
func (x *lab) write(s, body string) string {
	if err := os.WriteFile(x.p(s), []byte(body), 0o644); err != nil {
		x.Fatal(err)
	}
	return x.p(s)
}
func (x *lab) stat(p string) Stat {
	s, _ := x.l.Stat(bg, []string{p})
	return s[0]
}
func (x *lab) want(err, target error) {
	x.Helper()
	if !errors.Is(err, target) {
		x.Fatalf("want %v, got %v", target, err)
	}
}
func (x *lab) body(p, want string) {
	x.Helper()
	b, err := os.ReadFile(p)
	if err != nil || string(b) != want {
		x.Fatalf("%s holds %q (%v), want %q", p, b, err, want)
	}
}

func TestHardlinksCopiesSparse(t *testing.T) {
	x := newLab(t)
	a := x.write("media/dl/a.mkv", "same data")
	b := x.p("media/lib/A/a.mkv")
	os.Link(a, b)
	c := x.write("media/lib/A/copy.mkv", "same data")
	d := x.write("media/lib/A/other.mkv", "SAME DATA")
	sa, sb, sc, sd := x.stat(a), x.stat(b), x.stat(c), x.stat(d)
	if sa.ID != sb.ID || sa.Nlink != 2 || sc.ID.Ino == sa.ID.Ino || sa.Alloc == 0 {
		t.Fatal("link facts are wrong", sa, sb, sc)
	}
	if ok, err := x.l.Same(bg, Pair{Keep: a, Other: c, KeepI: sa.ID, OthI: sc.ID}); !ok || err != nil {
		t.Fatal("equal copies not equal", err)
	}
	if ok, _ := x.l.Same(bg, Pair{Keep: a, Other: d, KeepI: sa.ID, OthI: sd.ID}); ok {
		t.Fatal("different files with one size called equal")
	}
	f, _ := os.Create(x.p("media/dl/sparse"))
	f.Truncate(64 << 20)
	f.Close()
	if s := x.stat(x.p("media/dl/sparse")); s.Alloc > 1<<20 || s.ID.Size != 64<<20 {
		t.Fatal("sparse file must count what it occupies", s.Alloc)
	}
	if _, err := x.l.Discard(bg, Discard{Op: "o1", Path: a, Want: sa.ID, Nlink: 2, Permanent: true}); err != nil {
		t.Fatal(err)
	}
	x.body(b, "same data")
	if s := x.stat(b); s.Nlink != 1 {
		t.Fatal("link count", s.Nlink)
	}
	es, _ := x.l.Scan(bg, "r")
	if len(es) != 4 {
		t.Fatal("scan should list 4 files and hide the bin", len(es))
	}
}

func TestBinRoundTripAndRepeat(t *testing.T) {
	x := newLab(t)
	a := x.write("media/lib/A/a.mkv", "hello")
	s := x.stat(a)
	d := Discard{Op: "op1", Path: a, Want: s.ID, Nlink: 1}
	o, err := x.l.Discard(bg, d)
	if err != nil {
		t.Fatal(err)
	}
	if o2, err := x.l.Discard(bg, d); err != nil || !o2.Already {
		t.Fatal("a repeat must be harmless", o2, err)
	}
	os.Remove(x.p("media/lib/A"))
	m := Move{Op: "op1", Bin: o.BinPath, Dest: a, Want: s.ID}
	if err := x.l.Restore(bg, m); err != nil {
		t.Fatal(err)
	}
	x.body(a, "hello")
	if err := x.l.Restore(bg, m); err != nil {
		t.Fatal("restoring twice", err)
	}
	o, _ = x.l.Discard(bg, d)
	x.write("media/lib/A/a.mkv", "newer file")
	x.want(x.l.Restore(bg, m), ErrOccupied)
	x.body(a, "newer file")
	x.body(o.BinPath, "hello")
	if err := x.l.Purge(bg, m); err != nil {
		t.Fatal(err)
	}
	if err := x.l.Purge(bg, m); err != nil {
		t.Fatal("purging twice", err)
	}
	if _, err := os.Stat(o.BinPath); err == nil {
		t.Fatal("still in bin")
	}
}

func TestAttacks(t *testing.T) {
	x := newLab(t)
	secret := x.write("outside/secret", "keep me")
	a := x.write("media/lib/A/a.mkv", "hello")
	s := x.stat(a)
	do := func(p string, id Ident) error {
		_, err := x.l.Discard(bg, Discard{Op: "atk", Path: p, Want: id})
		return err
	}
	var so unix.Stat_t
	unix.Stat(secret, &so)
	for _, p := range []string{x.dir + "/media/../outside/secret", secret, "/etc/passwd", x.dir + "/media", x.dir + "/media/lib/../../outside/secret", "relative"} {
		x.want(do(p, ident(&so)), ErrOutside)
	}
	// a link inside the root that points outside, as a file and as a folder
	os.Symlink(secret, x.p("media/lib/link"))
	x.want(do(x.p("media/lib/link"), ident(&so)), ErrSymlink)
	os.Symlink(x.p("outside"), x.p("media/lib/dirlink"))
	x.want(do(x.p("media/lib/dirlink/secret"), ident(&so)), ErrSymlink)
	es, _ := x.l.Scan(bg, "r")
	for _, e := range es {
		if e.ID.Ino == so.Ino {
			t.Fatal("scan followed a link")
		}
	}
	// swapped after the preview
	os.Rename(x.p("media/lib/A"), x.p("media/lib/B"))
	os.Symlink(x.p("outside"), x.p("media/lib/A"))
	x.write("outside/a.mkv", "hello")
	x.want(do(a, s.ID), ErrSymlink)
	x.body(x.p("outside/a.mkv"), "hello")
	os.Remove(x.p("media/lib/A"))
	os.Rename(x.p("media/lib/B"), x.p("media/lib/A"))
	x.write("media/lib/A/tmp", "HELLO")
	os.Rename(x.p("media/lib/A/tmp"), a)
	x.want(do(a, s.ID), ErrChanged)
	x.body(a, "HELLO")
	// a new hard link appeared
	s = x.stat(a)
	os.Link(a, x.p("media/dl/new"))
	_, err := x.l.Discard(bg, Discard{Op: "atk2", Path: a, Want: s.ID, Nlink: 1})
	x.want(err, ErrChanged)
	// protected and look-only folders
	x.rs[0].Protected = []string{"lib/A"}
	x.want(do(a, s.ID), ErrProtected)
	x.rs[0].Protected = nil
	x.rs[0].LookOnly = true
	x.want(do(a, s.ID), ErrLookOnly)
	x.rs[0].LookOnly = false
	// a folder is never deleted
	x.want(do(x.p("media/lib/A"), s.ID), ErrChanged)
	// bin tricks
	for _, b := range []string{"/media/lib/A/a.mkv", "/media/" + BinDir + "/../lib/a.mkv", "/media/" + BinDir + "/atk/../../x"} {
		if err := x.l.Purge(bg, Move{Bin: x.dir + b, Want: s.ID}); !errors.Is(err, ErrOutside) {
			t.Fatal(b, err)
		}
	}
	if _, err := x.l.Discard(bg, Discard{Op: "../../outside", Path: a, Want: s.ID}); !errors.Is(err, ErrOutside) {
		t.Fatal(err)
	}
	// restore through a folder that became a link to somewhere else
	o, err := x.l.Discard(bg, Discard{Op: "r1", Path: a, Want: s.ID})
	if err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(x.p("media/lib/A"))
	os.Symlink(x.p("outside"), x.p("media/lib/A"))
	os.Remove(x.p("outside/a.mkv"))
	x.want(x.l.Restore(bg, Move{Bin: o.BinPath, Dest: a, Want: s.ID}), ErrSymlink)
	if _, err := os.Stat(x.p("outside/a.mkv")); err == nil {
		t.Fatal("restore escaped")
	}
	x.want(x.l.Restore(bg, Move{Bin: o.BinPath, Dest: x.p("outside/a.mkv"), Want: s.ID}), ErrOutside)
	x.body(secret, "keep me")
}

// The disk is not mounted, or an empty folder took its place.
func TestWrongRoot(t *testing.T) {
	x := newLab(t)
	a := x.write("media/lib/A/a.mkv", "hello")
	s := x.stat(a)
	os.Rename(x.p("media"), x.p("real"))
	os.MkdirAll(x.p("media/lib/A"), 0o755)
	if _, err := x.l.Scan(bg, "r"); !errors.Is(err, ErrRoot) {
		t.Fatal("an empty stand-in folder must not scan as empty", err)
	}
	_, err := x.l.Discard(bg, Discard{Op: "a", Path: a, Want: s.ID})
	x.want(err, ErrRoot)
	i, _ := x.l.Info(bg)
	if i[0].OK || i[0].Problem == "" {
		t.Fatal("not reported")
	}
}

func TestJoin(t *testing.T) {
	x := newLab(t)
	a, b := x.write("media/dl/a", "same data"), x.write("media/lib/A/a", "same data")
	c := x.write("media/lib/A/c", "SAME DATA")
	sa, sb, sc := x.stat(a), x.stat(b), x.stat(c)
	_, err := x.l.Join(bg, Pair{Op: "j1", Keep: a, Other: c, KeepI: sa.ID, OthI: sc.ID})
	x.want(err, ErrDiffer)
	o, err := x.l.Join(bg, Pair{Op: "j2", Keep: a, Other: b, KeepI: sa.ID, OthI: sb.ID})
	if err != nil {
		t.Fatal(err)
	}
	if s := x.stat(b); s.ID.Ino != sa.ID.Ino || s.Nlink != 2 {
		t.Fatal("not joined")
	}
	x.body(o.BinPath, "same data") // the old copy waits in the bin
	os.WriteFile(b, []byte("changed!!"), 0o644)
	_, err = x.l.Join(bg, Pair{Op: "j3", Keep: a, Other: c, KeepI: sa.ID, OthI: sc.ID})
	x.want(err, ErrChanged)
}

func TestSwapRace(t *testing.T) { // someone keeps swapping the file and its folder while we delete
	x := newLab(t)
	x.write("outside/a.mkv", "precious")
	stop := make(chan bool)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				os.Rename(x.p("media/lib/A"), x.p("media/lib/Z"))
				os.Symlink(x.p("outside"), x.p("media/lib/A"))
				os.Remove(x.p("media/lib/A"))
				os.Rename(x.p("media/lib/Z"), x.p("media/lib/A"))
			}
		}
	}()
	end := time.Now().Add(2 * time.Second)
	n := 0
	for i := 0; time.Now().Before(end); i++ {
		a := x.p("media/lib/A/a.mkv")
		s := x.stat(a)
		if !s.Exists {
			f, err := unix.Open(x.p("media"), unix.O_DIRECTORY, 0)
			if err == nil {
				if d, err := walk(f, "lib/A", false); err == nil {
					if h, err := unix.Openat(d, "a.mkv", unix.O_CREAT|unix.O_EXCL|unix.O_WRONLY, 0o644); err == nil {
						unix.Close(h)
					}
					unix.Close(d)
				}
				unix.Close(f)
			}
			continue
		}
		if _, err := x.l.Discard(bg, Discard{Op: "race", Path: a, Want: s.ID, Permanent: true}); err == nil {
			n++
		}
	}
	close(stop)
	if b, err := os.ReadFile(x.p("outside/a.mkv")); err != nil || string(b) != "precious" {
		t.Fatalf("a file outside was touched: %q %v", b, err)
	}
	t.Log("deletes won during the race:", n)
}

func TestUnapprovedRoot(t *testing.T) {
	x := newLab(t)
	a := x.write("media/lib/A/a.mkv", "hello")
	s := x.stat(a)
	x.rs[0].Ident = ""
	_, err := x.l.Discard(bg, Discard{Op: "u", Path: a, Want: s.ID})
	x.want(err, ErrRoot)
	x.body(a, "hello")
}

func TestPurgeObeysLaterRules(t *testing.T) { // rules added after something went into the bin
	for _, c := range []struct {
		want error
		rule func(x *lab)
	}{
		{ErrProtected, func(x *lab) { x.rs[0].Protected = []string{"dl"} }},
		{ErrLookOnly, func(x *lab) { x.rs[0].LookOnly = true }},
		{ErrLookOnly, func(x *lab) { x.rs = append(x.rs, Root{ID: "up", Path: x.dir, LookOnly: true}) }},
	} {
		x := newLab(t)
		p := x.write("media/dl/a.mkv", "data")
		id := x.stat(p).ID
		o, err := x.l.Discard(bg, Discard{Op: "op1", Path: p, Want: id, Nlink: 1})
		bin := o.BinPath
		if err != nil {
			x.Fatal(err)
		}
		c.rule(x)
		x.want(x.l.Purge(bg, Move{Bin: bin, Dest: p, Want: id}), c.want)
		x.body(bin, "data")
	}
}

// Folders this user may not write to are known before anything starts, not when the first file refuses to move.
func TestForeignFolderIsKnownBeforehand(t *testing.T) {
	x := newLab(t)
	os.MkdirAll(x.p("media/lib/B"), 0o755)
	a, b := x.write("media/lib/A/a.mkv", "hello"), x.write("media/lib/B/b.mkv", "there")
	os.Chmod(x.p("media/lib/A"), 0o555)
	defer os.Chmod(x.p("media/lib/A"), 0o755)
	if os.Geteuid() == 0 {
		t.Skip("root may write anywhere")
	}
	look := func(what string, wa, wb bool) {
		if fa, fb := x.stat(a).Stuck != "", x.stat(b).Stuck != ""; fa != wa || fb != wb {
			t.Errorf("%s: stat says %v %v", what, fa, fb)
		}
		es, _ := x.l.Scan(bg, "r")
		for _, e := range es {
			if e.Path == a && (e.Stuck != "") != wa || e.Path == b && (e.Stuck != "") != wb {
				t.Errorf("%s: scan says %q for %s", what, e.Stuck, e.Path)
			}
		}
	}
	look("one folder", true, false)
	os.Chmod(x.p("media/lib/A"), 0o755)
	look("none", false, false)
	is, _ := x.l.Info(bg)
	top := is[0].Path
	os.Chmod(top, 0o555) // no room for a recycle bin at the top, so nothing in it can go
	look("the top", true, true)
	if is, _ = x.l.Info(bg); !is[0].Fixed {
		t.Error("the folder itself does not say so")
	}
	os.Chmod(top, 0o755)
}

// Two folders on two different disks: nothing is ever moved or joined across, and each disk has a bin of its own.
func TestTwoDisks(t *testing.T) {
	x := newLab(t)
	d, err := os.MkdirTemp("/dev/shm", "outtakarr-test-")
	if err != nil {
		t.Skip("no second disk here")
	}
	defer os.RemoveAll(d)
	x.rs = append(x.rs, Root{ID: "s", Path: d})
	is, _ := x.l.Info(bg)
	x.rs[1].Ident = is[1].Now
	a, b := x.write("media/dl/a", "same data"), d+"/a"
	os.WriteFile(b, []byte("same data"), 0o644)
	sa, sb := x.stat(a), x.stat(b)
	if sa.ID.Dev == sb.ID.Dev {
		t.Skip("both folders are on one disk here")
	}
	if is[0].Pool == is[1].Pool {
		t.Fatal("two disks counted as one", is)
	}
	if _, err := x.l.Join(bg, Pair{Op: "j", Keep: a, Other: b, KeepI: sa.ID, OthI: sb.ID}); err == nil {
		t.Fatal("joined across disks")
	}
	x.body(a, "same data")
	x.body(b, "same data")
	o, err := x.l.Discard(bg, Discard{Op: "d", Path: b, Want: sb.ID, Nlink: sb.Nlink})
	if err != nil || !strings.HasPrefix(o.BinPath, d+"/"+BinDir) {
		t.Fatal("not in its own disk's bin", o, err)
	}
	x.body(o.BinPath, "same data")
	x.body(a, "same data")
	if err := x.l.Restore(bg, Move{Bin: o.BinPath, Dest: b, Want: sb.ID}); err != nil {
		t.Fatal(err)
	}
	x.body(b, "same data")
}

// Files thrown away before the app was renamed lie in a folder with the old name. They come back from there, and the
// folder goes when the last one is out.
func TestTheOldRecycleBin(t *testing.T) {
	x := newLab(t)
	l, at := x.l, func(p string) string { return x.p("media/" + p) }
	var ids []Ident
	for _, op := range []string{"one", "two"} {
		os.MkdirAll(at(OldBin+"/"+op), 0o700)
		os.WriteFile(at(OldBin+"/"+op+"/a.mkv"), []byte(op), 0o600)
		ss, err := l.Stat(t.Context(), []string{at(OldBin + "/" + op + "/a.mkv")})
		if err != nil || !ss[0].Exists {
			t.Fatal(err, ss)
		}
		ids = append(ids, ss[0].ID)
	}
	os.WriteFile(at(OldBin+"/.ignore"), nil, 0o600)
	es, err := l.Scan(t.Context(), "r")
	if err != nil || len(es) != 0 {
		t.Fatal("what is in the bin shows up as media", err, es)
	}
	if _, err := l.Discard(t.Context(), Discard{Op: "x", Path: at(OldBin + "/one/a.mkv"), Want: ids[0]}); err == nil {
		t.Fatal("something was thrown away out of the bin")
	}
	if err := l.Restore(t.Context(), Move{Bin: at(OldBin + "/one/a.mkv"), Dest: at("a.mkv"), Want: ids[0]}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(at("a.mkv")); string(b) != "one" {
		t.Fatal("wrong file")
	}
	if err := l.Purge(t.Context(), Move{Bin: at(OldBin + "/two/a.mkv"), Dest: at("a.mkv"), Want: ids[1]}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(at(OldBin)); !os.IsNotExist(err) {
		t.Fatal("the empty folder stayed", err)
	}
	o, err := l.Discard(t.Context(), Discard{Op: "new", Path: at("a.mkv"), Want: ids[0]})
	if err != nil || o.BinPath != at(BinDir+"/new/a.mkv") {
		t.Fatal(err, o)
	}
}
