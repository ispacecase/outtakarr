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

// PinWatch is how long a removal waits to see whether the files are left alone; PinKeep is how long the extra
// names stay after that, in case something on the server runs later.
var (
	PinWatch = 5 * time.Second
	PinKeep  = 24 * time.Hour
)

func pinKey(host string, i fsx.Ident) string { return fmt.Sprintf("%s|%d|%d", host, i.Dev, i.Ino) }

// pinned removes a download whose program will not say whether it deletes the files too. Every file first gets a
// second name in the recycle bin, which costs no space. If the program deletes any of them they are put straight
// back and the step reports it. The second names stay for a day, are checked again, and only then let go.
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
	undo := func() { // the removal never happened
		for _, b := range pins {
			e.letGo(context.WithoutCancel(ctx), f, b)
		}
	}
	for i, y := range ss {
		if !y.Exists || y.Err != "" {
			undo()
			return errors.New("one of its files is not there any more, or cannot be read")
		}
		id := fmt.Sprintf("%s-%s-hold%d", op.ID, s.ID, i+1)
		b := BinItem{ID: id, Op: op.ID, Host: s.Host, Path: s.Paths[i], Shown: showPath(&World{Roots: e.oldRoots()}, s.Host, s.Paths[i]), Title: s.Name, Key: s.Title, Want: y.ID, Alloc: y.Alloc, At: now, Expires: now.Add(PinKeep), State: "moving", Hold: true, Pin: true}
		if r := rootFor(&World{Roots: e.oldRoots()}, s.Host, b.Path); r != nil {
			b.Bin = strings.TrimRight(r.Path, "/") + "/" + fsx.BinDir + "/" + id + "/" + base(b.Path)
		}
		if err := e.DB.Put("bin", id, b); err != nil {
			undo()
			return err
		}
		o, err := f.Hold(ctx, fsx.Discard{Op: id, Path: b.Path, Want: y.ID})
		if err != nil {
			e.DB.Del("bin", id)
			undo()
			return fmt.Errorf("the files could not be held, so the download was not removed: %w", err)
		}
		b.Bin, b.State = o.BinPath, "here"
		e.DB.Put("bin", id, b)
		pins = append(pins, b)
	}
	err = remove(adapter.Pinned(ctx))
	if err != nil && !errors.As(err, new(adapter.Unsure)) {
		undo()
		return err
	}
	back := map[string]bool{}
	for end := time.Now().Add(PinWatch); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		look, e2 := f.Stat(ctx, s.Paths)
		if e2 != nil {
			return adapter.Unsure{Err: fmt.Errorf("the files could not be checked (%w); held copies are in the recycle bin", e2)}
		}
		for i, y := range look {
			if y.Err != "" || y.Exists && y.ID != pins[i].Want {
				return adapter.Unsure{Err: fmt.Errorf("%s is not what it was; a held copy is in the recycle bin", pins[i].Shown)}
			}
			if !y.Exists {
				if e3 := e.putBack(ctx, f, pins[i]); e3 != nil {
					return fmt.Errorf("the program deleted %s, and it could not be put back by itself (%w). It is safe in the recycle bin", pins[i].Shown, e3)
				}
				back[pins[i].ID] = true
				end = time.Now().Add(PinWatch) // whatever is doing this may not be finished
			}
		}
	}
	if len(back) > 0 {
		return fmt.Errorf("that server deleted %s along with the download. They were put straight back, and the cleanup stopped there. Held copies stay in the recycle bin for a day", count(len(back), "file"))
	}
	return err
}

// putBack gives a file its name again and keeps the held one, so a second deletion is survivable too.
func (e *Engine) putBack(ctx context.Context, f fsx.FS, b BinItem) error {
	if err := f.Restore(ctx, fsx.Move{Bin: b.Bin, Dest: b.Path, Want: b.Want}); err != nil {
		return err
	}
	_, err := f.Hold(ctx, fsx.Discard{Op: b.ID, Path: b.Path, Want: b.Want})
	return err
}

// letGo drops a held name, but only while the file still has its real one. Otherwise the file is put back.
func (e *Engine) letGo(ctx context.Context, f fsx.FS, b BinItem) error {
	ss, err := f.Stat(ctx, []string{b.Path})
	if err != nil {
		return err
	}
	if !ss[0].Exists && ss[0].Err == "" {
		return e.putBack(ctx, f, b)
	}
	if ss[0].Err != "" || ss[0].ID != b.Want {
		return errors.New(b.Shown + " is not what it was, so its held copy stays")
	}
	return e.drop(ctx, f, b)
}

func (e *Engine) drop(ctx context.Context, f fsx.FS, b BinItem) error {
	if err := f.Purge(ctx, fsx.Move{Bin: b.Bin, Dest: b.Path, Want: b.Want}); err != nil {
		return err
	}
	return e.DB.Del("bin", b.ID)
}

// pins are the held names of one exact file.
func (e *Engine) pins(host string, want fsx.Ident) (out []BinItem) {
	for _, b := range e.Bin() {
		if b.Pin && b.State == "here" && pinKey(b.Host, b.Want) == pinKey(host, want) {
			out = append(out, b)
		}
	}
	return
}

// checkPins looks at every held file again. A file that went missing is put back at once. One that is still
// exactly what it was is let go when its day is over. Anything else stays held.
func (e *Engine) checkPins(ctx context.Context) {
	if !e.run.TryLock() {
		return
	}
	defer e.run.Unlock()
	open := e.locks()
	for _, b := range e.Bin() {
		f := e.FS(b.Host)
		if !b.Pin || f == nil || open[b.Op] != "" {
			continue
		}
		ss, err := f.Stat(ctx, []string{b.Path, b.Bin})
		if err != nil || ss[0].Err != "" || !ss[1].Exists || ss[1].ID != b.Want {
			continue
		}
		switch {
		case !ss[0].Exists && b.At.Add(PinKeep).After(e.Clock().Add(-PinKeep)):
			if e.putBack(ctx, f, b) == nil {
				e.Tell("trouble", "A file was put back", "Something deleted "+b.Shown+" after its download was removed. The held copy was put back.", "", false)
			}
		case ss[0].Exists && ss[0].ID == b.Want && e.Clock().After(b.Expires):
			e.letGo(ctx, f, b)
		}
	}
}

// count: one file, two files.
func count(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}
