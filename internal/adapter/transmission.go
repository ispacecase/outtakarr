package adapter

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path"
	"strings"
	"sync"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	mk := func(bigly bool) func(Conn) Adapter {
		return func(c Conn) Adapter {
			x := newClient(c)
			if c.User != "" {
				x.auth = func(r *http.Request) { r.SetBasicAuth(c.User, c.Secret["password"]) }
			}
			return &trans{client: x, bigly: bigly}
		}
	}
	reg(Kind{ID: "transmission", Name: "Transmission", Family: "downloads", Fields: []string{"user", "password"}, URL: "http://localhost:9091", Hint: "The address of its web page and its login. Remote access must be allowed in its preferences.", New: mk(false)})
	reg(Kind{ID: "biglybt", Name: "BiglyBT", Family: "downloads", Fields: []string{"user", "password"}, URL: "http://localhost:9091", Hint: "Needs the plugin “Web Remote” (also called xmwebui) inside BiglyBT. Use the address and login from that plugin's settings.", New: mk(true)})
}

type trans struct {
	*client
	bigly  bool
	mu     sync.Mutex
	sid    string
	modern bool
}

func snake(s string) string {
	var b strings.Builder
	for _, c := range s {
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('_')
			c += 32
		}
		if c == '-' {
			c = '_'
		}
		b.WriteRune(c)
	}
	return b.String()
}

// plain gives every field one spelling, whichever dialect it came in.
func plainKeys(v any) any {
	switch x := v.(type) {
	case map[string]any:
		o := map[string]any{}
		for k, y := range x {
			o[snake(k)] = plainKeys(y)
		}
		return o
	case []any:
		for i := range x {
			x[i] = plainKeys(x[i])
		}
	}
	return v
}

func (t *trans) call(ctx context.Context, change bool, method string, args map[string]any, out any) error {
	p := ""
	if !strings.HasSuffix(t.base, "/rpc") {
		p = "/transmission/rpc"
	}
	for try := 0; try < 3; try++ {
		var body []byte
		if t.modern {
			a := map[string]any{}
			for k, v := range args {
				if f, ok := v.([]string); ok && k == "fields" {
					n := make([]string, len(f))
					for i := range f {
						n[i] = snake(f[i])
					}
					v = n
				}
				a[snake(k)] = v
			}
			body, _ = json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": snake(method), "params": a})
		} else {
			body, _ = json.Marshal(map[string]any{"method": method, "arguments": args})
		}
		t.mu.Lock()
		h := map[string]string{"X-Transmission-Session-Id": t.sid}
		t.mu.Unlock()
		b, hd, err := t.do(ctx, req{method: "POST", path: p, body: body, ctype: "application/json", header: h, change: change})
		if isCode(err, 409) && hd.Get("X-Transmission-Session-Id") != "" {
			t.mu.Lock()
			t.sid = hd.Get("X-Transmission-Session-Id")
			t.mu.Unlock()
			continue // nothing was done yet; it only wanted the session id
		}
		if err != nil {
			if t.bigly && isCode(err, 404) {
				return errors.New("BiglyBT's Web Remote plugin is not answering there; install it from Tools, Plugins")
			}
			return err
		}
		var r struct {
			Result    json.RawMessage
			Arguments json.RawMessage
			Error     *struct{ Message string }
		}
		if err := decode(b, &r); err != nil {
			return err
		}
		if r.Error != nil {
			if !t.modern && !change {
				t.modern = true
				continue
			}
			return errors.New("it said: " + Redact(r.Error.Message))
		}
		raw := r.Arguments
		if t.modern {
			raw = r.Result
		} else {
			var s string
			json.Unmarshal(r.Result, &s)
			if s != "success" {
				if !change && s != "" && strings.Contains(s, "method") && !t.bigly {
					t.modern = true
					continue
				}
				return errors.New("it said: " + Redact(s))
			}
		}
		if out == nil {
			return nil
		}
		var v any
		if err := decode(raw, &v); err != nil {
			return err
		}
		n, _ := json.Marshal(plainKeys(v))
		return decode(n, out)
	}
	return errors.New("it kept asking for a new session")
}

func (t *trans) Probe(ctx context.Context) (Probe, error) {
	var s struct {
		Version    string
		Client     string `json:"az_version"`
		RPCVersion int    `json:"rpc_version"`
	}
	if err := t.call(ctx, false, "session-get", map[string]any{}, &s); err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "Transmission", Version: s.Version, Can: map[string]string{"read": "yes", "stop": "yes", "remove": "yes", "put back": "no"}}
	isB := s.Client != "" || strings.Contains(strings.ToLower(s.Version), "biglybt") || strings.Contains(strings.ToLower(s.Version), "vuze")
	if t.bigly {
		p.Product = "BiglyBT"
		if s.Client != "" {
			p.Version = s.Client
		}
		if !isB {
			p.Notes = append(p.Notes, "It did not say it is BiglyBT. If this is Transmission, choose that instead.")
		}
	} else if isB {
		return p, errors.New("this is BiglyBT; choose that kind instead")
	}
	js, err := t.list(ctx, nil)
	for _, j := range js[:min(3, len(js))] {
		for _, f := range j.Files[:min(1, len(j.Files))] {
			p.Sample = append(p.Sample, f.Path)
		}
	}
	return p, err
}

func (t *trans) list(ctx context.Context, ids []string) ([]model.Job, error) {
	a := map[string]any{"fields": []string{"id", "hashString", "name", "status", "downloadDir", "totalSize", "percentDone", "leftUntilDone", "uploadRatio", "uploadedEver", "downloadedEver", "secondsSeeding", "addedDate", "doneDate", "activityDate", "trackerStats", "files", "labels", "error", "errorString"}}
	if ids != nil {
		a["ids"] = ids
	}
	var r struct {
		Torrents []struct {
			Hash     string `json:"hash_string"`
			Name     string
			Status   int
			Dir      string  `json:"download_dir"`
			Size     int64   `json:"total_size"`
			Done     float64 `json:"percent_done"`
			Left     int64   `json:"left_until_done"`
			Ratio    float64 `json:"upload_ratio"`
			Up       int64   `json:"uploaded_ever"`
			Down     int64   `json:"downloaded_ever"`
			Seeding  *int64  `json:"seconds_seeding"`
			Added    int64   `json:"added_date"`
			Finished int64   `json:"done_date"`
			Active   int64   `json:"activity_date"`
			Error    int
			ErrorS   string `json:"error_string"`
			Labels   []any
			Files    []struct {
				Name   string
				Length int64
			}
			Trackers []struct {
				Announce string
				Seeders  int  `json:"seeder_count"`
				Scraped  bool `json:"has_scraped"`
				Annd     bool `json:"has_announced"`
			} `json:"tracker_stats"`
		} `need:"yes"`
	}
	if err := t.call(ctx, false, "torrent-get", a, &r); err != nil {
		return nil, err
	}
	var out []model.Job
	for _, x := range r.Torrents {
		if x.Hash == "" {
			return nil, errors.New("a download came back without its id")
		}
		j := model.Job{Conn: t.c.ID, ID: x.Hash, Name: x.Name, Dir: x.Dir, Size: x.Size, Complete: x.Left == 0 && x.Done >= 1, Ratio: ratio(x.Ratio), Uploaded: &x.Up, Downloaded: &x.Down, SeedSecs: x.Seeding, AddedAt: unix(x.Added), DoneAt: unix(x.Finished), ActiveAt: unix(x.Active)}
		if x.Down == 0 { // a ratio over nothing downloaded proves nothing
			j.Ratio = nil
			if x.Size > 0 && j.Complete {
				j.Ratio = ratio(float64(x.Up) / float64(x.Size))
			}
		}
		for _, l := range x.Labels {
			if s, ok := l.(string); ok && j.Category == "" && !t.bigly { // BiglyBT puts its own status words here
				j.Category = s
			}
		}
		for _, f := range x.Files {
			j.Files = append(j.Files, model.JobFile{Path: path.Join(x.Dir, strings.ReplaceAll(f.Name, "\\", "/")), Size: f.Length})
		}
		j.FilesKnown = len(j.Files) > 0
		for _, k := range x.Trackers {
			j.Trackers = append(j.Trackers, trackerHost(k.Announce))
			if (k.Scraped || k.Annd) && k.Seeders >= 0 {
				s := k.Seeders
				j.Seeders = &s
			}
		}
		j.Trackers = model.Uniq(j.Trackers)
		switch x.Status {
		case 0:
			j.State = "stopped"
		case 1, 2:
			j.State, j.Busy = "checking", true
		case 3, 5:
			j.State = "queued"
		case 4:
			j.State, j.Busy = "downloading", true
		default:
			j.State = "seeding"
		}
		if x.Error == 3 { // a local error, not a tracker complaint
			j.State, j.Error = "error", Redact(x.ErrorS)
		}
		out = append(out, j)
	}
	return out, nil
}

func (t *trans) Fetch(ctx context.Context, _ *model.Snapshot) (*model.Snapshot, error) {
	js, err := t.list(ctx, nil)
	if err != nil {
		return nil, err
	}
	s := &model.Snapshot{Jobs: js}
	var d struct {
		Dir string `json:"download_dir"`
	}
	if !t.bigly && t.call(ctx, false, "session-get", map[string]any{}, &d) == nil && d.Dir != "" {
		var f struct {
			Size  int64 `json:"size_bytes"`
			Total int64 `json:"total_size"`
		}
		if t.call(ctx, false, "free-space", map[string]any{"path": d.Dir}, &f) == nil && f.Size > 0 {
			s.Spaces = []model.Space{{Path: d.Dir, Free: f.Size, Total: f.Total}}
		}
	}
	return s, nil
}

func (t *trans) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	js, err := t.list(ctx, []string{id})
	if err != nil {
		return nil, err
	}
	for i := range js {
		if strings.EqualFold(js[i].ID, id) {
			return &js[i], nil
		}
	}
	return nil, nil
}

// only makes sure the program understands this id as exactly one download. BiglyBT is particular about how ids
// are written, and answers with everything it has when it does not understand one.
func (t *trans) only(ctx context.Context, id string) error {
	js, err := t.list(ctx, []string{id})
	if err != nil {
		return err
	}
	if len(js) > 1 || len(js) == 1 && !strings.EqualFold(js[0].ID, id) {
		return errors.New("it did not understand which single download was meant")
	}
	return nil
}

func (t *trans) StopJob(ctx context.Context, id string) error {
	if err := oneID(id); err != nil {
		return err
	}
	if err := t.only(ctx, id); err != nil {
		return err
	}
	return t.call(ctx, true, "torrent-stop", map[string]any{"ids": []string{id}}, nil)
}

func (t *trans) RemoveJob(ctx context.Context, id string, withData bool) error {
	if err := oneID(id); err != nil { // no id would mean every torrent
		return err
	}
	if err := t.only(ctx, id); err != nil {
		return err
	}
	return t.call(ctx, true, "torrent-remove", map[string]any{"ids": []string{id}, "delete-local-data": withData}, nil)
}
