// Package teller asks a language model for a piece of story. It sends one question and reads one answer: no tools, no
// files, no memory of its own.
package teller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Company is one place to get a model from. Most of them speak the same language by now.
type Company struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	URL   string `json:"url,omitempty"`
	Keys  string `json:"keys,omitempty"` // where people get theirs
	Local bool   `json:"local,omitempty"`
}

var Companies = []Company{
	{"anthropic", "Anthropic (Claude)", "https://api.anthropic.com/v1", "https://platform.claude.com/settings/keys", false},
	{"openai", "OpenAI (ChatGPT)", "https://api.openai.com/v1", "https://platform.openai.com/api-keys", false},
	{"google", "Google (Gemini)", "https://generativelanguage.googleapis.com/v1beta/openai", "https://aistudio.google.com/apikey", false},
	{"mistral", "Mistral", "https://api.mistral.ai/v1", "https://console.mistral.ai/api-keys", false},
	{"openrouter", "OpenRouter", "https://openrouter.ai/api/v1", "https://openrouter.ai/settings/keys", false},
	{"groq", "Groq", "https://api.groq.com/openai/v1", "https://console.groq.com/keys", false},
	{"xai", "xAI (Grok)", "https://api.x.ai/v1", "https://console.x.ai", false},
	{"deepseek", "DeepSeek", "https://api.deepseek.com/v1", "https://platform.deepseek.com/api_keys", false},
	{"ollama", "Ollama, on this machine", "http://127.0.0.1:11434/v1", "", true},
	{"lmstudio", "LM Studio, on this machine", "http://127.0.0.1:1234/v1", "", true},
	{"other", "Another address", "", "", true},
}

func Find(id string) *Company {
	for i := range Companies {
		if Companies[i].ID == id {
			return &Companies[i]
		}
	}
	return nil
}

type Teller struct{ Company, URL, Model, Key string }

func (t Teller) base() (string, error) {
	c := Find(t.Company)
	if c == nil {
		return "", errors.New("pick where the model comes from")
	}
	u := c.URL
	if c.Local && t.URL != "" {
		u = strings.TrimRight(t.URL, "/")
	}
	p, err := url.Parse(u)
	if err != nil || p.Host == "" || p.Scheme != "http" && p.Scheme != "https" || p.User != nil {
		return "", errors.New("that address does not look right; it should be something like http://127.0.0.1:11434/v1")
	}
	return u, nil
}

// A key must not follow a redirect to somebody else.
var client = &http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (t Teller) call(ctx context.Context, method, path string, in, out any) error {
	base, err := t.base()
	if err != nil {
		return err
	}
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		return errors.New("that address does not look right")
	}
	q.Header.Set("Content-Type", "application/json")
	if t.Company == "anthropic" {
		q.Header.Set("x-api-key", t.Key)
		q.Header.Set("anthropic-version", "2023-06-01")
	} else if t.Key != "" {
		q.Header.Set("Authorization", "Bearer "+t.Key)
	}
	r, err := client.Do(q)
	if err != nil {
		return errors.New("the model did not answer; is the address right, and is it running?") // the real error may hold more than it should
	}
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return errors.New("the answer was cut off")
	}
	switch {
	case r.StatusCode == 401 || r.StatusCode == 403:
		return errors.New("the key was not accepted")
	case r.StatusCode == 404:
		return errors.New("there is no such model or address there")
	case r.StatusCode == 402 || r.StatusCode == 429:
		return errors.New("the account behind the key is out of credit, or asked too much too quickly")
	case r.StatusCode >= 300:
		return fmt.Errorf("the model's service said no (%d)", r.StatusCode)
	}
	if json.Unmarshal(b, out) != nil {
		return errors.New("the answer was not understood; is this the right kind of address?")
	}
	return nil
}

// Models lists what the key can use.
func (t Teller) Models(ctx context.Context) ([]string, error) {
	var r struct{ Data []struct{ ID string } }
	if err := t.call(ctx, "GET", "/models", nil, &r); err != nil {
		return nil, err
	}
	out := []string{}
	for _, m := range r.Data {
		id := strings.TrimPrefix(m.ID, "models/")
		if !slices.ContainsFunc([]string{"embed", "whisper", "tts", "dall-e", "moderation", "image", "audio", "realtime", "transcribe", "sora", "veo", "imagen"}, func(s string) bool { return strings.Contains(strings.ToLower(id), s) }) {
			out = append(out, id)
		}
	}
	return out, nil
}

// Ask sends the rules and the scene, and gives back whatever was said.
func (t Teller) Ask(ctx context.Context, rules, scene string) (string, error) {
	type msg struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	if t.Company == "anthropic" {
		var r struct{ Content []struct{ Type, Text string } }
		err := t.call(ctx, "POST", "/messages", map[string]any{"model": t.Model, "max_tokens": 4000, "system": rules, "messages": []msg{{"user", scene}}}, &r)
		var s string
		for _, c := range r.Content {
			if c.Type == "text" {
				s += c.Text
			}
		}
		return s, err
	}
	var r struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err := t.call(ctx, "POST", "/chat/completions", map[string]any{"model": t.Model, "messages": []msg{{"system", rules}, {"user", scene}}}, &r); err != nil {
		return "", err
	}
	if len(r.Choices) == 0 {
		return "", errors.New("the model said nothing")
	}
	return r.Choices[0].Message.Content, nil
}

// Object finds the answer in what a model wrote, which is not always only the answer.
func Object(s string, out any) error {
	if i := strings.LastIndex(s, "</think>"); i >= 0 {
		s = s[i+8:]
	}
	for i := 0; i < len(s); i++ {
		if s[i] == '{' && json.NewDecoder(strings.NewReader(s[i:])).Decode(out) == nil {
			return nil
		}
	}
	return errors.New("not understood")
}
