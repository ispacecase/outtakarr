// Package fsx is the only code that touches media files. Everything is done relative to an open folder
// handle, one path step at a time, without following symbolic links.
package fsx

import (
	"context"
	"errors"
	"time"

	"github.com/ispacecase/outtakarr/internal/press"
)

type Root struct {
	ID        string   `json:"id"`
	Host      string   `json:"host"`
	Label     string   `json:"label"`
	Path      string   `json:"path"`
	Purpose   string   `json:"purpose"` // library, downloads, both
	LookOnly  bool     `json:"lookOnly,omitempty"`
	Protected []string `json:"protected,omitempty"` // folders inside, relative
	Ident     string   `json:"ident,omitempty"`     // what the folder was when the owner approved it
}

// Ident says which exact file something is.
type Ident struct {
	Dev   uint64 `json:"dev"`
	Ino   uint64 `json:"ino"`
	Size  int64  `json:"size"`
	Mtime int64  `json:"mtime"` // nanoseconds
}

type Entry struct {
	Path   string `json:"path"`
	Root   string `json:"root"`
	ID     Ident  `json:"id"`
	Nlink  uint64 `json:"nlink"`
	Alloc  int64  `json:"alloc"`
	PDev   uint64 `json:"pdev"` // the folder holding it, so one entry seen through two mounts counts once
	PIno   uint64 `json:"pino"`
	Shared bool   `json:"shared,omitempty"` // some of its blocks are shared with another file
	Link   bool   `json:"link,omitempty"`   // a symbolic link; never followed
	Stuck  string `json:"stuck,omitempty"`  // why it cannot be moved right now, if so
}

type RootInfo struct {
	Root
	Pool    string `json:"pool"`
	FSType  string `json:"fsType"`
	Free    int64  `json:"free"`
	Total   int64  `json:"total"`
	OK      bool   `json:"ok"`
	Problem string `json:"problem,omitempty"`
	Now     string `json:"now,omitempty"`   // what the folder is at this moment
	Fixed   bool   `json:"fixed,omitempty"` // the system does not let this user change it
	Fuzzy   bool   `json:"fuzzy,omitempty"` // snapshots or shared blocks can make space results differ
}

type Stat struct {
	Entry
	Exists bool   `json:"exists"`
	Err    string `json:"err,omitempty"`
}

type Discard struct {
	Op        string `json:"op"` // unique per step; makes a repeat harmless
	Path      string `json:"path"`
	Want      Ident  `json:"want"`
	Nlink     uint64 `json:"nlink"`
	Permanent bool   `json:"permanent"`
}

// Outcome of a change to a file.
type Outcome struct {
	BinPath string `json:"binPath,omitempty"`
	Already bool   `json:"already,omitempty"`
}

type Move struct {
	Op   string `json:"op"`
	Bin  string `json:"bin"`
	Dest string `json:"dest,omitempty"`
	Want Ident  `json:"want"`
}

type Pair struct {
	Op    string `json:"op"`
	Keep  string `json:"keep"`
	Other string `json:"other"`
	KeepI Ident  `json:"keepId"`
	OthI  Ident  `json:"otherId"`
}

type FS interface {
	Info(ctx context.Context) ([]RootInfo, error)
	Scan(ctx context.Context, root string) ([]Entry, error)
	Stat(ctx context.Context, paths []string) ([]Stat, error)
	Discard(ctx context.Context, d Discard) (Outcome, error)
	Restore(ctx context.Context, m Move) error
	Purge(ctx context.Context, m Move) error
	Same(ctx context.Context, p Pair) (bool, error)
	Join(ctx context.Context, p Pair) (Outcome, error)         // replace Other with a link to Keep, keeping the old copy in the bin
	Hold(ctx context.Context, d Discard) (Outcome, error)      // an extra link in the bin, so a replacement cannot destroy it
	Tidy(ctx context.Context, dirs []string) ([]string, error) // remove folders only if empty
	Studio(ctx context.Context) (press.Studio, error)          // what could make files smaller there
	Taste(ctx context.Context, p Press) (*press.Taste, error)  // try a few seconds
	Press(ctx context.Context, p Press) (Pressed, error)       // start, or ask how it is going
	Steer(ctx context.Context, op, do string) error
	Trade(ctx context.Context, p Pair) (Outcome, error) // Keep, in the bin, and Other change places
}

var (
	ErrChanged   = errors.New("the file changed since it was checked")
	ErrNotOurs   = errors.New("its folder belongs to another user, and the system lets nobody else change it")
	ErrGone      = errors.New("the file is no longer there")
	ErrOutside   = errors.New("that path is outside the allowed folders")
	ErrProtected = errors.New("that folder is protected")
	ErrLookOnly  = errors.New("that folder is set to look only")
	ErrSymlink   = errors.New("a symbolic link is in the way, and links are never followed")
	ErrOccupied  = errors.New("something is already at that place")
	ErrRoot      = errors.New("the folder is not the one that was approved; the disk may not be mounted")
	ErrOtherDisk = errors.New("the file is on a different disk from its folder; add that disk's folder separately")
	ErrDiffer    = errors.New("the two files are not identical")
)

// Unsure wraps a failure where the change may or may not have happened.
type Unsure struct{ Err error }

func (u Unsure) Error() string { return "no clear answer: " + u.Err.Error() }
func (u Unsure) Unwrap() error { return u.Err }

const BinDir = ".outtakarr-recycle"

// OldBin is what the recycle bin was called when the app was called Reclaimarr. Files that were put there stay there
// until they are put back or removed; nothing new goes in, and the folder goes when it is empty.
const OldBin = ".reclaimarr-recycle"

type Clock func() time.Time
