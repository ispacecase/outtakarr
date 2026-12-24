// Package adapter talks to other programs. Each file translates one family of services into the shapes in
// package model. Adding a service means adding one file and one line in the Kinds table; see CONTRIBUTING.md.
package adapter

import (
	"context"
	"errors"

	"github.com/ispacecase/outtakarr/internal/model"
)

// Conn is one configured connection. Secret holds passwords and keys and never leaves the server.
type Conn struct {
	ID       string            `json:"id"`
	Kind     string            `json:"kind"`
	Name     string            `json:"name"`
	URL      string            `json:"url"`
	Host     string            `json:"host"` // which machine its files are on
	User     string            `json:"user,omitempty"`
	Mappings []model.Mapping   `json:"mappings,omitempty"`
	Options  map[string]string `json:"options,omitempty"`
	Off      bool              `json:"off,omitempty"`
	Secret   map[string]string `json:"secret,omitempty"`
}

type Probe struct {
	Product string            `json:"product"`
	Version string            `json:"version"`
	Can     map[string]string `json:"can"` // what it supports: yes, no, or a short explanation
	Notes   []string          `json:"notes,omitempty"`
	Choices []Offer           `json:"choices,omitempty"` // what the owner may pick from, kept in Conn.Options["services"]
	Sample  []string          `json:"sample,omitempty"`  // a few file paths, to check folder matching
}

type Adapter interface {
	Probe(ctx context.Context) (Probe, error)
	// Fetch returns a complete picture or an error, never a partial picture. prev may be nil.
	Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error)
}

// Downloads is a torrent or Usenet program.
type Downloads interface {
	Job(ctx context.Context, id string) (*model.Job, error) // nil, nil when the program confirms it has no such job
	StopJob(ctx context.Context, id string) error
	RemoveJob(ctx context.Context, id string, withData bool) error
}

// Rejoin is implemented by download programs that can hand over a job's own file and take it back.
type Rejoin interface {
	ExportJob(ctx context.Context, id string) ([]byte, error)
	AddJob(ctx context.Context, meta []byte, j model.Job) error
}

type Manager interface {
	Title(ctx context.Context, id string) (*model.Title, error)
	SetMonitored(ctx context.Context, t model.Title, units []string, on bool) error // no units means the whole title
	Exclude(ctx context.Context, t model.Title) error
	Excluded(ctx context.Context, t model.Title) (bool, error)
	RemoveTitle(ctx context.Context, id string, block bool) error // forgets the title, never its files
	Rescan(ctx context.Context, id string) error
	RemoveFile(ctx context.Context, fileID string) error // only used when files cannot be reached directly
	Raw(ctx context.Context, id string) ([]byte, error)  // everything needed to add it back
	PutBack(ctx context.Context, raw []byte) (string, error)
	Unexclude(ctx context.Context, t model.Title) error
	Queue(ctx context.Context) ([]model.QueueItem, error)
}

type Player interface {
	Streams(ctx context.Context) ([]model.Stream, error)
	Refresh(ctx context.Context, paths []string) error
	// Recheck reads a few items again for every viewer: watched, progress and favorites, right now.
	Recheck(ctx context.Context, ids []string) ([]model.Item, error)
}

var (
	ErrAuth        = errors.New("sign-in was refused")
	ErrUnsupported = errors.New("this program cannot do that")
	ErrNotAPI      = errors.New("the address answered with a web page instead of data; check the address, or a login page is in front of it")
)

type pinKey struct{}

// Artist is a program that has a cover for its titles.
type Artist interface {
	Art(ctx context.Context, id string) ([]byte, error)
}

// Missing says the program answered, and does not have the thing.
func Missing(err error) bool { return isCode(err, 404) }

// Pinned marks a removal whose files are safely held elsewhere, so a program that cannot promise to keep them
// may still be asked.
func Pinned(ctx context.Context) context.Context { return context.WithValue(ctx, pinKey{}, true) }
func pinned(ctx context.Context) bool            { return ctx.Value(pinKey{}) != nil }

// Unsure means the request may or may not have taken effect.
type Unsure struct{ Err error }

func (u Unsure) Error() string { return "no clear answer: " + u.Err.Error() }
func (u Unsure) Unwrap() error { return u.Err }

type Kind struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Family string   `json:"family"`          // downloads, manager, player, requests, extra
	Shelf  string   `json:"shelf,omitempty"` // where it is offered, when that is not with its family: books
	Fields []string `json:"fields"`          // which sign-in fields it needs: user, password, apiKey
	Hint   string   `json:"hint"`            // where to find the address and key
	URL    string   `json:"url"`             // example
	// BlocksOnlyRemoved: it can only block a title while taking it off its list, not on its own.
	BlocksOnlyRemoved bool               `json:"-"`
	Holds             bool               `json:"-"` // it can describe downloads although it is not a download program
	Asks              []Ask              `json:"asks,omitempty"`
	New               func(Conn) Adapter `json:"-"`
}

// Ask is a yes/no question only the owner can answer. It is stored as "yes" in Conn.Options.
type Ask struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Why  string `json:"why"`
}

var Kinds []Kind

func reg(k Kind) { Kinds = append(Kinds, k) }

func Find(id string) *Kind {
	for i := range Kinds {
		if Kinds[i].ID == id {
			return &Kinds[i]
		}
	}
	return nil
}

func New(c Conn) (Adapter, error) {
	k := Find(c.Kind)
	if k == nil {
		return nil, errors.New("unknown kind of service: " + c.Kind)
	}
	return k.New(c), nil
}
