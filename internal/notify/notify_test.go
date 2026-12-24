package notify

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

var msg = Message{ID: "m1", At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Event: "done", Title: "Cleaned up ✓", Text: "8 GiB came back\n@everyone"}

// Each receiver here refuses whatever the real one's documentation says it would refuse.
func TestEveryKindOfNotice(t *testing.T) {
	var last string
	mux := http.NewServeMux()
	body := func(r *http.Request) map[string]any {
		b, _ := io.ReadAll(r.Body)
		last = string(b)
		var m map[string]any
		json.Unmarshal(b, &m)
		return m
	}
	mux.HandleFunc("POST /api/webhooks/1/tok", func(w http.ResponseWriter, r *http.Request) {
		m := body(r)
		ping, _ := m["allowed_mentions"].(map[string]any)
		if c, _ := m["content"].(string); c == "" || len(c) > 2000 || ping == nil || len(ping["parse"].([]any)) != 0 {
			w.WriteHeader(400)
			return
		}
		if r.URL.Query().Get("wait") != "true" {
			w.WriteHeader(204)
			return
		}
		fmt.Fprint(w, `{"id":"99"}`)
	})
	mux.HandleFunc("POST /botT0K/sendMessage", func(w http.ResponseWriter, r *http.Request) {
		if m := body(r); m["chat_id"] != "42" || m["text"] == "" || m["parse_mode"] != nil {
			w.WriteHeader(400)
			return
		}
		fmt.Fprint(w, `{"ok":true,"result":{}}`)
	})
	mux.HandleFunc("POST /message", func(w http.ResponseWriter, r *http.Request) {
		if m := body(r); r.Header.Get("X-Gotify-Key") != "app" || m["message"] == "" {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"id":7}`)
	})
	mux.HandleFunc("POST /hook", func(w http.ResponseWriter, r *http.Request) {
		body(r)
		if r.Header.Get("X-Reclaimarr-Signature") != Sign("k", r.Header.Get("X-Reclaimarr-Timestamp"), []byte(last)) {
			w.WriteHeader(403)
		}
	})
	mux.HandleFunc("POST /busy", func(w http.ResponseWriter, r *http.Request) { w.Header().Set("Retry-After", "30"); w.WriteHeader(429) })
	mux.HandleFunc("POST /away", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/hook", 307) })
	srv := httptest.NewServer(mux)
	defer srv.Close()
	m := map[string]string{}
	for _, c := range []struct {
		kind     string
		opt, sec map[string]string
		want     string
	}{
		{"discord", m, map[string]string{"url": srv.URL + "/api/webhooks/1/tok"}, ""},
		{"discord", m, map[string]string{"url": srv.URL + "/api/webhooks/1/SECRET"}, "refused it with error 404"},
		{"telegram", map[string]string{"server": srv.URL, "chat": "42"}, map[string]string{"token": "T0K"}, ""},
		{"telegram", map[string]string{"server": srv.URL, "chat": "42"}, map[string]string{"token": "SECRET"}, "refused it with error 404"},
		{"gotify", map[string]string{"server": srv.URL + "/"}, map[string]string{"token": "app"}, ""},
		{"gotify", map[string]string{"server": srv.URL}, map[string]string{"token": "SECRET"}, "refused it with error 401"},
		{"webhook", m, map[string]string{"url": srv.URL + "/hook", "key": "k"}, ""},
		{"webhook", m, map[string]string{"url": srv.URL + "/busy"}, "tried again in 30s"},
		{"webhook", m, map[string]string{"url": srv.URL + "/away"}, "refused it with error 307"},
		{"webhook", m, map[string]string{"url": "http://127.0.0.1:9/SECRET"}, "did not answer"},
		{"webhook", m, m, "address is missing"},
	} {
		err := fmt.Sprint(Send(context.Background(), c.kind, c.opt, c.sec, msg))
		if c.want == "" && err != "<nil>" || c.want != "" && !strings.Contains(err, c.want) || strings.Contains(err, "SECRET") {
			t.Errorf("%s: %s, want %q", c.kind, err, c.want)
		}
	}
}

func TestEmail(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan string, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			r, data, all := bufio.NewReader(c), false, ""
			fmt.Fprint(c, "220 made up\r\n")
			for {
				s, err := r.ReadString('\n')
				if err != nil {
					break
				}
				all += s
				switch {
				case data && s == ".\r\n":
					data = false
					fmt.Fprint(c, "250 ok\r\n")
				case data:
				case strings.HasPrefix(s, "EHLO"):
					fmt.Fprint(c, "250 made up\r\n")
				case strings.HasPrefix(s, "DATA"):
					data = true
					fmt.Fprint(c, "354 go on\r\n")
				default:
					fmt.Fprint(c, "250 ok\r\n")
				}
			}
			got <- all
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	opt := map[string]string{"server": "127.0.0.1", "port": port, "from": "Reclaimarr <a@example.test>", "to": "b@example.test, c@example.test"}
	if err := Send(context.Background(), "email", opt, nil, msg); err != nil {
		t.Fatal(err)
	}
	s := <-got
	for _, x := range []string{"RCPT TO:<b@example.test>", "RCPT TO:<c@example.test>", "Subject: =?utf-8?q?Cleaned_up_", "8 GiB came back\r\n"} {
		if !strings.Contains(s, x) {
			t.Errorf("%q is not in:\n%s", x, s)
		}
	}
	if err := Send(context.Background(), "email", opt, map[string]string{"password": "SECRET"}, msg); err == nil || !strings.Contains(err.Error(), "not sent") {
		t.Error("a password without a private connection:", err)
	}
	if s := <-got; strings.Contains(s, "SECRET") || strings.Contains(s, "AUTH") {
		t.Error("the password went out in the open")
	}
}

// TestLabNotices sends to a real Gotify and a real mail server, given as "address token" and "host port".
func TestLabNotices(t *testing.T) {
	g, m := strings.Fields(os.Getenv("LAB_GOTIFY")), strings.Fields(os.Getenv("LAB_MAIL"))
	if len(g) != 2 || len(m) != 2 {
		t.Skip("lab not requested")
	}
	if err := Send(context.Background(), "gotify", map[string]string{"server": g[0]}, map[string]string{"token": g[1]}, msg); err != nil {
		t.Error(err)
	}
	if err := Send(context.Background(), "email", map[string]string{"server": m[0], "port": m[1], "from": "a@example.test", "to": "b@example.test"}, nil, msg); err != nil {
		t.Error(err)
	}
}
