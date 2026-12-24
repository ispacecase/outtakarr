package fsx

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/press"
)

func (x *lab) binned(name, body string) (string, Ident) {
	os.MkdirAll(x.p("media/"+BinDir+"/op1"), 0o700)
	x.write("media/"+BinDir+"/op1/"+name, body)
	p := x.p("media/" + BinDir + "/op1/" + name)
	return p, x.stat(p).ID
}

func TestTrade(t *testing.T) {
	x := newLab(t)
	old := x.write("media/lib/A/a.mkv", "the big one")
	other := x.p("media/dl/a.mkv")
	os.Link(old, other)
	was := x.stat(old).ID
	bin, id := x.binned("a.mkv", "small")
	pair := Pair{Op: "op2", Keep: bin, Other: old, KeepI: id, OthI: was}
	for range 2 { // asked twice, done once
		if o, err := x.l.Trade(bg, pair); err != nil || o.BinPath != bin {
			t.Fatal(o, err)
		}
		x.body(old, "small")
		x.body(bin, "the big one")
		x.body(other, "the big one")
	}
	back := Pair{Op: "op3", Keep: bin, Other: old, KeepI: was, OthI: id}
	if _, err := x.l.Trade(bg, back); err != nil {
		t.Fatal(err)
	}
	x.body(old, "the big one")
	x.body(bin, "small")

	// none of these may change a thing
	x.rs[0].LookOnly = true
	_, err := x.l.Trade(bg, pair)
	x.want(err, ErrLookOnly)
	x.rs[0].LookOnly = false
	x.rs[0].Protected = []string{"lib"}
	_, err = x.l.Trade(bg, pair)
	x.want(err, ErrProtected)
	x.rs[0].Protected = nil
	for _, p := range []Pair{
		{Keep: x.p("media/dl/a.mkv"), Other: old, KeepI: was, OthI: was},                      // not in the bin
		{Keep: bin, Other: x.p("outside/a.mkv"), KeepI: id, OthI: was},                        // outside
		{Keep: bin, Other: bin, KeepI: id, OthI: id},                                          // the bin itself
		{Keep: x.p("media/" + BinDir + "/../lib/A/a.mkv"), Other: old, KeepI: was, OthI: was}, // a path with a trick in it
	} {
		_, err = x.l.Trade(bg, p)
		x.want(err, ErrOutside)
	}
	wrong := pair
	wrong.OthI.Size++
	_, err = x.l.Trade(bg, wrong)
	x.want(err, ErrChanged)
	wrong = pair
	wrong.KeepI.Mtime++
	_, err = x.l.Trade(bg, wrong)
	x.want(err, ErrChanged)
	os.Remove(old)
	os.Symlink(x.write("outside/precious", "mine"), old)
	_, err = x.l.Trade(bg, pair)
	x.want(err, ErrSymlink)
	x.body(x.p("outside/precious"), "mine")
	x.body(bin, "small")
}

// The rest needs ffmpeg on the machine that runs the test.
func (x *lab) film(p string) Ident {
	if s := press.Look(bg); !s.Ready {
		x.Skip(s.Why)
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=24:d=30", "-f", "lavfi", "-i", "sine=440:d=30", "-c:v", "libx264", "-qp", "8", "-preset", "ultrafast", "-f", "matroska", p).CombinedOutput(); err != nil {
		x.Fatalf("%v %s", err, out)
	}
	return x.stat(p).ID
}

func (x *lab) wait(p Press) Pressed {
	for range 600 {
		o, err := x.l.Press(bg, p)
		if err != nil {
			x.Fatal(err)
		}
		if o.State != "working" {
			return o
		}
		time.Sleep(100 * time.Millisecond)
	}
	x.Fatal("it never ended")
	return Pressed{}
}

func (x *lab) binEmpty() {
	x.Helper()
	ds, _ := os.ReadDir(x.p("media/" + BinDir))
	for _, d := range ds {
		if d.IsDir() {
			fs, _ := os.ReadDir(x.p("media/" + BinDir + "/" + d.Name()))
			x.Errorf("left behind: %s %v", d.Name(), fs)
		}
	}
}

func TestPress(t *testing.T) {
	x := newLab(t)
	a := x.p("media/lib/A/a film's [2160p] \"name\" ünï.avi")
	id := x.film(a)
	os.Chmod(a, 0o664)
	before, _ := os.ReadFile(a)

	if s, err := x.l.Taste(bg, Press{Op: "taste", Path: a, Want: id, Level: press.Same}); err != nil || s.Size <= 0 || s.Size >= id.Size {
		t.Fatal(s, err)
	}
	x.binEmpty()

	p := Press{Op: "op1", Path: a, Want: id, Level: press.Same}
	o := x.wait(p)
	if o.State != "done" || !strings.HasSuffix(o.Bin, "ünï.mkv") || o.ID.Size >= id.Size {
		t.Fatalf("%+v", o)
	}
	if s, _ := os.Stat(o.Bin); s.Mode().Perm() != 0o664 {
		t.Error("the new file may be read by others than the old one", s.Mode())
	}
	if after, _ := os.ReadFile(a); string(after) != string(before) {
		t.Fatal("the original was touched")
	}
	x.l.Steer(bg, "op1", "stop") // forgotten, but a finished file is not thrown away behind anyone's back
	if !x.stat(o.Bin).Exists {
		t.Fatal("the finished file is gone")
	}
	if err := x.l.Purge(bg, Move{Bin: o.Bin, Want: o.ID}); err != nil {
		t.Fatal(err)
	}
	x.binEmpty()

	// stopped half way
	p.Op = "op2"
	x.l.Press(bg, p)
	x.l.Steer(bg, "op2", "pause")
	if o, _ := x.l.Press(bg, p); !o.Paused {
		t.Error("not paused")
	}
	if err := x.l.Steer(bg, "op2", "stop"); err != nil {
		t.Fatal(err)
	}
	x.binEmpty()

	// after a crash
	os.MkdirAll(x.p("media/"+BinDir+"/press-op3"), 0o700)
	x.write("media/"+BinDir+"/press-op3/a.mkv"+unfinished, "half")
	if err := x.l.Steer(bg, "op3", "stop"); err != nil {
		t.Fatal(err)
	}
	x.binEmpty()

	// what somebody threw away is safe from all of this, whatever it is called and whatever number is asked for
	os.MkdirAll(x.p("media/"+BinDir+"/op7"), 0o700)
	for _, n := range []string{"a.mkv", "b.mkv", "a.mkv" + unfinished} {
		x.write("media/"+BinDir+"/op7/"+n, "mine")
	}
	x.l.Taste(bg, Press{Op: "op7", Path: a, Want: id, Level: press.Same})
	x.l.Steer(bg, "op7", "stop")
	for _, n := range []string{"a.mkv", "b.mkv", "a.mkv" + unfinished} {
		x.body(x.p("media/"+BinDir+"/op7/"+n), "mine")
	}
	os.RemoveAll(x.p("media/" + BinDir + "/op7"))
	_, err := x.l.Discard(bg, Discard{Op: workshop + "op1", Path: a, Want: id})
	x.want(err, ErrOutside)
	_, err = x.l.Hold(bg, Discard{Op: workshop + "op1", Path: a, Want: id})
	x.want(err, ErrOutside)

	// a drive that fills up
	p.Op, p.Spare = "op4", 1<<60
	if o := x.wait(p); o.State != "failed" || o.Err != ErrFull.Error() {
		t.Errorf("%+v", o)
	}
	x.binEmpty()

	// the original changes meanwhile
	p.Op, p.Spare = "op5", 0
	x.l.Press(bg, p)
	os.Chtimes(a, time.Now(), time.Unix(1, 0))
	if o := x.wait(p); o.State != "failed" || o.Err != ErrChanged.Error() {
		t.Errorf("%+v", o)
	}
	x.binEmpty()
	p.Op = "op6"
	_, err = x.l.Press(bg, p)
	x.want(err, ErrChanged)
	x.rs[0].LookOnly = true
	_, err = x.l.Press(bg, p)
	x.want(err, ErrLookOnly)
	x.binEmpty()
}
