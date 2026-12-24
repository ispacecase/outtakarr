package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/fsx"
)

// PinWatch is how long files are watched after a program that cannot promise to keep them let go.
var PinWatch = 5 * time.Second

// pinned removes a download whose program might delete the files too. Every file first gets a second name in the
// recycle bin, which costs no space. If the program deletes any of them they are put straight back, and the
// step reports it. A crash in between leaves the second names in the recycle bin, where they can be restored.
func (e *Engine) pinned(ctx context.Context, op *Op, s *Step, remove func(context.Context) error) error {
	f := e.FS(s.Host)
	if f == nil {
		return errors.New("the files cannot be held, so the download was not removed")
	}
	ss, err := f.Stat(ctx, s.Paths)
	if err != nil {
		return err
	}
	now := e.Clock()
	var pins []BinItem
	release := func() {
		for _, b := range pins {
			if f.Purge(context.WithoutCancel(ctx), fsx.Move{Bin: b.Bin, Dest: b.Path, Want: b.Want}) == nil {
				e.DB.Del("bin", b.ID)
			}
		}
	}
	for i, y := range ss {
		if !y.Exists {
			release()
			return errors.New("one of its files is not there any more")
		}
		id := fmt.Sprintf("%s-%s-hold%d", op.ID, s.ID, i+1)
		b := BinItem{ID: id, Op: op.ID, Host: s.Host, Path: s.Paths[i], Shown: base(s.Paths[i]), Title: s.Name, Want: y.ID, Alloc: y.Alloc, At: now, Expires: now.Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour), State: "moving", Hold: true}
		if r := rootFor(&World{Roots: e.oldRoots()}, s.Host, b.Path); r != nil {
			b.Bin = strings.TrimRight(r.Path, "/") + "/" + fsx.BinDir + "/" + id + "/" + base(b.Path)
		}
		if err := e.DB.Put("bin", id, b); err != nil {
			release()
			return err
		}
		o, err := f.Hold(ctx, fsx.Discard{Op: id, Path: b.Path, Want: y.ID})
		if err != nil {
			e.DB.Del("bin", id)
			release()
			return fmt.Errorf("the files could not be held, so the download was not removed: %w", err)
		}
		b.Bin, b.State = o.BinPath, "here"
		e.DB.Put("bin", id, b)
		pins = append(pins, b)
	}
	err = remove(adapter.Pinned(ctx))
	if err != nil && !errors.As(err, new(adapter.Unsure)) {
		release()
		return err
	}
	saved := map[string]bool{}
	for end := time.Now().Add(PinWatch); ; time.Sleep(250 * time.Millisecond) {
		now, e2 := f.Stat(ctx, s.Paths)
		if e2 != nil { // cannot look: the second names stay where they are
			return adapter.Unsure{Err: e2}
		}
		for i, y := range now {
			if !y.Exists && y.Err == "" {
				if e3 := f.Restore(ctx, fsx.Move{Bin: pins[i].Bin, Dest: pins[i].Path, Want: pins[i].Want}); e3 != nil {
					return fmt.Errorf("the program deleted %s, and it could not be put back by itself (%w). It is safe in the recycle bin", pins[i].Shown, e3)
				}
				saved[pins[i].ID] = true
				e.DB.Del("bin", pins[i].ID)
			}
		}
		if len(saved) > 0 || time.Now().After(end) {
			break
		}
	}
	if len(saved) > 0 {
		var keep []BinItem
		for _, b := range pins {
			if !saved[b.ID] {
				keep = append(keep, b)
			}
		}
		pins = keep
		release()
		return fmt.Errorf("that server deleted %d file(s) along with the download. They were put straight back, and the cleanup stopped there", len(saved))
	}
	release()
	return err
}
