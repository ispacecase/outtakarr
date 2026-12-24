package demo

import (
	"context"
	"path"
	"time"

	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/press"
)

// Making things smaller on an imaginary disk: it takes a while, can be paused, and gives a smaller file.

type pressing struct {
	p      fsx.Press
	begun  time.Time
	spent  time.Duration
	paused bool
	out    fsx.Pressed
}

func (d *Disk) Studio(context.Context) (press.Studio, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	return press.Studio{Ready: d.w.NoPress == "", Why: d.w.NoPress, With: "the graphics card", Card: true}, nil
}

// less is what comes out: some things shrink well, some hardly.
func less(p fsx.Press) int64 {
	part := 34 + int64(p.Want.Ino%23)
	if p.Level == press.Small {
		part = part * 6 / 10
	}
	return p.Want.Size * part / 100
}

func (d *Disk) Taste(ctx context.Context, p fsx.Press) (*press.Taste, error) {
	d.w.mu.Lock()
	n := d.Files[p.Path]
	takes := d.w.Takes
	d.w.mu.Unlock()
	if n == nil {
		return nil, fsx.ErrGone
	}
	if n.id != p.Want {
		return nil, fsx.ErrChanged
	}
	select {
	case <-time.After(takes / 20):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	size := less(p)
	if d.w.Stubborn {
		size = p.Want.Size
	}
	return &press.Taste{Size: size, Secs: float64(p.Want.Size) / 60e6, Length: 6000, Like: .97, With: "the graphics card", Codec: "h264", Sound: 2, Subs: 3}, nil
}

func (d *Disk) Press(_ context.Context, p fsx.Press) (fsx.Pressed, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	x := d.presses[p.Op]
	if x == nil && p.Look {
		return fsx.Pressed{}, nil
	}
	if x == nil {
		if err := d.w.call("press", p.Path); err != nil {
			return fsx.Pressed{}, err
		}
		if n := d.Files[p.Path]; n == nil {
			return fsx.Pressed{}, fsx.ErrGone
		} else if n.id != p.Want {
			return fsx.Pressed{}, fsx.ErrChanged
		}
		if d.presses == nil {
			d.presses = map[string]*pressing{}
		}
		x = &pressing{p: p, begun: time.Now(), paused: p.Hold, out: fsx.Pressed{State: "working"}}
		d.presses[p.Op] = x
	}
	if x.out.State != "working" {
		return x.out, nil
	}
	spent := x.spent
	if !x.paused {
		spent += time.Since(x.begun)
	}
	share := 1.0
	if d.w.Takes > 0 {
		share = min(1, float64(spent)/float64(d.w.Takes))
	}
	x.out.Paused, x.out.Part, x.out.Share = x.paused, "pressing", share/.8
	if share > .8 {
		x.out.Part, x.out.Share = "checking", (share-.8)/.2
	}
	if share < 1 || x.paused {
		return x.out, nil
	}
	old := d.Files[p.Path]
	switch {
	case d.w.Spoils != "":
		x.out = fsx.Pressed{State: "failed", Err: d.w.Spoils}
	case d.w.Stubborn:
		x.out = fsx.Pressed{State: "failed", Err: press.ErrNoGain.Error(), NoGain: true}
	case old == nil || old.id != p.Want:
		x.out = fsx.Pressed{State: "failed", Err: fsx.ErrChanged.Error()}
	default:
		r, _ := d.root(p.Path)
		bin := r.Path + "/" + fsx.BinDir + "/press-" + p.Op + "/" + path.Base(fsx.PressName(p.Path))
		d.next++
		n := &inode{id: fsx.Ident{Dev: old.id.Dev, Ino: d.next, Size: less(p), Mtime: 2}, alloc: less(p), nlink: 1, pool: old.pool, body: "smaller " + old.body}
		d.Files[bin] = n
		d.Free[n.pool] -= n.alloc
		x.out = fsx.Pressed{State: "done", Bin: bin, ID: n.id, Alloc: n.alloc}
	}
	return x.out, nil
}

// Forget is what a restart of the app does to work that was going on.
func (d *Disk) Forget() { d.w.mu.Lock(); d.presses = nil; d.w.mu.Unlock() }

func (d *Disk) Steer(_ context.Context, op, do string) error {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	d.w.call("steer", op+" "+do)
	x := d.presses[op]
	switch {
	case x == nil:
	case do == "stop":
		delete(d.presses, op)
	case do == "pause" && !x.paused:
		x.paused, x.spent = true, x.spent+time.Since(x.begun)
	case do == "go" && x.paused:
		x.paused, x.begun = false, time.Now()
	}
	return nil
}

func (d *Disk) Trade(_ context.Context, p fsx.Pair) (fsx.Outcome, error) {
	d.w.mu.Lock()
	defer d.w.mu.Unlock()
	if err := d.w.call("trade", p.Other); err != nil {
		return fsx.Outcome{}, err
	}
	a, b := d.Files[p.Keep], d.Files[p.Other]
	switch {
	case a == nil || b == nil:
		return fsx.Outcome{}, fsx.ErrGone
	case a.id == p.OthI && b.id == p.KeepI:
		return fsx.Outcome{BinPath: p.Keep, Already: true}, nil
	case a.id != p.KeepI || b.id != p.OthI:
		return fsx.Outcome{}, fsx.ErrChanged
	}
	d.Files[p.Keep], d.Files[p.Other] = b, a
	d.w.noticed(p.Other, a)
	return fsx.Outcome{BinPath: p.Keep}, d.w.After["trade"]
}

// noticed: managers and players see that the file at a place is another one, the way a rescan would tell them.
func (w *World) noticed(p string, n *inode) {
	for i := range w.TitlesL {
		for f := range w.TitlesL[i].Files {
			if x := &w.TitlesL[i].Files[f]; x.Path == p {
				x.Size = n.id.Size
			}
		}
	}
	for i := range w.ItemsL {
		for k, q := range w.ItemsL[i].Paths {
			if q == p && k < len(w.ItemsL[i].Sizes) {
				w.ItemsL[i].Sizes[k] = n.id.Size
			}
		}
	}
}
