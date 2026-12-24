package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	reg(Kind{ID: "utorrent", Name: "µTorrent", Family: "downloads", Fields: []string{"user", "password"}, URL: "http://localhost:8080/gui", Hint: "µTorrent Classic or µTorrent Server with its WebUI turned on. µTorrent Web is a different program and has no such door.", New: func(c Conn) Adapter {
		c.URL = strings.TrimSuffix(strings.TrimRight(c.URL, "/"), "/gui")
		x := newClient(c)
		x.auth = func(r *http.Request) { r.SetBasicAuth(c.User, c.Secret["password"]) }
		return &utor{client: x}
	}})
}

type utor struct {
	*client
	mu    sync.Mutex
	token string
}

var tokenRe = regexp.MustCompile(`<div[^>]*id=['"]token['"][^>]*>([^<]+)</div>`)

func (u *utor) call(ctx context.Context, change bool, q url.Values, out any) error {
	for try := 0; ; try++ {
		u.mu.Lock()
		if u.token == "" {
			b, _, err := u.do(ctx, req{path: "/gui/token.html", html: true})
			if err != nil {
				u.mu.Unlock()
				return err
			}
			m := tokenRe.FindSubmatch(b)
			if m == nil {
				u.mu.Unlock()
				return errors.New("this does not look like µTorrent's WebUI")
			}
			u.token = string(m[1])
		}
		tok := u.token
		u.mu.Unlock()
		v := "/gui/?token=" + url.QueryEscape(tok)
		b, _, err := u.do(ctx, req{path: v, query: q, change: change})
		if (isCode(err, 400) || isCode(err, 300)) && try == 0 { // the token ran out; nothing was done
			u.mu.Lock()
			u.token = ""
			u.mu.Unlock()
			continue
		}
		if err != nil {
			return err
		}
		if out == nil {
			return nil
		}
		return decode(b, out)
	}
}

func (u *utor) Probe(ctx context.Context) (Probe, error) {
	js, build, err := u.list(ctx)
	if err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "µTorrent", Version: fmt.Sprint("build ", build), Can: map[string]string{"read": "yes", "stop": "yes", "remove": "yes", "put back": "no"}, Notes: []string{"µTorrent does not report how long something has seeded, so only ratio rules can be checked."}}
	for i := range js[:min(3, len(js))] {
		if err := u.files(ctx, &js[i]); err != nil {
			return p, err
		}
		for _, f := range js[i].Files[:min(1, len(js[i].Files))] {
			p.Sample = append(p.Sample, f.Path)
		}
	}
	return p, nil
}

func (u *utor) list(ctx context.Context) ([]model.Job, int, error) {
	var r struct {
		Build    int
		Torrents *[][]any
	}
	if err := u.call(ctx, false, url.Values{"list": {"1"}}, &r); err != nil {
		return nil, 0, err
	}
	if r.Torrents == nil {
		return nil, 0, errors.New("the list is missing from the answer")
	}
	var out []model.Job
	for _, t := range *r.Torrents {
		if len(t) < 19 {
			return nil, 0, errors.New("the list is incomplete")
		}
		n := func(i int) int64 {
			if i < len(t) {
				if f, ok := t[i].(float64); ok {
					return int64(f)
				}
			}
			return 0
		}
		s := func(i int) string {
			if i < len(t) {
				if x, ok := t[i].(string); ok {
					return x
				}
			}
			return ""
		}
		st := n(1)
		up, down := n(6), n(5)
		j := model.Job{Conn: u.c.ID, ID: s(0), Name: s(2), Size: n(3), Complete: n(4) >= 1000, Downloaded: &down, Uploaded: &up, Ratio: ratio(float64(n(7)) / 1000), Category: s(11), AddedAt: unix(n(23)), DoneAt: unix(n(24)), Dir: strings.ReplaceAll(s(26), "\\", "/")}
		if sw := int(n(15)); sw > 0 { // zero can also mean it has not asked yet
			j.Seeders = &sw
		}
		if j.ID == "" {
			return nil, 0, errors.New("a download came back without its id")
		}
		switch {
		case st&16 != 0:
			j.State, j.Error = "error", Redact(s(21))
		case st&2 != 0:
			j.State, j.Busy = "checking", true
		case st&1 == 0 && st&64 != 0:
			j.State = "queued"
		case st&1 == 0 || st&32 != 0:
			j.State = "stopped"
		case j.Complete:
			j.State = "seeding"
		default:
			j.State, j.Busy = "downloading", true
		}
		out = append(out, j)
	}
	return out, r.Build, nil
}

func (u *utor) files(ctx context.Context, j *model.Job) error {
	var r struct{ Files []json.RawMessage }
	if err := u.call(ctx, false, url.Values{"action": {"getfiles"}, "hash": {j.ID}}, &r); err != nil {
		return err
	}
	if len(r.Files) == 2 && j.Dir != "" {
		var fs [][]any
		if err := decode(r.Files[1], &fs); err != nil {
			return err
		}
		for _, f := range fs {
			if len(f) > 1 {
				n, _ := f[0].(string)
				sz, _ := f[1].(float64)
				j.Files = append(j.Files, model.JobFile{Path: path.Join(j.Dir, strings.ReplaceAll(n, "\\", "/")), Size: int64(sz)})
			}
		}
	}
	j.FilesKnown = len(j.Files) > 0
	var p struct {
		Props []struct{ Trackers string } `need:"yes"`
	}
	if err := u.call(ctx, false, url.Values{"action": {"getprops"}, "hash": {j.ID}}, &p); err != nil {
		return err
	}
	for _, x := range p.Props {
		for _, l := range strings.Fields(x.Trackers) {
			j.Trackers = append(j.Trackers, trackerHost(l))
		}
	}
	j.Trackers = model.Uniq(j.Trackers)
	return nil
}

func (u *utor) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	js, _, err := u.list(ctx)
	if err != nil {
		return nil, err
	}
	ask := reuse(js, prev)
	return &model.Snapshot{Jobs: js}, each(ctx, len(ask), 2, func(i int) error { return u.files(ctx, &js[ask[i]]) })
}

func (u *utor) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	js, _, err := u.list(ctx)
	if err != nil {
		return nil, err
	}
	for i := range js {
		if js[i].ID == id {
			return &js[i], u.files(ctx, &js[i])
		}
	}
	return nil, nil
}

func (u *utor) StopJob(ctx context.Context, id string) error {
	if err := oneID(id); err != nil {
		return err
	}
	return u.call(ctx, true, url.Values{"action": {"stop"}, "hash": {id}}, nil)
}

func (u *utor) RemoveJob(ctx context.Context, id string, withData bool) error {
	if err := oneID(id); err != nil {
		return err
	}
	return u.call(ctx, true, url.Values{"action": {map[bool]string{true: "removedata", false: "remove"}[withData]}, "hash": {id}}, nil)
}
