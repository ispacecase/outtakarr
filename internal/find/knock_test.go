package find

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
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

// A neighbor's program is never looked at, also when it stands in front of one of ours.
func TestOwned(t *testing.T) {
	row := func(at string, uid int) string {
		return "0: " + at + " 00000000:0000 0A 0:0 0:0 0 " + strconv.Itoa(uid) + " 0 1\n"
	}
	list := row("0100007F:1EC6", 1000) + row("00000000:1F90", 1000) + row("0100007F:1F90", 1001) + row("00000000:2383", 0) + row("0100007F:2383", 1000) + row("0A00000A:2384", 1000)
	mine, _, alone := owned(list, 1000)
	slices.Sort(mine)
	if alone || !slices.Equal(mine, []int{7878, 9091}) {
		t.Fatal(mine, alone)
	}
	if mine, all, alone := owned(row("00000000:1EC6", 0)+row("0100007F:2383", 1000), 1000); !alone || len(mine) != 1 || len(all) != 2 {
		t.Fatal(mine, all, alone)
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
