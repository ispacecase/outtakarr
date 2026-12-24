package adapter

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path"
	"strings"
	"sync"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	reg(Kind{ID: "deluge", Name: "Deluge", Family: "downloads", Fields: []string{"password"}, URL: "http://localhost:8112", Hint: "The address and password of Deluge's Web UI (deluge-web). It must be connected to its daemon.", New: func(c Conn) Adapter { return &deluge{client: newClient(c)} }})
}

type deluge struct {
	*client
	mu sync.Mutex
	in bool
}

func (d *deluge) raw(ctx context.Context, change bool, method string, args []any, out any) error {
	body, _ := json.Marshal(map[string]any{"id": 1, "method": method, "params": args})
	b, _, err := d.do(ctx, req{method: "POST", path: "/json", body: body, ctype: "application/json", change: change})
	if err != nil {
		return err
	}
	var r struct {
		Result json.RawMessage
		Error  *struct {
			Message string
			Code    int
		}
	}
	if err := decode(b, &r); err != nil {
		return err
	}
	if r.Error != nil {
		if r.Error.Code == 1 || strings.Contains(strings.ToLower(r.Error.Message), "not authenticated") {
			return ErrAuth
		}
		return errors.New("Deluge said: " + Redact(r.Error.Message))
	}
	if out == nil {
		return nil
	}
	return decode(r.Result, out)
}

func (d *deluge) login(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var ok bool
	if err := d.raw(ctx, false, "auth.login", []any{d.c.Secret["password"]}, &ok); err != nil {
		return err
	}
	if !ok {
		return ErrAuth
	}
	if err := d.raw(ctx, false, "web.connected", []any{}, &ok); err != nil {
		return err
	}
	if !ok {
		return errors.New("Deluge's Web UI is not connected to its daemon; open it, choose Connection Manager and connect")
	}
	d.in = true
	return nil
}

func (d *deluge) call(ctx context.Context, change bool, method string, out any, args ...any) error {
	if args == nil {
		args = []any{}
	}
	if !d.in {
		if err := d.login(ctx); err != nil {
			return err
		}
	}
	err := d.raw(ctx, change, method, args, out)
	if errors.Is(err, ErrAuth) {
		if err := d.login(ctx); err != nil {
			return err
		}
		err = d.raw(ctx, change, method, args, out)
	}
	return err
}

func (d *deluge) Probe(ctx context.Context) (Probe, error) {
	var v string
	if err := d.call(ctx, false, "daemon.info", &v); err != nil {
		if e := d.call(ctx, false, "daemon.get_version", &v); e != nil {
			return Probe{}, err
		}
	}
	p := Probe{Product: "Deluge", Version: v, Can: map[string]string{"read": "yes", "stop": "yes", "remove": "yes", "put back": "no"}}
	js, err := d.list(ctx, map[string]any{})
	for _, j := range js[:min(3, len(js))] {
		for _, f := range j.Files[:min(1, len(j.Files))] {
			p.Sample = append(p.Sample, f.Path)
		}
	}
	return p, err
}

func (d *deluge) list(ctx context.Context, filter map[string]any) ([]model.Job, error) {
	var r map[string]struct {
		Name, State, Message, Label string
		Dir                         string `json:"download_location"`
		SavePath                    string `json:"save_path"`
		Files                       []struct {
			Path string
			Size int64
		}
		Size     int64 `json:"total_size"`
		Progress float64
		Ratio    float64
		Up       int64   `json:"total_uploaded"`
		Down     int64   `json:"all_time_download"`
		Seeding  int64   `json:"seeding_time"`
		Added    float64 `json:"time_added"`
		Done     float64 `json:"completed_time"`
		SinceUp  float64 `json:"time_since_upload"`
		Seeds    int     `json:"total_seeds"`
		Trackers []struct{ URL string }
		Finished bool `json:"is_finished"`
	}
	f := []string{"name", "state", "message", "label", "download_location", "save_path", "files", "total_size", "progress", "ratio", "total_uploaded", "all_time_download", "seeding_time", "time_added", "completed_time", "time_since_upload", "total_seeds", "trackers", "is_finished"}
	if err := d.call(ctx, false, "core.get_torrents_status", &r, filter, f); err != nil {
		return nil, err
	}
	var out []model.Job
	for h, t := range r {
		if t.Dir == "" {
			t.Dir = t.SavePath
		}
		j := model.Job{Conn: d.c.ID, ID: h, Name: t.Name, Dir: t.Dir, Size: t.Size, Complete: t.Progress >= 100 || t.Finished, Ratio: ratio(t.Ratio), Uploaded: model.P(t.Up), Downloaded: model.P(t.Down), SeedSecs: model.P(t.Seeding), AddedAt: unix(int64(t.Added)), DoneAt: unix(int64(t.Done)), Category: t.Label}
		if t.Seeds >= 0 {
			j.Seeders = model.P(t.Seeds)
		}
		if t.State == "Error" {
			j.Error = Redact(t.Message)
		}
		for _, x := range t.Files {
			j.Files = append(j.Files, model.JobFile{Path: path.Join(t.Dir, x.Path), Size: x.Size})
		}
		j.FilesKnown = len(j.Files) > 0
		for _, x := range t.Trackers {
			j.Trackers = append(j.Trackers, trackerHost(x.URL))
		}
		j.Trackers = model.Uniq(j.Trackers)
		switch t.State {
		case "Seeding":
			j.State = "seeding"
		case "Paused":
			j.State = "stopped"
		case "Queued":
			j.State = "queued"
		case "Checking", "Moving", "Allocating":
			j.State, j.Busy = "checking", true
		case "Error":
			j.State = "error"
		default:
			j.State, j.Busy = "downloading", true
		}
		out = append(out, j)
	}
	return out, nil
}

func (d *deluge) Fetch(ctx context.Context, _ *model.Snapshot) (*model.Snapshot, error) {
	js, err := d.list(ctx, map[string]any{})
	if err != nil {
		return nil, err
	}
	s := &model.Snapshot{Jobs: js}
	var dir string
	var free int64
	if d.call(ctx, false, "core.get_config_value", &dir, "download_location") == nil && d.call(ctx, false, "core.get_free_space", &free) == nil && free > 0 {
		s.Spaces = []model.Space{{Path: dir, Free: free}}
	}
	return s, nil
}

func (d *deluge) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	js, err := d.list(ctx, map[string]any{"id": []string{id}})
	if err != nil {
		return nil, err
	}
	for i := range js {
		if js[i].ID == id {
			return &js[i], nil
		}
	}
	return nil, nil
}

func (d *deluge) StopJob(ctx context.Context, id string) error {
	if err := oneID(id); err != nil {
		return err
	}
	err := d.call(ctx, true, "core.pause_torrent", nil, id)
	if err != nil && !errors.As(err, new(Unsure)) { // version 1 wanted a list
		return d.call(ctx, true, "core.pause_torrent", nil, []string{id})
	}
	return err
}

func (d *deluge) RemoveJob(ctx context.Context, id string, withData bool) error {
	if err := oneID(id); err != nil {
		return err
	}
	var ok bool
	if err := d.call(ctx, true, "core.remove_torrent", &ok, id, withData); err != nil {
		return err
	}
	if !ok {
		return errors.New("Deluge would not remove it")
	}
	return nil
}

func (d *deluge) AddJob(ctx context.Context, meta []byte, j model.Job) error {
	return d.call(ctx, true, "core.add_torrent_file", nil, j.Name+".torrent", base64.StdEncoding.EncodeToString(meta), map[string]any{"download_location": j.Dir})
}
