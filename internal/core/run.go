package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/model"
	"github.com/ispacecase/reclaimarr/internal/store"
)

// Op is one plan being carried out, and afterwards its permanent record.
type Op struct {
	ID      string        `json:"id"`
	Plan    Plan          `json:"plan"`
	By      string        `json:"by"`
	State   string        `json:"state"` // running, done, partial, failed, interrupted, unsure
	Started time.Time     `json:"started"`
	Ended   *time.Time    `json:"ended,omitempty"`
	Steps   []OpStep      `json:"steps"`
	Before  []model.Space `json:"before,omitempty"`
	After   []model.Space `json:"after,omitempty"`
	Gained  *int64        `json:"gained,omitempty"` // measured, not estimated
	Locks   []string      `json:"locks,omitempty"`
	Note    string        `json:"note,omitempty"`
	Settled string        `json:"settled,omitempty"`
	Undone  bool          `json:"undone,omitempty"`
}

type OpStep struct {
	Step
	State string     `json:"state"` // waiting, doing, done, failed, unsure, skipped
	Note  string     `json:"note,omitempty"`
	At    *time.Time `json:"at,omitempty"`
}

// BinItem is one file waiting in the recycle bin.
type BinItem struct {
	ID      string    `json:"id"`
	Op      string    `json:"op"`
	Host    string    `json:"host"`
	Path    string    `json:"path"`
	Bin     string    `json:"bin"`
	Shown   string    `json:"shown"`
	Title   string    `json:"title"`
	Key     string    `json:"key"` // of the title it belongs to
	Want    fsx.Ident `json:"want"`
	Alloc   int64     `json:"alloc"`
	At      time.Time `json:"at"`
	Expires time.Time `json:"expires"`
	State   string    `json:"state"` // moving, here, lost
	Hold    bool      `json:"hold,omitempty"`
	Heir    *Heir     `json:"heir,omitempty"` // the smaller file that took its place
	Pin     bool      `json:"pin,omitempty"`  // held only until it is clear a server left the original alone
}

func (e *Engine) locks() map[string]string {
	out := map[string]string{}
	ops, _ := store.All[Op](e.DB, "open")
	for _, o := range ops {
		for _, k := range o.Locks {
			out[k] = o.ID
		}
	}
	return out
}

func (e *Engine) saveOp(op *Op) error {
	if op.State == "running" || op.State == "unsure" {
		if err := e.DB.Put("open", op.ID, Op{ID: op.ID, Locks: op.Locks, State: op.State}); err != nil {
			return err
		}
	} else if err := e.DB.Del("open", op.ID); err != nil {
		return err
	}
	return e.DB.Put("op", op.ID, op)
}

var errCrash = errors.New("simulated crash")

func (e *Engine) hook(point string, s *Step) error {
	if e.Hook != nil {
		return e.Hook(point, s)
	}
	return nil
}

func (e *Engine) perform(ctx context.Context, op *Op) {
	e.saveOp(op)
	stop, touched := false, false
	for i := range op.Steps {
		s := &op.Steps[i]
		if stop && !(s.Soft && s.Kind != "tidy" && touched) { // files that did go still need their apps told
			s.State, s.Note = "skipped", "not tried, because an earlier step did not finish"
			continue
		}
		if op.Plan.Rule != "" && e.Settings().Automatic.Stop {
			s.State, s.Note, stop = "skipped", "not tried, because of the emergency stop", true
			continue
		}
		s.State = "doing"
		s.At = model.P(e.Clock())
		if err := e.saveOp(op); err != nil { // no record, no action
			s.State, s.Note, stop = "failed", "the history could not be saved, so nothing was done", true
			continue
		}
		if e.hook("intent", &s.Step) != nil {
			return
		}
		err := e.do(ctx, op, &s.Step)
		if errors.Is(err, errCrash) || e.hook("effect", &s.Step) != nil {
			return
		}
		e.settleStep(ctx, op, s, err)
		if s.State != "done" && !s.Soft {
			stop = true
		} else if s.Path != "" {
			touched = true
		}
		e.saveOp(op)
	}
	e.finish(ctx, op)
}

// settleStep decides what really happened, by looking rather than trusting the answer.
func (e *Engine) settleStep(ctx context.Context, op *Op, s *OpStep, err error) {
	var u1 adapter.Unsure
	var u2 fsx.Unsure
	unsure := errors.As(err, &u1) || errors.As(err, &u2)
	if err != nil && !unsure {
		s.State, s.Note = "failed", adapter.Redact(err.Error())
		return
	}
	var ok bool
	var verr error
	for try := 0; try < 6; try++ { // some programs finish a moment later
		if ok, verr = e.check(ctx, op, &s.Step); ok || verr != nil && !unsure {
			break
		}
		select {
		case <-time.After(time.Duration(200*(try+1)) * time.Millisecond):
		case <-ctx.Done():
		}
	}
	switch {
	case ok:
		s.State, s.Note = "done", ""
		if err != nil {
			s.Note = "there was no clear answer, but checking shows it worked"
		}
		if n := e.after(op, &s.Step); n != "" {
			s.Note = n
		}
	case verr != nil:
		s.State, s.Note = "unsure", "It is not clear whether this happened: "+adapter.Redact(verr.Error())
		if s.Soft {
			s.State = "failed"
		}
	case unsure:
		s.State, s.Note = "failed", "there was no clear answer, and checking shows it did not happen"
	default:
		s.State, s.Note = "failed", "it was accepted, but checking shows it did not happen"
	}
}

func title(s *Step) model.Title {
	return model.Title{Conn: s.Conn, ID: s.Target, Name: s.Name, Year: s.Year, IDs: s.IDs, Kind: s.MKind}
}

type savedJob struct {
	Meta []byte    `json:"meta"`
	Job  model.Job `json:"job"`
}

func (e *Engine) do(ctx context.Context, op *Op, s *Step) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	oid := op.ID + "-" + s.ID
	if s.Conn != "" {
		a := e.Adapter(s.Conn)
		if a == nil {
			return errors.New("that connection no longer exists")
		}
		switch x := a.(type) {
		case adapter.Downloads:
			switch s.Kind {
			case "stop":
				return x.StopJob(ctx, s.Target)
			case "remove":
				j, err := x.Job(ctx, s.Target)
				if err != nil {
					return err
				}
				if j == nil {
					return nil
				}
				if r, ok := a.(adapter.Rejoin); ok && e.Settings().SaveJobs && !s.Data {
					if b, err := r.ExportJob(ctx, s.Target); err == nil && len(b) > 0 {
						e.DB.Put("savedjob", op.ID+"|"+s.ID, savedJob{b, *j})
					}
				}
				if err := e.DB.Put("removed", j.Conn+"|"+j.ID, map[string]string{"Op": op.ID}); err != nil {
					return err
				}
				if s.Pin {
					return e.pinned(ctx, op, s, func(ctx context.Context) error { return x.RemoveJob(ctx, s.Target, false) })
				}
				return x.RemoveJob(ctx, s.Target, s.Data)
			case "rejoin":
				var v savedJob
				if err := e.DB.Get("savedjob", s.Dest, &v); err != nil {
					return errors.New("no copy of this torrent was saved")
				}
				r, ok := a.(adapter.Rejoin)
				if !ok {
					return adapter.ErrUnsupported
				}
				return r.AddJob(ctx, v.Meta, v.Job)
			}
		case adapter.Manager:
			switch s.Kind {
			case "unmonitor", "monitor":
				t, err := x.Title(ctx, s.Target)
				if err != nil {
					return err
				}
				if t == nil {
					return errors.New("the title is no longer there")
				}
				if s.Kind == "unmonitor" {
					if b, err := x.Raw(ctx, s.Target); err == nil {
						e.DB.Put("savedtitle", op.ID+"|"+s.Conn+"|"+s.Target, b)
					}
				}
				return x.SetMonitored(ctx, *t, s.Units, s.Kind == "monitor")
			case "exclude":
				return x.Exclude(ctx, title(s))
			case "unexclude":
				return x.Unexclude(ctx, title(s))
			case "forget":
				return x.RemoveTitle(ctx, s.Target, s.Block)
			case "readd":
				var raw []byte
				if err := e.DB.Get("savedtitle", s.Dest, &raw); err != nil {
					return errors.New("the title's settings were not saved")
				}
				id, err := x.PutBack(ctx, raw)
				if err == nil {
					s.Target = id
				}
				return err
			case "rescan":
				return x.Rescan(ctx, s.Target)
			case "askfile":
				return x.RemoveFile(ctx, s.Target)
			case "grab", "place":
				w, ok := a.(adapter.Swapper)
				if !ok {
					return adapter.ErrUnsupported
				}
				if s.IDs["here"] != "" {
					s.IDs["sent"] = "yes"
					return nil
				}
				if s.Kind == "grab" {
					o, err := e.offer(s.Dest)
					if err != nil {
						return err
					}
					if o.Title != s.Target || o.Release.Conn != s.Conn {
						return errors.New("that version was found for something else")
					}
					if err := w.Grab(ctx, o.Release); err != nil {
						return err
					}
					s.IDs = map[string]string{"sent": "yes"} // it said yes; the queue may take a minute to show it
					return nil
				}
				t, err := x.Title(ctx, s.Target)
				if err != nil {
					return err
				}
				if t == nil {
					return errors.New("the title is no longer there")
				}
				return w.Place(ctx, *t, s.Dest, s.Units)
			}
		case adapter.Player:
			if s.Kind == "refresh" {
				return x.Refresh(ctx, s.Paths)
			}
		}
		return adapter.ErrUnsupported
	}
	f := e.FS(s.Host)
	if f == nil {
		return errors.New("that machine is not connected")
	}
	switch s.Kind {
	case "bin", "delete", "hold":
		now := e.Clock()
		var held []BinItem // names we hold it by ourselves; they go last, once the removal is certain
		if s.Kind != "hold" {
			held = e.pins(s.Host, s.Want)
		}
		d := fsx.Discard{Op: oid, Path: s.Path, Want: s.Want, Nlink: s.Nlink, Permanent: s.Kind == "delete"}
		if d.Nlink > 0 {
			d.Nlink += uint64(len(held))
		}
		free := func() error {
			for _, b := range held {
				if err := e.drop(ctx, f, b); err != nil {
					return fmt.Errorf("it was removed, but a held copy could not be let go, so its space is still taken: %w", err)
				}
			}
			return nil
		}
		if s.Kind == "delete" {
			if _, err := f.Discard(ctx, d); err != nil {
				return err
			}
			return free()
		}
		b := BinItem{ID: oid, Op: op.ID, Host: s.Host, Path: s.Path, Shown: s.Shown, Title: s.Name, Key: s.Title, Want: s.Want, Alloc: s.Alloc, At: now, Expires: now.Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour), State: "moving", Hold: s.Kind == "hold"}
		if r := rootFor(&World{Roots: e.oldRoots()}, s.Host, s.Path); r != nil {
			b.Bin = strings.TrimRight(r.Path, "/") + "/" + fsx.BinDir + "/" + oid + "/" + base(s.Path)
		}
		if err := e.DB.Put("bin", b.ID, b); err != nil {
			return err
		}
		var o fsx.Outcome
		var err error
		if s.Kind == "hold" {
			o, err = f.Hold(ctx, d)
		} else {
			o, err = f.Discard(ctx, d)
		}
		if err != nil {
			if !errors.As(err, new(fsx.Unsure)) && !errors.As(err, new(adapter.Unsure)) {
				e.DB.Del("bin", b.ID)
			}
			return err
		}
		b.Bin, b.State = o.BinPath, "here"
		if err := e.DB.Put("bin", b.ID, b); err != nil {
			return err
		}
		return free()
	case "trade":
		now := e.Clock()
		b := BinItem{ID: oid, Op: op.ID, Host: s.Host, Path: s.Path, Bin: s.Bin, Shown: s.Shown, Title: s.Name, Key: s.Title, Want: s.Want, Alloc: s.Alloc, At: now, Expires: now.Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour), State: "moving", Heir: &Heir{s.Path, s.keepIdent()}}
		if err := e.DB.Put("bin", oid, b); err != nil {
			return err
		}
		if _, err := f.Trade(ctx, fsx.Pair{Keep: s.Bin, Other: s.Path, KeepI: s.keepIdent(), OthI: s.Want}); err != nil {
			if !errors.As(err, new(fsx.Unsure)) && !errors.As(err, new(adapter.Unsure)) {
				e.DB.Del("bin", oid)
			}
			return err
		}
		return nil
	case "untrade":
		_, err := f.Trade(ctx, fsx.Pair{Keep: s.Bin, Other: s.Path, KeepI: s.Want, OthI: s.keepIdent()})
		return err
	case "put":
		return f.Restore(ctx, fsx.Move{Bin: s.Bin, Dest: s.Path, Want: s.Want})
	case "restore":
		return f.Restore(ctx, fsx.Move{Bin: s.Bin, Dest: s.Path, Want: s.Want})
	case "purge":
		return f.Purge(ctx, fsx.Move{Bin: s.Bin, Dest: s.Path, Want: s.Want})
	case "tidy":
		_, err := f.Tidy(ctx, s.Paths)
		return err
	case "join":
		now := e.Clock()
		o, err := f.Join(ctx, fsx.Pair{Op: oid, Keep: s.Dest, Other: s.Path, KeepI: s.keepIdent(), OthI: s.Want})
		if err != nil {
			return err
		}
		if o.BinPath != "" {
			return e.DB.Put("bin", oid, BinItem{ID: oid, Op: op.ID, Host: s.Host, Path: s.Path, Bin: o.BinPath, Shown: s.Shown, Title: s.Name, Key: s.Title, Want: s.Want, Alloc: s.Alloc, At: now, Expires: now.Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour), State: "here", Hold: true})
		}
		return nil
	}
	return adapter.ErrUnsupported
}

// keepIdent carries the second file's identity for a join, which has two.
func (s *Step) keepIdent() fsx.Ident {
	var i fsx.Ident
	fmt.Sscanf(s.IDs["keep"], "%d:%d:%d:%d", &i.Dev, &i.Ino, &i.Size, &i.Mtime)
	return i
}

// check looks at the outside world and says whether a step's effect is there.
func (e *Engine) check(ctx context.Context, op *Op, s *Step) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if s.Conn != "" {
		a := e.Adapter(s.Conn)
		if a == nil {
			return false, errors.New("that connection no longer exists")
		}
		switch x := a.(type) {
		case adapter.Downloads:
			if s.Kind == "rejoin" {
				var v savedJob
				if err := e.DB.Get("savedjob", s.Dest, &v); err != nil {
					return false, err
				}
				j, err := x.Job(ctx, v.Job.ID)
				return j != nil, err
			}
			j, err := x.Job(ctx, s.Target)
			if err != nil {
				return false, err
			}
			if s.Kind == "stop" {
				return j == nil || j.State == "stopped", nil
			}
			if j != nil {
				return false, nil
			}
			if !s.Data && len(s.Paths) > 0 { // told to keep the data: did it?
				f := e.FS(s.Host)
				if f == nil {
					return true, nil
				}
				ss, err := f.Stat(ctx, s.Paths)
				if err != nil {
					return false, err
				}
				for _, y := range ss {
					if !y.Exists && y.Err == "" {
						return false, errors.New("the program removed the data although it was told to keep it")
					}
				}
			}
			return true, nil
		case adapter.Manager:
			switch s.Kind {
			case "exclude", "unexclude":
				ok, err := x.Excluded(ctx, title(s))
				return ok == (s.Kind == "exclude"), err
			case "rescan":
				return true, nil
			case "askfile":
				t, err := x.Title(ctx, s.IDs["title"])
				if err != nil {
					return false, err
				}
				if t != nil {
					for _, f := range t.Files {
						if f.ID == s.Target {
							return false, nil
						}
					}
				}
				return true, nil
			}
			t, err := x.Title(ctx, s.Target)
			if err != nil {
				return false, err
			}
			switch s.Kind {
			case "forget":
				if t == nil && s.Block {
					return x.Excluded(ctx, title(s))
				}
				return t == nil, nil
			case "readd":
				return t != nil, nil
			case "grab":
				if s.IDs["sent"] == "yes" {
					return true, nil
				}
				q, err := x.Queue(ctx)
				for _, i := range q {
					if i.TitleID == s.Target && i.Name == s.Name {
						return true, err
					}
				}
				return false, err
			case "place": // the old files are off its list and others are there for the same parts
				if t == nil {
					return false, nil
				}
				old, have := map[string]bool{}, map[string]bool{}
				for _, id := range s.Paths {
					old[id] = true
				}
				for _, f := range t.Files {
					if old[f.ID] {
						return false, nil
					}
					for _, u := range f.Units {
						have[u] = true
					}
				}
				for _, u := range s.Units {
					if !have[u] {
						return false, nil
					}
				}
				return len(t.Files) > 0, nil
			}
			on := s.Kind == "monitor"
			if t == nil {
				return !on, nil
			}
			if len(s.Units) == 0 {
				return t.Monitored != nil && *t.Monitored == on, nil
			}
			want := map[string]bool{}
			for _, u := range s.Units {
				want[u] = true
			}
			for _, u := range t.Units {
				if want[u.ID] && (u.Monitored == nil || *u.Monitored != on) {
					return false, nil
				}
			}
			return true, nil
		}
		return true, nil
	}
	f := e.FS(s.Host)
	if f == nil {
		return false, errors.New("that machine is not connected")
	}
	stat := func(p string) (fsx.Stat, error) {
		ss, err := f.Stat(ctx, []string{p})
		if err != nil {
			return fsx.Stat{}, err
		}
		if ss[0].Err != "" {
			return ss[0], errors.New(ss[0].Err)
		}
		return ss[0], nil
	}
	switch s.Kind {
	case "bin", "delete":
		st, err := stat(s.Path)
		if err != nil || st.Exists && st.ID == s.Want {
			return false, err
		}
		if s.Kind == "delete" {
			return true, nil
		}
		var b BinItem
		if err := e.DB.Get("bin", op.ID+"-"+s.ID, &b); err != nil {
			return false, err
		}
		st, err = stat(b.Bin)
		if err == nil && st.Exists && st.ID == s.Want {
			if b.State != "here" {
				b.State = "here"
				e.DB.Put("bin", b.ID, b)
			}
			return true, nil
		}
		return false, err
	case "trade", "untrade": // both have to be where they belong
		here, there := s.keepIdent(), s.Want
		if s.Kind == "untrade" {
			here, there = there, here
		}
		st, err := stat(s.Path)
		if err != nil || !st.Exists || st.ID != here {
			return false, err
		}
		st, err = stat(s.Bin)
		if err == nil && (!st.Exists || st.ID != there) {
			err = errors.New("the smaller file is in place, but the original is not in the recycle bin")
		}
		return err == nil, err
	case "restore", "put":
		st, err := stat(s.Path)
		return st.Exists && st.ID == s.Want, err
	case "purge":
		st, err := stat(s.Bin)
		return !st.Exists, err
	case "join":
		st, err := stat(s.Path)
		return st.Exists && st.ID == s.keepIdent(), err
	}
	return true, nil
}

// after does the bookkeeping of a step that is certain to have happened, and says what else is worth knowing.
func (e *Engine) after(op *Op, s *Step) string {
	if s.Kind == "remove" || s.Kind == "forget" { // confirmed gone by our own hand
		e.mu.Lock()
		e.ours[s.Conn]++
		e.mu.Unlock()
	}
	switch s.Kind {
	case "restore", "purge":
		e.DB.Del("bin", s.Target)
	case "trade", "bin":
		var b BinItem
		if e.DB.Get("bin", op.ID+"-"+s.ID, &b) == nil {
			b.State = "here"
			if s.IDs["heir"] != "" {
				b.Heir = &Heir{s.Dest, s.keepIdent()}
			}
			e.DB.Put("bin", b.ID, b)
		}
	case "untrade": // now the smaller one waits in the bin, like anything else that was removed
		var b BinItem
		if e.DB.Get("bin", s.Target, &b) == nil && b.Heir != nil {
			e.DB.Del("bin", b.ID)
			now := e.Clock()
			b.ID, b.Op, b.Want, b.Alloc, b.Heir, b.At = op.ID+"-"+s.ID, op.ID, s.keepIdent(), 0, nil, now
			b.Expires = now.Add(time.Duration(e.Settings().BinDays) * 24 * time.Hour)
			if f := e.FS(s.Host); f != nil {
				if ss, err := f.Stat(context.Background(), []string{b.Bin}); err == nil {
					b.Alloc = ss[0].Alloc
				}
			}
			e.DB.Put("bin", b.ID, b)
		}
	}
	if s.Kind == "rejoin" {
		var v savedJob
		if e.DB.Get("savedjob", s.Dest, &v) == nil {
			e.DB.Del("removed", v.Job.Conn+"|"+v.Job.ID)
			return e.rejoined(s.Conn, v.Job)
		}
	}
	return ""
}

// RejoinWatch is how long a download that was put back is given to look through its files.
var RejoinWatch = 20 * time.Second

// rejoined makes sure a download that was put back found its files. Some programs have rules of their own that send
// a new download to another folder, and there it would quietly start fetching everything again.
func (e *Engine) rejoined(conn string, was model.Job) string {
	d, ok := e.Adapter(conn).(adapter.Downloads)
	if !ok || !was.Complete {
		return ""
	}
	ctx, end := context.WithTimeout(context.Background(), RejoinWatch+30*time.Second)
	defer end()
	var j *model.Job
	for stop := time.Now().Add(RejoinWatch); ; time.Sleep(time.Second) {
		if x, err := d.Job(ctx, was.ID); err == nil && x != nil {
			if j = x; j.Complete && len(j.Files) > 0 && len(was.Files) > 0 && j.Files[0].Path != was.Files[0].Path {
				return "it is back, but a rule of the program's own moved its files to " + j.Dir
			} else if j.Complete && !j.Busy {
				return ""
			}
		}
		if time.Now().After(stop) {
			break
		}
	}
	if j == nil || j.Busy && j.State != "downloading" {
		return "it is back, and still looking through its files"
	}
	if err := d.StopJob(ctx, was.ID); err != nil {
		return "it is back, but did not find its files and may fetch them again; look at it in the program"
	}
	return "it is back, but the program did not find its files, so it was stopped before it could fetch them again; point it to the right folder there"
}

func (e *Engine) finish(ctx context.Context, op *Op) {
	done, bad, unsure := 0, 0, 0
	for _, s := range op.Steps {
		switch s.State {
		case "done":
			done++
		case "unsure":
			unsure++
		default:
			if !(s.Soft && s.State == "failed") {
				bad++
			}
		}
	}
	switch {
	case unsure > 0:
		op.State = "unsure"
		op.Note = "One step gave no clear answer. Nothing overlapping can run until this is settled."
	case bad == 0:
		op.State = "done"
	case done == 0:
		op.State = "failed"
	default:
		op.State = "partial"
	}
	if op.Before != nil {
		want, _, _, _ := op.Plan.Totals()
		for try := 0; ; try++ { // some disks give space back a moment later
			op.After = e.measure(ctx, &op.Plan)
			var g int64
			for _, a := range op.After {
				for _, b := range op.Before {
					if a.Path == b.Path {
						g += a.Free - b.Free
					}
				}
			}
			if len(op.After) > 0 {
				op.Gained = &g
			}
			if op.State != "done" || g >= want*9/10 || try >= 3 || e.Demo {
				break
			}
			time.Sleep(time.Second)
		}
	}
	op.Ended = model.P(e.Clock())
	e.afterOp(ctx, op) // before the last save, so "done" on screen means the list is up to date too
	e.swapped(op)
	e.saveOp(op)
	e.rebuild()
	now, later, _, _ := op.Plan.Totals()
	what := strings.Join(op.Plan.Titles, ", ")
	if len(op.Plan.Titles) > 5 {
		what = fmt.Sprintf("%d titles", len(op.Plan.Titles))
	}
	if op.Plan.Kind == "cleanup" {
		t := map[string]string{"done": "Cleanup finished", "partial": "Cleanup stopped part way", "failed": "Cleanup did not run", "unsure": "Cleanup needs your attention"}[op.State]
		e.Tell("done", t, fmt.Sprintf("%s. Expected back now: %s, waiting in the recycle bin: %s.", what, Bytes(now), Bytes(later)), "", op.Plan.Hidden)
	}
}

// afterOp reads the changed parts again so the screen is right.
func (e *Engine) afterOp(ctx context.Context, op *Op) {
	conns, stat := map[string]bool{}, map[string][]string{}
	for _, s := range op.Steps {
		if s.Conn != "" {
			conns[s.Conn] = true
		}
		if s.Path != "" {
			stat[s.Host] = append(stat[s.Host], s.Path)
		}
	}
	for c := range conns {
		e.Sync(ctx, c)
	}
	touched := map[string]bool{}
	for h, ps := range stat {
		for _, r := range e.Settings().Roots {
			for _, p := range ps {
				if r.Host == h && model.Under(p, r.Path) && !touched[r.ID] {
					touched[r.ID] = true
					e.Scan(ctx, r)
				}
			}
		}
	}
	e.rebuild()
}

// recover looks at operations that were cut off and works out, without repeating anything, what happened.
func (e *Engine) recover(ctx context.Context) error {
	open, err := store.All[Op](e.DB, "open")
	if err != nil {
		return err
	}
	for _, o := range open {
		var op Op
		if o.State != "running" || e.DB.Get("op", o.ID, &op) != nil {
			continue
		}
		if !e.run.TryLock() {
			return nil // it is this very process that is working on it
		}
		e.reconcile(ctx, &op)
		if op.State == "running" {
			op.State = "done"
			for _, s := range op.Steps {
				if s.State != "done" && !s.Soft {
					op.State = "interrupted"
				}
			}
			op.Note = "Reclaimarr stopped while this was running. What was already done is marked; nothing was repeated."
		}
		op.Ended = model.P(e.Clock())
		e.saveOp(&op)
		e.run.Unlock()
		e.rebuild()
	}
	return nil
}

func (e *Engine) reconcile(ctx context.Context, op *Op) {
	unsure := false
	for i := range op.Steps {
		s := &op.Steps[i]
		switch s.State {
		case "doing", "unsure":
			ok, err := e.check(ctx, op, &s.Step)
			switch {
			case err != nil && !s.Soft:
				s.State, s.Note, unsure = "unsure", "It is not clear whether this happened: "+adapter.Redact(err.Error()), true
			case ok:
				s.State, s.Note = "done", "checked afterwards: it did happen"
				if n := e.after(op, &s.Step); n != "" {
					s.Note = n
				}
			default:
				s.State, s.Note = "failed", "checked afterwards: it did not happen"
				if s.Kind == "bin" {
					e.DB.Del("bin", op.ID+"-"+s.ID)
				}
			}
		case "waiting":
			s.State, s.Note = "skipped", "not tried"
		}
	}
	if unsure {
		op.State = "unsure"
	}
}

// Settle clears an unclear operation: by checking again, or by the owner saying they looked themselves.
func (e *Engine) Settle(ctx context.Context, id, user string, force bool) (*Op, error) {
	if !e.run.TryLock() {
		return nil, errors.New("another cleanup is running; try again when it is finished")
	}
	defer e.run.Unlock()
	var op Op
	if err := e.DB.Get("op", id, &op); err != nil {
		return nil, errors.New("there is no such cleanup")
	}
	if op.State != "unsure" {
		return &op, nil
	}
	op.State = "running"
	e.reconcile(ctx, &op)
	if op.State != "unsure" {
		op.State = "partial"
		all := true
		for _, s := range op.Steps {
			all = all && s.State == "done"
		}
		if all {
			op.State = "done"
		}
		op.Note, op.Settled = "", "checked again by "+user
	} else if force {
		op.State, op.Settled = "partial", user+" looked for themselves and released it"
		op.Note = "Some steps were never confirmed."
	}
	e.saveOp(&op)
	e.SyncAll(ctx)
	return &op, nil
}

func (e *Engine) Ops() []Op { o, _ := store.All[Op](e.DB, "op"); return o }

func (e *Engine) Op(id string) (*Op, error) {
	var o Op
	return &o, e.DB.Get("op", id, &o)
}

func Bytes(n int64) string {
	f, u := float64(n), 0
	for f >= 1024 && u < 5 || f <= -1024 && u < 5 {
		f, u = f/1024, u+1
	}
	s := fmt.Sprintf("%.1f", f)
	return strings.TrimSuffix(s, ".0") + " " + []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}[u]
}
