package adapter

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

func init() {
	auth := func(x *client, c Conn) {
		if c.User != "" {
			x.auth = func(r *http.Request) { r.SetBasicAuth(c.User, c.Secret["password"]) }
		}
	}
	reg(Kind{ID: "rtorrent", Name: "rTorrent", Family: "downloads", Fields: []string{"user", "password"}, URL: "https://server.example/RPC2  or  scgi://127.0.0.1:5000  or  unix:/home/you/.rtorrent.sock", Hint: "The XML-RPC address (often ends in /RPC2), or the local SCGI port or socket from .rtorrent.rc. A ruTorrent web address is a different choice.", New: func(c Conn) Adapter {
		x := newClient(c)
		auth(x, c)
		return &rtor{client: x}
	}})
	reg(Kind{ID: "rutorrent", Name: "ruTorrent", Family: "downloads", Fields: []string{"user", "password"}, URL: "https://server.example/rutorrent", Hint: "The address you open ruTorrent at, and its login. It uses ruTorrent's own RPC or HTTPRPC plugin.", New: func(c Conn) Adapter {
		x := newClient(c)
		auth(x, c)
		return &rtor{client: x, ru: true}
	}})
}

type rtor struct {
	*client
	ru   bool
	mode string // rpc or httprpc, once known
}

// --- XML-RPC, just enough of it

func xenc(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case string:
		b.WriteString("<value><string>")
		xml.EscapeText(b, []byte(x))
		b.WriteString("</string></value>")
	case []byte:
		b.WriteString("<value><base64>" + base64.StdEncoding.EncodeToString(x) + "</base64></value>")
	case int:
		fmt.Fprintf(b, "<value><i8>%d</i8></value>", x)
	}
}

type xval struct {
	Str    *string `xml:"string"`
	Int    *string `xml:"int"`
	I4     *string `xml:"i4"`
	I8     *string `xml:"i8"`
	Bool   *string `xml:"boolean"`
	Double *string `xml:"double"`
	B64    *string `xml:"base64"`
	Array  *struct {
		V []xval `xml:"data>value"`
	} `xml:"array"`
	Struct *struct {
		M []struct {
			Name  string `xml:"name"`
			Value xval   `xml:"value"`
		} `xml:"member"`
	} `xml:"struct"`
	Raw string `xml:",chardata"`
}

func (v xval) s() string {
	for _, p := range []*string{v.Str, v.I8, v.I4, v.Int, v.Bool, v.Double, v.B64} {
		if p != nil {
			return *p
		}
	}
	return strings.TrimSpace(v.Raw)
}

func (v xval) list() []xval {
	if v.Array == nil {
		return nil
	}
	return v.Array.V
}

func xdec(b []byte) (xval, error) {
	var r struct {
		XMLName xml.Name `xml:"methodResponse"`
		P       *xval    `xml:"params>param>value"`
		F       *xval    `xml:"fault>value"`
	}
	d := xml.NewDecoder(bytes.NewReader(b))
	d.Strict = false
	d.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
	if err := d.Decode(&r); err != nil {
		return xval{}, errors.New("the answer could not be understood; this may not be an rTorrent RPC address")
	}
	if r.F != nil {
		msg := ""
		if r.F.Struct != nil {
			for _, m := range r.F.Struct.M {
				if m.Name == "faultString" {
					msg = m.Value.s()
				}
			}
		}
		return xval{}, errors.New("rTorrent said: " + Redact(msg))
	}
	if r.P == nil {
		return xval{}, errors.New("the answer was empty")
	}
	return *r.P, nil
}

func (r *rtor) call(ctx context.Context, change bool, method string, args ...any) (xval, error) {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><methodCall><methodName>` + method + "</methodName><params>")
	for _, a := range args {
		b.WriteString("<param>")
		xenc(&b, a)
		b.WriteString("</param>")
	}
	b.WriteString("</params></methodCall>")
	var out []byte
	var err error
	if strings.HasPrefix(r.c.URL, "scgi://") || strings.HasPrefix(r.c.URL, "unix:") {
		out, err = r.scgi(ctx, b.Bytes(), change)
	} else {
		p := ""
		if r.ru {
			p = "/plugins/rpc/rpc.php"
		}
		out, _, err = r.do(ctx, req{method: "POST", path: p, body: b.Bytes(), ctype: "text/xml", change: change})
	}
	if err != nil {
		return xval{}, err
	}
	return xdec(out)
}

func (r *rtor) scgi(ctx context.Context, body []byte, change bool) ([]byte, error) {
	nw, addr := "unix", strings.TrimPrefix(r.c.URL, "unix:")
	if a, ok := strings.CutPrefix(r.c.URL, "scgi://"); ok {
		nw, addr = "tcp", strings.TrimRight(a, "/")
	}
	c, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, nw, addr)
	if err != nil {
		return nil, netErr(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Minute))
	h := "CONTENT_LENGTH\x00" + strconv.Itoa(len(body)) + "\x00SCGI\x001\x00"
	fmt.Fprintf(c, "%d:%s,", len(h), h)
	c.Write(body)
	b, err := io.ReadAll(bufio.NewReader(c))
	if err != nil {
		if change {
			return nil, Unsure{netErr(err)}
		}
		return nil, netErr(err)
	}
	if _, rest, ok := bytes.Cut(b, []byte("\r\n\r\n")); ok {
		return rest, nil
	}
	return nil, errors.New("rTorrent closed the connection without an answer")
}

// ruTorrent's other plugin, HTTPRPC, has its own small language.
func (r *rtor) http(ctx context.Context, change bool, form string) (any, error) {
	b, _, err := r.do(ctx, req{method: "POST", path: "/plugins/httprpc/action.php", body: []byte(form), ctype: "application/x-www-form-urlencoded", change: change})
	if err != nil {
		return nil, err
	}
	var v any
	return v, decode(b, &v)
}

func (r *rtor) pick(ctx context.Context) error {
	if r.mode != "" {
		return nil
	}
	_, err := r.call(ctx, false, "system.client_version")
	if err == nil {
		r.mode = "rpc"
		return nil
	}
	if !r.ru || errors.Is(err, ErrAuth) {
		return err
	}
	if _, e := r.http(ctx, false, "mode=list"); e != nil {
		return fmt.Errorf("neither the RPC nor the HTTPRPC plugin of ruTorrent answered: %w", e)
	}
	r.mode = "httprpc"
	return nil
}

func (r *rtor) Probe(ctx context.Context) (Probe, error) {
	if err := r.pick(ctx); err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "rTorrent", Can: map[string]string{"read": "yes", "stop": "yes", "remove": "yes", "put back": "yes"}}
	if r.mode == "rpc" {
		v, err := r.call(ctx, false, "system.client_version")
		if err != nil {
			return p, err
		}
		p.Version = v.s()
		if h, err := r.hooks(ctx); err != nil || len(h) > 0 {
			p.Can["remove"] = "no: something on that server runs extra commands when a download is removed (" + strings.Join(h, ", ") + ")"
		}
	} else {
		p.Can["put back"] = "no"
		p.Notes = append(p.Notes, "Connected through ruTorrent's HTTPRPC plugin.")
	}
	js, err := r.list(ctx)
	if err != nil {
		return p, err
	}
	for i := range js[:min(3, len(js))] {
		if err := r.files(ctx, &js[i]); err != nil {
			return p, err
		}
		for _, f := range js[i].Files[:min(1, len(js[i].Files))] {
			p.Sample = append(p.Sample, f.Path)
		}
	}
	return p, nil
}

// hooks lists commands that would delete files when a download is removed. ruTorrent's own erase plugin only
// acts on downloads marked for it, which is checked separately, so it is not listed.
func (r *rtor) hooks(ctx context.Context) ([]string, error) {
	v, err := r.call(ctx, false, "method.list_keys", "", "event.download.erased")
	if err != nil {
		return nil, err
	}
	var bad []string
	for _, k := range v.list() {
		n := k.s()
		if strings.HasPrefix(n, "!") || strings.HasPrefix(strings.ToLower(n), "erasedata") {
			continue
		}
		c, err := r.call(ctx, false, "method.get", "", "event.download.erased")
		body := ""
		if err == nil && c.Struct != nil {
			for _, m := range c.Struct.M {
				if m.Name == n {
					body = flat(m.Value)
				}
			}
		}
		if body == "" || strings.Contains(body, "rm ") || strings.Contains(body, "rm,") || strings.Contains(body, "delete") {
			bad = append(bad, n)
		}
	}
	return bad, nil
}

func flat(v xval) string {
	s := v.s()
	for _, x := range v.list() {
		s += " " + flat(x)
	}
	return s
}

func atoi(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }

var rtFields = []string{"d.hash=", "d.name=", "d.directory=", "d.state=", "d.is_active=", "d.complete=", "d.hashing=", "d.ratio=", "d.up.total=", "d.down.total=", "d.size_bytes=", "d.timestamp.finished=", "d.load_date=", "d.timestamp.last_active=", "d.custom1=", "d.message=", "d.custom5=", "d.custom=addtime"}

func (r *rtor) list(ctx context.Context) ([]model.Job, error) {
	if err := r.pick(ctx); err != nil {
		return nil, err
	}
	if r.mode == "httprpc" {
		return r.listHTTP(ctx)
	}
	args := []any{"", "main"}
	for _, f := range rtFields {
		args = append(args, f)
	}
	v, err := r.call(ctx, false, "d.multicall2", args...)
	if err != nil {
		return nil, err
	}
	var out []model.Job
	for _, row := range v.list() {
		c := row.list()
		if len(c) != len(rtFields) || c[0].s() == "" {
			return nil, errors.New("rTorrent answered with an incomplete list")
		}
		n := func(i int) int64 { return atoi(c[i].s()) }
		j := model.Job{Conn: r.c.ID, ID: c[0].s(), Name: c[1].s(), Dir: c[2].s(), Complete: n(5) == 1, Ratio: ratio(float64(n(7)) / 1000), Uploaded: model.P(n(8)), Downloaded: model.P(n(9)), Size: n(10), DoneAt: unix(n(11)), AddedAt: unix(n(12)), ActiveAt: unix(n(13)), Category: unesc(c[14].s())}
		if a := unix(n(17)); a != nil {
			j.AddedAt = a
		}
		rtState(&j, n(3) == 1, n(4) == 1, n(6) != 0, c[15].s())
		out = append(out, j)
	}
	return out, nil
}

func rtState(j *model.Job, started, active, hashing bool, msg string) {
	switch {
	case hashing:
		j.State, j.Busy = "checking", true
	case !started || !active:
		j.State = "stopped"
	case j.Complete:
		j.State = "seeding"
	default:
		j.State, j.Busy = "downloading", true
	}
	if msg != "" && !strings.HasPrefix(msg, "Tracker:") {
		j.Error = Redact(msg)
	}
	if j.DoneAt == nil && j.Complete {
		j.DoneAt = nil // a zero completion time is unknown, never "just now"
	}
}

func unesc(s string) string {
	if u, err := url.QueryUnescape(s); err == nil {
		return u
	}
	return s
}

func (r *rtor) listHTTP(ctx context.Context) ([]model.Job, error) {
	v, err := r.http(ctx, false, "mode=list")
	if err != nil {
		return nil, err
	}
	m, _ := v.(map[string]any)
	ts, ok := m["t"].(map[string]any)
	if !ok {
		if l, is := m["t"].([]any); is && len(l) == 0 {
			return nil, nil
		}
		return nil, errors.New("ruTorrent answered in an unexpected way")
	}
	var out []model.Job
	for h, x := range ts {
		c, _ := x.([]any)
		if len(c) < 29 {
			return nil, errors.New("ruTorrent answered with an incomplete list")
		}
		s := func(i int) string { return fmt.Sprint(c[i]) }
		n := func(i int) int64 { return atoi(s(i)) }
		// order fixed by ruTorrent: open, hashing, checked, active, name, size, done chunks, chunks, done bytes, up, ratio, ...
		j := model.Job{Conn: r.c.ID, ID: h, Name: s(4), Size: n(5), Complete: n(6) == n(7) && n(7) > 0, Uploaded: model.P(n(9)), Downloaded: model.P(n(8)), Ratio: ratio(float64(n(10)) / 1000), Category: unesc(s(14)), DoneAt: nil, AddedAt: nil}
		j.Dir = s(25)
		if len(c) > 26 {
			j.AddedAt = unix(n(26))
		}
		rtState(&j, n(0) == 1, n(3) == 1, n(1) != 0, s(29%len(c)))
		out = append(out, j)
	}
	return out, nil
}

func (r *rtor) files(ctx context.Context, j *model.Job) error {
	if r.mode == "httprpc" {
		v, err := r.http(ctx, false, "mode=fls&hash="+j.ID)
		if err != nil {
			return err
		}
		l, _ := v.([]any)
		for _, x := range l {
			if f, ok := x.([]any); ok && len(f) > 3 {
				j.Files = append(j.Files, model.JobFile{Path: path.Join(j.Dir, fmt.Sprint(f[0])), Size: atoi(fmt.Sprint(f[3]))})
			}
		}
		if v, err = r.http(ctx, false, "mode=trk&hash="+j.ID); err != nil {
			return err
		}
		l, _ = v.([]any)
		for _, x := range l {
			if t, ok := x.([]any); ok && len(t) > 4 {
				j.Trackers = append(j.Trackers, trackerHost(fmt.Sprint(t[0])))
				if s := int(atoi(fmt.Sprint(t[4]))); s > 0 {
					j.Seeders = &s
				}
			}
		}
	} else {
		v, err := r.call(ctx, false, "f.multicall", j.ID, "", "f.path=", "f.size_bytes=")
		if err != nil {
			return err
		}
		for _, f := range v.list() {
			if c := f.list(); len(c) == 2 {
				j.Files = append(j.Files, model.JobFile{Path: path.Join(j.Dir, c[0].s()), Size: atoi(c[1].s())})
			}
		}
		if v, err = r.call(ctx, false, "t.multicall", j.ID, "", "t.url=", "t.scrape_complete=", "t.scrape_time_last="); err != nil {
			return err
		}
		for _, f := range v.list() {
			if c := f.list(); len(c) == 3 {
				j.Trackers = append(j.Trackers, trackerHost(c[0].s()))
				if atoi(c[2].s()) > 0 {
					s := int(atoi(c[1].s()))
					j.Seeders = &s
				}
			}
		}
	}
	j.Trackers = model.Uniq(j.Trackers)
	j.FilesKnown = len(j.Files) > 0
	return nil
}

func (r *rtor) Fetch(ctx context.Context, prev *model.Snapshot) (*model.Snapshot, error) {
	js, err := r.list(ctx)
	if err != nil {
		return nil, err
	}
	ask := reuse(js, prev)
	return &model.Snapshot{Jobs: js}, each(ctx, len(ask), 4, func(i int) error { return r.files(ctx, &js[ask[i]]) })
}

func (r *rtor) Job(ctx context.Context, id string) (*model.Job, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	js, err := r.list(ctx)
	if err != nil {
		return nil, err
	}
	for i := range js {
		if strings.EqualFold(js[i].ID, id) {
			return &js[i], r.files(ctx, &js[i])
		}
	}
	return nil, nil
}

func (r *rtor) StopJob(ctx context.Context, id string) error {
	if err := oneID(id); err != nil {
		return err
	}
	if err := r.pick(ctx); err != nil {
		return err
	}
	if r.mode == "httprpc" {
		_, err := r.http(ctx, true, "mode=stop&hash="+id)
		return err
	}
	if _, err := r.call(ctx, true, "d.stop", id); err != nil {
		return err
	}
	_, err := r.call(ctx, true, "d.close", id)
	return err
}

func (r *rtor) RemoveJob(ctx context.Context, id string, withData bool) error {
	if err := oneID(id); err != nil {
		return err
	}
	if withData {
		return errors.New("rTorrent cannot delete data itself")
	}
	if err := r.pick(ctx); err != nil {
		return err
	}
	if r.mode == "httprpc" {
		_, err := r.http(ctx, true, "mode=remove&hash="+id)
		return err
	}
	if h, err := r.hooks(ctx); err != nil {
		return fmt.Errorf("it could not be checked whether removing this would also delete its data: %w", err)
	} else if len(h) > 0 {
		return errors.New("that server runs extra commands when a download is removed (" + strings.Join(h, ", ") + "), so keeping the data cannot be promised")
	}
	if v, err := r.call(ctx, false, "d.custom5", id); err == nil && v.s() != "" && v.s() != "0" {
		return errors.New("this download is marked to delete its data when removed")
	}
	_, err := r.call(ctx, true, "d.erase", id)
	return err
}

func (r *rtor) ExportJob(ctx context.Context, id string) ([]byte, error) {
	if err := r.pick(ctx); err != nil || r.mode != "rpc" {
		return nil, ErrUnsupported
	}
	p, err := r.call(ctx, false, "session.path")
	if err != nil || p.s() == "" {
		return nil, ErrUnsupported
	}
	v, err := r.call(ctx, false, "execute.capture", "", "base64", path.Join(p.s(), strings.ToUpper(id)+".torrent"))
	if err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(strings.Join(strings.Fields(v.s()), ""))
}

func (r *rtor) AddJob(ctx context.Context, meta []byte, j model.Job) error {
	if strings.ContainsAny(j.Dir, "\"\\,;") {
		return errors.New("the folder name has characters rTorrent cannot be told safely")
	}
	if err := r.pick(ctx); err != nil {
		return err
	}
	_, err := r.call(ctx, true, "load.raw_start_verbose", "", meta, `d.directory_base.set="`+j.Dir+`"`, `d.custom1.set="`+url.QueryEscape(j.Category)+`"`)
	return err
}
