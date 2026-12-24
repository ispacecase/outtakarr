// Package notify carries short messages to the places the owner chose, and nowhere else.
package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Message struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	Event string    `json:"event"`
	Title string    `json:"title"`
	Text  string    `json:"text"`
}

// Later is a refusal that says when to come back.
type Later struct{ Wait time.Duration }

func (l Later) Error() string { return "it asked to be tried again in " + l.Wait.String() }

// Kind describes one way of sending: the boxes to fill in, and which of them are secret.
type Kind struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Fields []Field `json:"fields"`
	send   func(ctx context.Context, opt, secret map[string]string, m Message) error
}

type Field struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Hint   string `json:"hint,omitempty"`
	Secret bool   `json:"secret,omitempty"`
	Maybe  bool   `json:"optional,omitempty"`
}

var Kinds = []Kind{
	{"discord", "Discord", []Field{{"url", "Webhook address", "In the channel's settings, under Integrations.", true, false}}, discord},
	{"telegram", "Telegram", []Field{{"token", "Bot token", "From the chat with BotFather.", true, false}, {"chat", "Chat number", "Where the bot should write.", false, false}, {"server", "Bot server", "Leave empty for Telegram's own.", false, true}}, telegram},
	{"gotify", "Gotify", []Field{{"server", "Address", "https://gotify.example.org", false, false}, {"token", "Application token", "", true, false}}, gotify},
	{"email", "Email", []Field{{"server", "Mail server", "smtp.example.org", false, false}, {"port", "Port", "465 or 587", false, false}, {"from", "From", "", false, false}, {"to", "To", "", false, false}, {"user", "User name", "", false, true}, {"password", "Password", "An app password, if your mail provider has them.", true, true}}, email},
	{"webhook", "Webhook", []Field{{"url", "Address", "Gets a small JSON message.", true, false}, {"key", "Signing key", "Each message is signed with it, so the receiver knows it is from here.", true, true}}, webhook},
}

func Find(id string) *Kind {
	for i := range Kinds {
		if Kinds[i].ID == id {
			return &Kinds[i]
		}
	}
	return nil
}

func Send(ctx context.Context, kind string, opt, secret map[string]string, m Message) error {
	k := Find(kind)
	if k == nil {
		return errors.New("unknown kind of notice: " + kind)
	}
	for _, f := range k.Fields {
		if !f.Maybe && opt[f.ID] == "" && secret[f.ID] == "" {
			return errors.New(strings.ToLower(f.Name) + " is missing")
		}
	}
	ctx, stop := context.WithTimeout(ctx, 30*time.Second)
	defer stop()
	return k.send(ctx, opt, secret, m)
}

// Addresses here often are the secret, so a redirect is never followed and an error never repeats the address.
var web = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func post(ctx context.Context, to string, head map[string]string, in any) ([]byte, error) {
	u, err := url.Parse(to)
	if err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
		return nil, errors.New("the address should start with https://")
	}
	b, ok := in.([]byte)
	if !ok {
		b, _ = json.Marshal(in)
	}
	r, err := http.NewRequestWithContext(ctx, "POST", to, bytes.NewReader(b))
	if err != nil {
		return nil, errors.New("the address cannot be used")
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("User-Agent", "Outtakarr")
	for k, v := range head {
		r.Header.Set(k, v)
	}
	a, err := web.Do(r)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("%s did not answer: %w", u.Hostname(), err)
	}
	defer a.Body.Close()
	out, _ := io.ReadAll(io.LimitReader(a.Body, 1<<20))
	if a.StatusCode == 429 {
		return nil, Later{wait(a.Header.Get("Retry-After"), out)}
	}
	if a.StatusCode/100 != 2 {
		return nil, fmt.Errorf("%s refused it with error %d", u.Hostname(), a.StatusCode)
	}
	return out, nil
}

func wait(head string, body []byte) time.Duration {
	var x struct {
		RetryAfter float64 `json:"retry_after"`
		Parameters struct {
			RetryAfter float64 `json:"retry_after"`
		} `json:"parameters"`
	}
	json.Unmarshal(body, &x)
	s, _ := strconv.ParseFloat(head, 64)
	s = max(s, x.RetryAfter, x.Parameters.RetryAfter, 1)
	return time.Duration(min(s, 86400) * float64(time.Second))
}

func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}

func discord(ctx context.Context, _, sec map[string]string, m Message) error {
	u, err := url.Parse(sec["url"])
	if err != nil {
		return errors.New("the webhook address cannot be read")
	}
	q := u.Query()
	q.Set("wait", "true")
	u.RawQuery = q.Encode()
	b, err := post(ctx, u.String(), nil, map[string]any{"content": cut("**"+m.Title+"**\n"+m.Text, 1900), "allowed_mentions": map[string]any{"parse": []string{}}})
	var a struct{ ID string }
	if err == nil && (json.Unmarshal(b, &a) != nil || a.ID == "") {
		return errors.New("Discord did not confirm the message")
	}
	return err
}

func telegram(ctx context.Context, opt, sec map[string]string, m Message) error {
	at := strings.TrimRight(opt["server"], "/")
	if at == "" {
		at = "https://api.telegram.org"
	}
	b, err := post(ctx, at+"/bot"+sec["token"]+"/sendMessage", nil, map[string]any{"chat_id": opt["chat"], "text": cut(m.Title+"\n"+m.Text, 4000), "link_preview_options": map[string]bool{"is_disabled": true}})
	var a struct{ OK bool }
	if err == nil && (json.Unmarshal(b, &a) != nil || !a.OK) {
		return errors.New("Telegram did not accept the message")
	}
	return err
}

func gotify(ctx context.Context, opt, sec map[string]string, m Message) error {
	p := 4
	if m.Event != "done" {
		p = 7
	}
	b, err := post(ctx, strings.TrimRight(opt["server"], "/")+"/message", map[string]string{"X-Gotify-Key": sec["token"]}, map[string]any{"title": m.Title, "message": m.Text, "priority": p})
	var a struct{ ID int64 }
	if err == nil && (json.Unmarshal(b, &a) != nil || a.ID == 0) {
		return errors.New("Gotify did not confirm the message")
	}
	return err
}

// Sign is how a receiver checks a webhook: the same sum over "timestamp.body", and a timestamp not older than five minutes.
func Sign(key, stamp string, body []byte) string {
	h := hmac.New(sha256.New, []byte(key))
	h.Write([]byte(stamp + "."))
	h.Write(body)
	return "sha256=" + hex.EncodeToString(h.Sum(nil))
}

func webhook(ctx context.Context, _, sec map[string]string, m Message) error {
	b, _ := json.Marshal(struct {
		Version int `json:"version"`
		Message
	}{1, m})
	head, stamp := map[string]string{"X-Outtakarr-Id": m.ID}, strconv.FormatInt(time.Now().Unix(), 10)
	if k := sec["key"]; k != "" {
		head["X-Outtakarr-Timestamp"], head["X-Outtakarr-Signature"] = stamp, Sign(k, stamp, b)
	}
	for k, v := range maps.Clone(head) { // whoever checks these may still look for the names from before the app was renamed
		head[strings.Replace(k, "Outtakarr", "Reclaimarr", 1)] = v
	}
	_, err := post(ctx, sec["url"], head, b)
	return err
}

func email(ctx context.Context, opt, sec map[string]string, m Message) error {
	from, err := mail.ParseAddress(opt["from"])
	if err != nil {
		return errors.New("the From address cannot be read")
	}
	to, err := mail.ParseAddressList(opt["to"])
	if err != nil {
		return errors.New("the To address cannot be read")
	}
	host := opt["server"]
	at, tc := net.JoinHostPort(host, opt["port"]), &tls.Config{ServerName: host}
	var c net.Conn
	d := &net.Dialer{Timeout: 15 * time.Second}
	if opt["port"] == "465" {
		c, err = (&tls.Dialer{NetDialer: d, Config: tc}).DialContext(ctx, "tcp", at)
	} else {
		c, err = d.DialContext(ctx, "tcp", at)
	}
	if err != nil {
		return fmt.Errorf("the mail server did not answer: %w", err)
	}
	if t, ok := ctx.Deadline(); ok {
		c.SetDeadline(t)
	}
	s, err := smtp.NewClient(c, host)
	if err != nil {
		c.Close()
		return fmt.Errorf("that does not look like a mail server: %w", err)
	}
	defer s.Close()
	if opt["port"] != "465" {
		if ok, _ := s.Extension("STARTTLS"); ok {
			if err := s.StartTLS(tc); err != nil {
				return fmt.Errorf("a private connection could not be made: %w", err)
			}
		} else if sec["password"] != "" {
			return errors.New("this mail server has no private connection on that port, so the password was not sent")
		}
	}
	if sec["password"] != "" {
		u := opt["user"]
		if u == "" {
			u = from.Address
		}
		if err := s.Auth(smtp.PlainAuth("", u, sec["password"], host)); err != nil {
			return errors.New("the mail server refused the user name or password")
		}
	}
	if err := s.Mail(from.Address); err != nil {
		return fmt.Errorf("the mail server refused the sender: %w", err)
	}
	var names []string
	for _, a := range to {
		if err := s.Rcpt(a.Address); err != nil {
			return fmt.Errorf("the mail server refused a receiver: %w", err)
		}
		names = append(names, a.String())
	}
	w, err := s.Data()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\nMessage-ID: <%s@outtakarr>\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s\r\n", from, strings.Join(names, ", "), mime.QEncoding.Encode("utf-8", strings.NewReplacer("\r", " ", "\n", " ").Replace(m.Title)), m.At.Format(time.RFC1123Z), m.ID, strings.ReplaceAll(m.Text, "\n", "\r\n"))
	if err := w.Close(); err != nil {
		return fmt.Errorf("the mail server did not take the message: %w", err)
	}
	s.Quit()
	return nil
}
