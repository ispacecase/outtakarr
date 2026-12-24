package core

import (
	"context"
	"fmt"
	"sort"

	"github.com/ispacecase/reclaimarr/internal/fsx"
)

// Early is an offer to empty the oldest things before their time, because the drive they wait on is nearly full.
type Early struct {
	Rows   []string `json:"rows"`   // of the bin
	Titles int      `json:"titles"` // how many that is
	Of     int      `json:"of"`     // how many wait there in all
	Bytes  int64    `json:"bytes"`  // what comes back at once
	Enough bool     `json:"enough"` // with that, the drive is no longer nearly full
}

// A drive without a rule of its own counts as nearly full below this share, and is fine again at the other.
const nearlyFull, fineAgain = 15, 20

// line says when a drive is nearly full, and when it is fine. The owner's own rule for it goes first.
func (e *Engine) line(pool string) (low, fine float64) {
	for _, r := range e.Settings().Automatic.Rules {
		if r.Pool == pool && r.LowPct > 0 {
			low, fine = max(low, r.LowPct), max(fine, r.TargetPct)
		}
	}
	if low == 0 {
		return nearlyFull, fineAgain
	}
	return low, max(low, fine)
}

// Early looks at one drive. It takes whole titles, oldest first, and only counts a file whose every name is in the bin.
func (e *Engine) Early(ctx context.Context, pool string) *Early {
	var free, total int64
	w := &World{Roots: e.oldRoots()}
	for _, r := range w.Roots {
		if r.Host+"/"+r.Pool == pool && r.OK {
			free, total = r.Free, r.Total
		}
	}
	low, fine := e.line(pool)
	if total == 0 || 100*float64(free) >= low*float64(total) {
		return nil
	}
	waits := e.waits()
	type group struct {
		key   string
		items []BinItem
	}
	var gs []*group
	by, paths := map[string]*group{}, map[string][]string{}
	for _, b := range e.Bin() {
		r := rootFor(w, b.Host, b.Path)
		if b.State != "here" || b.Pin || waits[b.ID] || r == nil || b.Host+"/"+r.Pool != pool || len(e.folderRules(b.Host, b.Path, "")) > 0 {
			continue
		}
		k := b.Op + "|" + b.Key + "|" + b.Title
		if by[k] == nil {
			by[k] = &group{key: k}
			gs = append(gs, by[k])
		}
		by[k].items = append(by[k].items, b)
		paths[b.Host] = append(paths[b.Host], b.Bin)
	}
	seen := map[string]fsx.Stat{}
	for host, ps := range paths {
		if f := e.FS(host); f != nil {
			if ss, err := f.Stat(ctx, ps); err == nil {
				for i, s := range ss {
					seen[host+ps[i]] = s
				}
			}
		}
	}
	sort.SliceStable(gs, func(i, j int) bool { return gs[i].items[0].At.Before(gs[j].items[0].At) })
	need := int64(fine/100*float64(total)) - free
	out, names := &Early{}, map[string]uint64{}
	for _, g := range gs {
		var back int64
		ok := true
		for _, b := range g.items {
			s := seen[b.Host+b.Bin]
			ok = ok && s.Exists && s.Err == "" && s.ID == b.Want
		}
		if !ok {
			continue // something is off with it, so it is not for a quick offer
		}
		out.Of++
		if out.Bytes >= need {
			continue
		}
		for _, b := range g.items {
			s, k := seen[b.Host+b.Bin], fmt.Sprint(b.Host, b.Want.Dev, " ", b.Want.Ino)
			if names[k]++; names[k] == s.Nlink && !s.Shared {
				back += s.Alloc
			}
			out.Rows = append(out.Rows, b.ID)
		}
		out.Titles, out.Bytes = out.Titles+1, out.Bytes+back
	}
	if out.Bytes == 0 {
		return nil
	}
	out.Enough = out.Bytes >= need
	return out
}

// TellEarly says it once when a drive becomes nearly full while the bin holds something that would help.
func (e *Engine) TellEarly(ctx context.Context) {
	for _, r := range e.oldRoots() {
		pool := r.Host + "/" + r.Pool
		var said bool
		e.DB.Get("lowbin", pool, &said)
		low, _ := e.line(pool)
		if !r.OK || r.Total == 0 {
			continue
		}
		if 100*float64(r.Free) >= low*float64(r.Total) {
			if said {
				e.DB.Del("lowbin", pool)
			}
			continue
		}
		if x := e.Early(ctx, pool); x != nil && !said && e.DB.Put("lowbin", pool, true) == nil {
			e.Tell("trouble", e.Lib().poolName(pool)+" is nearly full", fmt.Sprintf("%s is free. Emptying the oldest %s in the recycle bin would give %s back now. Nothing is emptied early unless you say so.", Bytes(r.Free), count(x.Titles, "title"), Bytes(x.Bytes)), "", false)
		}
	}
}
