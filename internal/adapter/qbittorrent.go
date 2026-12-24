package adapter

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/url"
	"path"
	"strings"
	"sync"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	reg(Kind{ID: "qbittorrent", Name: "qBittorrent", Family: "downloads", Fields: []string{"user", "password"}, URL: "http://localhost:8080", Hint: "The address and login of its Web UI (Options, Web UI). If it refuses a correct login, its outside and inside port numbers probably differ: make them the same.", New: func(c Conn) Adapter { return &qbit{client: newClient(c)} }})
}

type qbit struct {
	*client
	mu sync.Mutex
	in bool
}

func (q *qbit) call(ctx context.Context, p string, form url.Values, change bool) ([]byte, error) {
	ref := map[string]string{"Referer": q.base}
	login := func() error {
		q.mu.Lock()
		defer q.mu.Unlock()
		b, _, err := q.do(ctx, req{method: "POST", path: "/api/v2/auth/login", header: ref, ctype: "application/x-www-form-urlencoded", body: []byte(url.Values{"username": {q.c.User}, "password": {q.c.Secret["password"]}}.Encode())})
		if err == nil && strings.HasPrefix(string(b), "Fails") {
			err = ErrAuth
		}
		if errors.Is(err, ErrAuth) {
			return fmt.Errorf("%w. Check the name and password. If they are right, qBittorrent also refuses when its outside and inside port numbers differ, or after too many wrong tries", ErrAuth)
		}
		q.in = err == nil
		return err
	}
	if !q.in {
		if err := login(); err != nil {
			return nil, err
		}
	}
	r := req{path: "/api/v2/" + p, header: ref, change: change}
	if form != nil {
		r.method, r.ctype, r.body = "POST", "application/x-www-form-urlencoded", []byte(form.Encode())
	}
	b, _, err := q.do(ctx, r)
	if errors.Is(err, ErrAuth) { // session ran out
		if err := login(); err != nil {
			return nil, err
		}
		b, _, err = q.do(ctx, r)
	}
	return b, err
}

func (q *qbit) Probe(ctx context.Context) (Probe, error) {
	v, err := q.call(ctx, "app/version", nil, false)
	if err != nil {
		return Probe{}, err
	}
	if len(v) == 0 || len(v) > 40 || !strings.Contains(string(v), ".") {
		return Probe{}, errors.New("this does not look like qBittorrent")
	}
	p := Probe{Product: "qBittorrent", Version: string(v), Can: map[string]string{"read": "yes", "stop": "yes", "remove": "yes", "put back": "yes"}}
	js, err := q.list(ctx, "limit=3")
	for i := range js {
		q.files(ctx, &js[i])
		for _, f := range js[i].Files[:min(1, len(js[i].Files))] {
			p.Sample = append(p.Sample, f.Path)
		}
	}
	return p, err
}

type qbJob struct {
	Hash, Name, State, Category, Tracker string
	SavePath                             string `json:"save_path"`
	DownPath                             string `json:"download_path"`
	Progress, Ratio                      float64
	Size                                 int64 `json:"total_size"`
	Uploaded, Downloaded                 int64
	SeedTime                             int64 `json:"seeding_time"`
	Added                                int64 `json:"added_on"`
	Done                                 int64 `json:"completion_on"`
	Active                               int64 `json:"last_activity"`
	Seeds                                int   `json:"num_complete"`
}

func (q *qbit) list(ctx context.Context, query string) ([]model.Job, error) {
	b, err := q.call(ctx, "torrents/info?"+query, nil, false)
	if err != nil {
		return nil, err
	}
	var in []qbJob
	if err := decode(b, &in); err != nil {
		return nil, err
	}
	out := make([]model.Job, 0, len(in))
	for _, t := range in {
		if t.Hash == "" {
			return nil, errors.New("a download came back without its id")
		}
		s := t.State
		j := model.Job{Conn: q.c.ID, ID: t.Hash, Name: t.Name, Dir: t.SavePath, Size: t.Size, Ratio: ratio(t.Ratio), Uploaded: &t.Uploaded, Downloaded: &t.Downloaded, SeedSecs: &t.SeedTime, AddedAt: unix(t.Added), DoneAt: unix(t.Done), ActiveAt: unix(t.Active), Category: t.Category, Complete: t.Progress >= 1}
		if t.Seeds >= 0 {
			j.Seeders = &t.Seeds
		}
		if h := trackerHost(t.Tracker); h != "" {
			j.Trackers = []string{h}
		}
		if t.DownPath != "" && !j.Complete {
			j.Dir = t.DownPath
		}
		switch {
		case s == "error" || s == "missingFiles":
			j.State = "error"
			if s == "missingFiles" {
				j.Error = "its files are missing"
			}
		case strings.HasPrefix(s, "checking") || s == "moving" || s == "allocating":
			j.State, j.Busy = "checking", true
		case strings.HasPrefix(s, "stopped") || strings.HasPrefix(s, "paused"):
			j.State = "stopped"
		case strings.HasPrefix(s, "queued"):
			j.State = "queued"
		case strings.HasSuffix(s, "UP") || s == "uploading":
			j.State = "seeding"
		default:
			j.State, j.Busy = "downloading", !j.Complete
		}
		out = append(out, j)
	}
	return out, nil
}

func (q *qbit) files(ctx context.Context, j *model.Job) error {
	b, err := q.call(ctx, "torrents/files?hash="+url.QueryEscape(j.ID), nil, false)
	if err != nil {
		return err
	}
	var fs []struct {
		Name     string
		Size     int64
		Priority int
	}
	if err := decode(b, &fs); err != nil {
		return err
	}
	for _, f := range fs {
		j.Files = append(j.Files, model.JobFile{Path: path.Join(j.Dir, strings.ReplaceAll(f.Name, "\\", "/")), Size: f.Size})
	}
	j.FilesKnown = len(fs) > 0
	if b, err = q.call(ctx, "torrents/trackers?hash="+url.QueryEscape(j.ID), nil, false); err != nil {
		return err
	}
	var ts []struct{ URL string }
	if err := decode(b, &ts); err != nil {
		return err
	}
	for _, t := range ts {
		j.Trackers = append(j.Trackers, trackerHost(t.URL))
	}
	j.Trackers = model.Uniq(j.Trackers)
	return nil
}

// reuse copies file lists from the last snapshot for jobs that have not moved, so 10,000 jobs do not mean
// 10,000 questions every time. It returns the jobs that still need asking.
func reuse(js []model.Job, prev *model.Snapshot) []int {
	old := map[string]*model.Job{}
	if prev != nil {
		for i := range prev.Jobs {
			old[prev.Jobs[i].ID] = &prev.Jobs[i]
		}
	}
	var ask []int
	for i := range js {
		o := old[js[i].ID]
		if o != nil && o.FilesKnown && o.Complete && js[i].Complete && o.Dir == js[i].Dir && o.Name == js[i].Name && o.Size == js[i].Size {
			js[i].Files, js[i].FilesKnown = o.Files, true
			if len(js[i].Trackers) < len(o.Trackers) {
				js[i].Trackers = o.Trackers
			}
			continue
		}
		ask = append(ask, i)
	}
	return ask
}

func (q *qbit) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	js, err := q.list(ctx, "")
	if err != nil {
		return nil, err
	}
	ask := reuse(js, prev)
	err = each(ctx, len(ask), 8, func(i int) error {
		err := q.files(ctx, &js[ask[i]])
		if isCode(err, 404) {
			return errors.New("the list changed while reading it")
		}
		return err
	})
	s := &model.Snapshot{Jobs: js}
	if err == nil {
		if b, e := q.call(ctx, "sync/maindata?rid=0", nil, false); e == nil {
			var m struct {
				S struct {
					Free int64 `json:"free_space_on_disk"`
				} `json:"server_state"`
			}
			if decode(b, &m) == nil && m.S.Free > 0 {
				if b, e := q.call(ctx, "app/defaultSavePath", nil, false); e == nil {
					s.Spaces = []model.Space{{Path: string(b), Free: m.S.Free}}
				}
			}
		}
	}
	return s, err
}

func oneID(id string) error {
	if id == "" || id == "all" || strings.ContainsAny(id, "|, \n") {
		return errors.New("exactly one download must be named")
	}
	return nil
}

func (q *qbit) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	js, err := q.list(ctx, "hashes="+id)
	if err != nil || len(js) == 0 {
		return nil, err
	}
	if len(js) != 1 || js[0].ID != id {
		return nil, errors.New("it answered about a different download")
	}
	return &js[0], q.files(ctx, &js[0])
}

func (q *qbit) StopJob(ctx context.Context, id string) error {
	if err := oneID(id); err != nil {
		return err
	}
	_, err := q.call(ctx, "torrents/stop", url.Values{"hashes": {id}}, true)
	if isCode(err, 404) { // before version 5
		_, err = q.call(ctx, "torrents/pause", url.Values{"hashes": {id}}, true)
	}
	return err
}

func (q *qbit) RemoveJob(ctx context.Context, id string, withData bool) error {
	if err := oneID(id); err != nil {
		return err
	}
	_, err := q.call(ctx, "torrents/delete", url.Values{"hashes": {id}, "deleteFiles": {fmt.Sprint(withData)}}, true)
	return err
}

func (q *qbit) ExportJob(ctx context.Context, id string) ([]byte, error) {
	return q.call(ctx, "torrents/export?hash="+url.QueryEscape(id), nil, false)
}

func (q *qbit) AddJob(ctx context.Context, meta []byte, j model.Job) error {
	if _, err := q.call(ctx, "app/version", nil, false); err != nil {
		return err
	}
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	f, _ := w.CreateFormFile("torrents", "job.torrent")
	f.Write(meta)
	for k, v := range map[string]string{"savepath": j.Dir, "category": j.Category, "autoTMM": "false"} {
		w.WriteField(k, v)
	}
	w.Close()
	a, _, err := q.do(ctx, req{method: "POST", path: "/api/v2/torrents/add", header: map[string]string{"Referer": q.base}, ctype: w.FormDataContentType(), body: b.Bytes(), change: true})
	if err == nil && strings.HasPrefix(string(a), "Fails") {
		return errors.New("qBittorrent would not take it back")
	}
	return err
}
