package core

import (
	"slices"
	"strings"
	"time"
)

// Harbour is what the house remembers about letting go: what left, what came home, and what has been here for years.
// It is a record and never a score. Nothing in it is added up, ranked, praised or held against anybody.
type Harbour struct {
	Left []Leaving `json:"left"`
	Back []Leaving `json:"back"`
	Kept []Thing   `json:"kept"`
}

type Leaving struct {
	Key  string     `json:"key,omitempty"`
	Name string     `json:"name"`
	At   time.Time  `json:"at"`
	By   string     `json:"by,omitempty"` // whose hand it was, for those who may see the history anyway
	Part bool       `json:"part,omitempty"`
	Home *time.Time `json:"home,omitempty"`
	How  string     `json:"how,omitempty"` // restored, or fetched again
}

// Leave takes out what somebody would rather not have in their town.
func (h *Harbour) Leave(hides func(name string) bool) {
	gone := func(l Leaving) bool { return hides(l.Name) }
	h.Left, h.Back = slices.DeleteFunc(h.Left, gone), slices.DeleteFunc(h.Back, gone)
	h.Kept = slices.DeleteFunc(h.Kept, func(t Thing) bool { return hides(t.Name) })
}

const longKept = 3 * 365 * 24 * time.Hour

func (e *Engine) Harbour(login string, hands bool) *Harbour {
	h := &Harbour{Left: []Leaving{}, Back: []Leaving{}, Kept: []Thing{}}
	l := e.Lib()
	things := e.Things(login)
	here := map[string]*Thing{}
	for i := range things {
		if things[i].Key != "" {
			here[things[i].Key] = &things[i]
		}
	}
	ops := e.Ops()
	slices.SortFunc(ops, func(a, b Op) int { return a.Started.Compare(b.Started) })
	// titles are told apart by their steps, because a plan only lists names
	of := func(o *Op, kinds ...string) (ks []string, names map[string]string) {
		names = map[string]string{}
		for _, s := range o.Steps {
			if s.Title != "" && s.State == "done" && slices.Contains(kinds, s.Kind) && names[s.Title] == "" {
				ks = append(ks, s.Title)
				if names[s.Title] = s.Name; len(o.Plan.Titles) == 1 {
					names[s.Title] = o.Plan.Titles[0]
				}
				if t := l.byKey[s.Title]; t != nil {
					names[s.Title] = t.Name
				}
			}
		}
		return ks, names
	}
	home := map[string][]time.Time{} // when something was brought back out of the bin
	for i := range ops {
		ks, _ := of(&ops[i], "restore")
		for _, k := range ks {
			home[k] = append(home[k], ops[i].Started)
		}
	}
	for i := range ops {
		o := &ops[i]
		if o.Plan.Kind != "cleanup" || o.Plan.Hidden {
			continue
		}
		ks, names := of(o, "bin", "delete", "remove")
		for _, k := range ks {
			if t := l.byKey[k]; t != nil && t.Priv || names[k] == "" {
				continue
			}
			x := Leaving{Key: k, Name: names[k], At: o.Started}
			if hands {
				if x.By = o.By; o.Plan.Rule != "" {
					x.By = "a rule"
				}
			}
			now := here[k]
			for _, at := range home[k] {
				if at.After(x.At) {
					x.Home, x.How = &at, "restored"
					break
				}
			}
			if x.Home == nil && now != nil {
				if now.Added != nil && now.Added.After(o.Started) {
					x.Home, x.How = now.Added, "fetched"
				} else {
					x.Part = true // it was one copy, or one season
				}
			}
			if x.Home != nil {
				h.Back = append(h.Back, x)
			}
			h.Left = append(h.Left, x)
		}
	}
	slices.Reverse(h.Left)
	slices.Reverse(h.Back)
	now := e.Clock()
	for _, x := range things { // only from what this person did themselves, or the list would tell on the others
		old := x.Added != nil && now.Sub(*x.Added) > longKept
		if x.Key != "" && !x.Heavy && old && (x.Last == nil || now.Sub(*x.Last) > longKept) {
			h.Kept = append(h.Kept, x)
		}
	}
	slices.SortFunc(h.Kept, func(a, b Thing) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) }) // by name, and by nothing else
	return h
}
