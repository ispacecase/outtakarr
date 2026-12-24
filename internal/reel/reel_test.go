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
