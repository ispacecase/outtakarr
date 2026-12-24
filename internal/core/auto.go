package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/store"
)

// Proposal is what a rule would like to remove. In suggest mode it waits for a person. In auto mode it runs by
// itself once its waiting time is over, unless somebody says no, and then only what is still safe at that moment.
type Proposal struct {
	ID    string    `json:"id"`
	Rule  string    `json:"rule"`
	Name  string    `json:"name"`
	Pool  string    `json:"pool"`
	Where string    `json:"where"`
	Total int64     `json:"total"` // the size of the drive when this was proposed
	Need  int64     `json:"need"`
	Picks []Pick    `json:"picks"`
	Kept  []string  `json:"kept"` // rows somebody asked to spare
	At    time.Time `json:"at"`
	RunAt time.Time `json:"runAt"`
	State string    `json:"state"` // waiting, vetoed, done, dropped
	Why   string    `json:"why,omitempty"`
	Op    string    `json:"op,omitempty"`
	Ended time.Time `json:"ended,omitzero"`
	Auto  bool      `json:"auto"` // it will run by itself
}

func (e *Engine) Proposals() []Proposal {
	ps, _ := store.All[Proposal](e.DB, "proposal")
	slices.SortFunc(ps, func(a, b Proposal) int { return b.At.Compare(a.At) })
	return ps
}

func (p *Proposal) rows() (out []string) {
	for _, x := range p.Picks {
		if !slices.ContainsFunc(x.Rows, func(r string) bool { return slices.Contains(p.Kept, r) }) {
			out = append(out, x.Rows...)
		}
	}
	return
}

// Doubt is the reason automation is paused right now, or empty. It never acts on old or missing information.
func (e *Engine) Doubt() string {
	s := e.Settings()
	if s.Automatic.Stop {
		return "the emergency stop is on"
	}
	l, old := e.Lib(), 3*time.Duration(max(1, s.SyncMins))*time.Minute+10*time.Minute
	seen := false
	for _, x := range l.W.Sources {
		if x.Optional {
			continue
		}
		seen = true
		if x.Trouble != "" {
			return x.Name + " is having trouble: " + x.Trouble
		}
		if x.Snap == nil || e.Clock().Sub(x.Snap.At) > old {
			return x.Name + " has not been read recently"
		}
	}
	if !seen {
		return "nothing is connected yet"
	}
	for _, r := range l.W.Roots {
		if !r.OK {
			return "the folder " + r.Label + " cannot be used: " + r.Problem
		}
	}
	for _, o := range e.Ops() {
		if o.State == "unsure" {
			return "an earlier cleanup ended unclear and has to be settled first"
		}
	}
	return ""
}

// Automate gives every rule its turn.
func (e *Engine) Automate(ctx context.Context) {
	set := e.Settings()
	if set.Automatic.Mode == "manual" || set.Automatic.Mode == "" || e.Doubt() != "" {
		return
	}
	all := e.Proposals()
	for _, r := range set.Automatic.Rules {
		if r.Off {
			continue
		}
		var open, last *Proposal
		taken := map[string]bool{}
		for i := range all {
			p := &all[i]
			if p.State == "waiting" {
				for _, x := range p.rows() {
					taken[x] = true
				}
				if p.Pool == r.Pool {
					open = p
				}
			} else if p.Rule == r.ID && (last == nil || p.Ended.After(last.Ended)) {
				last = p
			}
		}
		if open != nil {
			if open.Rule == r.ID {
				e.due(ctx, set, r, open)
			}
			continue
		}
		if last != nil && e.Clock().Before(last.Ended.Add(hours(max(r.CoolHours, 1)))) {
			continue
		}
		if p := e.propose(set, r, taken); p != nil {
			all = append(all, *p)
		}
	}
}

func hours(h float64) time.Duration { return time.Duration(h * float64(time.Hour)) }

// room is what is free now plus what the recycle bin already promised, so waiting files are not asked for twice.
func (e *Engine) room(pool string) (free, total int64) {
	for _, r := range e.Lib().W.Roots {
		if r.Host+"/"+r.Pool == pool && r.OK {
			return r.Free + e.binWaiting(pool), r.Total
		}
	}
	return 0, 0
}

func (e *Engine) propose(set Settings, r AutoRule, taken map[string]bool) *Proposal {
	free, total := e.room(r.Pool)
	if total == 0 || 100*float64(free) >= r.LowPct*float64(total) {
		return nil
	}
	need := int64(r.TargetPct/100*float64(total)) - free
	g := Goal{Pool: r.Pool, Bytes: need, Filter: &r.Filter, Max: r.MaxItems, MaxB: r.MaxBytes}
	l := e.Lib()
	for k := range taken {
		g.Skip = append(g.Skip, k)
	}
	for _, x := range l.Rows("title") { // someone asked to keep it, and nobody has answered yet
		if s := l.Scope(x.Key); s != nil && len(l.marksOn("ask", s)) > 0 {
			g.Skip = append(g.Skip, x.Key)
		}
	}
	s := l.Suggest(g, 0)
	now := e.Clock()
	p := &Proposal{ID: NewID(), Rule: r.ID, Name: r.Name, Pool: r.Pool, Where: l.poolName(r.Pool), Total: total, Need: need, Picks: s.Picks, Kept: []string{}, At: now, RunAt: now.Add(hours(r.WaitHours)), State: "waiting", Auto: set.Automatic.Mode == "auto"}
	if len(s.Picks) == 0 {
		p.State, p.Ended, p.Why = "dropped", now, "nothing on it can safely go"
		e.DB.Put("proposal", p.ID, p)
		e.tell("trouble", p.Where+" is getting full", fmt.Sprintf("%s more is needed, but nothing on it can safely go.", Bytes(need)), "", false, "")
		return p
	}
	if e.DB.Put("proposal", p.ID, p) != nil {
		return nil
	}
	e.announce(l, p)
	e.Ver.Add(1)
	return p
}

func (e *Engine) announce(l *Library, p *Proposal) {
	var names, asked []string
	hidden := false
	for _, x := range p.Picks {
		names = append(names, x.Names...)
		for _, r := range x.Rows {
			if s := l.Scope(r); s != nil && s.T != nil {
				hidden = hidden || s.T.Priv
				for _, q := range s.T.Reqs {
					asked = append(asked, q.Name+" asked for "+s.T.Name+".")
				}
			}
		}
	}
	list := strings.Join(names[:min(len(names), 12)], ", ")
	if len(names) > 12 {
		list += fmt.Sprintf(" and %d more", len(names)-12)
	}
	t := "Leaving soon: " + list + "."
	if p.Auto {
		t += " They go on " + p.RunAt.Format("2 January at 15:04 MST") + " unless somebody asks to keep them."
	} else {
		t = "Could go: " + list + ". Nothing happens until you approve it."
	}
	e.tell("notice", p.Where+" is getting full", t, strings.Join(asked, " "), hidden, p.ID)
}

func (e *Engine) end(p *Proposal, state, why string) {
	p.State, p.Why, p.Ended = state, why, e.Clock()
	e.DB.Put("proposal", p.ID, p)
	e.Ver.Add(1)
}

// due looks after a proposal that is waiting, and runs it when its time has come and everything still holds.
func (e *Engine) due(ctx context.Context, set Settings, r AutoRule, p *Proposal) {
	free, total := e.room(p.Pool)
	if total != p.Total {
		e.end(p, "dropped", "the drive changed size since this was proposed")
		return
	}
	need := int64(r.TargetPct/100*float64(total)) - free
	if need <= 0 {
		e.end(p, "dropped", "there is enough room again")
		return
	}
	if !p.Auto || set.Automatic.Mode != "auto" || e.Clock().Before(p.RunAt) {
		return
	}
	if r.Notice && !e.delivered(p.ID) {
		p.RunAt, p.Why = e.Clock().Add(time.Hour), "waiting, because the notice has not reached anybody yet"
		e.DB.Put("proposal", p.ID, p)
		return
	}
	c, err := e.settledChoice(ctx, r, p, need)
	if err != nil {
		e.end(p, "dropped", err.Error())
		return
	}
	plan, err := e.Preview(ctx, "automatic", c)
	if err == nil && (len(plan.Blocks) > 0 || len(plan.Auto) > 0) {
		err = errors.New("it is no longer safe without a person looking: " + append(plan.Blocks, plan.Auto...)[0].Text)
	}
	if err == nil && e.Settings().Automatic.Stop {
		return
	}
	e.vote.Lock() // from here on nobody can say no any more, so look one last time whether somebody did
	defer e.vote.Unlock()
	var now Proposal
	if e.DB.Get("proposal", p.ID, &now) != nil || now.State != "waiting" || len(now.Kept) != len(p.Kept) {
		return
	}
	var op *Op
	if err == nil {
		plan.Rule = r.Name
		e.DB.Put("plan", plan.ID, plan)
		op, err = e.Run(ctx, "automatic", plan.ID)
	}
	if err != nil {
		e.end(p, "dropped", err.Error())
		return
	}
	p.Op = op.ID
	e.end(p, "done", "")
}

// settledChoice asks everything again, and keeps only titles that were announced, that nobody spared, and that
// would still be suggested today, within the same limits.
func (e *Engine) settledChoice(ctx context.Context, r AutoRule, p *Proposal, need int64) (c Choice, err error) {
	rows := p.rows()
	if len(rows) == 0 {
		return c, errors.New("everything in it was kept")
	}
	l := e.fresh(ctx, rows)
	ok := map[string]bool{}
	for _, k := range rows {
		if s := l.Scope(k); s != nil && len(l.marksOn("ask", s)) == 0 {
			ok[k] = true
		}
	}
	g := Goal{Pool: p.Pool, Bytes: need, Filter: &r.Filter, Max: r.MaxItems, MaxB: r.MaxBytes}
	for _, x := range l.Rows("title") {
		if !ok[x.Key] {
			g.Skip = append(g.Skip, x.Key)
		}
	}
	c = CleanAll()
	for _, x := range l.Suggest(g, 0).Picks {
		c.Rows = append(c.Rows, x.Rows...)
	}
	if len(c.Rows) == 0 {
		return c, errors.New("nothing in it can still safely go")
	}
	if r.Manager != "" {
		c.Manager = r.Manager
	}
	c.Forever, c.Block = r.Forever, r.Block
	return c, nil
}

// Answer lets a person decide about a proposal: spare some titles, or call the whole thing off.
func (e *Engine) Answer(id string, keep []string, off bool, by string) (*Proposal, error) {
	e.vote.Lock()
	defer e.vote.Unlock()
	var p Proposal
	if e.DB.Get("proposal", id, &p) != nil {
		return nil, errors.New("there is no such suggestion")
	}
	if p.State != "waiting" {
		return nil, errors.New("this one is already over")
	}
	p.Kept = append(p.Kept, keep...)
	if off || len(p.rows()) == 0 {
		e.end(&p, "vetoed", "called off by "+by)
	} else {
		e.DB.Put("proposal", p.ID, p)
	}
	return &p, nil
}
