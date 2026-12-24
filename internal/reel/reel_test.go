package reel

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func book(t *testing.T, n int, page func(i int) string) string {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	put := func(name, s string) {
		w, _ := z.Create(name)
		w.Write([]byte(s))
	}
	put("META-INF/container.xml", `<container><rootfiles><rootfile full-path="o/p.opf"/></rootfiles></container>`)
	var items, spine strings.Builder
	for i := range n {
		fmt.Fprintf(&items, `<item id="c%d" href="c%d.html" media-type="application/xhtml+xml"/>`, i, i)
		fmt.Fprintf(&spine, `<itemref idref="c%d"/><itemref idref="c%d"/>`, i, i)
		put(fmt.Sprintf("o/c%d.html", i), page(i))
	}
	put("o/p.opf", "<package><manifest>"+items.String()+"</manifest><spine>"+spine.String()+"</spine></package>")
	z.Close()
	p := filepath.Join(t.TempDir(), "a.epub")
	os.WriteFile(p, b.Bytes(), 0o600)
	return p
}

func TestAnHonestBookOpens(t *testing.T) {
	p := book(t, 12, func(i int) string {
		return strings.Repeat(fmt.Sprintf("<p>Chapter %d went on for some while about the weather over the harbour, and nobody minded it at all, because there was tea.</p>", i), 20)
	})
	l, err := Page(context.Background(), p, "x", 1)
	if err != nil || l == nil {
		t.Fatal(err)
	}
}

// Two hundred chapters that each unpack to more than a page may be, from a file of about a megabyte.
func TestABookThatUnpacksForEver(t *testing.T) {
	big := strings.Repeat(" ", 7<<20)
	p := book(t, 200, func(int) string { return big })
	s, _ := os.Stat(p)
	at := time.Now()
	Page(context.Background(), p, "x", 1)
	if d := time.Since(at); d > 2*time.Second {
		t.Errorf("%d bytes kept it busy for %s", s.Size(), d)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()
	at = time.Now()
	Page(ctx, p, "x", 1)
	if d := time.Since(at); d > 200*time.Millisecond {
		t.Errorf("kept reading for %s after everybody had left", d)
	}
}

func TestWhatSomebodySays(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "One Week (1920).mkv")
	os.WriteFile(p, nil, 0o600)
	os.WriteFile(filepath.Join(d, "One Week (1920).fr.srt"), []byte("1\n00:00:05,000 --> 00:00:07,000\nLa maison est partie sans nous ce matin.\n"), 0o600)
	os.WriteFile(filepath.Join(d, "One Week (1920).en.srt"), []byte("\ufeff1\r\n00:00:01,000 --> 00:00:02,000\r\nSubtitles by somebody at www.example.com\r\n\r\n2\r\n00:01:05,000 --> 00:01:07,000\r\n<i>The house is facing</i>\r\nthe wrong way again.\r\n\r\n3\r\n00:01:09,000 --> 00:01:10,000\r\n- Is it? - It is.\r\n\r\n4\r\n00:59:00,000 --> 00:59:03,000\r\nIn the end the train takes it.\r\n"), 0o600)
	for i := range 20 {
		q := Say(context.Background(), p, fmt.Sprint(i), 600)
		if q == nil || q.Text != "The house is facing the wrong way again." || q.At != 65 {
			t.Fatal(q)
		}
	}
	if q := Say(context.Background(), p, "x", 30); q != nil {
		t.Error("told something from further on:", q)
	}
}
