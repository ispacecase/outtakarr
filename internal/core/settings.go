// Package core decides. It joins facts from every source, applies protections, builds plans and runs them.
package core

import (
	"errors"
	"time"

	"github.com/ispacecase/outtakarr/internal/fsx"
)

type Person struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Accounts []string `json:"accounts"` // conn|user
	Counts   bool     `json:"counts"`   // counts as a viewer
}

type SeedRule struct {
	Tracker  string   `json:"tracker"` // host name or its ending; "" is the rule for every other tracker
	None     bool     `json:"none,omitempty"`
	MinRatio *float64 `json:"minRatio,omitempty"`
	MinHours *float64 `json:"minHours,omitempty"`
	Both     bool     `json:"both,omitempty"` // needs both, not either
}

type KeepRule struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Level  string `json:"level"` // title, group, unit, file
	Kind   string `json:"kind"`  // movie, show, music, book or "" for all
	Filter Filter `json:"filter"`
	Off    bool   `json:"off,omitempty"`
}

type View struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Level   string   `json:"level"`
	Filter  *Filter  `json:"filter,omitempty"`
	Sort    string   `json:"sort,omitempty"`
	Desc    bool     `json:"desc,omitempty"`
	Group   string   `json:"group,omitempty"`
	Columns []string `json:"columns,omitempty"`
}

type Protect struct {
	Favorites    bool `json:"favorites"`
	Watching     bool `json:"watching"`
	Returns      bool `json:"returns"`      // what somebody plays every year, or again and again
	WatchingDays int  `json:"watchingDays"` // started this recently
	Requests     bool `json:"requests"`     // requested, and the requester has not seen it
	RareSeeders  int  `json:"rareSeeders"`  // 0 is off
}

// Check refuses numbers that would turn a protection into nothing.
func (p Protect) Check() error {
	if p.WatchingDays < 0 || p.WatchingDays > 3650 || p.RareSeeders < 0 || p.RareSeeders > 100000 {
		return errors.New("the days and numbers for what stays are out of range")
	}
	return nil
}

type Settings struct {
	Rev       int64              `json:"rev"` // counts changes, so a page that was left open cannot undo newer ones
	Roots     []fsx.Root         `json:"roots"`
	People    []Person           `json:"people"`
	Seeding   []SeedRule         `json:"seeding"`
	Keep      []KeepRule         `json:"keep"`
	Protect   Protect            `json:"protect"`
	Weights   map[string]float64 `json:"weights"`
	BinDays   int                `json:"binDays"`
	How       How                `json:"how"`      // what a cleanup starts from
	SaveJobs  bool               `json:"saveJobs"` // keep a copy of a torrent's own file so it can be put back
	Views     []View             `json:"views"`
	SyncMins  int                `json:"syncMins"`
	Automatic Automation         `json:"automatic"`
	Notify    []Destination      `json:"notify"`
	Region    string             `json:"region,omitempty"` // for streaming availability
	Services  []string           `json:"services,omitempty"`
	SetupDone bool               `json:"setupDone"`
}

type Automation struct {
	Mode  string     `json:"mode"` // manual, suggest, auto
	Stop  bool       `json:"stop"` // emergency stop
	Rules []AutoRule `json:"rules"`
}

type AutoRule struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Pool      string  `json:"pool"`
	LowPct    float64 `json:"lowPct"`    // starts when free space falls below this
	TargetPct float64 `json:"targetPct"` // and stops when it would be back above this
	Filter    Filter  `json:"filter"`
	MaxItems  int     `json:"maxItems"`
	MaxBytes  int64   `json:"maxBytes"`
	WaitHours float64 `json:"waitHours"` // time to veto
	CoolHours float64 `json:"coolHours"`
	Forever   bool    `json:"forever,omitempty"`
	Manager   string  `json:"manager"`
	Block     bool    `json:"block"`
	Notice    bool    `json:"notice"` // a notice must be delivered first
	Off       bool    `json:"off,omitempty"`
}

type Destination struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"` // webhook, discord, telegram, gotify, email
	Name   string            `json:"name"`
	Opt    map[string]string `json:"opt"`
	Secret map[string]string `json:"secret,omitempty"`
	Events []string          `json:"events"` // notice, done, trouble
	People bool              `json:"people"` // include who watched what
	Off    bool              `json:"off,omitempty"`
}

func Defaults() Settings {
	return Settings{
		Protect: Protect{Favorites: true, Returns: true, Watching: true, WatchingDays: 30, Requests: true},
		Weights: map[string]float64{"watched": 45, "idle": 15, "size": 15, "age": 10, "ratio": 10, "seeders": 5, "elsewhere": 10},
		How:     CleanAll().How, BinDays: 14, SyncMins: 15, SaveJobs: true, Automatic: Automation{Mode: "manual"},
		Views: []View{
			{ID: "all", Name: "Everything", Level: "title", Sort: "size", Desc: true},
			{ID: "watched", Name: "Played and seeded", Level: "title", Sort: "size", Desc: true, Filter: &Filter{All: []Filter{{Field: "watchedAll", Op: "is", Value: true}, {Field: "ratio", Op: ">=", Value: 2.0}, {Field: "age", Op: ">=", Value: 30.0}, {Field: "protected", Op: "is", Value: false}}}},
			{ID: "never", Name: "Nobody played", Level: "title", Sort: "age", Desc: true, Filter: &Filter{All: []Filter{{Field: "watchedAny", Op: "is", Value: false}, {Field: "age", Op: ">=", Value: 90.0}}}},
			{ID: "unknown", Name: "Not known who played it", Level: "title", Sort: "size", Desc: true, Filter: &Filter{Field: "watchedAll", Op: "unknown"}},
			{ID: "seeding", Name: "Downloads by ratio", Level: "job", Sort: "ratio", Desc: true},
		},
	}
}

// Mark is something the owner said about a title, file or download.
type Mark struct {
	ID    string     `json:"id"`
	Kind  string     `json:"kind"` // keep, waive (seeding rule), freeleech, notfree, ask (a viewer asks to keep)
	Row   string     `json:"row"`
	Name  string     `json:"name"`
	Why   string     `json:"why,omitempty"`
	By    string     `json:"by"`
	At    time.Time  `json:"at"`
	Until *time.Time `json:"until,omitempty"`
}
