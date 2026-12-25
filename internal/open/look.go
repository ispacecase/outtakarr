package open

import (
	"bufio"
	"encoding/hex"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Here is what this machine can do.
type Here struct {
	Home   string
	Root   string // "" is the real machine; tests look in a folder
	Ports  map[string]string
	Spots  []Spot   // where ours could go in a web server's settings, the likeliest first
	Closed []Spot   // the same, in files only somebody else may change
	Pages  []string // folders that are put on the web, where an .htaccess could work
	Front  string   // what answers for web pages here: nginx, apache, caddy, another name, or nothing
	Names  []string // names this machine may be known by
	Public []netip.Addr
	House  []netip.Addr
	Tail   netip.Addr // its place in a private network such as Tailscale
	Me     string
	SSH    struct {
		Host, Port string
		On         bool
		Near       bool // the other end is in the same house
	}
}

var skip = map[string]bool{"node_modules": true, ".git": true, ".cache": true, "cache": true, "Cache": true, "logs": true, "Backups": true, "downloads": true, "torrents": true, "media": true, "Media": true, "MediaCover": true, "Metadata": true, "site-packages": true}

// Where is the quick part: which addresses this machine has and how somebody signed in to it.
func Where() *Here {
	h := &Here{}
	h.addresses()
	h.names()
	return h
}

// Look never changes anything and never leaves the machine, apart from asking what name its own addresses have.
func Look(home, root string, ports map[string]string) *Here {
	h := Where()
	h.Home, h.Root, h.Ports = home, root, ports
	h.Front = front(append([]string{"127.0.0.1"}, texts(h.Public)...))
	type file struct{ kind, path string }
	var fs []file
	seen := map[string]bool{}
	add := func(kind, p string) {
		if q, err := filepath.EvalSymlinks(p); err == nil && !seen[q] {
			seen[q] = true
			fs = append(fs, file{kind, q})
		}
	}
	n := 0
	var walk func(dir string, deep int)
	walk = func(dir string, deep int) {
		if n++; n > 8000 {
			return
		}
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() {
				if deep < 5 && !skip[e.Name()] {
					walk(p, deep+1)
				}
				continue
			}
			if k := kindOf(p); k != "" && e.Type().IsRegular() {
				add(k, p)
			}
		}
	}
	walk(home, 0)
	for _, g := range []string{"/etc/nginx/nginx.conf", "/etc/nginx/sites-enabled/*", "/etc/nginx/conf.d/*.conf", "/etc/nginx/*/*.conf", "/usr/local/etc/nginx/nginx.conf", "/usr/local/nginx/conf/nginx.conf", "/etc/caddy/Caddyfile", "/etc/caddy/*.d/*", "/etc/apache2/sites-enabled/*", "/etc/apache2/conf-enabled/*", "/etc/httpd/conf/httpd.conf", "/etc/httpd/conf.d/*.conf", "/etc/apache2/vhosts.d/*.conf"} {
		m, _ := filepath.Glob(root + g)
		for _, p := range m {
			k := "nginx"
			if strings.Contains(g, "caddy") {
				k = "caddy"
			} else if strings.Contains(g, "apache") || strings.Contains(g, "httpd") {
				k = "apache"
			}
			add(k, p)
		}
	}
	for _, f := range fs {
		i, err := os.Stat(f.path)
		if err != nil || !i.Mode().IsRegular() || i.Size() > 1<<20 {
			continue
		}
		b, err := os.ReadFile(f.path)
		if err != nil {
			continue
		}
		for _, s := range Spots(f.kind, f.path, string(b), ports) {
			can := unix.Access(f.path, unix.W_OK) == nil && unix.Access(filepath.Dir(f.path), unix.W_OK) == nil
			if s.Fresh {
				s.File, can = freshFile(f.path), unix.Access(filepath.Dir(f.path), unix.W_OK) == nil
			}
			switch {
			case !can:
				h.Closed = append(h.Closed, s)
			case s.Like != "" || h.runs(s.Kind) != nil: // an old settings file nobody reads is no way in
				h.Spots = append(h.Spots, s)
			}
		}
	}
	rank := func(a, b Spot) int { return score(b) - score(a) }
	slices.SortStableFunc(h.Spots, rank)
	slices.SortStableFunc(h.Closed, rank)
	h.pages()
	return h
}

func score(s Spot) (n int) {
	if s.Like != "" {
		n += 4
	}
	if s.TLS {
		n += 2
	}
	if len(s.Names) > 0 {
		n++
	}
	return
}

// kindOf goes by the name first and then by what is written in it, since other programs also have files ending in .conf.
func kindOf(p string) string {
	switch b := filepath.Base(p); {
	case b == "Caddyfile" || strings.HasSuffix(b, ".caddy"):
		return "caddy"
	case !strings.HasSuffix(b, ".conf"):
		return ""
	}
	i, err := os.Stat(p)
	if err != nil || i.Size() > 1<<20 {
		return ""
	}
	b, _ := os.ReadFile(p)
	switch s := string(b); {
	case strings.Contains(s, "proxy_pass") || strings.Contains(s, "server_name"):
		return "nginx"
	case strings.Contains(s, "ProxyPass") || strings.Contains(s, "<VirtualHost"):
		return "apache"
	}
	return ""
}

func (h *Here) addresses() {
	is, _ := net.Interfaces()
	for _, i := range is {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			p, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			h.sort(i.Name, p.Addr().Unmap())
		}
	}
}

var shared = netip.MustParsePrefix("100.64.0.0/10")

func (h *Here) sort(name string, a netip.Addr) {
	made := func(ps ...string) bool {
		return slices.ContainsFunc(ps, func(p string) bool { return strings.HasPrefix(name, p) })
	}
	switch {
	case !a.Is4():
	case made("tailscale", "zt", "wt", "netbird"):
		h.Tail = a
	case made("docker", "br-", "veth", "virbr", "lxc", "podman", "cni", "wg", "tun", "tap"): // not where people sit
	case a.IsPrivate():
		h.House = append(h.House, a)
	case a.IsGlobalUnicast() && !shared.Contains(a):
		h.Public = append(h.Public, a)
	}
}

func (h *Here) names() {
	if u, err := user.Current(); err == nil {
		h.Me = u.Username
	}
	n, _ := os.Hostname()
	if b, err := exec.Command("hostname", "-f").Output(); err == nil && strings.Contains(string(b), ".") {
		n = strings.TrimSpace(string(b))
	}
	add := func(n string) {
		if n = strings.ToLower(strings.TrimSuffix(n, ".")); strings.Contains(n, ".") && !strings.HasSuffix(n, ".local") && !strings.HasSuffix(n, ".localdomain") && !slices.Contains(h.Names, n) {
			h.Names = append(h.Names, n)
		}
	}
	add(n)
	if f := strings.Fields(os.Getenv("SSH_CONNECTION")); len(f) == 4 {
		h.SSH.On, h.SSH.Host, h.SSH.Port = true, f[2], f[3]
		if a, err := netip.ParseAddr(f[0]); err == nil {
			h.SSH.Near = a.Unmap().IsPrivate() || a.IsLoopback()
		}
		if a, err := netip.ParseAddr(f[2]); err == nil && a.Unmap().Is4() && !a.Unmap().IsPrivate() && !a.IsLoopback() && !shared.Contains(a.Unmap()) && !slices.Contains(h.Public, a.Unmap()) {
			h.Public = append(h.Public, a.Unmap())
		}
	}
	for _, a := range h.Public {
		done := make(chan []string, 1)
		go func() { ns, _ := net.LookupAddr(a.String()); done <- ns }()
		select {
		case ns := <-done:
			for _, n := range ns {
				add(n)
			}
		case <-time.After(3 * time.Second):
		}
	}
	if h.SSH.On { // a name is easier to type than a number, when it really leads to the same place
		for _, n := range h.Names {
			if as, err := net.LookupHost(n); err == nil && slices.Contains(as, h.SSH.Host) {
				h.SSH.Host = n
				break
			}
		}
	}
}

// Tunnel is the command for the owner's own computer.
func (h *Here) Tunnel(port string) string {
	host, p := h.SSH.Host, h.SSH.Port
	if host == "" {
		if host, _ = os.Hostname(); len(h.Names) > 0 {
			host = h.Names[0]
		}
	}
	c := "ssh -N -L " + port + ":127.0.0.1:" + port + " "
	if p != "" && p != "22" {
		c += "-p " + p + " "
	}
	return c + h.Me + "@" + host
}

func texts(as []netip.Addr) (out []string) {
	for _, a := range as {
		out = append(out, a.String())
	}
	return
}

// front asks what answers on the usual ports for web pages. Only the kind is looked at, not the page.
func front(hosts []string) string {
	for _, host := range hosts {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(host, "80"), time.Second)
		if err != nil {
			continue
		}
		c.SetDeadline(time.Now().Add(2 * time.Second))
		c.Write([]byte("HEAD / HTTP/1.0\r\nHost: " + host + "\r\n\r\n"))
		sc, name := bufio.NewScanner(c), "something"
		for sc.Scan() && sc.Text() != "" {
			if k, v, ok := strings.Cut(sc.Text(), ":"); ok && strings.EqualFold(k, "Server") {
				name = strings.ToLower(strings.TrimSpace(v))
			}
		}
		c.Close()
		for _, k := range []string{"nginx", "openresty", "apache", "caddy", "litespeed", "lighttpd", "traefik"} {
			if strings.Contains(name, k) {
				return k
			}
		}
		return "something"
	}
	return ""
}

// pages are the usual folders whose files are put on the web as they are.
func (h *Here) pages() {
	for _, g := range []string{"public_html", "www", "htdocs", "html", "webroot", "www/public_html", "www/*/public_html", "domains/*/public_html", "sites/*/public_html"} {
		m, _ := filepath.Glob(filepath.Join(h.Home, g))
		for _, p := range m {
			if i, err := os.Stat(p); err != nil || !i.IsDir() || unix.Access(p, unix.W_OK) != nil {
				continue
			}
			h.Pages = append(h.Pages, p)
			for _, d := range strings.Split(strings.TrimPrefix(p, h.Home), "/") {
				if strings.Contains(d, ".") && !strings.HasPrefix(d, ".") {
					h.Names = append([]string{d}, h.Names...)
				}
			}
		}
	}
	slices.SortStableFunc(h.Pages, func(a, b string) int { return strings.Count(b, "/") - strings.Count(a, "/") }) // the folder inside the folder is the real one
}

// proc is a web server that is running, outside any container.
type proc struct {
	pid  int
	args []string // what followed its name when it was started
	exe  string   // the program itself, only known for our own
	mine bool     // started by this very user
}

var programs = map[string][]string{"nginx": {"nginx", "openresty"}, "caddy": {"caddy"}, "apache": {"apache2", "httpd"}}

// runs finds the web server of this kind. On a shared machine anybody can call a program nginx, so another user's is only
// ever noticed. Ours has to be ours by its owner, and be the real program by the file it runs from.
func (h *Here) runs(kind string) (found *proc) {
	ps, _ := filepath.Glob("/proc/[0-9]*")
	for _, p := range ps {
		b, err := os.ReadFile(p + "/cmdline")
		if err != nil || len(b) == 0 {
			continue
		}
		args := strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
		x := &proc{args: args}
		switch l := args[0]; kind {
		case "nginx":
			i := strings.Index(l, "master process ")
			if !strings.HasPrefix(l, "nginx: ") || i < 0 {
				continue
			}
			x.args = strings.Fields(l[i+len("master process "):])
			if len(x.args) == 0 {
				continue
			}
		case "caddy":
			if filepath.Base(l) != "caddy" {
				continue
			}
		case "apache":
			if n := filepath.Base(strings.Fields(l + " ")[0]); n != "apache2" && n != "httpd" {
				continue
			}
			if s, err := os.ReadFile(p + "/stat"); err == nil { // the first one, not its helpers
				if f := strings.Fields(string(s[strings.LastIndexByte(string(s), ')')+1:])); len(f) > 1 {
					if up, err := os.ReadFile("/proc/" + f[1] + "/comm"); err == nil && (strings.HasPrefix(string(up), "apache2") || strings.HasPrefix(string(up), "httpd")) {
						continue
					}
				}
			}
		}
		if g, err := os.ReadFile(p + "/cgroup"); err == nil && !inBox() {
			if t := string(g); strings.Contains(t, "docker") || strings.Contains(t, "containerd") || strings.Contains(t, "libpod") {
				continue // it has its own idea of 127.0.0.1
			}
		}
		x.pid, _ = strconv.Atoi(filepath.Base(p))
		if i, err := os.Stat(p); err == nil {
			uid := i.Sys().(*syscall.Stat_t).Uid
			x.mine = int(uid) == os.Geteuid()
		}
		x.args = x.args[1:]
		if x.mine {
			e, err := os.Readlink(p + "/exe")
			if x.exe = e; err != nil || !slices.Contains(programs[kind], filepath.Base(e)) || !safe(e) {
				continue
			}
			return x
		}
		if found == nil {
			found = x
		}
	}
	return
}

// safe says that nobody but this user or the system can have put something else in that place.
func safe(p string) bool {
	for ; ; p = filepath.Dir(p) {
		i, err := os.Lstat(p)
		if err != nil {
			return false
		}
		if u := int(i.Sys().(*syscall.Stat_t).Uid); u != 0 && u != os.Geteuid() || i.Mode().Perm()&0o022 != 0 && i.Mode()&os.ModeSticky == 0 && i.Mode()&os.ModeSymlink == 0 && !own(i) {
			return false
		}
		if p == "/" || p == "." {
			return true
		}
	}
}

// own is a folder or file of this user's that only their own group may write to, which is how many systems make them.
func own(i os.FileInfo) bool {
	s := i.Sys().(*syscall.Stat_t)
	return os.Geteuid() != 0 && int(s.Uid) == os.Geteuid() && int(s.Gid) == os.Getegid() && i.Mode().Perm()&0o002 == 0
}

func inBox() bool { // whether this itself runs in a container, where everything beside it does too
	_, a := os.Stat("/.dockerenv")
	_, b := os.Stat("/run/.containerenv")
	return a == nil || b == nil
}

// FreePort finds one inside the range the owner's host allows.
func FreePort(from, to int) int {
	for p := from; p <= to; p++ {
		if l, err := net.Listen("tcp", "0.0.0.0:"+strconv.Itoa(p)); err == nil {
			l.Close()
			return p
		}
	}
	return 0
}

// Seen says which of these ports something listens on for the whole house, not only for this machine.
func Seen(port string) bool {
	b, err := os.ReadFile("/proc/net/tcp")
	if err != nil {
		return false
	}
	n, _ := strconv.Atoi(port)
	want := strings.ToUpper(hex.EncodeToString([]byte{byte(n >> 8), byte(n)}))
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 3 && f[3] == "0A" && f[1] == "00000000:"+want {
			return true
		}
	}
	return false
}
