package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/fsx"
	"github.com/ispacecase/outtakarr/internal/helper"
	"github.com/ispacecase/outtakarr/internal/model"
	"github.com/ispacecase/outtakarr/internal/store"
)

func (e *Engine) Bin() []BinItem { b, _ := store.All[BinItem](e.DB, "bin"); return b }

func sealSteps(p *Plan) {
	for i := range p.Steps {
		p.Steps[i].ID = fmt.Sprintf("s%03d", i+1)
	}
	b, _ := json.Marshal([]any{p.Steps, p.Blocks})
	h := sha256.Sum256(b)
	p.Digest = hex.EncodeToString(h[:])
}

func newPlan(kind string, c Choice) *Plan {
	return &Plan{Kind: kind, Choice: c, Steps: []Step{}, Blocks: []Block{}, Auto: []Block{}, Stays: []Survivor{}, Returns: []string{}, Warn: []string{}, Pools: []PoolSum{}, Titles: []string{}, Locks: []string{}}
}

// binPlan previews restoring or emptying. For a restore, Jobs "remove" means also put the downloads back,
// and Manager "remove" means also give the manager its title and watching back.
func (e *Engine) binPlan(ctx context.Context, kind string, c Choice) (*Plan, error) {
	p := newPlan(kind, c)
	e.look(ctx)
	w := &World{Roots: e.oldRoots()}
	all := map[string]BinItem{}
	for _, b := range e.Bin() {
		all[b.ID] = b
	}
	sums := map[string]*PoolSum{}
	ops := map[string]bool{}
	going := map[string]map[string]bool{}
	shrinks := map[string]Shrink{}
	for _, x := range e.Shrinks() {
		if x.Op != "" && x.open() {
			shrinks[x.Op] = x
		}
	}
	swaps := map[string]Swap{}
	for _, x := range e.Swaps() {
		for _, o := range x.Old {
			if x.open() {
				swaps[o.Bin] = x
			}
		}
	}
	for _, id := range c.Rows {
		b, ok := all[id]
		if !ok {
			p.Blocks = append(p.Blocks, Block{Code: "gone", Text: "One of these is no longer in the recycle bin."})
			continue
		}
		p.Titles = append(p.Titles, b.Title)
		ops[b.Op] = true
		if x, ok := swaps[id]; ok && (x.busy() || kind == "restore") {
			p.Blocks = append(p.Blocks, Block{Code: "swap", Title: b.Title, Text: b.Shown + " is the safety copy of something being replaced.", Fix: "Go through its replacement under Slim down instead."})
		} else if ok && x.State != "ready" {
			p.Warn = append(p.Warn, b.Title+": "+x.Note+" This is the only good copy of the old one.")
		}
		if x, ok := shrinks[b.Op]; ok && (x.State == "placing" || x.State == "settling" && kind == "empty") {
			p.Blocks = append(p.Blocks, Block{Code: "swap", Title: b.Title, Text: b.Shown + " is the original of something that was just made smaller, and that is still being looked at.", Fix: "Try again when that is done."})
		} else if ok && x.State == "worse" {
			p.Warn = append(p.Warn, b.Title+": "+x.Note)
		}
		p.Locks = append(p.Locks, "b:"+b.ID)
		f := e.FS(b.Host)
		if f == nil {
			p.Blocks = append(p.Blocks, Block{Code: "stale", Title: b.Title, Text: "The machine holding it is not connected."})
			continue
		}
		ss, err := f.Stat(ctx, []string{b.Bin, b.Path})
		switch {
		case err != nil:
			p.Blocks = append(p.Blocks, Block{Code: "stale", Title: b.Title, Text: "The machine holding it is not answering."})
			continue
		case ss[0].Err != "":
			p.Blocks = append(p.Blocks, Block{Code: "folder", Title: b.Title, Text: b.Shown + ": " + ss[0].Err})
			continue
		case !ss[0].Exists:
			p.Blocks = append(p.Blocks, Block{Code: "lost", Title: b.Title, Text: b.Shown + " is not in the recycle bin folder any more. Someone removed it by hand, and it cannot be restored."})
			continue
		case ss[0].ID != b.Want:
			p.Blocks = append(p.Blocks, Block{Code: "changed", Title: b.Title, Text: b.Shown + " was changed while it was in the recycle bin."})
			continue
		}
		pool := b.Host + "/?"
		fuzzy := ss[0].Shared
		if r := rootFor(w, b.Host, b.Path); r != nil {
			pool, fuzzy = b.Host+"/"+r.Pool, fuzzy || r.Fuzzy
		}
		p.Blocks = append(p.Blocks, e.folderRules(b.Host, b.Path, b.Shown)...)
		s := Step{Host: b.Host, Path: b.Path, Bin: b.Bin, Want: b.Want, Shown: b.Shown, Name: b.Title, Title: b.Key, Target: b.ID, Alloc: b.Alloc}
		if kind == "restore" {
			s.Kind, s.Text = "restore", "Put "+b.Shown+" back"
			if b.Hold && ss[1].Exists {
				p.Blocks = append(p.Blocks, Block{Code: "hold", Title: b.Title, Text: b.Shown + " is a safety copy of a file whose place is in use.", Fix: "Remove the file in its place first."})
			} else if h := b.Heir; h != nil && h.Path == b.Path && ss[1].Exists && ss[1].ID == h.ID {
				s.Kind, s.Text, s.IDs = "untrade", "Put "+b.Shown+" back. The smaller one goes to the recycle bin in its place", h.ids()
			} else if ss[1].Exists {
				p.Blocks = append(p.Blocks, Block{Code: "occupied", Title: b.Title, Text: "Something else is already at " + b.Shown + ". It will not be overwritten.", Fix: "Move that file away first."})
			}
		} else {
			s.Kind, s.Text, s.NoUndo = "purge", "Delete "+b.Shown+" for good", true
			s.Nlink = ss[0].Nlink
			k := fmt.Sprintf("%s|%d|%d", b.Host, b.Want.Dev, b.Want.Ino)
			if going[k] == nil {
				going[k] = map[string]bool{}
			}
			going[k][b.ID] = true
			if sums[pool] == nil {
				sums[pool] = &PoolSum{Pool: pool, Name: e.Lib().poolName(pool)}
			}
			if uint64(len(going[k])) == ss[0].Nlink { // the last name it has
				if fuzzy {
					sums[pool].Unsure += ss[0].Alloc
				} else {
					sums[pool].Now += ss[0].Alloc
				}
			}
			if len(going[k]) == 1 {
				sums[pool].Logical += b.Want.Size
			}
		}
		if h := b.Heir; kind == "restore" && h != nil && h.Path != b.Path { // the smaller one has a name of its own
			if hs, err := f.Stat(ctx, []string{h.Path}); err == nil && hs[0].Exists && hs[0].ID == h.ID {
				shown := e.Lib().shown(b.Host, h.Path)
				p.Blocks = append(p.Blocks, e.folderRules(b.Host, h.Path, shown)...)
				p.Steps = append(p.Steps, Step{Kind: "bin", Host: b.Host, Path: h.Path, Want: h.ID, Nlink: hs[0].Nlink, Alloc: hs[0].Alloc, Shown: shown, Name: b.Title, Title: b.Key, Text: "Move the smaller " + shown + " to the recycle bin"})
			}
		}
		p.Steps = append(p.Steps, s)
	}
	for _, k := range sortedKeys(sums) {
		p.Pools = append(p.Pools, *sums[k])
	}
	p.Titles = model.Uniq(p.Titles)
	if kind == "restore" {
		for _, id := range sortedKeys(ops) {
			op, err := e.Op(id)
			if err != nil {
				continue
			}
			for _, s := range op.Steps {
				if s.State != "done" {
					continue
				}
				src := e.name(s.Conn)
				key := op.ID + "|" + s.Conn + "|" + s.Target
				switch {
				case s.Kind == "remove" && c.Jobs == "remove":
					var v savedJob
					_, can := e.Adapter(s.Conn).(adapter.Rejoin)
					if can && e.DB.Get("savedjob", op.ID+"|"+s.ID, &v) == nil {
						p.Steps = append(p.Steps, Step{Kind: "rejoin", Conn: s.Conn, Target: s.Target, Name: s.Name, Dest: op.ID + "|" + s.ID, Soft: true, Text: "Add “" + s.Name + "” back to " + src})
					} else {
						p.Warn = append(p.Warn, "“"+s.Name+"” cannot be put back into "+src+" automatically. Add its torrent again by hand; the files will be there.")
					}
				case s.Kind == "unmonitor" && c.Manager == "remove":
					forgot := false
					for _, x := range op.Steps {
						forgot = forgot || x.Kind == "forget" && x.State == "done" && x.Conn == s.Conn && x.Target == s.Target
						if (x.Kind == "exclude" || x.Kind == "forget" && x.Block) && x.State == "done" && x.Conn == s.Conn && x.Target == s.Target {
							p.Steps = append(p.Steps, Step{Kind: "unexclude", Conn: s.Conn, Target: s.Target, Name: s.Name, IDs: s.IDs, Year: s.Year, MKind: s.MKind, Soft: true, Text: "Allow " + s.Name + " in " + src + " again"})
						}
					}
					if forgot {
						p.Steps = append(p.Steps, Step{Kind: "readd", Conn: s.Conn, Name: s.Name, Dest: key, Soft: true, Text: "Add " + s.Name + " back to " + src + " with its old settings"})
					} else if s.Was == nil || *s.Was {
						p.Steps = append(p.Steps, Step{Kind: "monitor", Conn: s.Conn, Target: s.Target, Name: s.Name, Units: s.Units, IDs: s.IDs, Soft: true, Text: "Have " + src + " watch for " + s.Name + " again"})
					}
					if !forgot {
						p.Steps = append(p.Steps, Step{Kind: "rescan", Conn: s.Conn, Target: s.Target, Name: s.Name, Soft: true, Text: "Have " + src + " look for the restored files"})
					}
				case s.Kind == "rescan" && c.Manager != "remove": // it knows the files are gone or changed, so it has to hear they are back
					p.Steps = append(p.Steps, Step{Kind: "rescan", Conn: s.Conn, Target: s.Target, Name: s.Name, Soft: true, Text: "Have " + src + " look for the restored files"})
				case s.Kind == "refresh":
					p.Steps = append(p.Steps, Step{Kind: "refresh", Conn: s.Conn, Paths: s.Paths, Soft: true, Text: "Refresh just this part of " + src})
				}
			}
		}
	}
	sealSteps(p)
	return p, nil
}

func (e *Engine) name(conn string) string {
	if c, ok := e.Conn(conn); ok {
		return c.Name
	}
	return "a connection that was removed"
}

func (e *Engine) PreviewBin(ctx context.Context, user, kind string, c Choice) (*Plan, error) {
	if kind != "restore" && kind != "empty" {
		return nil, errors.New("unknown action")
	}
	if len(c.Rows) == 0 {
		return nil, errors.New("nothing is selected")
	}
	p, err := e.binPlan(ctx, kind, c)
	if err != nil {
		return nil, err
	}
	return e.freeze(user, p)
}

// idle waits until nothing is being changed.
func (e *Engine) idle() { e.run.Lock(); e.run.Unlock() } //nolint

// waits lists what is held for a replacement that has not proven itself.
func (e *Engine) waits() map[string]bool {
	out := map[string]bool{}
	for _, x := range e.Swaps() {
		for _, o := range x.Old {
			out[o.Bin] = out[o.Bin] || x.open() && x.State != "ready"
		}
	}
	ops := map[string]bool{}
	for _, x := range e.Shrinks() {
		ops[x.Op] = x.Op != "" && x.open() && x.State != "ready"
	}
	for _, b := range e.Bin() {
		out[b.ID] = out[b.ID] || ops[b.Op]
	}
	return out
}

// Expire removes what has waited in the bin for as long as the owner chose.
func (e *Engine) Expire(ctx context.Context) {
	if e.Settings().Automatic.Stop {
		return
	}
	e.checkPins(ctx)
	waits := e.waits()
	var due []string
	for _, b := range e.Bin() {
		if b.Pin || waits[b.ID] {
			continue // these have their own rule
		}
		if b.State == "here" && e.Clock().After(b.Expires) {
			due = append(due, b.ID)
		}
	}
	if len(due) == 0 {
		return
	}
	for _, id := range due { // one by one, so one stuck file does not hold up the rest
		p, err := e.PreviewBin(ctx, "the recycle bin", "empty", Choice{Rows: []string{id}})
		if err == nil && len(p.Blocks) == 0 {
			_, err = e.Run(ctx, "the recycle bin", p.ID)
			e.idle()
		}
		if err != nil {
			log.Printf("recycle bin: %v", err)
		}
	}
}

func (e *Engine) folderRules(host, p, shown string) (out []Block) {
	for _, r := range e.oldRoots() {
		if r.Host != host || !model.Under(p, r.Path) {
			continue
		}
		if r.LookOnly || !r.OK {
			out = append(out, Block{Code: "folder", Title: shown, Text: shown + " is in a folder that cannot be changed."})
		}
		for _, d := range r.Protected {
			if model.Under(p, model.Clean(r.Path+"/"+d)) {
				out = append(out, Block{Code: "folder", Title: shown, Text: shown + " is in a protected folder."})
			}
		}
	}
	return out
}

// joinPlan previews turning two identical copies into one shared file. Both paths are named exactly.
// Rows are pairs: the file to keep, then its copy.
func (e *Engine) joinPlan(ctx context.Context, rows []string) (*Plan, error) {
	if len(rows) < 2 || len(rows)%2 != 0 || len(rows) > 400 {
		return nil, errors.New("name the two exact files")
	}
	l := e.fresh(ctx, nil)
	all := newPlan("join", Choice{Rows: rows})
	used := map[string]bool{}
	for i := 0; i < len(rows); i += 2 {
		if used[rows[i+1]] || used["keep "+rows[i+1]] || used[rows[i]] {
			return nil, errors.New("the same file was named twice")
		}
		used[rows[i+1]], used["keep "+rows[i]] = true, true
		p, err := e.joinOne(ctx, l, rows[i], rows[i+1])
		if err != nil {
			return nil, err
		}
		all.Blocks, all.Steps = append(all.Blocks, p.Blocks...), append(all.Steps, p.Steps...)
		all.Titles, all.Warn = model.Uniq(append(all.Titles, p.Titles...)), model.Uniq(append(all.Warn, p.Warn...))
		all.Locks = model.Uniq(append(all.Locks, p.Locks...))
		for _, x := range p.Pools {
			found := false
			for k := range all.Pools {
				if y := &all.Pools[k]; y.Pool == x.Pool {
					y.Later, y.Logical, found = y.Later+x.Later, y.Logical+x.Logical, true
				}
			}
			if !found {
				all.Pools = append(all.Pools, x)
			}
		}
	}
	sort.Strings(all.Locks)
	sealSteps(all)
	return all, nil
}

func (e *Engine) joinOne(ctx context.Context, l *Library, keep, other string) (*Plan, error) {
	p := newPlan("join", Choice{Rows: []string{keep, other}})
	a, b := l.Paths[keep], l.Paths[other]
	if a == nil || b == nil || a.E == nil || b.E == nil {
		return nil, errors.New("both files must be ones Outtakarr can see")
	}
	if a == b || a.Obj == b.Obj {
		return nil, errors.New("these are already one shared file")
	}
	f := e.FS(a.Host)
	if a.Host != b.Host || a.Obj.Pool != b.Obj.Pool || f == nil {
		return nil, errors.New("only files on the same disk can be shared")
	}
	ss, err := f.Stat(ctx, []string{a.Path, b.Path})
	if err != nil || !ss[0].Exists || !ss[1].Exists {
		return nil, errors.New("one of the files cannot be read")
	}
	same, err := f.Same(ctx, fsx.Pair{Keep: a.Path, Other: b.Path, KeepI: ss[0].ID, OthI: ss[1].ID})
	if err != nil {
		return nil, err
	}
	if !same {
		p.Blocks = append(p.Blocks, Block{Code: "differ", Text: "The two files have the same size but different contents. They are not copies."})
	}
	for _, x := range []*Path{a, b} {
		for _, r := range x.Obj.Paths {
			for _, j := range r.Jobs {
				if j.Busy || !j.Complete {
					p.Blocks = append(p.Blocks, Block{Code: "busy", Text: "“" + j.Name + "” is still changing one of them."})
				}
			}
		}
		p.Blocks = append(p.Blocks, e.folderRules(x.Host, x.Path, l.Show(x))...)
	}
	name := base(b.Path)
	if len(b.Obj.Ts) > 0 {
		name = b.Obj.Ts[0].Name
	}
	p.Titles = []string{name}
	k := ss[0].ID
	p.Steps = []Step{{Kind: "join", Host: b.Host, Path: b.Path, Dest: a.Path, Want: ss[1].ID, IDs: map[string]string{"keep": fmt.Sprintf("%d:%d:%d:%d", k.Dev, k.Ino, k.Size, k.Mtime)}, Shown: l.Show(b), Name: name, Alloc: ss[1].Alloc,
		Text: "Make " + l.Show(b) + " a second name for the same data as " + l.Show(a)}}
	later := ss[1].Alloc
	if ss[1].Nlink > 1 {
		later = 0
		p.Warn = append(p.Warn, "The replaced copy has other names too, so no space comes back until those are joined as well.")
	}
	p.Pools = []PoolSum{{Pool: a.Obj.Pool, Name: l.poolName(a.Obj.Pool), Later: later, Logical: ss[1].ID.Size}}
	p.Warn = append(p.Warn, "Every byte was compared and matches. The old copy waits in the recycle bin, so the space comes back when that is emptied.", "From then on the two paths are one file: editing one changes both, and they share one owner, one set of permissions and one date.")
	p.Locks = []string{"o:" + a.Obj.Key, "o:" + b.Obj.Key}
	for _, x := range p.Locks {
		if e.locks()[x] != "" {
			p.Blocks = append(p.Blocks, Block{Code: "locked", Text: "Another cleanup is working on one of these."})
		}
	}
	return p, nil
}

func (e *Engine) PreviewJoin(ctx context.Context, user string, pairs ...string) (*Plan, error) {
	p, err := e.joinPlan(ctx, pairs)
	if err != nil {
		return nil, err
	}
	return e.freeze(user, p)
}

// HostConf is another machine whose files are reached through a helper running there.
type HostConf struct {
	ID     string            `json:"id"`
	Name   string            `json:"name"`
	URL    string            `json:"url"`
	Secret map[string]string `json:"secret,omitempty"` // key
}

// Hosts lists the other machines. Their keys stay inside.
func (e *Engine) Hosts() []HostConf {
	hs, _ := store.All[HostConf](e.DB, "host")
	for i := range hs {
		hs[i].Secret = nil
	}
	return hs
}

// SaveHost tries the helper first, so a wrong key or address is found while the owner is looking.
func (e *Engine) SaveHost(ctx context.Context, h HostConf) error {
	if h.Secret["key"] == "" {
		var old HostConf
		if e.DB.Get("host", h.ID, &old) != nil || old.URL != h.URL {
			return errors.New("enter the key the helper showed when it started")
		}
		h.Secret, _ = e.DB.Unseal(old.Secret["sealed"])
	}
	f, err := helper.Dial(h.URL, h.Secret["key"], func() []fsx.Root { return e.rootsOf(h.ID) })
	if err != nil {
		return err
	}
	if _, err := f.Info(ctx); err != nil {
		return err
	}
	h.Secret = map[string]string{"sealed": e.DB.Seal(h.Secret)}
	if err := e.DB.Put("host", h.ID, h); err != nil {
		return err
	}
	e.SetFS(h.ID, f)
	e.look(ctx)
	e.rebuild()
	return nil
}

func (e *Engine) DropHost(id string) error {
	for _, r := range e.Settings().Roots {
		if r.Host == id {
			return errors.New("take its folders off the list first")
		}
	}
	e.mu.Lock()
	delete(e.hosts, id)
	e.mu.Unlock()
	return e.DB.Del("host", id)
}

func (h HostConf) open(e *Engine) (fsx.FS, error) {
	s, err := e.DB.Unseal(h.Secret["sealed"])
	if err != nil {
		return nil, err
	}
	return helper.Dial(h.URL, s["key"], func() []fsx.Root { return e.rootsOf(h.ID) })
}
