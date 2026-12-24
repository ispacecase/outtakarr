package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/ispacecase/outtakarr/internal/adapter"
	"github.com/ispacecase/outtakarr/internal/store"
)

// Covers come from whichever connected program already has them. Each is kept once, small, with the color it is
// mostly made of, so a whole drive can be drawn from its own artwork.
const coverW = 400

type Art struct {
	ID    string    `json:"id"`
	Color string    `json:"color"` // empty when nobody has a cover
	At    time.Time `json:"at"`
}

func artID(key string) string { h := sha256.Sum256([]byte(key)); return hex.EncodeToString(h[:12]) }

// Cover returns a small JPEG for a title. Once fetched it stays, so the recycle bin and the history can still show
// what a title looked like after the title itself is gone.
func (e *Engine) Cover(ctx context.Context, key string) ([]byte, error) {
	id, none := artID(key), errors.New("no cover is known for this")
	var a Art
	if e.DB.Get("art", id, &a) == nil {
		if a.Color == "" && e.Clock().Sub(a.At) < 24*time.Hour {
			return nil, none
		}
		if b, err := os.ReadFile(e.artFile(id)); a.Color != "" && err == nil {
			return b, nil
		}
	}
	t := e.Lib().byKey[key]
	if t == nil {
		return nil, none
	}
	type at struct{ conn, id string }
	var from []at
	for _, r := range t.Refs {
		from = append(from, at{r.Conn, r.ID})
	}
	for _, i := range t.Items {
		if k := (at{i.Conn, i.ID}); i.ShowID != "" {
			k.id = i.ShowID
			from = append(from, k)
			break
		} else {
			from = append(from, k)
		}
	}
	lost := false
	for _, f := range from[:min(len(from), 6)] {
		p, ok := e.Adapter(f.conn).(adapter.Artist)
		if !ok {
			continue
		}
		b, err := p.Art(ctx, f.id)
		if err != nil {
			lost = lost || !adapter.Missing(err)
			continue
		}
		small, hue, err := shrink(b)
		if err != nil {
			continue
		}
		os.MkdirAll(e.Covers, 0o700)
		if err := os.WriteFile(e.artFile(id), small, 0o600); err != nil {
			return small, nil
		}
		return small, e.DB.Put("art", id, Art{id, hue, e.Clock()})
	}
	if !lost {
		e.DB.Put("art", id, Art{ID: id, At: e.Clock()})
	}
	return nil, none
}

// Hue is the main color of a title's cover, if it has one yet.
func (e *Engine) Hue(key string) string { var a Art; e.DB.Get("art", artID(key), &a); return a.Color }

func (e *Engine) artFile(id string) string { return filepath.Join(e.Covers, id+".jpg") }

func (e *Engine) arts() map[string]string {
	as, _ := store.All[Art](e.DB, "art")
	m := map[string]string{}
	for _, a := range as {
		m[a.ID] = a.Color
	}
	return m
}

// Hang fetches covers nobody has asked for yet, one at a time, so the shelf is ready before it is opened.
func (e *Engine) Hang(ctx context.Context) {
	if e.Covers == "" || !e.Hanging.CompareAndSwap(false, true) {
		return
	}
	defer e.Hanging.Store(false)
	have, n := e.arts(), 0
	for _, t := range e.Lib().Ts {
		if _, ok := have[artID(t.Key)]; ok || len(t.Objs) == 0 || ctx.Err() != nil {
			continue
		}
		if _, err := e.Cover(ctx, t.Key); err == nil {
			n++
		}
	}
	if n > 0 {
		e.Ver.Add(1)
	}
}

// shrink averages the picture down and finds its color: every pixel votes, vivid ones louder.
func shrink(b []byte) ([]byte, string, error) {
	c, _, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || c.Width < 20 || c.Height < 20 || c.Width*c.Height > 40e6 {
		return nil, "", errors.New("that picture cannot be used")
	}
	src, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, "", err
	}
	w := min(coverW, c.Width)
	h := w * c.Height / c.Width
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	var sum [3]float64
	var votes float64
	o := src.Bounds().Min
	for y := range h {
		for x := range w {
			var r, g, bl, n uint32
			for sy := y * c.Height / h; sy < max((y+1)*c.Height/h, y*c.Height/h+1); sy++ {
				for sx := x * c.Width / w; sx < max((x+1)*c.Width/w, x*c.Width/w+1); sx++ {
					a, b, c, _ := src.At(o.X+sx, o.Y+sy).RGBA()
					r, g, bl, n = r+a>>8, g+b>>8, bl+c>>8, n+1
				}
			}
			r, g, bl = r/n, g/n, bl/n
			out.SetRGBA(x, y, color.RGBA{uint8(r), uint8(g), uint8(bl), 255})
			hi, lo := float64(max(r, g, bl)), float64(min(r, g, bl))
			v := .02 + math.Pow((hi-lo)/255, 1.5)*(hi/255)
			sum[0], sum[1], sum[2], votes = sum[0]+float64(r)*v, sum[1]+float64(g)*v, sum[2]+float64(bl)*v, votes+v
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 82}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("#%02x%02x%02x", int(sum[0]/votes), int(sum[1]/votes), int(sum[2]/votes)), nil
}

// Frame gives something remembered a cover of its own. The demo paints them; nothing real needs it.
func (e *Engine) Frame(kind, name string, year int, b []byte) {
	small, hue, err := shrink(b)
	if err != nil {
		return
	}
	m := e.recall()
	defer m.Unlock()
	for _, k := range names(kind, name, year, nil, "") {
		if w := m.works[m.name[k]]; w != nil {
			w.Art = artID("frame|" + w.ID)
			os.WriteFile(e.artFile(w.Art), small, 0o600)
			e.DB.Put("work", w.ID, w)
			e.DB.Put("art", w.Art, Art{w.Art, hue, e.Clock()})
		}
	}
}
