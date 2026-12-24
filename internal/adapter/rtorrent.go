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
	"regexp"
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
	reg(Kind{ID: "rtorrent", Name: "rTorrent", Family: "downloads", Fields: []string{"user", "password"}, URL: "https://server.example/RPC2  or  scgi://127.0.0.1:5000  or  unix:/home/you/.rtorrent.sock", Hint: "The XML-RPC address (often ends in /RPC2), or the local SCGI port or socket from .rtorrent.rc. A ruTorrent web address is a different choice.", Asks: []Ask{{ID: "keepsData", Text: "Nothing on this server deletes files when a download is removed", Why: "Reclaimarr checks this itself when it can. Some servers will not say, and then removing downloads stays off until you confirm it. If you are unsure, ask your provider."}}, New: func(c Conn) Adapter {
		x := newClient(c)
		auth(x, c)
		return &rtor{client: x}
	}})
	reg(Kind{ID: "rutorrent", Name: "ruTorrent", Family: "downloads", Fields: []string{"user", "password"}, URL: "https://server.example/rutorrent", Hint: "The address you open ruTorrent at, and its login. It uses ruTorrent's own RPC or HTTPRPC plugin.", Asks: []Ask{{ID: "keepsData", Text: "Nothing on this server deletes files when a download is removed", Why: "Reclaimarr checks this itself when it can. Some servers will not say, and then removing downloads stays off until you confirm it. If you are unsure, ask your provider."}}, New: func(c Conn) Adapter {
		x := newClient(c)
		auth(x, c)
		return &rtor{client: x, ru: true}
	}})
}

type rtor struct {
	*client
	ru   bool
	door string // which ruTorrent plugin answers, once known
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

// rfault is a clear answer that the command was refused or failed, unlike a lost connection.
type rfault string

func (f rfault) Error() string { return string(f) }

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
		return xval{}, rfault("rTorrent said: " + Redact(msg))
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
		out, _, err = r.do(ctx, req{method: "POST", path: r.door, body: b.Bytes(), ctype: "text/xml", change: change})
	}
	if err != nil {
		if _, e := xdec(out); len(out) > 0 && errors.As(e, new(rfault)) { // ruTorrent sends its refusals with an error status
			return xval{}, e
		}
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

// pick finds which of ruTorrent's two RPC plugins answers. Both speak the same language.
func (r *rtor) pick(ctx context.Context) error {
	if r.door != "" || !r.ru {
		return nil
	}
	var first error
	for _, d := range []string{"/plugins/rpc/rpc.php", "/plugins/httprpc/action.php"} {
		r.door = d
		_, err := r.call(ctx, false, "system.client_version")
		if err == nil || errors.Is(err, ErrAuth) {
			if err != nil {
				r.door = ""
			}
			return err
		}
		if first == nil {
			first = err
		}
	}
	r.door = ""
	return fmt.Errorf("neither the RPC nor the HTTPRPC plugin of ruTorrent answered: %w", first)
}

func (r *rtor) Probe(ctx context.Context) (Probe, error) {
	if err := r.pick(ctx); err != nil {
		return Probe{}, err
	}
	p := Probe{Product: "rTorrent", Can: map[string]string{"read": "yes", "stop": "yes", "remove": "yes", "put back": "yes"}}
	v, err := r.call(ctx, false, "system.client_version")
	if err != nil {
		return p, err
	}
	p.Version = v.s()
	if err := r.keeps(ctx); err != nil {
		p.Can["remove"] = "no: " + err.Error()
		if errors.Is(err, errWontSay) {
			p.Can["remove"] = "only while holding on to the files, because " + err.Error()
		}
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

// What a standard rTorrent or ruTorrent does when a download is removed: bookkeeping, and deleting the
// watched .torrent file. Anything else might delete the data, so it is refused.
var harmless = regexp.MustCompile(`^(ui\.unfocus_download=|cat=|d\.delete_tied=|execute2?\.nothrow(\.bg)?=\{sh,-c,"?\\?"\$0\\?" \\?"\$@\\?" </dev/null >/dev/null 2>&1 &"?,php[0-9.]*,/[^,;&|` + "`" + `]*/plugins/(history|telegram|xmpp)/update\.php,[^;&|` + "`" + `]*\})$`)

// deletes is for a server known to run something of its own on removal, or that cannot be read.
type deletes string

func (d deletes) Error() string { return string(d) }

var errWontSay = errors.New("this server will not say whether it also deletes files when a download is removed")

// keeps answers whether removing a download is certain to leave its data alone.
func (r *rtor) keeps(ctx context.Context) error {
	if r.c.Options["keepsData"] == "yes" {
		return nil
	}
	v, err := r.call(ctx, false, "method.get", "", "event.download.erased")
	if err != nil {
		if !errors.As(err, new(rfault)) { // a lost connection says nothing about what this server does
			return fmt.Errorf("it could not be checked what this server does when a download is removed: %w", err)
		}
		return errWontSay
	}
	if v.Struct == nil {
		return deletes("this server gave an answer that could not be understood when asked whether it also deletes files with a download. If you know it does not, say so in this connection's settings")
	}
	var bad []string
	for _, m := range v.Struct.M {
		if b, ok := flat(m.Value); !ok || b != "" && !harmless.MatchString(b) {
			bad = append(bad, m.Name)
		}
	}
	if len(bad) > 0 {
		return deletes("this server runs extra commands when a download is removed (" + Redact(strings.Join(bad, ", ")) + ") and they might delete its files. If you know they do not, say so in this connection's settings")
	}
	return nil
}

// flat gives a command as text. ok is false for anything that is not plain text.
func flat(v xval) (string, bool) {
	if v.Struct != nil || v.B64 != nil {
		return "", false
	}
	s := v.s()
	for _, x := range v.list() {
		t, ok := flat(x)
		if !ok {
			return "", false
		}
		s += " " + t
	}
	return strings.TrimSpace(s), true
}

func atoi(s string) int64 { n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64); return n }

var rtFields = []string{"d.hash=", "d.name=", "d.directory=", "d.state=", "d.is_active=", "d.complete=", "d.hashing=", "d.ratio=", "d.up.total=", "d.down.total=", "d.size_bytes=", "d.timestamp.finished=", "d.load_date=", "d.custom1=", "d.message=", "d.custom5=", "d.custom=addtime"}

func (r *rtor) list(ctx context.Context) ([]model.Job, error) {
	if err := r.pick(ctx); err != nil {
		return nil, err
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
		j := model.Job{Conn: r.c.ID, ID: c[0].s(), Name: c[1].s(), Dir: c[2].s(), Complete: n(5) == 1, Ratio: ratio(float64(n(7)) / 1000), Uploaded: model.P(n(8)), Downloaded: model.P(n(9)), Size: n(10), DoneAt: unix(n(11)), AddedAt: unix(n(12)), Category: unesc(c[13].s())}
		if a := unix(n(16)); a != nil {
			j.AddedAt = a
		}
		rtState(&j, n(3) == 1, n(4) == 1, n(6) != 0, c[14].s())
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
}

func unesc(s string) string {
	if u, err := url.QueryUnescape(s); err == nil {
		return u
	}
	return s
}

func (r *rtor) files(ctx context.Context, j *model.Job) error {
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
	s := &model.Snapshot{Jobs: js}
	if err := r.keeps(ctx); err != nil {
		if !errors.Is(err, errWontSay) && !errors.As(err, new(deletes)) {
			return nil, err
		}
		s.Unproven, s.Refuses = err.Error(), !errors.Is(err, errWontSay)
	}
	return s, each(ctx, len(ask), 4, func(i int) error { return r.files(ctx, &js[ask[i]]) })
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
	if err := r.keeps(ctx); err != nil && !(pinned(ctx) && errors.Is(err, errWontSay)) { // a known extra command is never worth the risk
		return err
	}
	v, err := r.call(ctx, false, "d.custom5", id) // how ruTorrent marks "delete the data too"
	if err != nil {
		return fmt.Errorf("it could not be checked whether removing this would also delete its data: %w", err)
	}
	if v.s() != "" && v.s() != "0" {
		return errors.New("this download is marked to delete its data when removed")
	}
	if _, err = r.call(ctx, true, "d.erase", id); err != nil && !errors.As(err, new(Unsure)) {
		return Unsure{err} // it was sent, so whatever went wrong, it may have happened
	}
	return err
}

func (r *rtor) ExportJob(ctx context.Context, id string) ([]byte, error) {
	if err := oneID(id); err != nil {
		return nil, err
	}
	if r.ru {
		b, _, err := r.do(ctx, req{method: "POST", path: "/plugins/source/action.php", body: []byte("hash=" + strings.ToUpper(id)), ctype: "application/x-www-form-urlencoded"})
		if err == nil && !bytes.HasPrefix(b, []byte("d")) {
			err = ErrUnsupported
		}
		return b, err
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
