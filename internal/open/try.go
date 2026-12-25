package open

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Address reads what somebody pasted. Without anything in front it is https; plain http is turned down.
func Address(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" || !strings.Contains(u.Hostname(), ".") && u.Hostname() != "localhost" || u.User != nil {
		return "", errors.New("that does not look like a web address")
	}
	if u.Scheme != "https" {
		return "", errors.New("that address starts with http, which sends your password where others can read it. It has to be https")
	}
	return "https://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/") + "/", nil
}

// Answer is what came back from an address.
type Answer struct {
	OK    bool
	Lock  bool // a sign-in of the web server's own stands in front, so what is behind it could not be seen
	Blind bool // this machine cannot reach it, which does not mean nobody can
	Code  int
	Text  string // what is wrong, in words
}

// Check asks the address for the page and makes sure it is this very copy that answers. word is what only this copy can say.
func Check(ctx context.Context, address, nonce, word string) Answer {
	c := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Scheme != "https" || r.URL.Host != via[0].URL.Host {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	defer c.CloseIdleConnections()
	q, err := http.NewRequestWithContext(ctx, "GET", address+"healthz?try="+nonce, nil)
	if err != nil {
		return Answer{Text: "that is not an address"}
	}
	r, err := c.Do(q)
	if err != nil {
		var dns *net.DNSError
		var who x509.HostnameError
		var ca x509.UnknownAuthorityError
		var inv x509.CertificateInvalidError
		var rec tls.RecordHeaderError
		switch {
		case errors.As(err, &dns):
			return Answer{Blind: true, Text: "that name does not lead anywhere yet"}
		case errors.As(err, &who):
			return Answer{Text: "its certificate is for another name, so a browser would warn you"}
		case errors.As(err, &ca), errors.As(err, &inv):
			return Answer{Text: "its certificate is not one browsers trust, so a browser would warn you"}
		case errors.As(err, &rec):
			return Answer{Text: "it does not speak https"}
		case errors.Is(err, syscall.ECONNREFUSED):
			return Answer{Blind: true, Text: "nothing answers at that address"}
		}
		return Answer{Blind: true, Text: "it cannot be reached from this machine"}
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	a := Answer{Code: r.StatusCode}
	switch {
	case r.StatusCode == 200 && strings.TrimSpace(string(b)) == word:
		a.OK = true
	case r.StatusCode == 401, r.StatusCode >= 300 && r.StatusCode < 400 && strings.HasPrefix(r.Header.Get("Location"), "https://"), r.StatusCode == 200 && strings.Contains(strings.ToLower(string(b)), "password"):
		a.Lock, a.Text = true, "the web server asks for a login of its own first"
	case r.StatusCode >= 300 && r.StatusCode < 400:
		a.Text = "it sends you to an address without https"
	case r.StatusCode == 404 || r.StatusCode == 200:
		a.Text = "the web server answers, but shows something else there"
	case r.StatusCode == 403:
		a.Text = "the web server answers, but does not allow it"
	case r.StatusCode == 502 || r.StatusCode == 503 || r.StatusCode == 504:
		a.Text = "the web server answers, but cannot get through to Outtakarr"
	default:
		a.Text = fmt.Sprintf("the web server answers with an error (%d)", r.StatusCode)
	}
	return a
}

// Change is one edit to a web server's settings that can be taken back.
type Change struct {
	Spot
	Text  string // the whole new file
	Piece string
	old   []byte
	was   bool
	mode  os.FileMode
	Kept  string // the copy of the old one
	dir   string // a folder made for it
}

func (s Spot) Change(port string) (*Change, error) {
	c := &Change{Spot: s, Piece: s.Piece(port), mode: 0o644}
	if i, err := os.Stat(s.File); err == nil {
		c.was, c.mode = true, i.Mode().Perm()
		if c.old, err = os.ReadFile(s.File); err != nil {
			return nil, err
		}
		if _, ours := cut(string(c.old)); s.Fresh && !ours && len(c.old) > 0 {
			return nil, errors.New(s.File + " exists already, and Outtakarr did not make it")
		}
	}
	if !s.Fresh && s.Kind != "htaccess" && string(c.old) != s.seen {
		return nil, errors.New("somebody changed " + s.File + " just now")
	}
	c.Text = s.Put(string(c.old), port)
	return c, nil
}

// Do keeps a copy of the old file, writes the new one, and has the web server test it before it is used. When anything is
// wrong, the old one is back before this returns.
func (c *Change) Do(h *Here, keep string) error {
	if now, err := os.ReadFile(c.File); err == nil != c.was || string(now) != string(c.old) {
		return errors.New("somebody changed that file just now")
	}
	if c.was {
		if err := os.MkdirAll(keep, 0o700); err != nil {
			return err
		}
		c.Kept = filepath.Join(keep, filepath.Base(c.File)+"."+time.Now().Format("20060102-150405"))
		if err := os.WriteFile(c.Kept, c.old, 0o600); err != nil {
			return err
		}
	} else if d := filepath.Dir(c.File); !there(d) {
		if err := os.Mkdir(d, 0o755); err != nil {
			return err
		}
		c.dir = d
	}
	if err := os.WriteFile(c.File, []byte(c.Text), c.mode); err != nil { // in place, so the file keeps its owner and its links
		return errors.Join(err, c.back())
	}
	if out, err := c.test(h); err != nil {
		return errors.Join(fmt.Errorf("the web server does not accept it: %s", out), c.back())
	}
	if err := c.again(h); err != nil {
		return errors.Join(err, c.Undo(h))
	}
	return nil
}

func there(p string) bool { _, err := os.Stat(p); return err == nil }

func (c *Change) back() error {
	if c.was {
		return os.WriteFile(c.File, c.old, c.mode)
	}
	err := os.Remove(c.File)
	if c.dir != "" {
		os.Remove(c.dir)
	}
	return err
}

// Undo puts the old file back and has the web server read it.
func (c *Change) Undo(h *Here) error { return errors.Join(c.back(), c.again(h)) }

// Again says whether this user can have the web server read its settings again.
func (c *Change) Again(h *Here) bool {
	p := h.runs(c.Kind)
	return c.Kind == "htaccess" || p != nil && p.mine
}

func (c *Change) test(h *Here) (string, error) {
	p := h.runs(c.Kind)
	if c.Kind == "htaccess" || p == nil || !p.mine {
		return "", nil
	}
	var x *exec.Cmd
	switch c.Kind {
	case "nginx":
		x = exec.Command(p.args[0], append(p.args[1:], "-t")...)
	case "caddy":
		x = exec.Command(p.exe(), "validate", "--config", c.main(p), "--adapter", "caddyfile")
	case "apache":
		x = exec.Command(p.args[0], append(p.args[1:], "-t")...)
		x.Env = append(os.Environ(), p.env()...)
	}
	b, err := x.CombinedOutput()
	ls := strings.Split(strings.TrimSpace(string(b)), "\n")
	return ls[max(0, len(ls)-2)], err
}

func (p *proc) exe() string {
	if e, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", p.pid)); err == nil {
		return e
	}
	return p.args[0]
}

// env is what the web server was started with; Apache's own settings lean on it.
func (p *proc) env() []string {
	b, _ := os.ReadFile(fmt.Sprintf("/proc/%d/environ", p.pid))
	return strings.Split(strings.TrimRight(string(b), "\x00"), "\x00")
}

func (c *Change) main(p *proc) string {
	for i, a := range p.args {
		if (a == "--config" || a == "-c") && i+1 < len(p.args) {
			return p.args[i+1]
		}
	}
	return c.File
}

func (c *Change) again(h *Here) error {
	p := h.runs(c.Kind)
	if c.Kind == "htaccess" || p == nil || !p.mine {
		return nil // its settings are read by somebody else; the check says whether that happened
	}
	switch c.Kind {
	case "nginx":
		return syscall.Kill(p.pid, syscall.SIGHUP)
	case "apache":
		return syscall.Kill(p.pid, syscall.SIGUSR1)
	}
	if b, err := exec.Command(p.exe(), "reload", "--config", c.main(p), "--adapter", "caddyfile").CombinedOutput(); err != nil {
		return fmt.Errorf("the web server would not read it again: %s", strings.TrimSpace(string(b)))
	}
	return nil
}

// Strip takes our piece out of a file again, for when Outtakarr goes away or moves.
func Strip(h *Here, kind, file string) error {
	b, err := os.ReadFile(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	s, ours := cut(string(b))
	if !ours {
		return nil
	}
	c := &Change{Spot: Spot{Kind: kind, File: file}}
	if strings.TrimSpace(s) == "" {
		if err := os.Remove(file); err != nil {
			return err
		}
		if kind == "htaccess" {
			os.Remove(filepath.Dir(file))
		}
	} else if err := os.WriteFile(file, []byte(s), 0o644); err != nil {
		return err
	}
	return c.again(h)
}
