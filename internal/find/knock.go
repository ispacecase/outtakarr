package find

import (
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
// the owner's own machine, and everything on it counts. On a shared one, a neighbor's programs are nobody's business, and
// when that cannot be told, it counts as shared.
func Listening() []int {
	a, err := os.ReadFile("/proc/net/tcp")
	b, err6 := os.ReadFile("/proc/net/tcp6")
	mine, all, alone := owned(string(a)+"\n"+string(b), os.Getuid())
	if err != nil || err6 != nil && !os.IsNotExist(err6) || !alone || shared() {
		return mine
	}
	return append(all, usual...)
}

// owned reads the kernel's list. What counts for a port is who answers on 127.0.0.1: somebody listening on exactly that
// address goes before somebody listening everywhere.
func owned(list string, me int) (mine, all []int, alone bool) {
	alone = true
	exact, wide := map[int]int{}, map[int]int{}
	for _, l := range strings.Split(list, "\n") {
		w := strings.Fields(l)
		if len(w) < 8 || w[3] != "0A" {
			continue
		}
		at, h, _ := strings.Cut(w[1], ":")
		p, err := strconv.ParseInt(h, 16, 32)
		uid, bad := strconv.Atoi(w[7])
		if err != nil || bad != nil {
			return mine, nil, false
		}
		if uid >= 1000 && uid != me && uid != 65534 {
			alone = false
		}
		into := map[string]map[int]int{"0100007F": exact, "0000000000000000FFFF00000100007F": exact, "00000000": wide, strings.Repeat("0", 32): wide}[at]
		if into == nil || p == 22 || p == 25 || p == 53 {
			continue
		}
		if was, two := into[int(p)]; two && was != uid {
			uid = -1 // two people share it, so nobody can say who answers
		}
		into[int(p)] = uid
	}
	for p, uid := range wide {
		if _, covered := exact[p]; !covered {
			exact[p] = uid
		}
	}
	for p, uid := range exact {
		if all = append(all, p); uid == me {
			mine = append(mine, p)
		}
	}
	return
}

// shared says whether other people have a home here.
func shared() bool {
	es, err := os.ReadDir("/home")
	if err != nil {
		return true
	}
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
	if strings.Contains(strings.ToLower(b[:min(len(b), 800)]), "audiobookshelf") {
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
