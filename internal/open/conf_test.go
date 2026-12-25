package open

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var ports = map[string]string{"7878": "Radarr", "8989": "Sonarr"}

// Every shape a web server's settings came in, and where ours has to land in it.
func TestSpots(t *testing.T) {
	for _, c := range []struct{ name, kind, text, path, like, names, after string }{
		{"a file for each program", "nginx", "location /me/radarr {\n  auth_basic \"in\";\n  auth_basic_user_file /home/me/.pw;\n  proxy_pass http://127.0.0.1:7878;\n}\n", "/me/outtakarr/", "Radarr", "", ""},
		{"inside one server", "nginx", "# { a comment\nhttp {\n  server {\n    listen 443 ssl;\n    server_name box.example.org *.x.org;\n    location ^~ /sonarr/ {\n      proxy_pass http://localhost:8989/sonarr/; # }\n      if ($a ~ \"}\") { return 403; }\n    }\n    location / { root /srv/${host}/x; }\n  }\n}\n", "/outtakarr/", "Sonarr", "box.example.org", "    }\n"},
		{"nothing to copy", "nginx", "server { listen 80; server_name a.org; return 301 https://a.org; }\nserver {\n    listen 443 ssl;\n    server_name a.org;\n    root /srv;\n}\n", "/outtakarr/", "", "a.org", "    root /srv;\n"},
		{"Caddy with a name", "caddy", "{\n\temail a@b.org\n}\nbox.example.org {\n\thandle_path /radarr/* {\n\t\treverse_proxy localhost:7878 {\n\t\t\theader_up Host {host}\n\t\t}\n\t}\n\tfile_server\n}\n", "/outtakarr/", "Radarr", "box.example.org", "\t}\n"},
		{"Caddy in one line", "caddy", "box.example.org {\n\treverse_proxy /radarr/* 127.0.0.1:7878\n}\n", "/outtakarr/", "Radarr", "box.example.org", "127.0.0.1:7878\n"},
		{"Apache", "apache", "<VirtualHost *:443>\n    ServerName box.example.org\n    SSLEngine on\n    ProxyPass /radarr http://127.0.0.1:7878/radarr\n</VirtualHost>\n", "/outtakarr/", "Radarr", "box.example.org", "SSLEngine on\n"},
	} {
		ss := Spots(c.kind, "/x/radarr.conf", c.text, ports)
		if len(ss) != 1 {
			t.Fatalf("%s: %d places", c.name, len(ss))
		}
		s := ss[0]
		if s.Path != c.path || s.Like != c.like || strings.Join(s.Names, " ") != c.names || s.Fresh != (c.after == "") {
			t.Errorf("%s: %+v", c.name, s)
		}
		a := s.Put(c.text, "8787")
		if s.Fresh {
			if !strings.Contains(a, "auth_basic_user_file /home/me/.pw;") {
				t.Errorf("%s: the login in front was lost\n%s", c.name, a)
			}
			continue
		}
		if i := strings.Index(a, begins); !strings.HasSuffix(strings.TrimRight(a[:i], " \t"), c.after) {
			t.Errorf("%s: in the wrong place\n%s", c.name, a)
		}
		if parse(c.kind, a) == nil {
			t.Errorf("%s: broken\n%s", c.name, a)
		}
		if back, ours := cut(a); !ours || back != c.text {
			t.Errorf("%s: taking it out leaves something else\n%s", c.name, back)
		}
		again := Spots(c.kind, "/x/radarr.conf", a, ports)[0].Put(a, "8790")
		if strings.Count(again, begins) != 1 || strings.Contains(again, "8787") {
			t.Errorf("%s: a second time adds up\n%s", c.name, again)
		}
	}
	for _, broken := range []string{"server {\n location /radarr { proxy_pass http://127.0.0.1:7878;\n", "}\nlocation /radarr { proxy_pass http://127.0.0.1:7878; }", "location ~ ^/(radarr|x) { proxy_pass http://127.0.0.1:7878; }"} {
		if s := Spots("nginx", "f", broken, ports); len(s) > 0 {
			t.Errorf("found a place in %q", broken)
		}
	}
}

// A login in front of the other program has to be in front of ours, or be named when it cannot be.
func TestGates(t *testing.T) {
	for _, c := range []struct{ kind, text, want, wary string }{
		{"nginx", "location /radarr {\n auth_request /sso;\n include /etc/authelia.conf;\n proxy_pass http://127.0.0.1:7878;\n}\n", "auth_request /sso;", "include /etc/authelia.conf;"},
		{"caddy", "a.example.org {\n handle /radarr/* {\n  basic_auth {\n   me $2a$14$x\n  }\n  reverse_proxy localhost:7878\n }\n}\n", "me $2a$14$x", ""},
		{"caddy", "a.example.org {\n basic_auth /radarr/* {\n  me $2a$14$x\n }\n reverse_proxy /radarr/* localhost:7878\n}\n", "", "basic_auth /radarr/* {"},
		{"apache", "<VirtualHost *:443>\nServerName a.example.org\nProxyPass /radarr http://127.0.0.1:7878/radarr\n<Location /radarr>\nAuthType Basic\nAuthUserFile /x\nRequire valid-user\n</Location>\n<Location />\nRequire ip 10.0.0.0/8\n</Location>\n</VirtualHost>\n", "Require valid-user\n</Location>", "<Location /radarr>|<Location />"},
		{"apache", "<Location ~ ^/rad>\nRequire valid-user\n</Location>\n<IfModule mod_auth_basic.c>\n<Location /radarr>\nRequire user me\n</Location>\n</IfModule>\nProxyPass /radarr http://127.0.0.1:7878/radarr\n", "Require user me\n</Location>", "<Location ~ ^/rad>"},
		{"caddy", "a.example.org {\n handle /radarr/* {\n  route {\n   basic_auth {\n    me $2a$14$x\n   }\n   basic_auth /radarr/x* {\n    you $2a$14$x\n   }\n   reverse_proxy localhost:7878\n  }\n }\n handle /other/* {\n  forward_auth x:1\n }\n route @out {\n  forward_auth y:1\n }\n}\n", "me $2a$14$x", "basic_auth /radarr/x* {|forward_auth y:1"},
		{"apache", "<Location />\nRequire valid-user\n</Location>\n<Location /radarr>\nRequire ip 1.2.3.4\n</Location>\nProxyPass /radarr http://127.0.0.1:7878/radarr\n", "Require ip 1.2.3.4\n</Location>", "<Location />|<Location /radarr>"},
		{"apache", "<Location /me>\nRequire valid-user\n</Location>\n<Location /me/radarr>\nRequire ip 1.2.3.4\n</Location>\nProxyPass /me/radarr http://127.0.0.1:7878/radarr\n", "Require ip 1.2.3.4\n</Location>", "<Location /me>|<Location /me/radarr>"},
		{"apache", "<Location /radarr>\nAuthType Basic\nRequire valid-user\n</Location>\n<Location /radarr/>\nLimitRequestBody 9\n</Location>\nProxyPass /radarr http://127.0.0.1:7878/radarr\n", "Require valid-user\n</Location>\n<Location \"/outtakarr/\">\nLimitRequestBody 9\n</Location>", "<Location /radarr>|<Location /radarr/>"},
		{"apache", "<Location /radarr>\nRequire ip 1.2.3.4\n</Location>\n<Location />\nRequire valid-user\n</Location>\nProxyPass /radarr http://127.0.0.1:7878/radarr\n", "Require ip 1.2.3.4\n</Location>", "<Location /radarr>|<Location />"},
		{"apache", "ProxyPass /radarr http://127.0.0.1:7878/radarr\n<Location />\nRequire valid-user\n</Location>\n<IfModule x>\n<Location /radarr>\nRequire ip 1.2.3.4\n</Location>\n</IfModule>\n", "Require ip 1.2.3.4\n</Location>", "<Location />|<Location /radarr>"},
	} {
		s := Spots(c.kind, "/x/a.conf", c.text, ports)[0]
		if p := strings.ReplaceAll(s.Piece("1"), "    ", ""); !strings.Contains(p, c.want) || strings.Contains(p, "10.0.0.0") {
			t.Errorf("%s: not in front\n%s", c.kind, p)
		}
		if w := strings.Join(s.Wary, "|"); w != c.wary {
			t.Errorf("%s: said %q", c.kind, w)
		}
		if a := s.Put(c.text, "1"); !s.Fresh && parse(c.kind, a) == nil {
			t.Errorf("broken\n%s", a)
		}
	}
}

func TestChangeAndBack(t *testing.T) {
	d := t.TempDir()
	f := filepath.Join(d, "site.conf")
	text := "server {\n    listen 443 ssl;\n    server_name a.example.org;\n    location /radarr {\n        proxy_pass http://127.0.0.1:7878;\n    }\n}\n"
	os.WriteFile(f, []byte(text), 0o640)
	h := &Here{Home: d}
	c, err := Spots("nginx", f, text, ports)[0].Change("8787")
	if err != nil {
		t.Fatal(err)
	}
	c.Kind = "htaccess" // no web server of this machine is to be asked
	if err := c.Do(h, filepath.Join(d, "kept")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(c.Kept); string(b) != text {
		t.Error("the old one was not kept")
	}
	if b, _ := os.ReadFile(f); !strings.Contains(string(b), "location /outtakarr/ {") {
		t.Error("nothing was added")
	}
	if err := c.Undo(h); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(f); string(b) != text {
		t.Error("the old one is not back")
	}
	own := Spot{Kind: "htaccess", File: filepath.Join(d, "outtakarr", ".htaccess"), Path: "/outtakarr/"}
	c, _ = own.Change("8787")
	if err := c.Do(h, d); err != nil {
		t.Fatal(err)
	}
	if err := Strip(h, "htaccess", own.File); err != nil || there(filepath.Dir(own.File)) {
		t.Error("its folder stayed", err)
	}
	os.WriteFile(f, []byte("changed meanwhile"), 0o640)
	if _, err = Spots("nginx", f, text, ports)[0].Change("8787"); err == nil {
		t.Error("would have put it in the wrong place")
	}
	os.WriteFile(f, []byte(text), 0o640)
	c, _ = Spots("nginx", f, text, ports)[0].Change("8787")
	os.WriteFile(f, []byte("changed after all"), 0o640)
	if c.Do(h, d) == nil {
		t.Error("wrote over somebody else's change")
	}
}

func TestAddress(t *testing.T) {
	for in, want := range map[string]string{"box.example.org/Me/outtakarr": "https://box.example.org/Me/outtakarr/", " https://A.b/ ": "https://a.b/", "http://a.b/x": "", "radarr": "", "https://me:pw@a.b": ""} {
		if got, _ := Address(in); got != want {
			t.Errorf("%q gave %q", in, got)
		}
	}
}
