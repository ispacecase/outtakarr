// Package find looks through the owner's own home folder for the settings of programs Outtakarr can work with, so
// setting up is saying yes instead of copying addresses and keys. It only reads, only files this user can read
// anyway, and only when asked.
package find

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Found struct {
	ID     string            `json:"id"`
	Kind   string            `json:"kind"`
	Name   string            `json:"name"`
	URL    string            `json:"url"`
	User   string            `json:"user,omitempty"`
	Folder string            `json:"folder,omitempty"`
	From   string            `json:"from"` // the file it was read from, starting at ~
	Has    []string          `json:"has"`  // which secrets were found
	Needs  []string          `json:"needs"`
	Seen   bool              `json:"seen,omitempty"` // it answered, but its settings are out of reach
	Hint   string            `json:"hint,omitempty"` // where the missing part is found
	Secret map[string]string `json:"-"`
}

// a reader turns one settings file into an address and keys. It returns nil when the file is not what it seemed.
type reader struct {
	file string // the name of the settings file
	dir  string // what one of the folders above it is called, in small letters; "" is any
	kind string
	read func(b []byte) *Found
}

var arrs = map[string][2]string{"radarr": {"Radarr", "7878"}, "sonarr": {"Sonarr", "8989"}, "lidarr": {"Lidarr", "8686"}, "readarr": {"Readarr", "8787"}, "whisparr": {"Whisparr", "6969"}}

func readers() (rs []reader) {
	for k, v := range arrs {
		rs = append(rs, reader{"config.xml", k, k, arr(v[1])})
	}
	return append(rs,
		reader{"sabnzbd.ini", "", "sabnzbd", func(b []byte) *Found {
			m := ini(b)
			if m["api_key"] == "" {
				return nil
			}
			base, said := m["url_base"]
			if !said { // older versions never wrote it down
				base = "/sabnzbd"
			}
			return &Found{URL: at(m["port"], "8080", base), Secret: map[string]string{"apiKey": m["api_key"]}}
		}},
		reader{"nzbget.conf", "", "nzbget", func(b []byte) *Found {
			m := ini(b)
			if m["controlport"] == "" {
				return nil
			}
			return &Found{URL: at(m["controlport"], "6789", ""), User: m["controlusername"], Secret: map[string]string{"password": m["controlpassword"]}}
		}},
		reader{"settings.json", "transmission", "transmission", daemon}, reader{"settings.json", "transmission-daemon", "transmission", daemon},
		reader{"qBittorrent.conf", "", "qbittorrent", func(b []byte) *Found {
			m := ini(b)
			return &Found{URL: at(m[`webui\port`], "8080", ""), User: or(m[`webui\username`], "admin"), Secret: map[string]string{}}
		}},
		reader{"web.conf", "deluge", "deluge", func(b []byte) *Found {
			var x struct {
				Port int
				Base string
			}
			if i := bytes.LastIndex(b, []byte("\n{")); i >= 0 { // two JSON documents, one after the other
				b = b[i+1:]
			} else if i := bytes.Index(b, []byte("}{")); i >= 0 {
				b = b[i+1:]
			}
			if json.Unmarshal(b, &x) != nil || x.Port == 0 {
				return nil
			}
			return &Found{URL: at(json.Number(num(x.Port)).String(), "8112", x.Base), Secret: map[string]string{}}
		}},
		reader{".rtorrent.rc", "", "rtorrent", rtorrent}, reader{"rtorrent.rc", "", "rtorrent", rtorrent},
		reader{"Preferences.xml", "plex media server", "plex", func(b []byte) *Found {
			var x struct {
				Token string `xml:"PlexOnlineToken,attr"`
				Port  string `xml:"ManualPortMappingPort,attr"`
			}
			if xml.Unmarshal(b, &x) != nil {
				return nil
			}
			return &Found{URL: "http://127.0.0.1:32400", Secret: map[string]string{"token": x.Token}}
		}},
		reader{"config.ini", "tautulli", "tautulli", func(b []byte) *Found {
			m := ini(b)
			if m["api_key"] == "" {
				return nil
			}
			return &Found{URL: at(m["http_port"], "8181", m["http_root"]), Secret: map[string]string{"apiKey": m["api_key"]}}
		}},
		reader{"settings.json", "seerr", "seerr", seerr}, reader{"settings.json", "overseerr", "overseerr", seerr}, reader{"settings.json", "jellyseerr", "jellyseerr", seerr},
	)
}

func num(n int) string { b, _ := json.Marshal(n); return string(b) }

func or(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

func at(port, usual, base string) string {
	base = strings.Trim(base, "/ ")
	if base != "" {
		base = "/" + base
	}
	return "http://127.0.0.1:" + or(port, usual) + base
}

func arr(port string) func([]byte) *Found {
	return func(b []byte) *Found {
		var x struct{ Port, UrlBase, ApiKey string }
		if xml.Unmarshal(b, &x) != nil || x.ApiKey == "" {
			return nil
		}
		return &Found{URL: at(x.Port, port, x.UrlBase), Secret: map[string]string{"apiKey": x.ApiKey}}
	}
}

func daemon(b []byte) *Found {
	var x struct {
		On   *bool  `json:"rpc-enabled"`
		Port int    `json:"rpc-port"`
		Path string `json:"rpc-url"`
		User string `json:"rpc-username"`
		Auth bool   `json:"rpc-authentication-required"`
	}
	if json.Unmarshal(b, &x) != nil || x.Port == 0 || x.On != nil && !*x.On {
		return nil
	}
	f := &Found{URL: at(num(x.Port), "9091", x.Path+"rpc"), Secret: map[string]string{}}
	if x.Auth {
		f.User = x.User
	}
	return f
}

func seerr(b []byte) *Found {
	var x struct{ Main struct{ ApiKey string } }
	if json.Unmarshal(b, &x) != nil || x.Main.ApiKey == "" {
		return nil
	}
	return &Found{URL: "http://127.0.0.1:5055", Secret: map[string]string{"apiKey": x.Main.ApiKey}}
}

var scgi = regexp.MustCompile(`(?m)^\s*(?:network\.scgi\.open_(port|local)(?:\s*=\s*|\.set\s*=\s*)|scgi_(port|local)\s*=\s*)"?([^"\s,)]+)`)

func rtorrent(b []byte) *Found {
	m := scgi.FindSubmatch(b)
	if m == nil {
		return nil
	}
	to := string(m[3])
	if string(m[1])+string(m[2]) == "local" {
		h, _ := os.UserHomeDir()
		if to = strings.Replace(to, "~", h, 1); !filepath.IsAbs(to) {
			return nil // built from other settings, so only rTorrent itself knows it
		}
		return &Found{URL: "unix:" + to, Secret: map[string]string{}}
	}
	return &Found{URL: "scgi://" + to, Secret: map[string]string{}}
}

// ini reads the first value of each name, in small letters.
func ini(b []byte) map[string]string {
	m := map[string]string{}
	s := bufio.NewScanner(bytes.NewReader(b))
	s.Buffer(nil, 1<<20)
	for s.Scan() {
		k, v, ok := strings.Cut(s.Text(), "=")
		if k = strings.ToLower(strings.TrimSpace(k)); ok && !strings.HasPrefix(k, "#") {
			if _, had := m[k]; !had { // the first one counts: later sections repeat names like port
				m[k] = strings.Trim(strings.TrimSpace(v), `"`)
			}
		}
	}
	return m
}

var skip = map[string]bool{"node_modules": true, ".git": true, ".cache": true, "cache": true, "Cache": true, "MediaCover": true, "Metadata": true, "Media": true, "logs": true, "Backups": true, "downloads": true, "torrents": true, "media": true, ".outtakarr-recycle": true, ".reclaimarr-recycle": true}

// Look walks the home folder, not very deep, and never follows links.
func Look(home string) []Found {
	byFile, seen, out := map[string][]reader{}, map[string]bool{}, []Found{}
	for _, r := range readers() {
		byFile[r.file] = append(byFile[r.file], r)
	}
	folders := 0
	var walk func(dir string, deep int)
	walk = func(dir string, deep int) {
		if folders++; folders > 20000 {
			return
		}
		es, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range es {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if deep < 7 && !skip[e.Name()] {
					walk(p, deep+1)
				}
				continue
			}
			if e.Name() == "metadata.db" && e.Type().IsRegular() && calibre(p) && len(out) < 200 { // a Calibre library is a folder, not a program
				rel, _ := filepath.Rel(home, dir)
				out = append(out, Found{ID: "calibre " + dir, Kind: "calibre", Folder: dir, From: "~/" + rel, Has: []string{}, Needs: []string{}, Secret: map[string]string{}})
				continue
			}
			for _, r := range byFile[e.Name()] {
				if !e.Type().IsRegular() || !inside(home, p, r.dir) {
					continue
				}
				i, err := e.Info()
				if err != nil || i.Size() > 1<<20 {
					continue
				}
				b, err := os.ReadFile(p)
				if err != nil {
					continue
				}
				f := r.read(b)
				if f == nil || seen[r.kind+f.URL] {
					continue
				}
				seen[r.kind+f.URL] = true
				rel, _ := filepath.Rel(home, p)
				f.Kind, f.From, f.ID, f.Has = r.kind, "~/"+rel, r.kind+" "+f.URL, []string{}
				for k, v := range f.Secret {
					if v == "" {
						delete(f.Secret, k)
					} else {
						f.Has = append(f.Has, k)
					}
				}
				out = append(out, *f)
			}
		}
	}
	walk(home, 0)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// calibre knows its database by what stands beside it: a folder for each author, with a book in it that has a metadata.opf.
func calibre(p string) bool {
	m, _ := filepath.Glob(filepath.Join(filepath.Dir(p), "*", "*", "metadata.opf"))
	return len(m) > 0
}

func inside(home, p, want string) bool {
	if want == "" {
		return true
	}
	rel, _ := filepath.Rel(home, filepath.Dir(p))
	for _, d := range strings.Split(strings.ToLower(rel), "/") {
		if d = strings.TrimPrefix(d, "."); d == want || strings.HasPrefix(d, want) && strings.Trim(d[len(want):], "-_ 0123456789kv") == "" {
			return true
		}
	}
	return false
}
