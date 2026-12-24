package core

import (
	"slices"
	"time"
)

// Coming is something a download program is still fetching.
type Coming struct {
	Row, Name, State, Why string
	Since                 *time.Time
}

func (e *Engine) Coming() (out []Coming) {
	l := e.Lib()
	for _, t := range l.Ts {
		for _, j := range t.Jobs {
			if j.Complete || t.Priv || slices.ContainsFunc(out, func(c Coming) bool { return c.Name == t.Name }) {
				continue
			}
			c := Coming{Name: t.Name, State: j.State, Since: j.AddedAt}
			if len(t.Objs) > 0 {
				c.Row = "t:" + t.Key
			}
			switch {
			case j.Error != "":
				c.State, c.Why = "delayed", "its download program reports a problem"
			case j.State == "stopped":
				c.State, c.Why = "delayed", "somebody paused it"
			case j.Seeders != nil && *j.Seeders == 0:
				c.State, c.Why = "delayed", "nobody is there to send it"
			}
			out = append(out, c)
		}
	}
	return out[:min(len(out), 8)]
}

func (l *Library) PoolName(p string) string {
	for _, r := range l.W.Roots {
		if r.Pool == p {
			return l.poolName(r.Host + "/" + p)
		}
	}
	return ""
}

func (p Proposal) Rows() (out []string) {
	for _, x := range p.Picks {
		if !slices.ContainsFunc(x.Rows, func(r string) bool { return slices.Contains(p.Kept, r) }) {
			out = append(out, x.Rows...)
		}
	}
	return out
}
