package adapter

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

type client struct {
	c    Conn
	base string
	h    *http.Client
	auth func(*http.Request)
}

func newClient(c Conn) *client {
	jar, _ := cookiejar.New(nil)
	tc := &tls.Config{}
	if pem := c.Options["ca"]; pem != "" {
		p, _ := x509.SystemCertPool()
		if p == nil {
			p = x509.NewCertPool()
		}
		p.AppendCertsFromPEM([]byte(pem))
		tc.RootCAs = p
	}
	t := &http.Transport{TLSClientConfig: tc, MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 60 * time.Second, DialContext: (&net.Dialer{Timeout: 10 * time.Second}).DialContext}
	x := &client{c: c, base: strings.TrimRight(c.URL, "/")}
	if s := strings.TrimPrefix(c.URL, "unix:"); s != c.URL { // a local socket
		t.DialContext = func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", s)
		}
		x.base = "http://unix"
	}
	x.h = &http.Client{Transport: t, Jar: jar, Timeout: 120 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Host != via[0].URL.Host || (via[0].URL.Scheme == "https" && r.URL.Scheme != "https") {
			return errors.New("it redirects to a different server, and passwords are never sent along")
		}
		if len(via) > 5 {
			return errors.New("too many redirects")
		}
		return nil
	}}
	return x
}

type status struct {
	code int
	msg  string
}

func (s status) Error() string {
	if s.msg != "" {
		return fmt.Sprintf("it answered with error %d: %s", s.code, s.msg)
	}
	return fmt.Sprintf("it answered with error %d", s.code)
}

func isCode(err error, code int) bool {
	var s status
	return errors.As(err, &s) && s.code == code
}

var secretish = regexp.MustCompile(`(?i)((?:api_?key|token|passkey|password|pass|secret|auth|sid|authkey|torrent_pass)["']?\s*[=:]\s*["']?)[^&\s"',}]+`)
var longhex = regexp.MustCompile(`\b[A-Za-z0-9_-]{28,}\b`)
var urlq = regexp.MustCompile(`(https?://)([^/\s"']+@)?([^/\s"']+)[^\s"']*`)

// Redact removes anything that could be a key, a login or a web address's private part.
func Redact(s string) string {
	s = urlq.ReplaceAllString(s, "$1$3/…")
	s = secretish.ReplaceAllString(s, "$1…")
	return longhex.ReplaceAllString(s, "…")
}

func netErr(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	var d *net.DNSError
	switch {
	case errors.As(err, &d):
		return errors.New("the server name could not be found")
	case errors.Is(err, context.DeadlineExceeded), strings.Contains(err.Error(), "Client.Timeout"):
		return errors.New("it did not answer in time")
	case strings.Contains(err.Error(), "connection refused"):
		return errors.New("nothing is listening at that address")
	}
	return errors.New(Redact(err.Error()))
}

type req struct {
	method, path string
	query        url.Values
	body         []byte
	ctype        string
	header       map[string]string
	change       bool // it alters something, so a lost answer is uncertain
	html         bool // an HTML answer is expected
}

func (c *client) do(ctx context.Context, q req) ([]byte, http.Header, error) {
	if q.method == "" {
		q.method = "GET"
	}
	u := c.base + q.path
	if len(q.query) > 0 {
		if strings.Contains(u, "?") {
			u += "&" + q.query.Encode()
		} else {
			u += "?" + q.query.Encode()
		}
	}
	for try := 0; ; try++ {
		r, err := http.NewRequestWithContext(ctx, q.method, u, bytes.NewReader(q.body))
		if err != nil {
			return nil, nil, errors.New("the address is not valid")
		}
		if q.ctype != "" {
			r.Header.Set("Content-Type", q.ctype)
		}
		r.Header.Set("Accept", "application/json, */*")
		r.Header.Set("User-Agent", "Reclaimarr")
		if n, p := c.c.Options["proxyUser"], c.c.Secret["proxyPassword"]; n != "" {
			r.SetBasicAuth(n, p)
		}
		if c.auth != nil {
			c.auth(r)
		}
		for k, v := range q.header {
			r.Header.Set(k, v)
		}
		res, err := c.h.Do(r)
		if err != nil {
			e := netErr(err)
			if q.change && !strings.Contains(e.Error(), "nothing is listening") && !strings.Contains(e.Error(), "could not be found") {
				return nil, nil, Unsure{e}
			}
			return nil, nil, e
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 512<<20))
		res.Body.Close()
		if err != nil {
			if q.change {
				return nil, nil, Unsure{netErr(err)}
			}
			return nil, nil, errors.New("the answer was cut off")
		}
		if res.StatusCode == 429 && try < 3 && !q.change {
			d, _ := strconv.Atoi(res.Header.Get("Retry-After"))
			select {
			case <-time.After(time.Duration(min(max(d, 1), 30)) * time.Second):
				continue
			case <-ctx.Done():
				return nil, nil, netErr(ctx.Err())
			}
		}
		switch {
		case res.StatusCode == 401 || res.StatusCode == 403:
			return b, res.Header, fmt.Errorf("%w (%d)", ErrAuth, res.StatusCode)
		case res.StatusCode == 409 && q.header["X-Transmission-Session-Id"] == "" && res.Header.Get("X-Transmission-Session-Id") != "":
			return b, res.Header, status{409, ""}
		case res.StatusCode == 502 || res.StatusCode == 503 || res.StatusCode == 504:
			if q.change {
				return nil, nil, Unsure{status{res.StatusCode, ""}}
			}
			return nil, nil, status{res.StatusCode, "the program behind it is not running"}
		case res.StatusCode >= 400:
			return b, res.Header, status{res.StatusCode, brief(b)}
		}
		t := bytes.ToLower(bytes.TrimSpace(b[:min(len(b), 200)]))
		if !q.html && (bytes.HasPrefix(t, []byte("<!doctype html")) || bytes.HasPrefix(t, []byte("<html"))) {
			return nil, nil, ErrNotAPI
		}
		return b, res.Header, nil
	}
}

func brief(b []byte) string {
	s := strings.TrimSpace(string(b))
	var m map[string]any
	if json.Unmarshal(b, &m) == nil {
		for _, k := range []string{"message", "errorMessage", "error"} {
			if v, ok := m[k].(string); ok {
				s = v
			}
		}
	}
	if strings.HasPrefix(s, "<") {
		return ""
	}
	r := []rune(Redact(s)) // redact first: cutting a key in half would hide it from the redactor
	if len(r) > 200 {
		return string(r[:200]) + "…"
	}
	return string(r)
}

// get reads JSON into out.
func (c *client) get(ctx context.Context, path string, q url.Values, out any) error {
	b, _, err := c.do(ctx, req{path: path, query: q})
	if err != nil {
		return err
	}
	return decode(b, out)
}

// decode reads an answer. A field tagged need:"yes" has to be there: an answer without it is a wrong answer, and
// must never be mistaken for one that says "there is nothing".
func decode(b []byte, out any) error {
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("the answer could not be understood (%s)", strings.Split(err.Error(), "\n")[0])
	}
	return needs(b, reflect.TypeOf(out).Elem())
}

func needs(b []byte, t reflect.Type) error {
	null := string(bytes.TrimSpace(b)) == "null"
	switch t.Kind() {
	case reflect.Slice, reflect.Map:
		if null {
			return errors.New("the answer was empty where a list belongs")
		}
		return nil
	case reflect.Struct:
	default:
		return nil
	}
	var m map[string]json.RawMessage
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Tag.Get("need") == "" {
			continue
		}
		if m == nil && json.Unmarshal(b, &m) != nil {
			return errors.New("the answer had an unexpected shape")
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "" {
			name = f.Name
		}
		var got json.RawMessage
		for k, v := range m {
			if strings.EqualFold(k, name) && string(v) != "null" {
				got = v
			}
		}
		if got == nil {
			return fmt.Errorf("the answer has no “%s” in it", name)
		}
		if err := needs(got, f.Type); err != nil {
			return err
		}
	}
	return nil
}

func (c *client) send(ctx context.Context, method, path string, q url.Values, in, out any) error {
	var body []byte
	if in != nil {
		body, _ = json.Marshal(in)
	}
	b, _, err := c.do(ctx, req{method: method, path: path, query: q, body: body, ctype: "application/json", change: true})
	if err != nil {
		return err
	}
	if out != nil {
		return decode(b, out)
	}
	return nil
}

// each runs f over n items, a few at a time, and stops at the first error.
func each(ctx context.Context, n, wide int, f func(i int) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var mu sync.Mutex
	var first error
	ch := make(chan int)
	for w := 0; w < min(wide, n); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range ch {
				if err := f(i); err != nil {
					mu.Lock()
					if first == nil {
						first = err
						cancel()
					}
					mu.Unlock()
				}
			}
		}()
	}
loop:
	for i := 0; i < n; i++ {
		select {
		case ch <- i:
		case <-ctx.Done():
			break loop
		}
	}
	close(ch)
	wg.Wait()
	if first == nil {
		return ctx.Err()
	}
	return first
}

func unix(s int64) *time.Time {
	if s <= 0 {
		return nil
	}
	t := time.Unix(s, 0).UTC()
	return &t
}

func iso(s string) *time.Time {
	for _, f := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.9999999Z", "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(f, s); err == nil && t.Year() > 1970 {
			t = t.UTC()
			return &t
		}
	}
	return nil
}

// trackerHost keeps only the server name; the rest of a tracker address can hold a personal key.
func trackerHost(s string) string {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || u.Hostname() == "" {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

func ratio(v float64) *float64 {
	if v < 0 || v != v || v > 1e9 {
		return nil
	}
	return &v
}

func langs(ss ...string) []string {
	var out []string
	for _, s := range ss {
		for _, l := range strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == ',' || r == ' ' }) {
			l = strings.ToLower(l)
			if v, ok := lang3[l]; ok {
				l = v
			}
			out = append(out, l)
		}
	}
	return model.Uniq(out)
}

// LangName is a language as a person says it.
func LangName(code string) string {
	for n, c := range lang3 {
		if c == code && len(n) > 3 {
			return strings.ToUpper(n[:1]) + n[1:]
		}
	}
	return code
}

var lang3 = map[string]string{"en": "eng", "es": "spa", "fr": "fra", "fre": "fra", "de": "deu", "ger": "deu", "it": "ita", "ja": "jpn", "ko": "kor", "zh": "zho", "chi": "zho", "pt": "por", "ru": "rus", "nl": "nld", "dut": "nld", "sv": "swe", "da": "dan", "no": "nor", "fi": "fin", "pl": "pol", "english": "eng", "spanish": "spa", "french": "fra", "german": "deu", "japanese": "jpn", "italian": "ita", "korean": "kor", "chinese": "zho", "portuguese": "por", "russian": "rus", "dutch": "nld", "swedish": "swe", "danish": "dan", "norwegian": "nor", "finnish": "fin", "polish": "pol"}
