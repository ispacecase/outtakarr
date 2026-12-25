// Package open finds out how the owner can reach the page from where they sit, using only what this machine can really
// do, and adds one small piece to a web server's settings when they say yes.
package open

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// node is one line or block in a web server's settings. nginx ends lines with a semicolon, Caddy with the line,
// Apache puts blocks between <Name …> and </Name>.
type node struct {
	words          []string
	from, body, to int // where it starts, where its block starts (0 is none) and where it ends
	end            int // where the block's closing mark starts
	kids           []*node
}

func (n *node) is(w string) bool { return len(n.words) > 0 && strings.EqualFold(n.words[0], w) }

func parse(kind, s string) *node {
	if kind == "apache" {
		return parseTags(s)
	}
	top := &node{to: len(s), end: len(s)}
	stack, cur := []*node{top}, (*node)(nil)
	add := func(w string, at int) {
		if cur == nil {
			cur = &node{from: at}
		}
		cur.words = append(cur.words, w)
	}
	close := func(at int) {
		if cur != nil {
			cur.to = at
			up := stack[len(stack)-1]
			up.kids, cur = append(up.kids, cur), nil
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == '\n' && kind == "caddy":
			close(i)
			i++
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			i++
		case c == '\\' && i+1 < len(s) && s[i+1] == '\n':
			i += 2
		case c == '#':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		case c == ';' && kind == "nginx":
			close(i + 1)
			i++
		case c == '{' && (kind == "nginx" || i+1 == len(s) || strings.ContainsRune(" \t\r\n", rune(s[i+1]))):
			if cur == nil {
				cur = &node{from: i}
			}
			cur.body = i + 1
			stack, cur = append(stack, cur), nil
			i++
		case c == '}':
			close(i)
			if len(stack) == 1 {
				return nil // more closed than opened: not something to edit
			}
			n := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			n.end, n.to = i, i+1
			up := stack[len(stack)-1]
			up.kids = append(up.kids, n)
			i++
		case c == '"' || c == '\'' || c == '`' && kind == "caddy":
			j := i + 1
			for j < len(s) && s[j] != c {
				if s[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(s) {
				return nil
			}
			add(s[i+1:j], i)
			i = j + 1
		default:
			j, deep := i, 0
			for ; j < len(s); j++ {
				if s[j] == '{' && (j > i && s[j-1] == '$' || kind == "caddy") {
					deep++
				} else if s[j] == '}' && deep > 0 {
					deep--
				} else if deep == 0 && (strings.ContainsRune(" \t\r\n", rune(s[j])) || kind == "nginx" && strings.ContainsRune(";{}", rune(s[j]))) {
					break
				}
			}
			add(s[i:j], i)
			i = j
		}
	}
	if len(stack) > 1 {
		return nil
	}
	close(len(s))
	return top
}

var tag = regexp.MustCompile(`^\s*<(/?)([A-Za-z]+)\s*([^>]*)>`)

func parseTags(s string) *node {
	top := &node{to: len(s), end: len(s)}
	stack := []*node{top}
	for at := 0; at < len(s); {
		e := strings.IndexByte(s[at:], '\n') + 1
		if e == 0 {
			e = len(s) - at
		}
		line, up := s[at:at+e], stack[len(stack)-1]
		if m := tag.FindStringSubmatch(line); m != nil && m[1] == "" {
			stack = append(stack, &node{words: append([]string{m[2]}, fields(m[3])...), from: at, body: at + e})
		} else if m != nil {
			if len(stack) == 1 || !up.is(m[2]) {
				return nil
			}
			up.end, up.to = at, at+e
			stack = stack[:len(stack)-1]
			stack[len(stack)-1].kids = append(stack[len(stack)-1].kids, up)
		} else if w := fields(line); len(w) > 0 && !strings.HasPrefix(w[0], "#") {
			up.kids = append(up.kids, &node{words: w, from: at, to: at + e})
		}
		at += e
	}
	if len(stack) > 1 {
		return nil
	}
	return top
}

func fields(s string) (out []string) {
	for _, w := range strings.Fields(s) {
		out = append(out, strings.Trim(w, `"'`))
	}
	return
}

// Spot is a place in a web server's settings where ours fits.
type Spot struct {
	Kind  string // nginx, caddy, apache or htaccess
	File  string
	Fresh bool     // a file of its own beside the others, instead of a piece inside one
	Like  string   // the program that is opened the same way here
	Path  string   // where ours goes, such as /outtakarr/ or /me/outtakarr/
	Names []string // the names this web server answers to here
	TLS   bool
	seen  string // the file as it was looked at
	at    int
	pad   string
	extra []string // the login and other limits in front of the other program, kept in front of ours too
	Wary  []string // what may stand in front of it and could not be copied
}

var local = regexp.MustCompile(`(?:127\.0\.0\.1|localhost|\[::1\]|0\.0\.0\.0):(\d+)`)

// Spots looks in one settings file. ports says which program is behind which port on this machine.
func Spots(kind, file, text string, ports map[string]string) (out []Spot) {
	whole := text
	text, _ = cut(text)
	top := parse(kind, text)
	if top == nil {
		return nil
	}
	pad := func(at int) string {
		l := text[strings.LastIndexByte(text[:at], '\n')+1 : at]
		return l[:len(l)-len(strings.TrimLeft(l, " \t"))]
	}
	names := func(site *node) (ns []string, tls bool) {
		if site == nil {
			return
		}
		add := func(w string) {
			if w = strings.TrimSuffix(w, ","); strings.Contains(w, ".") && !strings.ContainsAny(w, "*~$^{") {
				ns = append(ns, w)
			}
		}
		if kind == "caddy" {
			tls = true
			for _, w := range site.words {
				if strings.HasPrefix(w, "http://") || strings.HasPrefix(w, ":80") {
					tls = false
				}
				add(strings.TrimPrefix(strings.TrimPrefix(w, "https://"), "http://"))
			}
		} else if kind == "apache" {
			tls = slices.ContainsFunc(site.words, func(w string) bool { return strings.HasSuffix(w, ":443") })
		}
		for _, k := range site.kids {
			switch {
			case k.is("server_name"), k.is("ServerName"), k.is("ServerAlias"):
				for _, w := range k.words[1:] {
					add(strings.Split(strings.TrimPrefix(w, "https://"), ":")[0])
				}
			case k.is("listen") && kind == "nginx":
				tls = tls || slices.Contains(k.words, "ssl")
			}
		}
		return
	}
	isSite := func(n *node, depth int) bool {
		return kind == "nginx" && n.is("server") && n.body > 0 || kind == "apache" && n.is("VirtualHost") || kind == "caddy" && depth == 0 && n.body > 0 && len(n.words) > 0 && !strings.HasPrefix(n.words[0], "(")
	}
	var walk func(n *node, trail []*node, site *node)
	walk = func(n *node, trail []*node, site *node) {
		for _, k := range n.kids {
			s := site
			if isSite(k, len(trail)) {
				s = k
			}
			if len(k.kids) > 0 || k.body > 0 {
				walk(k, append(slices.Clone(trail), k), s)
			}
			var app string
			if k.is("proxy_pass") || k.is("reverse_proxy") || k.is("ProxyPass") || k.is("RewriteRule") {
				for _, w := range k.words[1:] {
					if m := local.FindStringSubmatch(w); m != nil && ports[m[1]] != "" {
						app = ports[m[1]]
					}
				}
			}
			if app == "" {
				continue
			}
			x := Spot{Kind: kind, File: file, Like: app, seen: whole}
			x.Names, x.TLS = names(site)
			where := k
			switch kind {
			case "nginx":
				i := len(trail) - 1
				for i >= 0 && !trail[i].is("location") {
					i--
				}
				if i < 0 {
					continue
				}
				where = trail[i]
				x.at, x.Path = where.to, beside(where.words[len(where.words)-1])
				if len(where.words) == 2 && where.words[1] == "/" {
					x.Path = "/outtakarr/" // that program has the whole name to itself; ours fits in below it
				}
				for _, l := range where.kids {
					if w := strings.ToLower(l.words[0]); strings.HasPrefix(w, "auth_") || w == "allow" || w == "deny" || w == "satisfy" || w == "error_page" {
						x.extra = append(x.extra, strings.TrimSpace(text[l.from:l.to]))
					} else if w == "include" || w == "if" || strings.HasSuffix(w, "_by_lua_block") || strings.HasSuffix(w, "_by_lua_file") {
						x.wary(text, l)
					}
				}
				x.Fresh = i == 0 && site == nil
			case "caddy":
				for i := len(trail) - 1; i > 0; i-- { // out of handle { } and friends, up to the site itself
					where = trail[i]
				}
				x.at, x.Path = where.to, "/outtakarr/"
				caddyGate(&x, text, trail, site)
				for _, w := range append(slices.Clone(where.words), k.words...) {
					if strings.HasPrefix(w, "/") && len(w) > 2 {
						x.Path = beside(strings.TrimSuffix(w, "*"))
						break
					}
				}
			case "apache":
				x.Path = "/outtakarr/"
				for i := len(trail) - 1; i >= 0; i-- {
					if trail[i].is("Location") {
						where = trail[i]
						x.Path = beside(where.words[len(where.words)-1])
					}
				}
				if where == k && strings.HasPrefix(k.words[1], "/") && len(k.words[1]) > 1 {
					x.Path = beside(k.words[1])
				}
				x.at = where.from
				apacheGate(&x, text, k, where, top, site)
			}
			if x.Path == "" {
				continue
			}
			x.pad = pad(where.from)
			out = append(out, x)
		}
	}
	walk(top, nil, nil)
	if len(out) > 0 {
		return
	}
	for depth, level := 0, top.kids; depth < 2 && len(level) > 0; depth++ { // nobody to copy, so a site with a name of its own
		var next []*node
		for _, n := range level {
			if next = append(next, n.kids...); !isSite(n, depth) {
				continue
			}
			ns, tls := names(n)
			if len(ns) == 0 || !tls {
				continue
			}
			p := pad(n.from)
			out = append(out, Spot{seen: whole, Kind: kind, File: file, Path: "/outtakarr/", Names: ns, TLS: tls, at: n.end - len(tail(text[:n.end])), pad: p + "    "})
		}
		level = next
	}
	return
}

var gates = map[string]bool{"basic_auth": true, "basicauth": true, "forward_auth": true, "authorize": true, "authenticate": true}

func first(text string, n *node) string {
	return strings.TrimSpace(strings.SplitN(text[n.from:n.to], "\n", 2)[0])
}

func (s *Spot) wary(text string, n *node) {
	if l := first(text, n); !slices.Contains(s.Wary, l) {
		s.Wary = append(s.Wary, l)
	}
}

// caddyGate copies a login that belongs to the other program only. One for the whole site covers ours as it is. Anything
// that might be a login and is neither of those is named, so the owner decides.
func caddyGate(x *Spot, text string, trail []*node, site *node) {
	for i, b := range trail {
		if b == site || site == nil && i == 0 {
			continue
		}
		for _, l := range b.kids {
			switch {
			case len(l.words) == 0:
			case gates[l.words[0]] && !matched(l):
				x.extra = append(x.extra, strings.TrimSpace(text[l.from:l.to]))
			case gates[l.words[0]] || l.is("import"):
				x.wary(text, l)
			}
		}
	}
	var walk func(n *node, top bool)
	walk = func(n *node, top bool) {
		for _, l := range n.kids {
			if len(l.words) == 0 {
				continue
			}
			w := l.words[0]
			elsewhere := (w == "handle" || w == "handle_path") && len(l.words) > 1 && strings.HasPrefix(l.words[1], "/")
			switch {
			case slices.Contains(trail, l) || elsewhere: // looked at above, or about another program
			case l.is("import"), gates[w] && (!top || matched(l)):
				x.wary(text, l)
			default:
				walk(l, false)
			}
		}
	}
	if site != nil {
		walk(site, true)
	}
}

func matched(l *node) bool {
	return len(l.words) > 1 && (strings.HasPrefix(l.words[1], "/") || strings.HasPrefix(l.words[1], "@") || l.words[1] == "*")
}

// next stands between what two <Location> blocks say.
const next = "\x00"

var limits = []string{"auth", "require", "limit", "order", "allow", "deny", "satisfy", "ssl", "session"}

// apacheGate does the same for what Apache's blocks say about who may see the other program.
func apacheGate(x *Spot, text string, k, where, top, site *node) {
	at := "/"
	if where != k {
		at = where.words[len(where.words)-1]
	} else if strings.HasPrefix(k.words[1], "/") {
		at = k.words[1]
	}
	at = strings.TrimRight(at, "/") + "/"
	limit := func(n *node) bool {
		w := strings.ToLower(n.words[0])
		return slices.ContainsFunc(limits, func(p string) bool { return strings.HasPrefix(w, p) }) && w != "allowoverride"
	}
	var guarded func(n *node) bool
	guarded = func(n *node) bool {
		return slices.ContainsFunc(n.kids, func(c *node) bool { return limit(c) || c.is("Include") || c.is("IncludeOptional") || guarded(c) })
	}
	var say []*node
	var walk func(n *node)
	walk = func(n *node) {
		for _, l := range n.kids {
			switch {
			case l.is("Include"), l.is("IncludeOptional"), l.is("Use"):
				x.wary(text, l)
			case l.is("LocationMatch"), l.is("Proxy"), l.is("ProxyMatch"), l.is("Location") && (len(l.words) != 2 || strings.ContainsAny(l.words[1], "~*?[")):
				if guarded(l) {
					x.wary(text, l)
				}
			case l.is("Location"):
				p := strings.TrimRight(l.words[1], "/") + "/"
				if !strings.HasPrefix(at, p) { // about something else
					continue
				}
				if guarded(l) {
					say = append(say, l)
				}
				if strings.HasPrefix(x.Path, p) { // about ours as well, so it needs no copy
					continue
				}
				if slices.ContainsFunc(l.kids, limit) && len(x.extra) > 0 {
					x.extra = append(x.extra, next) // each block stays whole and in order, so Apache adds them up the way it does for the other program
				}
				for _, y := range l.kids {
					if limit(y) {
						for _, line := range strings.Split(strings.TrimSpace(text[y.from:y.to]), "\n") {
							x.extra = append(x.extra, strings.TrimSpace(line))
						}
					} else if y.body > 0 && guarded(y) || y.is("Include") || y.is("IncludeOptional") {
						x.wary(text, y)
					}
				}
			case l.body > 0 && !l.is("Directory") && !l.is("Files") && !l.is("VirtualHost"): // <IfModule …> and the like
				walk(l)
			}
		}
	}
	walk(top)
	if site != nil {
		walk(site)
	}
	if len(say) > 1 && len(x.extra) > 0 { // who has the last word depends on their order and on what wraps them, so the owner looks
		for _, l := range say {
			x.wary(text, l)
		}
	}
}

func tail(s string) string { return s[len(strings.TrimRight(s, " \t")):] }

// beside turns /me/radarr/ into /me/outtakarr/.
func beside(p string) string {
	if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, `()[]*?^$\|`) {
		return ""
	}
	return strings.TrimSuffix(path.Dir(strings.TrimRight(p, "/")), "/") + "/outtakarr/"
}

const (
	begins = "# outtakarr: added by “outtakarr open”; it takes this out again by itself"
	ends   = "# outtakarr: end"
)

// Piece is what goes into the settings. The path is taken off on the way, so it works however the web server is reached.
func (s Spot) Piece(port string) string {
	at, p := "http://127.0.0.1:"+port+"/", s.Path
	var ls []string
	switch s.Kind {
	case "nginx":
		ls = append([]string{"location " + p + " {"}, prefix("    ", s.extra)...)
		ls = append(ls, "    proxy_pass "+at+";", "    proxy_set_header Host $http_host;", "    proxy_set_header X-Forwarded-Proto $scheme;", "    proxy_read_timeout 300;", "}")
	case "caddy":
		ls = []string{"redir " + strings.TrimSuffix(p, "/") + " " + p, "handle_path " + p + "* {"}
		ls = append(append(ls, prefix("    ", s.extra)...), "    reverse_proxy 127.0.0.1:"+port, "}")
	case "apache":
		ls = []string{`ProxyPass "` + p + `" "` + at + `"`, `ProxyPassReverse "` + p + `" "` + at + `"`}
		if len(s.extra) > 0 {
			ls = append(ls, `<Location "`+p+`">`)
			for _, l := range s.extra {
				if l == next {
					ls = append(ls, "</Location>", `<Location "`+p+`">`)
				} else {
					ls = append(ls, "    "+l)
				}
			}
			ls = append(ls, "</Location>")
		}
	case "htaccess":
		ls = []string{"RewriteEngine On", "RewriteRule ^(.*)$ " + at + "$1 [P,L]"}
	}
	ls = append(append([]string{begins}, ls...), ends)
	return strings.Join(prefix(s.pad, ls), "\n") + "\n"
}

func prefix(p string, ls []string) (out []string) {
	for _, l := range ls {
		out = append(out, p+l)
	}
	return
}

// Put gives the file's new text. Whatever we put there before is replaced.
func (s Spot) Put(old, port string) string {
	if s.Fresh || s.Kind == "htaccess" {
		return s.Piece(port)
	}
	old, _ = cut(old)
	at := s.at
	if s.Kind == "apache" { // before the other one, since the first that fits wins there
		at = strings.LastIndexByte(old[:at], '\n') + 1
		return old[:at] + s.Piece(port) + old[at:]
	}
	if i := strings.IndexByte(old[at:], '\n'); i >= 0 && strings.TrimSpace(old[at:at+i]) == "" {
		at += i + 1
	} else if strings.TrimSpace(old[strings.LastIndexByte(old[:at], '\n')+1:at]) != "" {
		return old[:at] + "\n" + s.Piece(port) + old[at:]
	}
	return old[:at] + s.Piece(port) + old[at:]
}

// cut takes our piece out, and says whether there was one.
func cut(s string) (string, bool) {
	i := strings.Index(s, begins)
	if i < 0 {
		return s, false
	}
	j := strings.Index(s[i:], ends)
	if j < 0 {
		return s, false
	}
	i, j = strings.LastIndexByte(s[:i], '\n')+1, i+j+len(ends)
	if j < len(s) && s[j] == '\n' {
		j++
	}
	return s[:i] + s[j:], true
}

func freshFile(like string) string { return filepath.Join(filepath.Dir(like), "outtakarr.conf") }

// ByHand is the same thing in words for whoever may change the web server.
func ByHand(kind, port string) string {
	s := Spot{Kind: kind, Path: "/outtakarr/"}
	ls := strings.Split(strings.TrimSpace(s.Piece(port)), "\n")
	return fmt.Sprintln(strings.Join(ls[1:len(ls)-1], "\n"))
}
