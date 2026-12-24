package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/ispacecase/reclaimarr/internal/adapter"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/fsx"
	"github.com/ispacecase/reclaimarr/internal/model"
)

// Choice is what the owner asked for. Each part is separate; nothing is added to it.
type Choice struct {
	Rows    []string `json:"rows"`
	Jobs    string   `json:"jobs"`   // keep, stop, remove
	Copies  []string `json:"copies"` // download, library, other
	Forever bool     `json:"forever"`
	Manager string   `json:"manager"` // leave, unmonitor, remove
	Block   bool     `json:"block"`   // keep it from being added again
	Refresh bool     `json:"refresh"`
	Get     string   `json:"get,omitempty"` // the one release that takes its place
}

type Step struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Text   string            `json:"text"`
	Conn   string            `json:"conn,omitempty"`
	Target string            `json:"target,omitempty"`
	Name   string            `json:"name,omitempty"`
	Title  string            `json:"title,omitempty"` // title key, for grouping
	Host   string            `json:"host,omitempty"`
	Path   string            `json:"path,omitempty"`
	Paths  []string          `json:"paths,omitempty"`
	Shown  string            `json:"shown,omitempty"`
	Want   fsx.Ident         `json:"want"`
	Nlink  uint64            `json:"nlink,omitempty"`
	Alloc  int64             `json:"alloc,omitempty"`
	Units  []string          `json:"units,omitempty"`
	IDs    map[string]string `json:"ids,omitempty"`
	Year   int               `json:"year,omitempty"`
	MKind  string            `json:"mkind,omitempty"`
	Data   bool              `json:"data,omitempty"`   // the program also deletes the data
	Block  bool              `json:"block,omitempty"`  // also block it, for managers that can only do both at once
	Pin    bool              `json:"pin,omitempty"`    // hold on to the files while it is removed, in case the program deletes them
	Soft   bool              `json:"soft,omitempty"`   // tidying up; failing does not undo anything
	NoUndo bool              `json:"noUndo,omitempty"` // cannot be taken back
	Was    *bool             `json:"was,omitempty"`
	Dest   string            `json:"dest,omitempty"`
	Bin    string            `json:"bin,omitempty"`
}

type Block struct {
	Code  string `json:"code"`
	Row   string `json:"row,omitempty"`
	Title string `json:"title,omitempty"`
	Text  string `json:"text"`
	Fix   string `json:"fix,omitempty"`
}

type Survivor struct {
	Title string `json:"title"`
	What  string `json:"what"` // file, download, manager
	Text  string `json:"text"`
}

type PoolSum struct {
	Pool    string `json:"pool"`
	Name    string `json:"name"`
	Now     int64  `json:"now"`     // comes back right away
	Later   int64  `json:"later"`   // comes back when the bin is emptied
	Unsure  int64  `json:"unsure"`  // cannot be promised
	Logical int64  `json:"logical"` // what the files add up to on paper
}

type Plan struct {
	ID      string     `json:"id"`
	Choice  Choice     `json:"choice"`
	By      string     `json:"by"`
	At      time.Time  `json:"at"`
	Expires time.Time  `json:"expires"`
	Steps   []Step     `json:"steps"`
	Blocks  []Block    `json:"blocks"`
	Auto    []Block    `json:"autoBlocks"` // fine for a person to approve, never for automation
	Stays   []Survivor `json:"stays"`
	Returns []string   `json:"returns"` // what could bring it back
	Warn    []string   `json:"warn"`
	Pools   []PoolSum  `json:"pools"`
	Titles  []string   `json:"titles"`
	Names   []string   `json:"names"`
	Digest  string     `json:"digest"`
	Locks   []string   `json:"locks"`
	Used    bool       `json:"used,omitempty"`
	Rule    string     `json:"rule,omitempty"`
	Kind    string     `json:"kind,omitempty"` // cleanup, restore, empty, join, replace
	Hidden  bool       `json:"hidden,omitempty"`
}

func (p *Plan) Totals() (now, later, unsure, logical int64) {
	for _, x := range p.Pools {
		now, later, unsure, logical = now+x.Now, later+x.Later, unsure+x.Unsure, logical+x.Logical
	}
	return
}

var sidecar = map[string]bool{".srt": true, ".sub": true, ".idx": true, ".ass": true, ".ssa": true, ".vtt": true, ".sup": true, ".nfo": true, ".jpg": true, ".jpeg": true, ".png": true, ".tbn": true, ".webp": true, ".txt": true, ".xml": true, ".bif": true, ".sfv": true, ".url": true, ".lrc": true, ".opf": true, ".cue": true, ".log": true, ".m3u": true, ".edl": true, ".md5": true}

type planner struct {
	l     *Library
	c     Choice
	p     *Plan
	objs  map[*Obj]bool
	jobs  map[*JobN]bool
	expl  map[*JobN]bool // chosen by name
	objx  map[*Obj]bool  // chosen by name
	gone  map[*Path]bool
	whole map[*T]bool
	units map[*T]map[*UnitN]bool
	ts    []*T
	pick  map[*Path]bool
}

// Plan works out exactly what a choice means, without changing anything.
func (l *Library) Plan(c Choice) *Plan {
	p := &Plan{Choice: c, Kind: "cleanup", Steps: []Step{}, Blocks: []Block{}, Auto: []Block{}, Stays: []Survivor{}, Returns: []string{}, Warn: []string{}, Pools: []PoolSum{}, Titles: []string{}}
	x := &planner{l: l, c: c, p: p, objs: map[*Obj]bool{}, jobs: map[*JobN]bool{}, expl: map[*JobN]bool{}, objx: map[*Obj]bool{}, gone: map[*Path]bool{}, whole: map[*T]bool{}, units: map[*T]map[*UnitN]bool{}, pick: map[*Path]bool{}}
	x.build()
	x.seal()
	return p
}

func (x *planner) block(code, row, title, text, fix string) {
	b := Block{code, row, title, text, fix}
	for _, y := range x.p.Blocks {
		if y == b {
			return
		}
	}
	x.p.Blocks = append(x.p.Blocks, b)
}

// word refuses an instruction nobody taught us, rather than guessing or leaving it out.
func (x *planner) word(what, got string, known ...string) {
	if !slices.Contains(known, got) {
		x.block("unclear", "", "", fmt.Sprintf("“%s” is not something that can be done with a %s.", got, what), "")
	}
}

func (x *planner) build() {
	l, c, p := x.l, x.c, x.p
	copies := map[string]bool{}
	for _, k := range c.Copies {
		copies[k] = true
		x.word("copy", k, "download", "library", "other")
	}
	x.word("download", c.Jobs, "", "keep", "stop", "remove")
	x.word("manager", c.Manager, "", "leave", "unmonitor", "remove")
	if len(c.Rows) == 0 {
		x.block("empty", "", "", "Nothing is selected.", "")
		return
	}
	if len(copies) == 0 && c.Jobs != "stop" && c.Jobs != "remove" && c.Manager != "unmonitor" && c.Manager != "remove" {
		x.block("empty", "", "", "Nothing was chosen to happen.", "Pick at least one thing to do.")
	}
	seen := map[string]bool{}
	var scopes []*Scope
	for _, r := range c.Rows {
		s := l.Scope(r)
		if s == nil {
			x.block("gone", r, "", "One of the selected things is no longer there.", "Refresh and select again.")
			continue
		}
		if seen[s.id()] {
			continue
		}
		seen[s.id()] = true
		scopes = append(scopes, s)
		if s.T != nil && l.W.Swapping[s.T.Key] {
			x.block("busy", r, s.T.Name, "A smaller version of it is on its way.", "Wait for that, or put it back to how it was first.")
		}
		if s.T != nil && s.Job == nil {
			x.ts = addT(x.ts, s.T)
			if x.units[s.T] == nil {
				x.units[s.T] = map[*UnitN]bool{}
			}
			for _, u := range s.Units {
				x.units[s.T][u] = true
			}
			x.whole[s.T] = x.whole[s.T] || s.Whole
		}
		for _, o := range s.Objs {
			x.objs[o] = true
			if s.Obj != nil {
				x.objx[o] = true
			}
		}
		if s.Job != nil {
			x.expl[s.Job] = true
			for _, t := range s.Job.Ts {
				x.ts = addT(x.ts, t)
				if x.units[t] == nil {
					x.units[t] = map[*UnitN]bool{}
				}
				for _, u := range t.Units {
					if touches(u, s.Objs) {
						x.units[t][u] = true
					}
				}
			}
		}
		if c.Jobs == "stop" || c.Jobs == "remove" {
			for _, j := range s.Jobs {
				x.jobs[j] = true
			}
		}
	}
	for _, s := range scopes {
		x.guard(s, len(copies) > 0)
	}
	for _, t := range x.ts {
		p.Titles = append(p.Titles, t.Name)
		p.Hidden = p.Hidden || t.Priv
	}
	p.Titles = model.Uniq(p.Titles)
	jobs := x.sortedJobs()
	for _, j := range jobs {
		x.job(j)
	}
	x.files(copies, jobs)
	x.managers(copies)
	x.steps(copies, jobs)
}

func (s *Scope) id() string {
	if s.T != nil && s.Whole {
		return "t:" + s.T.Key
	}
	return s.Row
}

func (x *planner) sortedJobs() []*JobN {
	var out []*JobN
	for j := range x.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Key() < out[b].Key() })
	return out
}

func (x *planner) guard(s *Scope, files bool) {
	l := x.l
	level := map[string]string{"t:": "title", "g:": "group", "u:": "unit", "f:": "file", "j:": "job"}[s.Row[:2]]
	r := l.row(level, s)
	name := r.Title
	if r.Sub != "" {
		name += " " + r.Sub
	} else if r.Name != "" {
		name += ", " + r.Name
	}
	for _, q := range r.Reasons {
		switch q.Code {
		case "favorite", "watching", "playing":
			if !files {
				continue
			}
		case "request":
			if !files && x.c.Manager == "leave" {
				continue
			}
		case "rare", "busy":
			if !files && len(x.jobs) == 0 {
				continue
			}
		}
		fix := map[string]string{"keep": "Remove the keep first if you changed your mind.", "favorite": "Favorites can be turned off as a protection in Settings.", "playing": "Try again when it has finished.", "busy": "Try again when it has finished.", "rule": "Change the rule in Settings."}[q.Code]
		x.block(q.Code, s.Row, name, name+" is protected: "+q.Text+".", fix)
	}
	if files {
		for _, o := range s.Objs {
			for _, p := range o.Paths {
				for _, i := range p.Items {
					x.fresh(i.Conn, s.Row, name, true)
				}
				for _, f := range p.Files {
					x.fresh(f.T.Conn, s.Row, name, false)
				}
			}
		}
		for _, d := range l.W.Sources { // a cross-seed could be hiding in a program that is not answering
			if d.Holds && sameHost(d.Host, s) {
				x.fresh(d.ID, s.Row, name, false)
			}
		}
		for _, j := range l.Jobs {
			if src := l.W.source(j.Conn); hidden(j) && src != nil && sameHost(src.Host, s) && x.couldUse(j, src, s) {
				x.block("unknown", "j:"+j.Key(), j.Name, "“"+j.Name+"” in "+src.Name+" may use these files, but it does not say which files it has.", "Wait until it does, or remove that download first.")
			}
		}
	}
}

// hidden: a download that has data but does not say where. A magnet still waiting for its details has none yet.
func hidden(j *JobN) bool {
	return !j.FilesKnown && (j.Size > 0 || j.Complete) && (!j.Usenet || j.Src != nil && j.Src.Family == "extra")
}

func (x *planner) couldUse(j *JobN, src *Source, s *Scope) bool {
	dir, ok := model.Translate(src.Mappings, j.Dir)
	for _, o := range s.Objs {
		for _, p := range o.Paths {
			if j.Dir == "" || p.Host == src.Host && (!ok || model.Under(p.Path, dir)) { // an unmatched folder could be anywhere
				return true
			}
		}
	}
	return false
}

func sameHost(h string, s *Scope) bool {
	for _, o := range s.Objs {
		if o.Host == h {
			return true
		}
	}
	return false
}

func (x *planner) fresh(conn, row, name string, streams bool) {
	src := x.l.W.source(conn)
	if src == nil {
		return
	}
	if src.Trouble != "" || src.Snap == nil {
		x.block("stale", "", "", src.Name+" is not answering, so its last good information cannot be trusted for deleting. "+src.Trouble, "Fix the connection, or remove it in Settings if you no longer use it.")
	} else if e := x.l.W.StreamX[conn]; streams && e != "" {
		x.block("stale", "", "", "It is not possible to see who is watching on "+src.Name+" right now. "+e, "Try again in a moment.")
	}
}

func (x *planner) job(j *JobN) {
	l := x.l
	if ok, why := l.seedOK(j); ok != Yes {
		x.block("seeding", "j:"+j.Key(), j.Name, "“"+j.Name+"” must keep seeding: "+why+".", "Change the rule in Settings, or let this one download off its rule.")
	}
	x.fresh(j.Conn, "", "", false)
	if !j.FilesKnown && len(x.c.Copies) > 0 {
		x.block("unknown", "j:"+j.Key(), j.Name, "The files inside “"+j.Name+"” are not known.", "")
	}
	if x.expl[j] {
		return
	}
	others := []string{}
	for _, o := range j.Objs {
		if x.objs[o] || !referenced(o) {
			continue
		}
		n := ""
		for _, t := range o.Ts {
			n = t.Name
			for _, u := range t.Units {
				if touches(u, []*Obj{o}) {
					n = t.Name + " " + u.Key
				}
			}
		}
		others = append(others, n)
	}
	if len(others) > 0 {
		others = model.Uniq(others)
		x.block("pack", "j:"+j.Key(), j.Name, fmt.Sprintf("The download “%s” also holds %d you did not select: %s.", j.Name, len(others), brief(others, 4)), "Select those too, or leave the download alone.")
	}
}

func brief(s []string, n int) string {
	if len(s) > n {
		return strings.Join(s[:n], ", ") + fmt.Sprintf(" and %d more", len(s)-n)
	}
	return strings.Join(s, ", ")
}

func referenced(o *Obj) bool {
	for _, p := range o.Paths {
		if len(p.Files) > 0 || len(p.Items) > 0 {
			return true
		}
	}
	return false
}

func (x *planner) files(copies map[string]bool, jobs []*JobN) {
	l, c := x.l, x.c
	if len(copies) == 0 {
		x.staysAll()
		return
	}
	cand := map[*Path]bool{}
	for _, r := range c.Rows {
		s := l.Scope(r)
		if s == nil {
			continue
		}
		own := map[*Path]bool{}
		if s.Job != nil {
			for _, p := range s.Job.At {
				own[p] = true
			}
		}
		for _, o := range s.Objs {
			for _, p := range o.Paths {
				if s.Job == nil || own[p] || l.role(p) == "library" {
					cand[p] = true
				}
			}
		}
	}
	if copies["download"] && c.Jobs == "remove" { // the rest of what these downloads brought along
		for _, j := range jobs {
			for _, p := range j.At {
				cand[p] = true
			}
		}
	}
	for p := range cand {
		role := l.role(p)
		if p.Missing {
			continue
		}
		if role == "both" && (!copies["download"] || !copies["library"]) {
			continue
		}
		if role == "both" || copies[role] {
			x.pick[p] = true
		}
	}
	x.sidecars(copies)
	paths := x.picked()
	for _, p := range paths {
		x.path(p)
	}
	x.account()
}

func (x *planner) picked() []*Path {
	out := make([]*Path, 0, len(x.pick))
	for p := range x.pick {
		out = append(out, p)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Key() < out[b].Key() })
	return out
}

// sidecars adds the subtitles, artwork and notes that belong to a library file being removed. Anything else
// found next to it is left alone and mentioned.
func (x *planner) sidecars(copies map[string]bool) {
	if !copies["library"] {
		return
	}
	l := x.l
	for _, p := range x.picked() {
		if len(p.Files) == 0 && len(p.Items) == 0 {
			continue
		}
		stem := strings.TrimSuffix(path.Base(p.Path), path.Ext(p.Path))
		for _, q := range l.dirs[p.Host+"|"+path.Dir(p.Path)] {
			if q.E != nil && !x.pick[q] && len(q.Jobs)+len(q.Files)+len(q.Items) == 0 && strings.HasPrefix(path.Base(q.Path), stem+".") && sidecar[strings.ToLower(path.Ext(q.Path))] {
				x.pick[q] = true
			}
		}
	}
	for _, t := range x.ts {
		if !x.whole[t] {
			continue
		}
		for _, r := range t.Refs {
			s := l.W.source(r.Conn)
			if r.Folder == "" || s == nil {
				continue
			}
			dir, _ := model.Translate(s.Mappings, r.Folder)
			var extra []*Path
			clear := true
			for d, ps := range l.dirs {
				h, dd, _ := strings.Cut(d, "|")
				if h != s.Host || !model.Under(dd, dir) {
					continue
				}
				for _, q := range ps {
					if q.E == nil || x.pick[q] {
						continue
					}
					if len(q.Jobs)+len(q.Files)+len(q.Items) > 0 {
						clear = false
					} else if sidecar[strings.ToLower(path.Ext(q.Path))] {
						extra = append(extra, q)
					} else {
						x.p.Warn = append(x.p.Warn, l.Show(q)+" is not known to any app, so it is left alone.")
					}
				}
			}
			if clear && dir != "/" {
				for _, q := range extra {
					x.pick[q] = true
				}
			}
		}
	}
	sort.Strings(x.p.Warn)
}

func (x *planner) path(p *Path) {
	l := x.l
	shown := l.Show(p)
	name := base(p.Path)
	if p.Symlink {
		x.block("link", "", name, shown+" is a symbolic link, and those are never touched.", "Remove it by hand.")
		return
	}
	for _, j := range p.Jobs {
		if !x.jobs[j] || x.c.Jobs != "remove" {
			why := "Remove that download as well, or leave this copy."
			if x.jobs[j] {
				why = "Choose “remove the download” instead of only stopping it."
			}
			x.block("shared", "j:"+j.Key(), name, "“"+j.Name+"” in "+j.Src.Name+" still needs "+shown+".", why)
		}
	}
	for _, f := range p.Files {
		s := l.W.source(f.T.Conn)
		var t *T
		for _, y := range p.Obj.Ts {
			for _, r := range y.Refs {
				if r == f.T {
					t = y
				}
			}
		}
		if t == nil {
			continue
		}
		in := false
		for _, y := range x.ts {
			in = in || y == t
		}
		if !in && !x.objx[p.Obj] {
			x.block("multi", "", name, shown+" also belongs to "+t.Name+" in "+s.Name+", which you did not select.", "Select it too, or leave this file.")
			continue
		}
		if x.objx[p.Obj] || x.whole[t] {
			continue
		}
		var miss []string
		for _, u := range t.Units {
			if touches(u, []*Obj{p.Obj}) && !x.units[t][u] {
				miss = append(miss, u.Key)
			}
		}
		if len(miss) > 0 {
			x.block("multi", "", name, name+" also holds "+brief(miss, 4)+", which you did not select.", "Select every episode in the file, or leave it.")
		}
	}
	// The owner's folder rules come first, however the file would be removed.
	r := rootFor(l.W, p.Host, p.Path)
	if r != nil && !r.OK {
		x.block("folder", "", name, "The folder “"+r.Label+"” is not available. "+r.Problem, "")
	}
	for _, q := range l.W.Set.Roots {
		if q.Host != p.Host || !model.Under(p.Path, q.Path) {
			continue
		}
		if q.LookOnly {
			x.block("folder", "", name, "The folder “"+q.Label+"” is set to look only.", "Change that in Settings.")
		}
		for _, d := range q.Protected {
			if model.Under(p.Path, model.Clean(q.Path+"/"+d)) {
				x.block("folder", "", name, shown+" is in a protected folder.", "Protected folders are never changed.")
			}
		}
	}
	if p.E != nil && p.E.Stuck != "" {
		fix := "Nothing is started that could not be finished. Solve that and look again."
		if p.E.Stuck == fsx.ErrNotOurs.Error() {
			fix = "Run Reclaimarr as the user that owns the media, or give that folder's group the right to write."
		}
		x.block("folder", "", name, "Reclaimarr cannot move "+shown+": "+strings.TrimSuffix(p.E.Stuck, ".")+".", fix)
	}
	if p.E == nil { // no direct access to the disk
		x.remote(p)
		return
	}
	if r == nil {
		x.block("folder", "", name, shown+" is not in a folder Reclaimarr may touch.", "Add its folder in Settings.")
	}
}

// remote handles files that can only be removed by asking the program that owns them.
func (x *planner) remote(p *Path) {
	l := x.l
	shown := l.Show(p)
	if !x.c.Forever {
		x.block("remote", "", base(p.Path), shown+" can only be deleted for good, because Reclaimarr cannot reach that disk itself.", "Choose permanent deletion, or run the helper on that machine to get a recycle bin.")
		return
	}
	switch l.role(p) {
	case "library":
		if len(p.Files) == 0 {
			x.block("remote", "", base(p.Path), "No manager knows "+shown+", and Reclaimarr cannot reach that disk itself.", "Run the helper on that machine.")
		}
	case "download":
		if len(p.Jobs) != 1 {
			x.block("remote", "", base(p.Path), "More than one download uses "+shown+", so no program can be asked to delete just this.", "Run the helper on that machine.")
			return
		}
		for _, q := range p.Jobs[0].At {
			if !x.pick[q] && !q.Missing || len(q.Jobs) > 1 {
				x.block("remote", "", base(p.Path), "“"+p.Jobs[0].Name+"” can only be deleted as a whole, and part of it has to stay.", "Run the helper on that machine.")
				return
			}
		}
	default:
		x.block("remote", "", base(p.Path), "One path, "+shown+", is both the download and the library copy, and Reclaimarr cannot reach that disk itself.", "Run the helper on that machine.")
	}
}

// account counts what comes back. Each real file once, and only when every name it has is going.
func (x *planner) account() {
	l := x.l
	objs := map[*Obj]bool{}
	for p := range x.pick {
		objs[p.Obj] = true
	}
	for o := range x.objs {
		objs[o] = true
	}
	sums := map[string]*PoolSum{}
	keys := []string{}
	for o := range objs {
		keys = append(keys, o.Key)
	}
	sort.Strings(keys)
	for _, k := range keys {
		o := l.Objs[k]
		if allMissing(o) {
			continue
		}
		pool := o.Pool
		if pool == "" {
			pool = o.Host + "/?"
		}
		s := sums[pool]
		if s == nil {
			s = &PoolSum{Pool: pool, Name: l.poolName(pool)}
			if s.Name == "" {
				s.Name = "a disk Reclaimarr cannot see"
			}
			sums[pool] = s
		}
		s.Logical += o.Size
		n, all := uint64(o.names(func(p *Path) bool { return x.pick[p] })), uint64(o.names(nil))
		title := base(o.Paths[0].Path)
		if len(o.Ts) > 0 {
			title = o.Ts[0].Name
		}
		for _, p := range o.Paths {
			if !x.pick[p] && !p.Missing {
				x.p.Stays = append(x.p.Stays, Survivor{title, "file", l.Show(p)})
			}
		}
		switch {
		case !o.Known:
			if x.pick[o.Paths[0]] {
				s.Unsure += o.Size
			}
		case n > o.Nlink:
			s.Unsure += o.Alloc
			x.p.Warn = append(x.p.Warn, "The link count of "+title+" does not add up, so its space is not promised.")
			x.p.Auto = append(x.p.Auto, Block{"unsure", "", title, "Its link count does not add up.", ""})
		case n == 0 || n < all:
		case n < o.Nlink:
			t := fmt.Sprintf("%s has %s somewhere Reclaimarr cannot see, so nothing comes back until that goes too.", title, count(int(o.Nlink-n), "more name"))
			x.p.Warn = append(x.p.Warn, t)
			x.p.Stays = append(x.p.Stays, Survivor{title, "file", fmt.Sprintf("%s in a place Reclaimarr cannot see", count(int(o.Nlink-n), "name"))})
			x.p.Auto = append(x.p.Auto, Block{"unseen", "", title, t, "Add the folder it is in."})
		case o.Fuzzy:
			s.Unsure += o.Alloc
		case x.c.Forever:
			s.Now += o.Alloc
		default:
			s.Later += o.Alloc
		}
	}
	for _, k := range sortedKeys(sums) {
		x.p.Pools = append(x.p.Pools, *sums[k])
		if sums[k].Unsure > 0 {
			x.p.Auto = append(x.p.Auto, Block{"unsure", "", "", "Some of the space cannot be promised.", ""})
		}
	}
}

func (x *planner) staysAll() { x.account() }

// refsOf lists the manager entries a selection reaches, with the units it covers in each.
func (x *planner) refsOf(t *T) (out []*model.Title, units map[*model.Title][]string) {
	units = map[*model.Title][]string{}
	for _, r := range t.Refs {
		if x.whole[t] {
			out = append(out, r)
			continue
		}
		var us []string
		for _, u := range t.Units {
			if x.units[t][u] {
				for _, q := range u.Refs {
					if q.T == r {
						us = append(us, q.U.ID)
					}
				}
			}
		}
		file := false
		for i := range r.Files {
			p := x.l.at(x.l.W.source(r.Conn), r.Files[i].Path, 0)
			file = file || x.objs[p.Obj]
		}
		if len(us) > 0 && (file || len(x.objx) == 0) {
			out, units[r] = append(out, r), us
		} else if len(r.Units) == 0 && file {
			out = append(out, r)
		}
	}
	return
}

func (x *planner) managers(copies map[string]bool) {
	l, c := x.l, x.c
	for _, t := range x.ts {
		refs, units := x.refsOf(t)
		for _, r := range refs {
			src := l.W.source(r.Conn)
			us := units[r]
			name := t.Name
			if c.Manager == "unmonitor" || c.Manager == "remove" {
				x.fresh(r.Conn, "", "", false)
				if g := partAlbum(r, us); g != "" && (src.Kind == "lidarr" || src.Kind == "readarr") {
					x.block("part", "", name, src.Name+" watches whole albums, and only part of “"+g+"” is selected.", "Select the whole album, or leave the manager alone.")
				}
			}
			if c.Manager == "remove" {
				left := 0
				for i := range r.Files {
					p := l.at(src, r.Files[i].Path, 0)
					if !x.pick[p] && !p.Missing {
						left++
					}
				}
				if left > 0 {
					x.block("notempty", "", name, fmt.Sprintf("%s cannot be removed from %s while %d of its files stay.", name, src.Name, left), "Stop watching for it instead, or remove its library copy too.")
				}
			}
			on := r.Monitored == nil || *r.Monitored
			if on && len(us) > 0 {
				on = false
				for _, u := range r.Units {
					for _, id := range us {
						on = on || u.ID == id && (u.Monitored == nil || *u.Monitored)
					}
				}
			}
			switch {
			case c.Manager == "remove" && !c.Block:
				x.p.Returns = append(x.p.Returns, "An import list in "+src.Name+" could add "+name+" again, because it will not be blocked.")
			case c.Manager == "leave" && on && copies["library"]:
				x.p.Returns = append(x.p.Returns, src.Name+" is still watching for "+name+" and will probably download it again.")
			case c.Manager == "unmonitor" && c.Block && len(us) > 0 && !x.whole[t]:
				x.p.Warn = append(x.p.Warn, "Only whole titles can be blocked from being added again. "+name+" is just no longer watched for.")
			}
			if c.Manager == "leave" {
				x.p.Stays = append(x.p.Stays, Survivor{name, "manager", src.Name + " still lists it"})
			}
		}
		if c.Manager != "leave" && copies["library"] {
			for _, r := range t.Refs {
				if !hasRef(refs, r) && (r.Monitored == nil || *r.Monitored) && len(x.units[t]) == 0 {
					x.p.Returns = append(x.p.Returns, l.W.name(r.Conn)+" also watches for "+t.Name+".")
				}
			}
		}
		for _, q := range t.Reqs {
			if q.Status == "pending" || q.Status == "approved" {
				x.p.Returns = append(x.p.Returns, q.Name+"'s open request could bring "+t.Name+" back.")
			}
		}
		if len(t.Reqs) > 0 && copies["library"] {
			x.p.Returns = append(x.p.Returns, "Someone could request "+t.Name+" again. Blocking it in the manager does not stop requests.")
		}
	}
	x.p.Returns = model.Uniq(x.p.Returns)
}

func hasRef(rs []*model.Title, r *model.Title) bool {
	for _, y := range rs {
		if y == r {
			return true
		}
	}
	return false
}

// crowded says why a download's folder holds more than the download. If its server did delete the folder, other
// things would go too, and those are not being held.
func (x *planner) crowded(j *JobN) string {
	mine := map[*Path]bool{}
	dirs := map[string]bool{}
	for _, p := range j.At {
		mine[p] = true
		dirs[path.Dir(p.Path)] = true
	}
	host := j.Src.Host
	dir, ok := model.Translate(j.Src.Mappings, j.Dir)
	if !ok || j.Dir == "" {
		return "it does not say which folder it uses"
	}
	dirs[dir] = true
	for d := range dirs {
		for _, r := range x.l.W.Roots {
			if r.Host == host && model.Under(r.Path, d) {
				return "it sits directly in a shared folder"
			}
		}
	}
	for _, p := range x.l.Paths {
		if p.Host != host || mine[p] {
			continue
		}
		for d := range dirs {
			if model.Under(p.Path, d) {
				return "its folder also holds " + base(p.Path)
			}
		}
	}
	return ""
}

func blocksAlone(s *Source) bool {
	k := adapter.Find(s.Kind)
	return k == nil || !k.BlocksOnlyRemoved
}

func partAlbum(r *model.Title, us []string) string {
	pick, left := map[string]bool{}, map[string]bool{}
	in := map[string]bool{}
	for _, u := range us {
		in[u] = true
	}
	for _, u := range r.Units {
		if in[u.ID] {
			pick[u.Group] = true
		} else {
			left[u.Group] = true
		}
	}
	for g := range pick {
		if left[g] {
			return g
		}
	}
	return ""
}

func (x *planner) steps(copies map[string]bool, jobs []*JobN) {
	l, c, p := x.l, x.c, x.p
	add := func(s Step) { p.Steps = append(p.Steps, s) }
	var forget, rescan []Step
	for _, t := range x.ts {
		refs, units := x.refsOf(t)
		for _, r := range refs {
			src := l.W.source(r.Conn)
			b := Step{Conn: r.Conn, Target: r.ID, Name: t.Name, Title: t.Key, IDs: r.IDs, Year: r.Year, MKind: r.Kind, Units: units[r], Was: r.Monitored}
			what := t.Name
			if len(b.Units) > 0 {
				what = fmt.Sprintf("%s (%s)", t.Name, unitText(t, x.units[t]))
			}
			if c.Manager == "unmonitor" || c.Manager == "remove" {
				s := b
				s.Kind, s.Text = "unmonitor", "Tell "+src.Name+" to stop watching for "+what
				if c.Manager == "remove" {
					s.Units = nil
				}
				add(s)
				if c.Block && !blocksAlone(src) {
					if c.Manager != "remove" {
						p.Warn = append(p.Warn, src.Name+" can only block a title while removing it from its list. "+t.Name+" stays listed there without being watched for, which also keeps it from coming back.")
					}
				} else if c.Block && (x.whole[t] || c.Manager == "remove" || len(r.Units) == 0) {
					s := b
					s.Kind, s.Text = "exclude", "Block "+t.Name+" from being added to "+src.Name+" again"
					add(s)
				}
			}
			if c.Manager == "remove" {
				s := b
				s.Kind, s.Text = "forget", "Remove "+t.Name+" from "+src.Name
				if c.Block && !blocksAlone(src) {
					s.Block, s.Text = true, s.Text+" and block it from being added again"
				}
				forget = append(forget, s)
			} else if copies["library"] && len(r.Files) > 0 {
				s := b
				s.Kind, s.Text, s.Soft = "rescan", "Have "+src.Name+" look again, so it knows the files are gone", true
				rescan = append(rescan, s)
			}
		}
	}
	for _, j := range jobs {
		if j.Src.Snap != nil && j.Src.Snap.ReadOnly {
			x.block("readonly", "j:"+j.Key(), j.Name, "“"+j.Name+"” comes from "+j.Src.Name+", which only informs. Reclaimarr cannot tell it to do anything.", "Remove the download in the program it belongs to, then bring in a newer list.")
			continue
		}
		s := Step{Conn: j.Conn, Target: j.ID, Name: j.Name}
		if len(j.Ts) > 0 {
			s.Title = j.Ts[0].Key
		}
		if c.Jobs == "stop" {
			s.Kind, s.Text = "stop", "Stop “"+j.Name+"” in "+j.Src.Name+", keeping its data"
		} else {
			s.Kind, s.Text = "remove", "Remove “"+j.Name+"” from "+j.Src.Name+", keeping its data for now"
			for _, q := range j.At {
				if q.E == nil && !q.Missing && x.pick[q] {
					s.Data = true
				}
			}
			s.Host = j.Src.Host
			for _, q := range j.At {
				if q.E != nil {
					s.Paths = append(s.Paths, q.Path)
				}
			}
			if j.Src.Snap != nil && j.Src.Snap.Unproven != "" && !s.Data {
				s.Pin = true
				s.Text += ". Its files are held in the recycle bin meanwhile, because that server cannot promise to leave them alone"
				if j.Src.Snap.Refuses {
					x.block("unproven", "j:"+j.Key(), j.Name, "Removing “"+j.Name+"” is not tried: "+j.Src.Snap.Unproven+".", "If you know those commands leave files alone, say so in the settings of "+j.Src.Name+".")
				} else if why := x.crowded(j); why != "" {
					x.block("unproven", "j:"+j.Key(), j.Name, "Removing “"+j.Name+"” might delete files, because "+j.Src.Snap.Unproven+", and "+why+".", "If you know that server leaves files alone, say so in the settings of "+j.Src.Name+".")
				} else if !j.FilesKnown || len(s.Paths) < len(j.At) || len(s.Paths) == 0 {
					x.block("unproven", "j:"+j.Key(), j.Name, "Removing “"+j.Name+"” might delete its files: "+j.Src.Snap.Unproven+".", "Give Reclaimarr access to the folder it is in, and it can hold on to the files while the download is removed.")
				}
			}
			if s.Data {
				s.Paths = nil
				s.NoUndo, s.Text = true, "Have "+j.Src.Name+" delete “"+j.Name+"” and its data for good"
				for _, q := range j.At {
					s.Paths = append(s.Paths, q.Path)
				}
			}
		}
		add(s)
	}
	dirs, seen := map[string]map[string]bool{}, map[string]bool{}
	refresh := map[string][]string{}
	for _, q := range x.picked() {
		s := Step{Host: q.Host, Path: q.Path, Shown: l.Show(q)}
		if len(q.Obj.Ts) > 0 {
			s.Title, s.Name = q.Obj.Ts[0].Key, q.Obj.Ts[0].Name
		}
		for _, src := range l.W.Sources {
			if src.Family == "player" && src.Host == q.Host && src.Snap != nil {
				back := model.Back(src.Mappings, q.Path)
				for _, sec := range src.Snap.Sections {
					for _, sp := range sec.Paths {
						if model.Under(back, sp) {
							refresh[src.ID] = append(refresh[src.ID], back)
						}
					}
				}
			}
		}
		if q.E == nil {
			if l.role(q) == "library" && len(q.Files) > 0 {
				f := q.Files[0]
				s.Kind, s.Conn, s.Target, s.NoUndo = "askfile", f.T.Conn, f.F.ID, true
				s.Text, s.IDs = "Have "+l.W.name(f.T.Conn)+" delete "+s.Shown+" for good", map[string]string{"title": f.T.ID}
				add(s)
			}
			continue
		}
		d := dirent(q.E)
		if seen[q.Host+d] {
			continue // the same entry seen through another mount
		}
		seen[q.Host+d] = true
		s.Want, s.Nlink, s.Alloc = q.E.ID, q.Obj.Nlink, q.Obj.Alloc
		if c.Forever {
			s.Kind, s.Text, s.NoUndo = "delete", "Delete "+s.Shown+" for good", true
		} else {
			s.Kind, s.Text = "bin", "Move "+s.Shown+" to the recycle bin"
		}
		add(s)
		if dirs[q.Host] == nil {
			dirs[q.Host] = map[string]bool{}
		}
		if r := rootFor(l.W, q.Host, q.Path); r != nil {
			for d := path.Dir(q.Path); d != strings.TrimRight(r.Path, "/") && model.Under(d, r.Path); d = path.Dir(d) {
				if x.anchors()[q.Host+"|"+d] {
					break
				}
				if x.emptied(q.Host, d) {
					dirs[q.Host][d] = true
				}
			}
		}
	}
	// a second or third link of one file: each earlier removal lowers the count the next one should see
	left := map[fsx.Ident]uint64{}
	for i := range p.Steps {
		s := &p.Steps[i]
		if s.Kind == "delete" {
			if _, ok := left[s.Want]; !ok {
				left[s.Want] = s.Nlink
			}
			s.Nlink = left[s.Want]
			left[s.Want]--
		}
	}
	for _, h := range sortedKeys(dirs) {
		if ds := sortedKeys(dirs[h]); len(ds) > 0 {
			add(Step{Kind: "tidy", Host: h, Paths: ds, Soft: true, Text: fmt.Sprintf("Remove %s if left empty", count(len(ds), "folder"))})
		}
	}
	p.Steps = append(p.Steps, forget...)
	p.Steps = append(p.Steps, rescan...)
	if c.Refresh {
		for _, k := range sortedKeys(refresh) {
			add(Step{Kind: "refresh", Conn: k, Paths: model.Uniq(refresh[k]), Soft: true, Text: "Refresh just this part of " + l.W.name(k)})
		}
	}
	for i := range p.Steps {
		p.Steps[i].ID = fmt.Sprintf("s%03d", i+1)
	}
	if c.Jobs == "stop" || c.Jobs == "remove" {
		if len(jobs) == 0 {
			p.Warn = append(p.Warn, "There is no download for this.")
		}
	} else {
		for _, o := range sortedObjs(x.objs) {
			for _, j := range jobsOf([]*Obj{o}) {
				p.Stays = append(p.Stays, Survivor{j.Name, "download", j.Src.Name + " keeps “" + j.Name + "”"})
			}
		}
	}
	st := p.Stays[:0]
	seenS := map[Survivor]bool{}
	for _, s := range p.Stays {
		if !seenS[s] {
			seenS[s] = true
			st = append(st, s)
		}
	}
	p.Stays = st
}

func sortedObjs(m map[*Obj]bool) []*Obj {
	var out []*Obj
	for o := range m {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// anchors are folders apps depend on even when empty: library roots, download folders and everything above them.
func (x *planner) anchors() map[string]bool {
	l := x.l
	if l.anchor != nil {
		return l.anchor
	}
	l.anchor = map[string]bool{}
	add := func(s *Source, p string) {
		for d, _ := model.Translate(s.Mappings, p); d != "/" && !l.anchor[s.Host+"|"+d]; d = path.Dir(d) {
			l.anchor[s.Host+"|"+d] = true
		}
	}
	for _, s := range l.W.Sources {
		if s.Snap == nil {
			continue
		}
		for i := range s.Snap.Titles {
			if f := s.Snap.Titles[i].Folder; f != "" {
				add(s, path.Dir(strings.ReplaceAll(f, "\\", "/")))
			}
		}
		for _, c := range s.Snap.Sections {
			for _, p := range c.Paths {
				add(s, p)
			}
		}
		for i := range s.Snap.Jobs {
			add(s, s.Snap.Jobs[i].Dir)
		}
	}
	return l.anchor
}

func (x *planner) emptied(host, dir string) bool {
	for _, q := range x.l.dirs[host+"|"+dir] {
		if q.E != nil && !x.pick[q] {
			return false
		}
	}
	return true
}

func unitText(t *T, us map[*UnitN]bool) string {
	var out []string
	for _, u := range t.Units {
		if us[u] {
			out = append(out, u.Key)
		}
	}
	return brief(out, 4)
}

// seal records everything the plan depends on, so any change to it is noticed before running.
func (x *planner) seal() {
	p := x.p
	locks := map[string]bool{}
	for _, t := range x.ts {
		locks["t:"+t.Key] = true
	}
	for j := range x.jobs {
		locks["j:"+j.Key()] = true
	}
	for q := range x.pick {
		locks["o:"+q.Obj.Key] = true
	}
	p.Locks = sortedKeys(locks)
	for _, k := range p.Locks {
		if op := x.l.W.Locks[k]; op != "" {
			x.block("locked", "", "", "Another cleanup is working on part of this, or did not finish clearly.", "Open History and settle that one first.")
			break
		}
	}
	type fact struct {
		Steps  []Step
		Blocks []Block
		Stays  []Survivor
		Pools  []PoolSum
		Set    any
	}
	s := x.l.W.Set
	b, _ := json.Marshal(fact{p.Steps, p.Blocks, p.Stays, p.Pools, []any{s.Protect, s.Keep, s.Seeding, s.Roots, s.People}})
	h := sha256.Sum256(b)
	p.Digest = hex.EncodeToString(h[:])
}
