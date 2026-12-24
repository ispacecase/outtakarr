package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	reg(Kind{ID: "sabnzbd", Name: "SABnzbd", Family: "downloads", Fields: []string{"apiKey"}, URL: "http://localhost:8080", Hint: "Its address, and the full API key from Config, General (not the NZB key).", New: func(c Conn) Adapter {
		c.URL = strings.TrimSuffix(strings.TrimRight(c.URL, "/"), "/api")
		return &sab{client: newClient(c)}
	}})
	reg(Kind{ID: "nzbget", Name: "NZBGet", Family: "downloads", Fields: []string{"user", "password"}, URL: "http://localhost:6789", Hint: "Its address, and the control user name and password from Settings, Security.", New: func(c Conn) Adapter {
		x := newClient(c)
		x.auth = func(r *http.Request) { r.SetBasicAuth(c.User, c.Secret["password"]) }
		return &nzbget{client: x}
	}})
}

type sab struct{ *client }

func (s *sab) call(ctx context.Context, change bool, q url.Values, out any) error {
	q.Set("output", "json")
	q.Set("apikey", s.c.Secret["apiKey"])
	b, _, err := s.do(ctx, req{path: "/api", query: q, change: change})
	if err != nil {
		return err
	}
	var e struct {
		Status *bool
		Error  string
	}
	json.Unmarshal(b, &e)
	if e.Error != "" {
		if strings.Contains(strings.ToLower(e.Error), "api key") {
			return ErrAuth
		}
		return errors.New("SABnzbd said: " + Redact(e.Error))
	}
	if change && e.Status != nil && !*e.Status {
		return errors.New("SABnzbd did not do it")
	}
	if out == nil {
		return nil
	}
	return decode(b, out)
}

func (s *sab) Probe(ctx context.Context) (Probe, error) {
	var v struct{ Version string }
	if err := s.call(ctx, false, url.Values{"mode": {"version"}}, &v); err != nil {
		return Probe{}, err
	}
	if v.Version == "" {
		return Probe{}, errors.New("this does not look like SABnzbd")
	}
	p := Probe{Product: "SABnzbd", Version: v.Version, Can: map[string]string{"read": "yes", "stop": "yes, while still in the queue", "remove": "yes", "seeding": "does not apply to Usenet"}}
	js, err := s.Fetch(ctx, nil)
	if err == nil {
		for _, j := range js.Jobs[:min(3, len(js.Jobs))] {
			if j.Dir != "" {
				p.Sample = append(p.Sample, j.Dir)
			}
		}
	}
	return p, err
}

func (s *sab) Fetch(ctx context.Context, _ *model.Snapshot) (*model.Snapshot, error) {
	o := &model.Snapshot{}
	for {
		var r struct {
			Queue *struct {
				NoOfSlots int    `json:"noofslots_total"`
				Free      string `json:"diskspace2"`
				Dir       string `json:"complete_dir"`
				Slots     []struct {
					ID       string `json:"nzo_id"`
					Filename string
					Status   string
					MB       string
					Cat      string
					Added    int64 `json:"time_added"`
				}
			}
		}
		if err := s.call(ctx, false, url.Values{"mode": {"queue"}, "start": {strconv.Itoa(len(o.Jobs))}, "limit": {"200"}}, &r); err != nil {
			return nil, err
		}
		if r.Queue == nil {
			return nil, errors.New("the queue is missing from the answer")
		}
		for _, x := range r.Queue.Slots {
			mb, _ := strconv.ParseFloat(x.MB, 64)
			j := model.Job{Conn: s.c.ID, ID: x.ID, Name: x.Filename, Usenet: true, Size: int64(mb * (1 << 20)), Category: x.Cat, AddedAt: unix(x.Added), State: "downloading", Busy: true}
			if x.Status == "Paused" {
				j.State, j.Busy = "stopped", false
			}
			o.Jobs = append(o.Jobs, j)
		}
		if len(o.Jobs) >= r.Queue.NoOfSlots {
			break
		}
		if len(r.Queue.Slots) == 0 {
			return nil, errors.New("the queue ended before it should have")
		}
	}
	for n := 0; ; {
		var r struct {
			History *struct {
				Total int `json:"noofslots"`
				Slots []struct {
					ID       string `json:"nzo_id"`
					Name     string
					Status   string
					Bytes    int64
					Category string
					Done     int64 `json:"completed"`
					Added    int64 `json:"time_added"`
					Storage  string
					Fail     string `json:"fail_message"`
				}
			}
		}
		if err := s.call(ctx, false, url.Values{"mode": {"history"}, "archive": {"0"}, "start": {strconv.Itoa(n)}, "limit": {"200"}}, &r); err != nil {
			return nil, err
		}
		if r.History == nil {
			return nil, errors.New("the history is missing from the answer")
		}
		for _, x := range r.History.Slots {
			j := model.Job{Conn: s.c.ID, ID: x.ID, Name: x.Name, Usenet: true, Size: x.Bytes, Category: x.Category, DoneAt: unix(x.Done), AddedAt: unix(x.Added), Dir: x.Storage}
			switch x.Status {
			case "Completed":
				j.State, j.Complete = "complete", true
			case "Failed":
				j.State, j.Error = "error", Redact(x.Fail)
			default: // Extracting, Verifying, Repairing, Moving, Running
				j.State, j.Busy = "processing", true
			}
			o.Jobs = append(o.Jobs, j)
		}
		n += len(r.History.Slots)
		if n >= r.History.Total {
			return o, nil
		}
		if len(r.History.Slots) == 0 {
			return nil, errors.New("the history ended before it should have")
		}
	}
}

func jobIn(s *model.Snapshot, err error, id string) (*model.Job, error) {
	if err != nil {
		return nil, err
	}
	for i := range s.Jobs {
		if s.Jobs[i].ID == id {
			return &s.Jobs[i], nil
		}
	}
	return nil, nil
}

func (s *sab) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	o, err := s.Fetch(ctx, nil)
	return jobIn(o, err, id)
}

func (s *sab) StopJob(ctx context.Context, id string) error {
	if err := oneID(id); err != nil {
		return err
	}
	return s.call(ctx, true, url.Values{"mode": {"queue"}, "name": {"pause"}, "value": {id}}, nil)
}

func (s *sab) RemoveJob(ctx context.Context, id string, withData bool) error {
	j, err := s.Job(ctx, id)
	if err != nil || j == nil {
		return err
	}
	if withData {
		return errors.New("SABnzbd only deletes the files of failed downloads")
	}
	where := "history"
	if j.State == "downloading" || j.State == "stopped" {
		where = "queue"
	}
	return s.call(ctx, true, url.Values{"mode": {where}, "name": {"delete"}, "value": {id}, "del_files": {"0"}, "archive": {"0"}}, nil)
}

type nzbget struct{ *client }

func (n *nzbget) call(ctx context.Context, change bool, method string, out any, args ...any) error {
	if args == nil {
		args = []any{}
	}
	body, _ := json.Marshal(map[string]any{"method": method, "params": args, "id": 1})
	b, _, err := n.do(ctx, req{method: "POST", path: "/jsonrpc", body: body, ctype: "application/json", change: change})
	if err != nil {
		return err
	}
	var r struct {
		Result json.RawMessage
		Error  *struct{ Message string }
	}
	if err := decode(b, &r); err != nil {
		return err
	}
	if r.Error != nil {
		return errors.New("NZBGet said: " + Redact(r.Error.Message))
	}
	return decode(r.Result, out)
}

func (n *nzbget) Probe(ctx context.Context) (Probe, error) {
	var v string
	if err := n.call(ctx, false, "version", &v); err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "NZBGet", Version: v, Can: map[string]string{"read": "yes", "stop": "yes, while still in the queue", "remove": "yes", "seeding": "does not apply to Usenet"}}
	s, err := n.Fetch(ctx, nil)
	if err == nil {
		for _, j := range s.Jobs[:min(3, len(s.Jobs))] {
			if j.Dir != "" {
				p.Sample = append(p.Sample, j.Dir)
			}
		}
	}
	return p, err
}

type nzbItem struct {
	NZBID                    int
	Name, NZBName            string
	Status, Kind, Category   string
	DestDir, FinalDir        string
	FileSizeLo, FileSizeHi   int64
	HistoryTime, MinPostTime int64
}

func (n *nzbget) Fetch(ctx context.Context, _ *model.Snapshot) (*model.Snapshot, error) {
	var q, h []nzbItem
	if err := n.call(ctx, false, "listgroups", &q, 0); err != nil {
		return nil, err
	}
	if err := n.call(ctx, false, "history", &h, false); err != nil {
		return nil, err
	}
	o := &model.Snapshot{}
	for _, x := range q {
		j := model.Job{Conn: n.c.ID, ID: strconv.Itoa(x.NZBID), Name: x.NZBName, Usenet: true, Size: x.FileSizeHi<<32 | x.FileSizeLo, Category: x.Category, State: "downloading", Busy: true}
		switch x.Status {
		case "PAUSED":
			j.State, j.Busy = "stopped", false
		case "QUEUED":
			j.State = "queued"
		case "DOWNLOADING", "FETCHING":
		default:
			j.State = "processing"
		}
		o.Jobs = append(o.Jobs, j)
	}
	for _, x := range h {
		if x.Kind != "" && x.Kind != "NZB" {
			continue
		}
		j := model.Job{Conn: n.c.ID, ID: strconv.Itoa(x.NZBID), Name: x.Name, Usenet: true, Size: x.FileSizeHi<<32 | x.FileSizeLo, Category: x.Category, DoneAt: unix(x.HistoryTime), Dir: x.DestDir, State: "complete", Complete: true}
		if x.FinalDir != "" {
			j.Dir = x.FinalDir
		}
		if !strings.HasPrefix(x.Status, "SUCCESS") {
			j.State, j.Complete, j.Error = "error", false, x.Status
		}
		o.Jobs = append(o.Jobs, j)
	}
	return o, nil
}

func (n *nzbget) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	o, err := n.Fetch(ctx, nil)
	return jobIn(o, err, id)
}

func (n *nzbget) edit(ctx context.Context, cmd, id string) error {
	i, err := strconv.Atoi(id)
	if err != nil || i <= 0 {
		return errors.New("exactly one download must be named")
	}
	var ok bool
	if err := n.call(ctx, true, "editqueue", &ok, cmd, "", []int{i}); err != nil {
		if errors.As(err, new(Unsure)) {
			return err
		}
		// before version 18 there was one more number in front
		if e := n.call(ctx, true, "editqueue", &ok, cmd, 0, "", []int{i}); e != nil {
			return err
		}
	}
	if !ok {
		return errors.New("NZBGet did not do it")
	}
	return nil
}

func (n *nzbget) StopJob(ctx context.Context, id string) error { return n.edit(ctx, "GroupPause", id) }

func (n *nzbget) RemoveJob(ctx context.Context, id string, withData bool) error {
	j, err := n.Job(ctx, id)
	if err != nil || j == nil {
		return err
	}
	if withData {
		return errors.New("NZBGet only deletes the files of failed downloads")
	}
	if j.State == "complete" || j.State == "error" {
		return n.edit(ctx, "HistoryFinalDelete", id)
	}
	if err := n.edit(ctx, "GroupParkDelete", id); err != nil { // keeps what was downloaded so far
		return err
	}
	for i := 0; i < 20; i++ { // it moves to the history first
		if j, err = n.Job(ctx, id); err != nil || j == nil {
			return err
		}
		if j.State == "complete" || j.State == "error" {
			return n.edit(ctx, "HistoryFinalDelete", id)
		}
		time.Sleep(300 * time.Millisecond)
	}
	return nil
}
