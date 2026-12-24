package adapter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/model"
)

// The ways an answer can be wrong while still looking like an answer.
var spoiled = map[string]func(b []byte) (int, string, []byte){
	"refused": func([]byte) (int, string, []byte) {
		return 401, "application/json", []byte(`{"message":"Unauthorized"}`)
	},
	"broken": func([]byte) (int, string, []byte) { return 500, "text/plain", []byte("oops") },
	"login": func([]byte) (int, string, []byte) {
		return 200, "text/html", []byte("<!doctype html><html><body><form>Sign in</form></body></html>")
	},
	"cut":     func(b []byte) (int, string, []byte) { return 200, "application/json", b[:len(b)/2] },
	"nothing": func([]byte) (int, string, []byte) { return 200, "application/json", nil },
	"hollow":  func([]byte) (int, string, []byte) { return 200, "application/json", []byte("{}") },
	"rpc error": func([]byte) (int, string, []byte) {
		return 200, "application/json", []byte(`{"id":1,"result":null,"error":{"code":-32000,"message":"no"}}`)
	},
	"fault": func([]byte) (int, string, []byte) {
		return 200, "text/xml", []byte(`<?xml version="1.0"?><methodResponse><fault><value><struct><member><name>faultCode</name><value><i4>-506</i4></value></member><member><name>faultString</name><value><string>Method not defined</string></value></member></struct></value></fault></methodResponse>`)
	},
}

var total = regexp.MustCompile(`(?i)^(total|totalRecords|TotalRecordCount|totalSize|recordsFiltered|noofslots(_total)?|results)$`)

// short gives back a page with half its list missing while its total still says otherwise.
func short(b []byte) ([]byte, bool) {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil, false
	}
	hit := false
	var walk func(any)
	walk = func(v any) {
		m, ok := v.(map[string]any)
		if !ok {
			return
		}
		counted := false
		for k, x := range m {
			if n, isN := x.(json.Number); isN && total.MatchString(k) && n != "0" {
				counted = true
			}
		}
		for k, x := range m {
			if l, isL := x.([]any); isL && counted && len(l) > 1 && k != "Role" {
				m[k], hit = l[:len(l)/2], true
			} else {
				walk(x)
			}
		}
	}
	walk(v)
	out, _ := json.Marshal(v)
	return out, hit
}

// facts is everything in a snapshot whose silent disappearance could cost somebody a file. What a snapshot itself
// marks as unknown is not silent.
func facts(s *model.Snapshot) map[string]bool {
	o := map[string]bool{}
	for _, j := range s.Jobs {
		o["job "+j.ID] = true
		if !j.FilesKnown {
			o["unknown files "+j.ID] = true
		}
		for _, f := range j.Files {
			o["job "+j.ID+" file "+f.Path] = true
		}
		for _, t := range j.Trackers {
			o["job "+j.ID+" tracker "+t] = true
		}
	}
	for _, t := range s.Titles {
		o["title "+t.ID] = true
		for _, f := range t.Files {
			o["title "+t.ID+" file "+f.Path] = true
		}
		for _, u := range t.Units {
			o["title "+t.ID+" part "+u.ID] = true
		}
	}
	for _, i := range s.Items {
		o["item "+i.ID] = true
		for _, p := range i.Paths {
			o["item "+i.ID+" file "+p] = true
		}
		for _, f := range i.Fav {
			o["item "+i.ID+" favorite of "+f] = true
		}
	}
	for _, r := range s.Requests {
		o["request "+r.ID] = true
	}
	for _, u := range s.Users {
		o["user "+u.ID] = true
	}
	for _, p := range s.Plays {
		o["viewing "+p.ID] = true
	}
	for _, q := range s.Queue {
		o["queue "+q.DownloadID] = true
	}
	return o
}

// TestLabFaults puts a saboteur between Reclaimarr and each real program that is running, and spoils one answer
// at a time. The picture must come out complete, or not at all.
func TestLabFaults(t *testing.T) {
	only := os.Getenv("LAB")
	for n, c := range labConns(t) {
		if only != "all" && !strings.Contains(","+only+",", ","+n+",") || !strings.HasPrefix(c.URL, "http") {
			continue
		}
		t.Run(n, func(t *testing.T) {
			at, _ := url.Parse(c.URL)
			if r, err := (&http.Client{Timeout: 5 * time.Second}).Get(at.Scheme + "://" + at.Host); err != nil {
				t.Skip("not running")
			} else {
				r.Body.Close()
			}
			var mu sync.Mutex
			count, target, how, did := 0, -1, "", ""
			px := httputil.NewSingleHostReverseProxy(&url.URL{Scheme: at.Scheme, Host: at.Host})
			px.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, _ error) { w.WriteHeader(502) }
			px.ModifyResponse = func(r *http.Response) error {
				mu.Lock()
				defer mu.Unlock()
				i := count
				count++
				if i != target {
					return nil
				}
				b, _ := io.ReadAll(r.Body)
				r.Body.Close()
				code, ct, nb := r.StatusCode, r.Header.Get("Content-Type"), b
				if how == "short page" {
					if x, ok := short(b); ok {
						nb = x
						did = r.Request.URL.Path
					}
				} else if r.StatusCode < 300 {
					code, ct, nb = spoiled[how](b)
					did = r.Request.URL.Path
				}
				r.StatusCode, r.Body, r.ContentLength = code, io.NopCloser(bytes.NewReader(nb)), int64(len(nb))
				r.Header.Set("Content-Type", ct)
				r.Header.Set("Content-Length", fmt.Sprint(len(nb)))
				r.Header.Del("Content-Encoding")
				return nil
			}
			dir := px.Director
			px.Director = func(q *http.Request) {
				dir(q)
				q.Host = at.Host
				q.Header["X-Forwarded-For"] = nil
				for _, h := range []string{"Origin", "Referer"} {
					if q.Header.Get(h) != "" {
						q.Header.Set(h, at.Scheme+"://"+at.Host)
					}
				}
				q.Header.Set("Accept-Encoding", "identity")
			}
			// Every program also gets moved below a path of its own, as it is behind many a shared web address.
			// Whatever forgets to ask there is noticed.
			const below = "/my/apps/x"
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasPrefix(r.URL.Path, below) {
					t.Errorf("%s forgot the path in front of it", r.URL.Path)
				}
				http.StripPrefix(below, px).ServeHTTP(w, r)
			}))
			defer srv.Close()
			c := c
			c.URL = srv.URL + below + at.Path
			read := func() (*model.Snapshot, error) {
				a, err := New(c)
				if err != nil {
					t.Fatal(err)
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				return a.Fetch(ctx, nil)
			}
			clean, err := read()
			if err != nil {
				t.Fatal(err)
			}
			want, calls := facts(clean), count
			if len(want) == 0 {
				t.Fatal("nothing in it to lose")
			}
			ways := []string{"short page"}
			for w := range spoiled {
				ways = append(ways, w)
			}
			slices.Sort(ways)
			refused, whole := 0, 0
			for _, w := range ways {
				for i := 0; i < min(calls, 25); i++ {
					mu.Lock()
					count, target, how, did = 0, i, w, ""
					mu.Unlock()
					s, err := read()
					if did == "" {
						continue
					}
					if err != nil {
						refused++
						continue
					}
					got := facts(s)
					var lost []string
					for f := range want {
						id := strings.SplitN(f, " file ", 2)[0]
						if !got[f] && !got["unknown files "+strings.TrimPrefix(id, "job ")] && !strings.HasPrefix(f, "unknown") {
							lost = append(lost, f)
						}
					}
					if len(lost) > 0 {
						slices.Sort(lost)
						t.Errorf("%s on %s (answer %d) quietly lost %d facts, such as %s", w, did, i, len(lost), lost[0])
					} else {
						whole++
					}
				}
			}
			t.Logf("%d facts over %d answers: %d spoiled readings refused, %d still complete", len(want), calls, refused, whole)
		})
	}
}

// TestFaultsEverywhere needs no real programs: whatever the kind, a server that only gives bad answers is an error
// and never an empty program.
func TestFaultsEverywhere(t *testing.T) {
	for _, k := range Kinds {
		if k.New == nil || slices.Contains(k.Fields, "file") {
			continue
		}
		for w, f := range spoiled {
			srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
				code, ct, b := f([]byte(`{"records":[{"id":1},{"id":2}]}`))
				rw.Header().Set("Content-Type", ct)
				rw.WriteHeader(code)
				rw.Write(b)
			}))
			a, err := New(Conn{ID: "x", Kind: k.ID, URL: srv.URL, User: "u", Secret: map[string]string{"password": "p", "apiKey": "k"}, Options: map[string]string{"region": "US", "services": "8"}})
			if err != nil {
				t.Fatal(k.ID, err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			if s, err := a.Fetch(ctx, nil); err == nil && k.ID != "tmdb" {
				t.Errorf("%s took %q for a real answer: %d things", k.ID, w, s.Count())
			}
			if _, err := a.Probe(ctx); err == nil {
				t.Errorf("%s: testing the connection passed on %q", k.ID, w)
			}
			cancel()
			srv.Close()
		}
	}
	// 429 says when to come back; it is obeyed, and then given up on
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		n++
		rw.Header().Set("Retry-After", "1")
		rw.WriteHeader(429)
	}))
	defer srv.Close()
	a, _ := New(Conn{ID: "x", Kind: "radarr", URL: srv.URL, Secret: map[string]string{"apiKey": "k"}})
	if _, err := a.Fetch(context.Background(), nil); err == nil || n < 2 {
		t.Fatal(err, n)
	}
}

func TestFreeleechFlags(t *testing.T) {
	for in, want := range map[string]string{"": "unknown", "0": "unknown", "G_Internal": "unknown", "G_Freeleech": "yes", "Freeleech, Internal": "yes", "G_Halfleech": "no", "G_Freeleech75": "no", "Scene, Freeleech25": "no"} {
		got := "unknown"
		if f := freeleech(in); f != nil {
			got = map[bool]string{true: "yes", false: "no"}[*f]
		}
		if got != want {
			t.Errorf("%q: %s, want %s", in, got, want)
		}
	}
}
