package core

import (
	"context"
	"time"
)

// Live keeps everything going until the context ends: refreshing, expiring, automation and posters on one beat, so
// they never trip over each other, and the post on its own, so a slow mail server holds up nothing.
func (e *Engine) Live(ctx context.Context) {
	go beat(ctx, 5*time.Second, e.here(e.Post))
	go beat(ctx, 3*time.Second, e.here(e.Shrink))
	go beat(ctx, 20*time.Second, e.here(e.Listen))
	var last time.Time
	beat(ctx, 10*time.Second, e.here(func(ctx context.Context) {
		if e.Clock().Sub(last) >= time.Duration(max(1, e.Settings().SyncMins))*time.Minute {
			e.SyncAll(ctx)
			last = e.Clock() // from the end, so a slow library is not refreshed without pause
			go e.Hang(ctx)
			go e.Elsewhere(ctx)
			e.Expire(ctx)
			e.TellEarly(ctx)
			e.DB.Prune("plan", e.Clock().Add(-24*time.Hour))
			e.DB.Prune("offer", e.Clock().Add(-offerLife))
			e.DB.Prune("taste", e.Clock().Add(-7*24*time.Hour))
		}
		e.Follow(ctx)
		e.Automate(ctx)
	}))
}

// at home only: a copy that is away has nothing to look after
func (e *Engine) here(f func(context.Context)) func(context.Context) {
	return func(ctx context.Context) {
		if !e.IsAway() {
			f(ctx)
		}
	}
}

func beat(ctx context.Context, every time.Duration, f func(context.Context)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for f(ctx); ; f(ctx) {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
