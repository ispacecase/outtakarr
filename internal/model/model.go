// Package model holds the shapes every service is translated into. A nil pointer always means "unknown".
package model

import (
	"sort"
	"strings"
	"time"
)

const (
	Movie = "movie"
	Show  = "show"
	Music = "music"
	Book  = "book"
	Other = "other"
)

// What a book is, when it is not printed on paper.
const (
	Audiobook = "audiobook"
	Comic     = "comic"
)

func P[T any](v T) *T { return &v }

type JobFile struct {
	Path string `json:"path"` // absolute, as the client sees it
	Size int64  `json:"size"`
}

// Job is one torrent or one Usenet download.
type Job struct {
	Conn       string     `json:"conn"`
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Usenet     bool       `json:"usenet,omitempty"`
	State      string     `json:"state"` // seeding, stopped, downloading, queued, checking, processing, error, complete
	Complete   bool       `json:"complete"`
	Busy       bool       `json:"busy,omitempty"` // being written, checked, moved or unpacked
	Files      []JobFile  `json:"files,omitempty"`
	FilesKnown bool       `json:"filesKnown"`
	Dir        string     `json:"dir,omitempty"`
	Size       int64      `json:"size"`
	Ratio      *float64   `json:"ratio,omitempty"`
	Uploaded   *int64     `json:"uploaded,omitempty"`
	Downloaded *int64     `json:"downloaded,omitempty"`
	SeedSecs   *int64     `json:"seedSecs,omitempty"`
	AddedAt    *time.Time `json:"addedAt,omitempty"`
	DoneAt     *time.Time `json:"doneAt,omitempty"`
	ActiveAt   *time.Time `json:"activeAt,omitempty"`
	Seeders    *int       `json:"seeders,omitempty"`
	Trackers   []string   `json:"trackers,omitempty"` // host names only, never keys
	Freeleech  *bool      `json:"freeleech,omitempty"`
	Category   string     `json:"category,omitempty"`
	Error      string     `json:"error,omitempty"`
}

func (j *Job) Key() string { return j.Conn + "|" + j.ID }

type Unit struct { // an episode or a track
	ID        string `json:"id"`
	Key       string `json:"key"` // S01E02, or 1-03
	Name      string `json:"name,omitempty"`
	Group     string `json:"group"` // Season 1, or the album or book name
	GroupID   string `json:"groupId,omitempty"`
	Monitored *bool  `json:"monitored,omitempty"`
}

type MFile struct {
	ID         string     `json:"id"`
	Path       string     `json:"path"`
	Size       int64      `json:"size"`
	Quality    string     `json:"quality,omitempty"`
	Resolution int        `json:"resolution,omitempty"`
	Audio      []string   `json:"audio,omitempty"`
	Subs       []string   `json:"subs,omitempty"`
	Runtime    float64    `json:"runtime,omitempty"` // seconds
	Edition    string     `json:"edition,omitempty"`
	Units      []string   `json:"units,omitempty"` // Unit.ID
	AddedAt    *time.Time `json:"addedAt,omitempty"`
}

// Release is one version a manager could download.
type Release struct {
	Conn       string   `json:"conn"`
	ID         string   `json:"id"`
	Indexer    int      `json:"indexer"`
	From       string   `json:"from,omitempty"` // the indexer's name
	Title      string   `json:"title"`
	Size       int64    `json:"size"`
	Quality    string   `json:"quality,omitempty"`
	Resolution int      `json:"resolution,omitempty"`
	Edition    string   `json:"edition,omitempty"`
	Langs      []string `json:"langs,omitempty"`
	Usenet     bool     `json:"usenet,omitempty"`
	Seeders    *int     `json:"seeders,omitempty"`
	Doubt      string   `json:"doubt,omitempty"` // why the manager would think twice
}

// Title is one entry in a manager.
type Title struct {
	Conn      string            `json:"conn"`
	ID        string            `json:"id"`
	Kind      string            `json:"kind"`
	Name      string            `json:"name"`
	Year      int               `json:"year,omitempty"`
	IDs       map[string]string `json:"ids,omitempty"`
	Monitored *bool             `json:"monitored,omitempty"`
	Folder    string            `json:"folder,omitempty"`
	Units     []Unit            `json:"units,omitempty"`
	Files     []MFile           `json:"files,omitempty"`
	ProfileID int               `json:"profileId,omitempty"`
	Private   bool              `json:"private,omitempty"` // sensitive catalogue
	Motifs    []string          `json:"motifs,omitempty"`  // small things it is about, see package motif
	Ties      []string          `json:"ties,omitempty"`    // see Tie
	Gist      string            `json:"gist,omitempty"`    // see Gist
}

func (t *Title) Key() string { return t.Conn + "|" + t.ID }

type Watch struct {
	Played  *bool      `json:"played,omitempty"`
	Percent *float64   `json:"percent,omitempty"`
	Last    *time.Time `json:"last,omitempty"`
}

// Gist keeps the opening of what a service says a title is about: how it starts, and nothing from further on.
func Gist(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	out := ""
	for len(s) > 0 {
		i := strings.IndexAny(s, ".!?")
		for i >= 0 && i+1 < len(s) && s[i+1] != ' ' {
			j := strings.IndexAny(s[i+1:], ".!?")
			if j < 0 {
				i = -1
				break
			}
			i += 1 + j
		}
		if i < 0 {
			i = len(s) - 1
		}
		if len(out)+i+2 > 220 {
			break
		}
		out, s = strings.TrimSpace(out+" "+s[:i+1]), strings.TrimSpace(s[i+1:])
		if len(out) > 60 {
			return out
		}
	}
	if out == "" && s != "" { // one very long sentence
		cut := strings.LastIndex(s[:min(len(s), 200)], " ")
		if cut > 40 {
			return strings.TrimRight(strings.ToValidUTF8(s[:cut], ""), ",;: ") + "…"
		}
	}
	return out
}

// Tie writes down something two titles can share, as its service states it: who made it ("by"), who is in it ("with"),
// the series it belongs to ("set") or its genre ("genre").
func Tie(to []string, kind string, names ...string) []string {
	for _, n := range names {
		if n = strings.TrimSpace(n); n != "" && !strings.EqualFold(n, "Various Artists") {
			to = append(to, kind+":"+n)
		}
	}
	return to
}

// Item is one playable thing in a media server.
type Item struct {
	Conn       string            `json:"conn"`
	ID         string            `json:"id"`
	Kind       string            `json:"kind"`
	Form       string            `json:"form,omitempty"` // of a book: audiobook or comic
	Name       string            `json:"name"`
	Year       int               `json:"year,omitempty"`
	IDs        map[string]string `json:"ids,omitempty"`
	Show       string            `json:"show,omitempty"` // show or artist name
	ShowID     string            `json:"showId,omitempty"`
	ShowIDs    map[string]string `json:"showIds,omitempty"`
	UnitKey    string            `json:"unitKey,omitempty"`
	Group      string            `json:"group,omitempty"`
	Paths      []string          `json:"paths,omitempty"`
	Sizes      []int64           `json:"sizes,omitempty"`
	Runtime    float64           `json:"runtime,omitempty"`
	Resolution int               `json:"resolution,omitempty"`
	Audio      []string          `json:"audio,omitempty"`
	Section    string            `json:"section,omitempty"`
	AddedAt    *time.Time        `json:"addedAt,omitempty"`
	Watch      map[string]Watch  `json:"watch,omitempty"` // by user id; a missing user is unknown
	Fav        []string          `json:"fav,omitempty"`   // user ids
	Motifs     []string          `json:"motifs,omitempty"`
	Ties       []string          `json:"ties,omitempty"` // see Tie
	Gist       string            `json:"gist,omitempty"` // of the film, show or book, never of one episode
}

type User struct {
	Conn  string            `json:"conn"`
	ID    string            `json:"id"`
	Name  string            `json:"name"`
	Links map[string]string `json:"links,omitempty"` // account ids on other services, as the service states them
}

func (u User) Key() string { return u.Conn + "|" + u.ID }

type Stream struct {
	Conn    string  `json:"conn"`
	ItemID  string  `json:"itemId"`
	Path    string  `json:"path,omitempty"`
	User    string  `json:"user,omitempty"`
	UserID  string  `json:"userId,omitempty"`
	Percent float64 `json:"percent,omitempty"`
}

type Request struct {
	Conn   string            `json:"conn"`
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	IDs    map[string]string `json:"ids"`
	Title  string            `json:"title,omitempty"`
	Is4K   bool              `json:"is4k,omitempty"`
	Groups []string          `json:"groups,omitempty"` // Season 1
	User   string            `json:"user"`             // user id at the service
	Name   string            `json:"name"`
	Status string            `json:"status"` // pending, approved, available, declined, failed
	At     *time.Time        `json:"at,omitempty"`
}

func (r *Request) Key() string { return r.Conn + "|" + r.ID }

// Play is one viewing reported by an optional history service.
type Play struct {
	Conn     string            `json:"conn"`
	ID       string            `json:"id"`
	Server   string            `json:"server,omitempty"` // Snapshot.Machine of the media server whose item ids and users these are
	ItemID   string            `json:"itemId"`
	User     string            `json:"user"`
	Name     string            `json:"name"`
	IDs      map[string]string `json:"ids,omitempty"`
	At       time.Time         `json:"at"`
	Percent  *float64          `json:"percent,omitempty"`
	Start    *time.Time        `json:"start,omitempty"`
	Title    string            `json:"title,omitempty"` // of the film, show or artist, for what is no longer in the library
	Kind     string            `json:"kind,omitempty"`
	Year     int               `json:"year,omitempty"`
	Unit     string            `json:"unit,omitempty"`
	UnitName string            `json:"unitName,omitempty"`
	Secs     float64           `json:"secs,omitempty"` // how long it was played, from a service that does not say how far
}

type QueueItem struct {
	Left       int64    `json:"left,omitempty"` // bytes still to come
	Conn       string   `json:"conn"`
	ID         string   `json:"id"`
	TitleID    string   `json:"titleId"`
	DownloadID string   `json:"downloadId"`
	Name       string   `json:"name"`
	State      string   `json:"state"` // downloading, importing, blocked, failed
	Messages   []string `json:"messages,omitempty"`
	Path       string   `json:"path,omitempty"`
}

// Event is one line of a manager's history.
type Event struct {
	Conn       string    `json:"conn"`
	ID         string    `json:"id"`
	TitleID    string    `json:"titleId"`
	UnitID     string    `json:"unitId,omitempty"`
	Type       string    `json:"type"` // grabbed, imported, deleted, failed, other
	Reason     string    `json:"reason,omitempty"`
	DownloadID string    `json:"downloadId,omitempty"`
	Name       string    `json:"name,omitempty"`
	From       string    `json:"from,omitempty"`
	To         string    `json:"to,omitempty"`
	At         time.Time `json:"at"`
	Free       *bool     `json:"free,omitempty"` // whether the indexer called it freeleech when it was fetched
}

type Profile struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
	Max  int    `json:"max,omitempty"` // highest resolution allowed
}

type Section struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Paths []string `json:"paths"`
}

type Space struct {
	Path  string `json:"path"`
	Free  int64  `json:"free"`
	Total int64  `json:"total,omitempty"`
}

// Snapshot is everything one connection said at one moment. Only complete ones are kept.
type Snapshot struct {
	Machine  string      `json:"machine,omitempty"`  // the number a media server gives itself, by which history services name it
	ReadOnly bool        `json:"readOnly,omitempty"` // nothing here can be asked to change anything
	Refuses  bool        `json:"refuses,omitempty"`  // and it is known to run extra commands, so removing is never tried
	Unproven string      `json:"unproven,omitempty"` // why it is not certain that removing a download here keeps its files
	Conn     string      `json:"conn"`
	At       time.Time   `json:"at"`
	Jobs     []Job       `json:"jobs,omitempty"`
	Titles   []Title     `json:"titles,omitempty"`
	Items    []Item      `json:"items,omitempty"`
	Users    []User      `json:"users,omitempty"`
	Requests []Request   `json:"requests,omitempty"`
	Plays    []Play      `json:"plays,omitempty"`
	Past     []Play      `json:"past,omitempty"` // what a media server remembers of its own; tells of evenings, decides nothing
	Queue    []QueueItem `json:"queue,omitempty"`
	Events   []Event     `json:"events,omitempty"`
	Profiles []Profile   `json:"profiles,omitempty"`
	Sections []Section   `json:"sections,omitempty"`
	Spaces   []Space     `json:"spaces,omitempty"`
}

// Count is how many main things a snapshot holds, used to notice a source suddenly going empty.
func (s *Snapshot) Count() int {
	return len(s.Jobs) + len(s.Titles) + len(s.Items) + len(s.Requests)
}

// Mapping turns a path as a service sees it into a path on a host.
type Mapping struct {
	Remote string `json:"remote"`
	Local  string `json:"local"`
}

// Translate applies the longest matching mapping. ok is false when mappings exist but none fits.
func Translate(ms []Mapping, p string) (string, bool) {
	p = strings.ReplaceAll(p, "\\", "/")
	best := -1
	for i, m := range ms {
		r := strings.TrimRight(m.Remote, "/")
		if (p == r || strings.HasPrefix(p, r+"/")) && (best < 0 || len(r) > len(strings.TrimRight(ms[best].Remote, "/"))) {
			best = i
		}
	}
	if best >= 0 {
		return Clean(strings.TrimRight(ms[best].Local, "/") + p[len(strings.TrimRight(ms[best].Remote, "/")):]), true
	}
	return Clean(p), len(ms) == 0
}

// Back is the reverse of Translate.
func Back(ms []Mapping, p string) string {
	r := make([]Mapping, len(ms))
	for i, m := range ms {
		r[i] = Mapping{Remote: m.Local, Local: m.Remote}
	}
	s, _ := Translate(r, p)
	return s
}

func Clean(p string) string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." {
			continue
		}
		if s == ".." {
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			continue
		}
		out = append(out, s)
	}
	return "/" + strings.Join(out, "/")
}

func Under(p, dir string) bool {
	dir = strings.TrimRight(dir, "/")
	return p == dir || strings.HasPrefix(p, dir+"/")
}

func Uniq(in []string) []string {
	m := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !m[s] {
			m[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
