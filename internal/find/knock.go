package find

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Programs say what they are on their front page, before anybody signs in. That finds the ones in a container, whose
// settings are not in the owner's folder.
var fronts = []struct{ says, kind string }{
	{"radarr", "radarr"}, {"sonarr", "sonarr"}, {"lidarr", "lidarr"}, {"readarr", "readarr"}, {"whisparr", "whisparr"},
	{"qbittorrent", "qbittorrent"}, {"transmission", "transmission"}, {"deluge", "deluge"}, {"rutorrent", "rtorrent"}, {"torrent webui", "utorrent"},
	{"sabnzbd", "sabnzbd"}, {"nzbget", "nzbget"}, {"jellyfin", "jellyfin"}, {"emby", "emby"}, {"plex", "plex"}, {"tautulli", "tautulli"}, {"jellystat", "jellystat"},
	{"jellyseerr", "jellyseerr"}, {"overseerr", "overseerr"}, {"seerr", "seerr"}, {"audiobookshelf", "audiobookshelf"}, {"kavita", "kavita"}, {"komga", "komga"},
}

// Usual ports are tried too, since a container's port does not always show as something listening.
var usual = []int{7878, 8989, 8686, 8787, 6969, 8080, 9091, 8112, 8085, 6789, 8096, 32400, 8181, 3000, 5055, 13378, 5000, 25600, 8083, 80}

var title = regexp.MustCompile(`(?is)<title[^>]*>([^<]{1,200})</title>`)

// Listening gives the ports on which this user's own programs answer. When nobody else on the machine runs any, it is
// the owner's own machine, and everything on it counts. On a shared one, a neighbor's programs are nobody's business.
func Listening() []int {
	me, mine, theirs, others := os.Getuid(), []int{}, []int{}, false
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		r, err := os.Open(f)
		if err != nil {
			continue
		}
		for s := bufio.NewScanner(r); s.Scan(); {
			w := strings.Fields(s.Text())
			if len(w) < 8 || w[3] != "0A" {
				continue
			}
			_, h, _ := strings.Cut(w[1], ":")
			p, err := strconv.ParseInt(h, 16, 32)
			uid, _ := strconv.Atoi(w[7])
			switch {
			case err != nil || p == 22 || p == 25 || p == 53:
			case uid == me:
				mine = append(mine, int(p))
			default:
				theirs = append(theirs, int(p))
				others = others || uid >= 1000 && uid < 60000
			}
		}
		r.Close()
	}
	if others || shared() {
		return mine
	}
	return append(append(mine, theirs...), usual...)
}

// shared says whether other people have a home here.
func shared() bool {
	es, _ := os.ReadDir("/home")
	n := 0
	for _, e := range es {
		if e.IsDir() && e.Name() != "lost+found" && e.Name() != "linuxbrew" {
			n++
		}
	}
	return n > 3
}

// Knock asks each port for its front page. It sends no password and changes nothing.
func Knock(ctx context.Context, ports []int) []Found {
	slices.Sort(ports)
	ports = slices.Compact(ports)
	var mu sync.Mutex
	var wg sync.WaitGroup
	out, room := []Found{}, make(chan struct{}, 24)
	for _, p := range ports[:min(len(ports), 400)] {
		wg.Go(func() {
			room <- struct{}{}
			defer func() { <-room }()
			if f := front(ctx, "http://127.0.0.1:"+strconv.Itoa(p)); f != nil {
				mu.Lock()
				out = append(out, *f)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	slices.SortFunc(out, func(a, b Found) int { return strings.Compare(a.ID, b.ID) })
	return out
}

func front(ctx context.Context, at string) *Found {
	c := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	ask := func(path string) (*http.Response, string) {
		q, err := http.NewRequestWithContext(ctx, "GET", at+path, nil)
		if err != nil {
			return nil, ""
		}
		q.Header.Set("Accept", "text/html,application/json,*/*")
		r, err := c.Do(q)
		if err != nil {
			return nil, ""
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(r.Body, 96<<10))
		return r, string(b)
	}
	r, b := ask("/")
	if r == nil {
		return nil
	}
	said := strings.ToLower(r.Header.Get("Www-Authenticate") + " " + r.Header.Get("Server"))
	if m := title.FindStringSubmatch(b); m != nil {
		said += " " + strings.ToLower(m[1])
	}
	if m := title.FindString(b); m == "" && strings.Contains(strings.ToLower(b[:min(len(b), 800)]), "audiobookshelf") {
		said += " audiobookshelf" // it only names itself in its own files
	}
	if r.Header.Get("X-Plex-Protocol") != "" {
		said += " plex"
	}
	for _, f := range fronts {
		if strings.Contains(said, f.says) {
			u := at + base(r.Request.URL)
			return &Found{Kind: f.kind, URL: u, ID: f.kind + " " + u, Has: []string{}, Needs: []string{}, Secret: map[string]string{}, Seen: true}
		}
	}
	return nil
}

// base is the part of the address that belongs to the program, without the page it sent us to.
func base(u *url.URL) string {
	p := strings.TrimRight(u.Path, "/")
	for _, cut := range []string{"/login", "/transmission", "/web", "/ui", "/setup", "/wizard", "/home", "/index.html", "/general", "/authentication"} {
		if i := strings.Index(p, cut); i >= 0 {
			p = p[:i]
		}
	}
	return p
}

// All is what the settings files say, and after that whatever else answers.
func All(ctx context.Context, home string) []Found {
	out := Look(home)
	port := func(f Found) string { u, _ := url.Parse(f.URL); return f.Kind + u.Port() }
	for _, f := range Knock(ctx, Listening()) {
		if !slices.ContainsFunc(out, func(x Found) bool { return port(x) == port(f) }) {
			out = append(out, f)
		}
	}
	return out
}
