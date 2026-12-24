package core

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"slices"
	"time"

	"github.com/ispacecase/reclaimarr/internal/adapter"
	"github.com/ispacecase/reclaimarr/internal/notify"
	"github.com/ispacecase/reclaimarr/internal/store"
)

// Letter is one message on its way to one place. It is written down first and sent after, so a restart or an
// outage delays it but never loses it, and the same event is never sent twice to the same place.
type Letter struct {
	ID    string         `json:"id"`
	To    string         `json:"to"`
	Msg   notify.Message `json:"msg"`
	About string         `json:"about,omitempty"` // the proposal that waits for it
	Next  time.Time      `json:"next"`
	Tries int            `json:"tries"`
	State string         `json:"state"` // waiting, sent, failed
	Err   string         `json:"err,omitempty"`
}

const letterTries = 8

// tell writes a message to everyone who wants this kind of event. private titles are not named, and personal, a
// line about who watched or asked for what, only goes where the owner allowed it.
func (e *Engine) tell(kind, title, text, personal string, private bool, about string) (n int) {
	if private {
		title, text, personal = "Something changed in a private library", "Open Reclaimarr to see it.", ""
	}
	for _, d := range e.Settings().Notify {
		if d.Off || !slices.Contains(d.Events, kind) {
			continue
		}
		t := text
		if d.People && personal != "" {
			t += "\n" + personal
		}
		now := e.Clock()
		h := sha256.Sum256([]byte(d.ID + "\x00" + kind + "\x00" + title + "\x00" + t + "\x00" + about + "\x00" + now.Format("2006-01-02 15")))
		id := now.Format("20060102-") + hex.EncodeToString(h[:10])
		var old Letter
		if e.DB.Get("letter", id, &old) == nil {
			continue
		}
		if e.DB.Put("letter", id, Letter{ID: id, To: d.ID, About: about, Next: now, State: "waiting", Msg: notify.Message{ID: id, At: now, Event: kind, Title: title, Text: t}}) == nil {
			n++
		}
	}
	return n
}

// Post sends whatever is due.
func (e *Engine) Post(ctx context.Context) {
	if e.Demo {
		return
	}
	ls, _ := store.All[Letter](e.DB, "letter")
	ds := map[string]Destination{}
	for _, d := range e.Settings().Notify {
		ds[d.ID] = d
	}
	for _, l := range ls {
		if l.State != "waiting" || l.Next.After(e.Clock()) {
			continue
		}
		d, ok := ds[l.To]
		if !ok || d.Off {
			l.State, l.Err = "failed", "that destination was turned off"
			e.DB.Put("letter", l.ID, l)
			continue
		}
		err := notify.Send(ctx, d.Kind, d.Opt, d.Secret, l.Msg)
		if ctx.Err() != nil {
			return
		}
		l.Tries++
		var later notify.Later
		switch {
		case err == nil:
			l.State, l.Err = "sent", ""
		case errors.As(err, &later):
			l.Next, l.Err = e.Clock().Add(later.Wait), err.Error()
		default:
			l.Next, l.Err = e.Clock().Add(time.Minute<<min(l.Tries, 9)), adapter.Redact(err.Error())
		}
		if err != nil && l.Tries >= letterTries {
			l.State = "failed"
			log.Printf("notice to %s: %s", d.Name, l.Err)
		}
		e.DB.Put("letter", l.ID, l)
	}
	e.DB.Prune("letter", e.Clock().Add(-30*24*time.Hour))
}

// Letters lists recent messages, newest first.
func (e *Engine) Letters() []Letter {
	ls, _ := store.All[Letter](e.DB, "letter")
	slices.SortFunc(ls, func(a, b Letter) int { return b.Msg.At.Compare(a.Msg.At) })
	return ls
}

// delivered says whether at least one place really got the notice about something.
func (e *Engine) delivered(about string) bool {
	for _, l := range e.Letters() {
		if l.About == about && l.State == "sent" {
			return true
		}
	}
	return false
}
