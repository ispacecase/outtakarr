package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/ispacecase/outtakarr/internal/adapter"
)

// plexTV stands in for plex.tv: nobody is signed in until in is true.
type plexTV struct {
	in   bool
	list []map[string]any
}

func (p *plexTV) start(t *testing.T) {
	w := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		say := func(v any) { json.NewEncoder(w).Encode(v) }
		if q.Header.Get("X-Plex-Client-Identifier") == "" {
			t.Error("Plex wants to know which program this is")
		}
		signed := q.Header.Get("X-Plex-Token") == "account-secret"
		switch {
		case q.Method == "POST" && q.URL.Path == "/pins" && q.URL.Query().Get("strong") == "true":
			w.WriteHeader(201)
			say(map[string]any{"id": 7, "code": "slip", "authToken": nil})
		case q.URL.Path == "/pins/7" && !p.in:
			say(map[string]any{"id": 7, "code": "slip", "authToken": nil})
		case q.URL.Path == "/pins/7":
			say(map[string]any{"id": 7, "code": "slip", "authToken": "account-secret"})
		case q.URL.Path == "/resources" && signed:
			say(p.list)
		default:
			w.WriteHeader(404)
		}
	}))
	old := adapter.PlexTV
	adapter.PlexTV = w.URL
	t.Cleanup(func() { adapter.PlexTV = old; w.Close() })
}

func TestPlexSignIn(t *testing.T) {
	r := open(t)
	var asked, trusted []string
	server := func(id string) *httptest.Server {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
			asked = append(asked, id)
			if k := q.Header.Get("X-Plex-Token"); k != "" {
				trusted = append(trusted, id+" "+k)
			}
			fmt.Fprintf(w, `{"MediaContainer":{"size":0,"machineIdentifier":%q,"version":"1.0","friendlyName":"Den"}}`, id)
		}))
		t.Cleanup(s.Close)
		return s
	}
	den, other, liar := server("den"), server("other"), server("somebody-else")
	way := func(s *httptest.Server) map[string]any { return map[string]any{"uri": s.URL, "local": true} }
	tv := &plexTV{list: []map[string]any{
		{"name": "Phone", "provides": "client,player", "clientIdentifier": "phone", "accessToken": "x"},
		{"name": "Den", "provides": "server", "clientIdentifier": "den", "owned": true, "accessToken": "den-secret", "connections": []any{way(liar), map[string]any{"uri": "http://192.0.2.1:32400", "local": false}, way(den)}},
		{"name": "Other", "provides": "server", "clientIdentifier": "other", "owned": true, "accessToken": "other-secret", "connections": []any{way(other)}},
	}}
	tv.start(t)
	if w := r.do("admin", "POST", "plex/servers", nil); w.Code < 400 {
		t.Fatal("servers were listed before anybody signed in")
	}
	w := r.do("admin", "POST", "plex/start", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "code=slip") {
		t.Fatal(w.Code, w.Body)
	}
	if w = r.do("admin", "POST", "plex/servers", nil); !strings.Contains(w.Body.String(), "waiting") {
		t.Fatal(w.Body)
	}
	tv.in = true
	if w = r.do("admin", "POST", "plex/servers", nil); strings.Contains(w.Body.String(), "secret") || !strings.Contains(w.Body.String(), "Den") || strings.Contains(w.Body.String(), "Phone") {
		t.Fatal(w.Body)
	}
	if len(asked) > 0 {
		t.Fatal("a server was contacted before it was chosen", asked)
	}
	if w = r.do("viewer", "POST", "plex/take", map[string]any{"Machine": "den"}); w.Code != 403 {
		t.Fatal(w.Code)
	}
	// an existing connection is not quietly pointed at another server, and what was typed for its address stays with it
	if w = r.do("admin", "POST", "plex/take", map[string]any{"Machine": "den", "ID": "plex-demo"}); w.Code < 400 || !strings.Contains(w.Body.String(), "another server") {
		t.Fatal(w.Code, w.Body)
	}
	w = r.do("admin", "POST", "plex/take", map[string]any{"Machine": "den"})
	if w.Code != 200 || strings.Contains(w.Body.String(), "den-secret") {
		t.Fatal(w.Code, w.Body)
	}
	for _, x := range trusted {
		if x != "den den-secret" {
			t.Fatal("a token went where it should not:", x)
		}
	}
	if strings.Contains(strings.Join(asked, " "), "other") {
		t.Fatal("the server that was not chosen was contacted")
	}
	if w = r.do("admin", "POST", "plex/take", map[string]any{"Machine": "den"}); w.Code < 400 {
		t.Fatal("one sign-in worked twice")
	}
}

// The real test server, which has to be running (lab/lab.py) and signed in (lab/claim.py). plex.tv itself is a stand-in here, so
// that nothing else on the account is ever listed. Only the first step, asking for a slip, goes to the real plex.tv.
func TestLabPlexSignIn(t *testing.T) {
	if os.Getenv("LAB") == "" {
		t.Skip("needs the lab")
	}
	r := open(t)
	w := r.do("admin", "POST", "plex/start", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "https://app.plex.tv/auth#?") {
		t.Fatal(w.Code, w.Body)
	}
	if w = r.do("admin", "POST", "plex/servers", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "waiting") {
		t.Fatal("the real plex.tv: ", w.Code, w.Body)
	}
	b, _ := exec.Command("docker", "exec", "outtakarr-test-plex", "cat", "/config/Library/Application Support/Plex Media Server/Preferences.xml").Output()
	pref := func(k string) string {
		if m := regexp.MustCompile(k + `="([^"]*)"`).FindSubmatch(b); m != nil {
			return string(m[1])
		}
		t.Fatal("the test server is not signed in")
		return ""
	}
	tv := &plexTV{in: true, list: []map[string]any{{"name": "Outtakarr test", "provides": "server", "clientIdentifier": pref("ProcessedMachineIdentifier"), "owned": true, "accessToken": pref("PlexOnlineToken"), "connections": []any{map[string]any{"uri": "http://127.0.0.1:19401", "local": true}}}}}
	tv.start(t)
	r.do("admin", "POST", "plex/start", nil)
	r.do("admin", "POST", "plex/servers", nil)
	if w = r.do("admin", "POST", "plex/take", map[string]any{"Machine": pref("ProcessedMachineIdentifier")}); w.Code != 200 || !strings.Contains(w.Body.String(), "19401") {
		t.Fatal(w.Code)
	}
	t.Log("connected to the test server")
}
