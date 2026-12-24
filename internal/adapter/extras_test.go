package adapter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var bg = context.Background()

func TestImportedTable(t *testing.T) {
	in := "\ufeffTitle;Year;tmdb_id;Username;Watched At;Percent Complete;Season;Episode;Path\n" +
		"Charade;1963;4808;bob;2026-01-02 20:00;97%;;;\n" +
		"Charade;1963;4808;bob;2026-02-02;12;;;\n" +
		"Charade;1963;4808;eve;2026-02-02;12;;;\n" +
		"One Step Beyond;1959;10377;bob;2026-03-01;;1;2;\n" +
		"Home Movie;;;eve;2026-03-01;;;;/data/home/1.mkv\n\n"
	f := imported{Conn{ID: "f", Secret: map[string]string{"file": in}}}
	s, err := f.Fetch(bg, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Items) != 3 || len(s.Users) != 2 || !s.ReadOnly {
		t.Fatalf("%+v", s)
	}
	c := s.Items[0]
	if w := c.Watch["bob"]; !*w.Played || *w.Percent != 97 || w.Last.Month() != 2 {
		t.Errorf("seen once is seen, last time is the latest: %v %v %v", *w.Played, *w.Percent, w.Last)
	}
	if w := c.Watch["eve"]; *w.Played {
		t.Error("12% is not watched")
	}
	if e := s.Items[1]; e.Kind != "show" || e.UnitKey != "S01E02" || e.ShowIDs["tmdb"] != "10377" || !*e.Watch["bob"].Played {
		t.Errorf("%+v", e)
	}
	for in, want := range map[string]string{
		"":                                      "choose a file",
		"a,b\n1,2":                              "no column",
		"title,year\nX,soon":                    "line 2: year is “soon”",
		"title,date\nX,2026-01-01\nY,yesterday": "line 3: date",
		"title,type\nX,banana":                  "line 2: type",
		"title,type\nX,download":                "needs the path",
		"title,type\nX,request":                 "needs a tmdb",
		"title,type,tmdb,status\nX,request,1,maybe": "status “maybe”",
		"[1]":                                  "starts with {",
		`{"itmes":[]}`:                         "unknown field",
		`{"items":[{"kind":"movie"}]}`:         "no id of its own",
		`{"items":[{"id":"1","kind":"film"}]}`: "kind “film”",
		`{"items":[{"id":"1","kind":"movie","watch":{"zed":{"played":true}}}]}`: "“zed”",
	} {
		if _, err := (imported{Conn{Secret: map[string]string{"file": in}}}).Fetch(bg, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %s", in, err, want)
		}
	}
	s, err = (imported{Conn{Secret: map[string]string{"file": "type,name,path,size,ratio\ndownload,Old thing,/data/dl/Old thing,1234,2.5\n"}}}).Fetch(bg, nil)
	if err != nil || len(s.Jobs) != 1 || s.Jobs[0].FilesKnown || s.Jobs[0].Dir != "/data/dl/Old thing" || *s.Jobs[0].Ratio != 2.5 {
		t.Fatalf("%v %+v", err, s)
	}
}

func TestBridge(t *testing.T) {
	jobs, told := `{"id":"a","name":"A","complete":true,"filesKnown":true,"files":[{"path":"/d/a.mkv","size":5}],"size":5}`, ""
	can := `"stop","remove"`
	w := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(401)
			return
		}
		if r.Method == "POST" {
			b := make([]byte, 200)
			n, _ := r.Body.Read(b)
			told += r.URL.Path + string(b[:n])
			jobs = ""
			return
		}
		w.Write([]byte(`{"product":"Shelfd","version":"2","can":[` + can + `],"jobs":[` + jobs + `]}`))
	}))
	defer w.Close()
	a, _ := New(Conn{ID: "b", Kind: "bridge", URL: w.URL, Secret: map[string]string{"apiKey": "k"}})
	p, err := a.Probe(bg)
	if err != nil || p.Product != "Shelfd" || p.Can["remove downloads"] != "yes" {
		t.Fatal(p, err)
	}
	s, _ := a.Fetch(bg, nil)
	if s.ReadOnly || s.Unproven == "" || s.Jobs[0].Conn != "b" {
		t.Fatalf("%+v", s)
	}
	d := a.(Downloads)
	if err := d.RemoveJob(bg, "a", false); err == nil || told != "" {
		t.Fatal("it was asked to remove a download without its files being held first")
	}
	if err := d.RemoveJob(Pinned(bg), "a", false); err != nil || told != `/remove{"files":false,"id":"a"}` {
		t.Fatal(err, told)
	}
	if j, err := d.Job(bg, "a"); j != nil || err != nil {
		t.Fatal(j, err)
	}
	can = ""
	if err := d.StopJob(bg, "a"); err != ErrUnsupported {
		t.Fatal(err)
	}
	if s, _ = a.Fetch(bg, nil); !s.ReadOnly {
		t.Fatal("it says it can do nothing")
	}
	bad, _ := New(Conn{Kind: "bridge", URL: w.URL})
	if _, err := bad.Probe(bg); err == nil {
		t.Fatal("no key")
	}
}

// A stand-in: the real one needs somebody's own key.
func TestStreaming(t *testing.T) {
	w := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api_key") != "short" && r.Header.Get("Authorization") != "Bearer "+strings.Repeat("x", 60) {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/3/watch/providers/movie", "/3/watch/providers/tv":
			if r.URL.Query().Get("watch_region") != "DE" {
				t.Error("country", r.URL)
			}
			w.Write([]byte(`{"results":[{"provider_id":8,"provider_name":"Netflix"},{"provider_id":9,"provider_name":"Amazon"}]}`))
		case "/3/movie/4808/watch/providers":
			w.Write([]byte(`{"id":4808,"results":{"US":{"flatrate":[{"provider_id":9,"provider_name":"Amazon"}]},"DE":{"rent":[{"provider_id":9,"provider_name":"Amazon"}],"flatrate":[{"provider_id":8,"provider_name":"Netflix"}]}}}`))
		default:
			w.WriteHeader(404)
			w.Write([]byte(`{"success":false,"status_code":34}`))
		}
	}))
	defer w.Close()
	for _, k := range []string{"short", strings.Repeat("x", 60)} {
		a, _ := New(Conn{Kind: "tmdb", URL: w.URL, Secret: map[string]string{"apiKey": k}, Options: map[string]string{"country": "de"}})
		if p, err := a.Probe(bg); err != nil || len(p.Choices) != 2 {
			t.Fatal(p, err)
		}
		o, err := a.(Streaming).Offers(bg, "movie", "4808")
		if err != nil || len(o) != 1 || o[0].Name != "Netflix" {
			t.Fatal("only what a subscription includes, and only in the chosen country:", o, err)
		}
		if o, err := a.(Streaming).Offers(bg, "show", "1"); o != nil && len(o) > 0 || err != nil {
			t.Fatal(o, err)
		}
	}
}
