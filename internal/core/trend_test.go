package core

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ispacecase/reclaimarr/internal/store"
)

func TestTrends(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	fill := func(days int, clean int) (ps []store.Sample) {
		free := int64(1000)
		for d := 0; d < days; d++ {
			free -= 10
			if d == clean {
				free += 400
			}
			ps = append(ps, store.Sample{At: day.AddDate(0, 0, d), A: free, B: 2000})
		}
		return
	}
	if x := trend(fill(6, -1), day); x.Daily != nil || x.Full != nil || x.Days != 6 {
		t.Fatalf("six days is not enough to say anything: %+v", x)
	}
	x := trend(fill(30, -1), day)
	if *x.Daily != 10 || x.Full.Sub(x.Points[29].At) != 70*24*time.Hour {
		t.Fatalf("%+v %v", *x.Daily, x.Full)
	}
	if x := trend(fill(30, 3), day); *x.Daily != 10 { // one big cleanup is not a trend
		t.Fatalf("a cleanup bent the forecast: %d", *x.Daily)
	}
	if x := trend(nil, day); x.Days != 0 || x.Points == nil {
		t.Fatal(x)
	}
	// uploads: a removed download lowers the count, and starting over from nothing does too
	var ps []store.Sample
	for d, up := range []int64{0, 100, 200, 50, 150, 0, 100, 200} {
		ps = append(ps, store.Sample{At: day.AddDate(0, 0, d), A: up, B: 100})
	}
	if s := sent(ps); s.Up != 500 || s.Kept != 100 && s.Kept != 96 {
		t.Fatalf("%+v", s)
	}
}

func TestUploadCounterThatStartsOver(t *testing.T) {
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var ps []store.Sample
	for d, up := range []int64{100, 200, 300, 40, 140, 240, 340, 440, 540, 640, 740, 840, 940, 1040, 1140, 1240} { // a download was removed, or the counter began again
		ps = append(ps, store.Sample{At: day.AddDate(0, 0, d), A: up, B: 1000})
	}
	x := sent(ps)
	b, _ := json.Marshal(x)
	t.Log(string(b))
	if x == nil || x.Up != 1400 {
		t.Fatal("a counter that starts over must neither subtract nor invent")
	}
}
