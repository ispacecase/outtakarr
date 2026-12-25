package find

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"testing"
)

func TestKnock(t *testing.T) {
	m := http.NewServeMux()
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/films/login?returnUrl=%2F", 302)
	})
	m.HandleFunc("/films/login", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("<html><title>Login - Radarr</title>"))
	})
	a := httptest.NewServer(m)
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<title>My site</title>")) }))
	defer a.Close()
	defer b.Close()
	port := func(s string) int { u, _ := url.Parse(s); n, _ := strconv.Atoi(u.Port()); return n }
	fs := Knock(context.Background(), []int{port(a.URL), port(b.URL), port(a.URL)})
	if len(fs) != 1 || fs[0].Kind != "radarr" || fs[0].URL != a.URL+"/films" {
		t.Fatalf("%+v", fs)
	}
}

// TestLabKnock looks at the lab's own programs, and at nothing else on this machine.
func TestLabKnock(t *testing.T) {
	if os.Getenv("LAB") == "" {
		t.Skip("needs the lab")
	}
	for _, f := range Knock(context.Background(), []int{19078, 19080, 19090, 19096, 19401, 19501, 19502, 19503}) {
		t.Log(f.Kind, f.URL)
	}
}
