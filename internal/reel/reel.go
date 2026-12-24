// Package reel takes a song, a few seconds of a film or a page of a book off somebody's own shelves, to be heard or
// seen at the right moment. It opens files for reading and for nothing else; a test looks after that.
package reel

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"hash/fnv"
	"html"
	"io"
	"math/rand/v2"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

var types = map[string]string{".mp3": "audio/mpeg", ".flac": "audio/flac", ".m4a": "audio/mp4", ".m4b": "audio/mp4", ".aac": "audio/aac", ".ogg": "audio/ogg", ".oga": "audio/ogg", ".opus": "audio/ogg", ".wav": "audio/wav"}

// Song plays a file as it is. Browsers know all of these.
func Song(w http.ResponseWriter, q *http.Request, p string) error {
	t := types[strings.ToLower(filepath.Ext(p))]
	if t == "" {
		return errors.New("this is not something a browser can play")
	}
	f, err := open(p)
	if err != nil {
		return err
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", t)
	w.Header().Set("Cache-Control", "private, no-store")
	http.ServeContent(w, q, "", s.ModTime(), f)
	return nil
}

func open(p string) (*os.File, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, errors.New("the file cannot be read just now")
	}
	if s, err := f.Stat(); err != nil || !s.Mode().IsRegular() {
		f.Close()
		return nil, errors.New("that is not a plain file")
	}
	return f, nil
}

var (
	once   sync.Once
	ffmpeg string
	gate   = make(chan struct{}, 2)
	mu     sync.Mutex
	kept   = map[string][]byte{}
	order  []string
)

// Tool finds ffmpeg, without which there are no clips.
func Tool() string {
	once.Do(func() {
		home, _ := os.UserHomeDir()
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			ffmpeg = p
			return
		}
		for _, d := range []string{filepath.Join(home, ".local/bin"), filepath.Join(home, "bin"), "/usr/lib/jellyfin-ffmpeg", "/usr/local/bin"} {
			if s, err := os.Stat(filepath.Join(d, "ffmpeg")); err == nil && !s.IsDir() {
				ffmpeg = filepath.Join(d, "ffmpeg")
				return
			}
		}
	})
	return ffmpeg
}

// Clip cuts a small piece out of a film, in a shape every browser plays. It is kept in memory for a while, never on the drive.
func Clip(ctx context.Context, p string, at, secs float64) ([]byte, error) {
	if Tool() == "" {
		return nil, errors.New("showing a clip needs the program ffmpeg, which is not on this machine")
	}
	k := fmt.Sprintf("%s|%.1f|%.1f", p, at, secs)
	mu.Lock()
	b := kept[k]
	mu.Unlock()
	if b != nil {
		return b, nil
	}
	select {
	case gate <- struct{}{}:
		defer func() { <-gate }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	f, err := open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	ctx, stop := context.WithTimeout(ctx, 60*time.Second)
	defer stop()
	c := exec.CommandContext(ctx, ffmpeg, "-nostdin", "-v", "error", "-ss", strconv.FormatFloat(at, 'f', 2, 64), "-i", "/proc/self/fd/3", "-t", strconv.FormatFloat(secs, 'f', 2, 64),
		"-map", "0:V:0", "-map", "0:a:0?", "-sn", "-dn", "-map_metadata", "-1", "-vf", "scale='min(854,iw)':-2,format=yuv420p", "-c:v", "libx264", "-preset", "veryfast", "-crf", "27", "-threads", "2", "-c:a", "aac", "-ac", "2", "-b:a", "96k", "-movflags", "frag_keyframe+empty_moov+default_base_moof", "-f", "mp4", "pipe:1")
	c.ExtraFiles = []*os.File{f}
	var out, said bytes.Buffer
	c.Stdout, c.Stderr = &out, &said
	if err := c.Run(); err != nil || out.Len() < 1000 {
		return nil, errors.New("no clip could be cut from this file")
	}
	mu.Lock()
	defer mu.Unlock()
	kept[k] = out.Bytes()
	if order = append(order, k); len(order) > 24 {
		delete(kept, order[0])
		order = order[1:]
	}
	return out.Bytes(), nil
}

func Dice(words ...any) *rand.Rand {
	h := fnv.New64a()
	fmt.Fprintln(h, words...)
	return rand.New(rand.NewPCG(h.Sum64(), 3))
}

// Leaf is a page: words, or a picture when the book is a comic.
type Leaf struct {
	Text  []string `json:"text,omitempty"`
	Pic   []byte   `json:"pic,omitempty"`
	Mime  string   `json:"mime,omitempty"`
	Where float64  `json:"where"`
}

const most = 40 << 20

// Page opens a book somewhere before the point where it could give anything away.
func Page(ctx context.Context, p, seed string, upto float64) (*Leaf, error) {
	f, err := open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	s, err := f.Stat()
	if err != nil {
		return nil, err
	}
	r := Dice(seed, filepath.Base(p))
	at := .04 + r.Float64()*max(.02, min(upto, .92)-.04)
	switch strings.ToLower(filepath.Ext(p)) {
	case ".txt":
		b, err := io.ReadAll(io.LimitReader(f, 8<<20))
		if err != nil {
			return nil, err
		}
		return leaf(paragraphs(string(b)), at)
	case ".cbz":
		return comic(f, s.Size(), at)
	case ".epub":
		return epub(ctx, f, s.Size(), at)
	}
	return nil, errors.New("this kind of book cannot be opened here")
}

func comic(f io.ReaderAt, size int64, at float64) (*Leaf, error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return nil, errors.New("this comic cannot be opened")
	}
	mimes := map[string]string{".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".gif": "image/gif"}
	var ps []*zip.File
	for _, x := range z.File {
		if mimes[strings.ToLower(path.Ext(x.Name))] != "" && !strings.Contains(x.Name, "__MACOSX") {
			ps = append(ps, x)
		}
	}
	if len(ps) == 0 {
		return nil, errors.New("there are no pages in this comic")
	}
	slices.SortFunc(ps, func(a, b *zip.File) int { return strings.Compare(a.Name, b.Name) })
	i := min(int(at*float64(len(ps))), len(ps)-1)
	if i == 0 && len(ps) > 3 && at > .2 {
		i = 1
	}
	b, err := read(ps[i], 24<<20)
	if err != nil {
		return nil, err
	}
	return &Leaf{Pic: b, Mime: mimes[strings.ToLower(path.Ext(ps[i].Name))], Where: float64(i) / float64(len(ps))}, nil
}

func read(x *zip.File, most int64) ([]byte, error) {
	r, err := x.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, most+1))
	if err == nil && int64(len(b)) > most {
		err = errors.New("that page is too large")
	}
	return b, err
}

func epub(ctx context.Context, f io.ReaderAt, size int64, at float64) (*Leaf, error) {
	z, err := zip.NewReader(f, size)
	if err != nil {
		return nil, errors.New("this book cannot be opened")
	}
	by := map[string]*zip.File{}
	for _, x := range z.File {
		by[x.Name] = x
	}
	var box struct {
		Roots []struct {
			Path string `xml:"full-path,attr"`
		} `xml:"rootfiles>rootfile"`
	}
	c := by["META-INF/container.xml"]
	if c == nil {
		return nil, errors.New("this book has no contents")
	}
	b, err := read(c, 1<<20)
	if err != nil || xml.Unmarshal(b, &box) != nil || len(box.Roots) == 0 || by[box.Roots[0].Path] == nil {
		return nil, errors.New("this book has no contents")
	}
	var pack struct {
		Items []struct {
			ID   string `xml:"id,attr"`
			Href string `xml:"href,attr"`
			Type string `xml:"media-type,attr"`
		} `xml:"manifest>item"`
		Spine []struct {
			Ref string `xml:"idref,attr"`
		} `xml:"spine>itemref"`
	}
	if b, err = read(by[box.Roots[0].Path], 4<<20); err != nil || xml.Unmarshal(b, &pack) != nil {
		return nil, errors.New("this book has no contents")
	}
	href := map[string]string{}
	for _, i := range pack.Items {
		if strings.Contains(i.Type, "html") {
			href[i.ID] = i.Href
		}
	}
	var ps []string
	n, had := 0, map[*zip.File]bool{} // a book can be made to unpack for ever, so work is counted and not only results
	for i, s := range pack.Spine {
		x := by[path.Join(path.Dir(box.Roots[0].Path), href[s.Ref])]
		if x == nil || href[s.Ref] == "" || had[x] {
			continue
		}
		if had[x] = true; n > most || i > 3000 || ctx.Err() != nil {
			break
		}
		b, err := read(x, 6<<20)
		if n += len(b); err == nil {
			ps = append(ps, Prose(string(b))...)
		}
	}
	return leaf(ps, at)
}

var (
	skip  = regexp.MustCompile(`(?is)<(head|style|script|nav|table)\b.*?</(head|style|script|nav|table)>`)
	block = regexp.MustCompile(`(?is)<p\b[^>]*>(.*?)</p>`)
	tag   = regexp.MustCompile(`(?s)<[^>]*>`)
	legal = regexp.MustCompile(`(?i)gutenberg|copyright|all rights reserved|isbn|www\.|http|table of contents|standard ebooks|e-?book`)
)

func Prose(s string) (out []string) {
	for _, m := range block.FindAllStringSubmatch(skip.ReplaceAllString(s, " "), -1) {
		if t := strings.Join(strings.Fields(html.UnescapeString(tag.ReplaceAllString(m[1], ""))), " "); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func paragraphs(s string) (out []string) {
	for _, p := range regexp.MustCompile(`\r?\n\s*\r?\n`).Split(s, -1) {
		if t := strings.Join(strings.Fields(p), " "); t != "" && utf8.ValidString(t) {
			out = append(out, t)
		}
	}
	return out
}

// leaf is about a page of whole paragraphs, starting with one that reads like a story and not like a title page.
func leaf(ps []string, at float64) (*Leaf, error) {
	total := 0
	for _, p := range ps {
		total += len(p)
	}
	if total < 1500 {
		return nil, errors.New("there is not enough to read in this")
	}
	want, had := int(at*float64(total)), 0
	l := &Leaf{Where: at}
	n := 0
	for _, p := range ps {
		had += len(p)
		if had < want || n == 0 && (len(p) < 90 || legal.MatchString(p)) || legal.MatchString(p) {
			continue
		}
		if len(p) > 1100 {
			i := strings.LastIndexAny(p[:1100], ".!?")
			if i < 200 {
				i = 1099
			}
			p = strings.ToValidUTF8(p[:i+1], "")
		}
		l.Text = append(l.Text, p)
		if n += len(p); n > 700 {
			break
		}
	}
	if n == 0 {
		return nil, errors.New("there is not enough to read in this")
	}
	return l, nil
}
