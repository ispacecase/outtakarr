package fsx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ispacecase/outtakarr/internal/press"
)

// Press asks for a smaller version of one file. It grows in the recycle folder of the same disk, under a name of its
// own, and the original is only ever read. Putting it in the original's place is a separate step: Trade.
type Press struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Want  Ident  `json:"want"`
	Level string `json:"level"`
	Spare int64  `json:"spare"`          // free space nobody may use up for this
	Hold  bool   `json:"hold,omitempty"` // begin paused
	Look  bool   `json:"look,omitempty"` // only ask, never begin
}

// Pressed is how that is going.
type Pressed struct {
	State  string  `json:"state"` // "", working, done, failed. Empty: nothing is known about it, after a restart for example
	Part   string  `json:"part,omitempty"`
	Share  float64 `json:"share,omitempty"`
	Paused bool    `json:"paused,omitempty"`
	Err    string  `json:"err,omitempty"`
	NoGain bool    `json:"noGain,omitempty"`
	Bin    string  `json:"bin,omitempty"` // where the finished file waits
	ID     Ident   `json:"id"`
	Alloc  int64   `json:"alloc,omitempty"`
}

// Work happens in folders of its own inside the bin, which no other change may use, so clearing up after it can never
// meet a file that somebody threw away.
const (
	workshop   = "press-"
	unfinished = ".pressing"
)

// ErrFull ends the work before the drive does.
var ErrFull = errors.New("the drive was getting too full, so it was stopped and cleaned up")

type pressing struct {
	job  *press.Job
	stop context.CancelFunc
	end  chan struct{}
	out  Pressed
}

// The work outlives the question that started it, and a helper gets a new Local with every question.
var presses struct {
	sync.Mutex
	m map[string]*pressing
}

// PressName is what the smaller file will be called.
func PressName(p string) string {
	if _, keep := press.Suits(p); keep {
		return p
	}
	return strings.TrimSuffix(p, path.Ext(p)) + ".mkv"
}

func (l *Local) Studio(ctx context.Context) (press.Studio, error) { return press.Look(ctx), nil }

// open gets a file for reading after every rule has had its say, and the folder its smaller version grows in.
func (l *Local) open(p Press) (*os.File, *spot, int, error) {
	if strings.HasSuffix(p.Path, unfinished) || p.Op == "" {
		return nil, nil, -1, ErrOutside
	}
	s, err := l.spot(p.Path, false)
	if err != nil {
		return nil, nil, -1, err
	}
	st, err := check(s.dir, s.name, p.Want)
	if err != nil {
		s.close()
		return nil, nil, -1, err
	}
	fd, err := unix.Openat(s.dir, s.name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
	if err != nil {
		s.close()
		return nil, nil, -1, err
	}
	in := os.NewFile(uintptr(fd), s.name)
	var now, bin unix.Stat_t
	b := -1
	if err = unix.Fstat(fd, &now); err == nil && ident(&now) != p.Want {
		err = ErrChanged
	}
	if err == nil {
		b, err = binFor(s.root, workshop+p.Op, true)
	}
	if err == nil {
		if err = unix.Fstat(b, &bin); err == nil && bin.Dev != st.Dev {
			err = ErrOtherDisk
		}
	}
	if err != nil {
		in.Close()
		if b >= 0 {
			unix.Close(b)
			dropBin(s.root, workshop+p.Op)
		}
		s.close()
		return nil, nil, -1, err
	}
	return in, s, b, nil
}

// Taste tries a few seconds of a file, for real.
func (l *Local) Taste(ctx context.Context, p Press) (*press.Taste, error) {
	var r [8]byte
	rand.Read(r[:])
	p.Op = "try-" + hex.EncodeToString(r[:]) // never a folder that anything is in
	in, s, b, err := l.open(p)
	if err != nil {
		return nil, err
	}
	defer s.close()
	defer in.Close()
	defer func() {
		for _, n := range []string{"a.mkv", "b.mkv"} {
			unix.Unlinkat(b, n, 0)
		}
		unix.Close(b)
		dropBin(s.root, workshop+p.Op)
	}()
	return press.Try(ctx, in, p.Want.Size, p.Level, fmt.Sprintf("/proc/self/fd/%d", b))
}

// Press starts the work, or says how it is going if it was started before.
func (l *Local) Press(ctx context.Context, p Press) (Pressed, error) {
	presses.Lock()
	defer presses.Unlock()
	if x := presses.m[p.Op]; x != nil {
		o := x.out
		if o.State == "working" {
			o.Part, o.Share = x.job.Now()
			o.Paused = x.job.Paused()
		}
		return o, nil
	}
	if p.Look {
		return Pressed{}, nil
	}
	in, s, b, err := l.open(p)
	if err != nil {
		return Pressed{}, err
	}
	name := path.Base(PressName(p.Path))
	unix.Unlinkat(b, name+unfinished, 0) // from before a restart
	fd, err := unix.Openat(b, name+unfinished, unix.O_CREAT|unix.O_EXCL|unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o600)
	if err != nil {
		in.Close()
		unix.Close(b)
		s.close()
		return Pressed{}, err
	}
	work, stop := context.WithCancel(context.Background())
	x := &pressing{job: &press.Job{}, stop: stop, end: make(chan struct{}), out: Pressed{State: "working"}}
	x.job.Pause(p.Hold)
	if presses.m == nil {
		presses.m = map[string]*pressing{}
	}
	presses.m[p.Op] = x
	go func() {
		defer close(x.end)
		defer stop()
		out := os.NewFile(uintptr(fd), name)
		done, err := l.press(work, x.job, p, in, out, s, b, name)
		if err != nil {
			unix.Unlinkat(b, name+unfinished, 0)
			dropBin(s.root, workshop+p.Op)
			done = Pressed{State: "failed", Err: err.Error(), NoGain: errors.Is(err, press.ErrNoGain)}
		}
		in.Close()
		out.Close()
		unix.Close(b)
		s.close()
		presses.Lock()
		x.out = done
		presses.Unlock()
	}()
	return x.out, nil
}

func (l *Local) press(ctx context.Context, j *press.Job, p Press, in, out *os.File, s *spot, b int, name string) (Pressed, error) {
	ctx, full := context.WithCancelCause(ctx)
	defer full(nil)
	go func() { // others write to this drive too
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			var f unix.Statfs_t
			if unix.Fstatfs(int(out.Fd()), &f) == nil && int64(f.Bavail)*int64(f.Bsize) < p.Spare {
				full(ErrFull)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	if err := press.Make(ctx, j, in, out, name, p.Level); err != nil {
		if c := context.Cause(ctx); c != nil {
			err = c
		}
		return Pressed{}, err
	}
	was, err := check(s.dir, s.name, p.Want)
	if err != nil {
		return Pressed{}, err
	}
	fd := int(out.Fd())
	unix.Fchown(fd, -1, int(was.Gid)) // as far as this user may
	unix.Fchown(fd, int(was.Uid), -1)
	if err := unix.Fchmod(fd, was.Mode&0o777); err != nil {
		return Pressed{}, err
	}
	if err := out.Sync(); err != nil {
		return Pressed{}, err
	}
	if err := rename(b, name+unfinished, b, name); err != nil {
		return Pressed{}, err
	}
	unix.Fsync(b)
	now, err := statAt(b, name)
	if err != nil {
		return Pressed{}, err
	}
	return Pressed{State: "done", Bin: clean(s.r.Path) + "/" + BinDir + "/" + workshop + p.Op + "/" + name, ID: ident(&now), Alloc: now.Blocks * 512}, nil
}

// Steer pauses, continues or ends the work: "pause", "go" or "stop". Stopping leaves nothing behind, except that a
// finished file is the caller's to throw away.
func (l *Local) Steer(ctx context.Context, op, do string) error {
	presses.Lock()
	x := presses.m[op]
	presses.Unlock()
	if x == nil {
		if do == "stop" {
			return l.sweep(op)
		}
		return nil
	}
	switch do {
	case "pause", "go":
		x.job.Pause(do == "pause")
	case "stop":
		x.stop()
		select {
		case <-x.end:
		case <-ctx.Done():
			return Unsure{ctx.Err()}
		}
		presses.Lock()
		delete(presses.m, op)
		presses.Unlock()
	}
	return nil
}

// sweep removes what a crash left half made. Only names this work gives are touched.
func (l *Local) sweep(op string) error {
	for _, r := range l.Roots() {
		if r.LookOnly {
			continue
		}
		root, err := openRoot(r)
		if err != nil {
			continue
		}
		if b, err := binFor(root, workshop+op, false); err == nil {
			d, _ := unix.Dup(b)
			f := os.NewFile(uintptr(d), op)
			ns, _ := f.Readdirnames(-1)
			f.Close()
			for _, n := range ns {
				if strings.HasSuffix(n, unfinished) {
					unix.Unlinkat(b, n, 0)
				}
			}
			unix.Close(b)
			dropBin(root, workshop+op)
		}
		unix.Close(root)
	}
	return nil
}

// Trade makes a file in the bin and one outside change places in a single step, so there is always one there. Keep is
// the one in the bin. Doing it twice puts everything back.
func (l *Local) Trade(ctx context.Context, p Pair) (Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := Outcome{BinPath: p.Keep}
	r, op, name, err := l.inBin(p.Keep)
	if err != nil {
		return Outcome{}, err
	}
	o, err := l.spot(p.Other, false)
	if err != nil {
		return Outcome{}, err
	}
	defer o.close()
	if o.r.ID != r.ID {
		return Outcome{}, ErrOutside
	}
	b, err := binFor(o.root, op, false)
	if err != nil {
		return Outcome{}, err
	}
	defer unix.Close(b)
	if _, err := check(b, name, p.OthI); err == nil {
		if _, err := check(o.dir, o.name, p.KeepI); err == nil {
			out.Already = true
			return out, nil
		}
	}
	if _, err := check(b, name, p.KeepI); err != nil {
		return Outcome{}, err
	}
	if _, err := check(o.dir, o.name, p.OthI); err != nil {
		return Outcome{}, err
	}
	swap := func() error { return unix.Renameat2(b, name, o.dir, o.name, unix.RENAME_EXCHANGE) }
	if err := swap(); err != nil {
		if errors.Is(err, unix.EXDEV) {
			return Outcome{}, ErrOtherDisk
		}
		return Outcome{}, fmt.Errorf("this disk cannot swap files safely: %w", err)
	}
	_, e1 := check(b, name, p.OthI) // somebody may have been faster
	_, e2 := check(o.dir, o.name, p.KeepI)
	if e1 != nil || e2 != nil {
		if err := swap(); err != nil {
			return out, Unsure{err}
		}
		return Outcome{}, ErrChanged
	}
	unix.Fsync(b)
	unix.Fsync(o.dir)
	return out, nil
}
