package server

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/core"
	"github.com/ispacecase/reclaimarr/internal/demo"
)

// Ten thousand downloads. The numbers are printed; the limits are only there to notice when something goes badly wrong.
func TestTenThousandDownloads(t *testing.T) {
	n := 10000
	if testing.Short() {
		n = 1000
	}
	e, w, err := demo.New(demo.Sample)
	if err != nil {
		t.Fatal(err)
	}
	demo.Many(w, n)
	s := &Server{E: e, Open: true, Version: "test"}
	r := &rig{T: t, s: s, h: s.Handler()}
	heap := func() float64 {
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return float64(m.HeapAlloc) / (1 << 20)
	}
	took := func(what string, most time.Duration, f func()) {
		at := time.Now()
		f()
		d := time.Since(at)
		t.Logf("%-46s %8.1f ms", what, float64(d.Microseconds())/1000)
		if d > most {
			t.Errorf("%s took %s", what, d)
		}
	}
	cpu, _ := os.ReadFile("/proc/cpuinfo")
	for _, l := range strings.Split(string(cpu), "\n") {
		if strings.HasPrefix(l, "model name") {
			t.Log(strings.TrimSpace(strings.SplitN(l, ":", 2)[1]), "with", runtime.NumCPU(), "threads")
			break
		}
	}
	before := heap()
	took("first full reading and matching", time.Minute, func() { e.SyncAll(t.Context()) })
	took("a second reading", time.Minute, func() { e.SyncAll(t.Context()) })
	t.Logf("%d downloads, %d titles, %d MiB more memory in use", len(e.Lib().Rows("job")), len(e.Lib().Rows("title")), int(heap()-before))
	asked := w.Asked
	list := func(level, sort string, from int, search string) (rows []map[string]any, total int) {
		x := r.do("", "POST", "rows", map[string]any{"level": level, "sort": sort, "desc": true, "offset": from, "limit": 100, "q": search})
		var o struct {
			Rows  []map[string]any
			Total int
		}
		if err := json.Unmarshal(x.Body.Bytes(), &o); err != nil || x.Code != 200 {
			t.Fatal(x.Code, x.Body.String()[:min(300, x.Body.Len())])
		}
		return o.Rows, o.Total
	}
	for _, sort := range []string{"size", "ratio", "age", "title", "score"} {
		took("a page of downloads by "+sort, 3*time.Second, func() { list("job", sort, 0, "") })
	}
	took("a search", 3*time.Second, func() { list("title", "size", 0, "Reel 77") })
	seen, total := map[string]bool{}, 0
	took("every page, one after the other", 2*time.Minute, func() {
		for from := 0; ; from += 100 {
			rows, n := list("job", "size", from, "")
			total = n
			for _, x := range rows {
				seen[fmt.Sprint(x["key"])] = true
			}
			if len(rows) == 0 || from > n {
				break
			}
		}
	})
	if len(seen) != total || total < n {
		t.Fatalf("the pages held %d different downloads of %d", len(seen), total)
	}
	if w.Asked != asked {
		t.Fatalf("sorting, paging and searching asked the programs %d more times", w.Asked-asked)
	}
	t.Log("sorting, paging and searching asked the programs nothing at all")
	row, _ := list("title", "size", 0, "Reel 77")
	took("a preview", 10*time.Second, func() {
		p, err := e.Preview(t.Context(), "me", core.Choice{Rows: []string{fmt.Sprint(row[0]["key"])}, How: core.How{Jobs: "remove", Copies: []string{"download", "library"}, Manager: "unmonitor"}})
		if err != nil || len(p.Steps) == 0 {
			t.Fatal(err)
		}
	})
}
