package demo

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"strings"
	"testing"
)

// TestPosterSheet lays the demo's posters out on one sheet to look at. SHEET=file.jpg turns it on.
func TestPosterSheet(t *testing.T) {
	to := os.Getenv("SHEET")
	if to == "" {
		t.Skip("set SHEET to a file name")
	}
	ns := strings.Split(films+"|"+shows, "|")
	const per = 16
	out := image.NewRGBA(image.Rect(0, 0, per*130, (len(ns)/per+1)*195))
	for i, n := range ns {
		m, _ := jpeg.Decode(bytes.NewReader(poster(n)))
		for y := range 190 {
			for x := range 126 {
				out.Set(i%per*130+x, i/per*195+y, m.At(x*400/126, y*600/190))
			}
		}
	}
	f, _ := os.Create(to)
	jpeg.Encode(f, out, nil)
	f.Close()
}
