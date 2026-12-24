package reel

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Quote is something somebody says in a film, and when.
type Quote struct {
	Text string
	At   float64
}

var (
	cueAt  = regexp.MustCompile(`(\d+):(\d\d):(\d\d)[,.](\d{3})\s*-->`)
	markup = regexp.MustCompile(`<[^>]*>|\{[^}]*\}`)
	noise  = regexp.MustCompile(`(?i)[\[\]♪♫#]|\(|subtitle|sync(ed|hron)|www\.|\.com|opensubtitles|corrected by|translat`)
)

// Say finds one line of a film before the given second, out of a subtitle file lying beside it or the film's own.
// It says nothing when there is none, which is often.
func Say(ctx context.Context, p, seed string, upto float64) *Quote {
	r := Dice(seed, filepath.Base(p), "line")
	qs := quotes(beside(p), upto)
	if len(qs) == 0 && Tool() != "" && upto > 300 {
		from := 60 + r.Float64()*(upto-240)
		k := p + "|say|" + strconv.Itoa(int(from))
		mu.Lock()
		b, had := kept[k]
		mu.Unlock()
		if !had {
			b = inside(ctx, p, from, 150)
			mu.Lock()
			kept[k] = b
			if order = append(order, k); len(order) > 60 {
				delete(kept, order[0])
				order = order[1:]
			}
			mu.Unlock()
		}
		if qs = quotes(b, 150); len(qs) > 0 {
			q := qs[r.IntN(len(qs))]
			q.At += from
			return &q
		}
	}
	if len(qs) == 0 {
		return nil
	}
	return &qs[r.IntN(len(qs))]
}

// beside reads the subtitle file next to a film: the one without a language first, then English, then any.
func beside(p string) []byte {
	base := strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
	fs, err := os.ReadDir(filepath.Dir(p))
	if err != nil {
		return nil
	}
	best, name := 9, ""
	for _, f := range fs {
		n := f.Name()
		if !f.Type().IsRegular() || !strings.HasPrefix(n, base) || strings.ToLower(filepath.Ext(n)) != ".srt" {
			continue
		}
		mid := strings.ToLower(strings.Trim(strings.TrimSuffix(n[len(base):], filepath.Ext(n)), "."))
		rank := 3
		switch {
		case strings.Contains(mid, "forced"):
			rank = 8 // only the parts in another language
		case mid == "":
			rank = 0
		case mid == "en" || mid == "eng" || strings.HasPrefix(mid, "en"):
			rank = 1
		}
		if rank < best {
			best, name = rank, n
		}
	}
	if name == "" {
		return nil
	}
	f, err := open(filepath.Join(filepath.Dir(p), name))
	if err != nil {
		return nil
	}
	defer f.Close()
	b := make([]byte, 2<<20)
	n, _ := f.ReadAt(b, 0)
	return b[:n]
}

// inside asks ffmpeg for a few minutes of the subtitles in the file itself.
func inside(ctx context.Context, p string, at, secs float64) []byte {
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	default:
		return nil // something bigger is being cut; nobody waits for a line
	}
	f, err := open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", "/proc/self/fd/3", "-t", strconv.FormatFloat(secs, 'f', 2, 64), "-map", "0:s:0", "-f", "srt", "pipe:1")
	c.ExtraFiles = []*os.File{f}
	out := brim{most: 1 << 20}
	c.Stdout = &out
	c.Run() // what it managed to say is good enough
	return out.b.Bytes()
}

// brim takes so much and no more. A file can hold any amount of text for any one minute.
type brim struct {
	b    bytes.Buffer
	most int
}

func (w *brim) Write(p []byte) (int, error) {
	if w.b.Len()+len(p) > w.most {
		return 0, errors.New("that is a great deal of talking")
	}
	return w.b.Write(p)
}

// quotes keeps what stands on its own: one whole sentence or two that somebody says.
func quotes(b []byte, upto float64) (out []Quote) {
	s := strings.ReplaceAll(strings.TrimPrefix(string(b), "\ufeff"), "\r", "")
	if !utf8.ValidString(s) {
		s = strings.ToValidUTF8(s, "’") // old files; it is nearly always that
	}
	seen := map[string]bool{}
	for _, c := range strings.Split(s, "\n\n") {
		m := cueAt.FindStringSubmatchIndex(c)
		if m == nil {
			continue
		}
		n := func(i int) float64 { x, _ := strconv.ParseFloat(c[m[i]:m[i+1]], 64); return x }
		at := n(2)*3600 + n(4)*60 + n(6) + n(8)/1000
		_, text, _ := strings.Cut(c[m[1]:], "\n")
		if at > upto || noise.MatchString(text) {
			continue
		}
		text = strings.TrimSpace(markup.ReplaceAllString(text, ""))
		if strings.HasPrefix(text, "-") || strings.Contains(text, "\n-") || strings.HasPrefix(text, "–") {
			continue // two people at once
		}
		text = strings.Join(strings.Fields(text), " ")
		first, _ := utf8.DecodeRuneInString(strings.TrimLeft(text, `"'“‘¿¡`))
		last := strings.TrimRight(text, `"'”’`)
		if ws := len(strings.Fields(text)); ws < 5 || ws > 22 || !unicode.IsUpper(first) || last == "" || !strings.ContainsAny(last[len(last)-1:], ".!?") || strings.HasSuffix(last, "...") || seen[text] || strings.ToUpper(text) == text {
			continue
		}
		seen[text] = true
		out = append(out, Quote{text, at})
	}
	slices.SortFunc(out, func(a, b Quote) int { return int(a.At*10 - b.At*10) })
	return out
}
