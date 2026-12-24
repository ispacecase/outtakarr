package press

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These make real video with the ffmpeg that is here. Without one there is nothing to test.
func film(t *testing.T, name string, args ...string) string {
	t.Helper()
	if _, err := look(context.Background()); err != nil {
		t.Skip(err)
	}
	p := filepath.Join(t.TempDir(), name)
	if out, err := exec.Command("ffmpeg", append(append([]string{"-v", "error", "-y"}, args...), p)...).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return p
}

// full has what a good release has: two languages, subtitles, chapters and a font.
func full(t *testing.T, name string, more ...string) string {
	d := t.TempDir()
	os.WriteFile(d+"/s.srt", []byte("1\n00:00:01,000 --> 00:00:04,000\nHello\n\n2\n00:00:20,000 --> 00:00:24,000\nBye\n"), 0o600)
	os.WriteFile(d+"/c.txt", []byte(";FFMETADATA1\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=0\nEND=20000\ntitle=One\n[CHAPTER]\nTIMEBASE=1/1000\nSTART=20000\nEND=40000\ntitle=Two\n"), 0o600)
	os.WriteFile(d+"/f.ttf", []byte("not really a font"), 0o600)
	a := []string{"-f", "lavfi", "-i", "testsrc2=s=1280x720:r=24:d=40,noise=alls=4:allf=t", "-f", "lavfi", "-i", "sine=440:d=40", "-f", "lavfi", "-i", "sine=880:d=40", "-i", d + "/s.srt", "-i", d + "/c.txt",
		"-map", "0", "-map", "1", "-map", "2", "-map", "3", "-map_chapters", "4", "-c:a:0", "ac3", "-c:a:1", "aac", "-metadata:s:a:0", "language=eng", "-metadata:s:a:0", "title=Main", "-metadata:s:a:1", "language=fra", "-metadata:s:s:0", "language=eng", "-disposition:s:0", "forced", "-qp", "10"}
	if strings.HasSuffix(name, ".mkv") {
		a = append(a, "-attach", d+"/f.ttf", "-metadata:s:t", "mimetype=font/ttf", "-c:s", "srt")
	} else {
		a = append(a, "-c:s", "mov_text")
	}
	return film(t, name, append(append(a, "-c:v", "libx264", "-preset", "ultrafast"), more...)...)
}

func pressed(t *testing.T, in, level string) (string, error) {
	t.Helper()
	a, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	to := filepath.Join(t.TempDir(), "out")
	b, err := os.OpenFile(to, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	return to, Make(context.Background(), &Job{}, a, b, in, level)
}

func flags(i *Info, kind string, n int) string {
	for _, s := range i.Streams {
		if s.Kind == kind {
			if n == 0 {
				return s.flags()
			}
			n--
		}
	}
	return "0"
}

func TestStopsWhenItGrows(t *testing.T) {
	in := film(t, "s.mkv", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=24:d=20,noise=alls=30:allf=t", "-c:v", "libx264", "-crf", "45", "-preset", "veryfast")
	if _, err := pressed(t, in, Same); err != ErrNoGain {
		t.Error(err)
	}
}

func size(p string) int64 { s, _ := os.Stat(p); return s.Size() }

func TestEverythingComesAcross(t *testing.T) {
	for _, n := range []string{"a.mkv", "a.mp4"} {
		in := full(t, n)
		before, _ := os.ReadFile(in)
		out, err := pressed(t, in, Same)
		if err != nil {
			t.Fatal(n, err)
		}
		t.Logf("%s: %d to %d with %s", n, size(in), size(out), Look(context.Background()).With)
		if size(out) >= size(in) {
			t.Error(n, "did not get smaller")
		}
		if after, _ := os.ReadFile(in); string(before) != string(after) {
			t.Error("the original was touched")
		}
	}
}

func TestWhatATrySaysIsAboutRight(t *testing.T) {
	in := full(t, "a.mkv")
	f, _ := os.Open(in)
	defer f.Close()
	for _, l := range []string{Same, Small} {
		x, err := Try(context.Background(), f, size(in), l, t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		out, err := pressed(t, in, l)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s: said %d in %.0fs, was %d in %.0fs; like %.3f; stills %d %d", l, x.Size, x.Secs, size(out), time.Since(t0).Seconds(), x.Like, len(x.Before), len(x.After))
		if r := float64(x.Size) / float64(size(out)); r < .7 || r > 1.4 {
			t.Errorf("%s: said %d, was %d", l, x.Size, size(out))
		}
		if x.Sound != 2 || x.Subs != 1 || len(x.Before) == 0 || len(x.After) == 0 {
			t.Errorf("%+v", x)
		}
	}
}

func TestHDRStays(t *testing.T) {
	in := film(t, "h.mkv", "-f", "lavfi", "-i", "testsrc2=s=1280x720:r=24:d=12", "-pix_fmt", "yuv420p10le", "-c:v", "libx265", "-preset", "ultrafast", "-crf", "8",
		"-color_primaries", "bt2020", "-color_trc", "smpte2084", "-colorspace", "bt2020nc",
		"-x265-params", "log-level=error:hdr10=1:colorprim=bt2020:transfer=smpte2084:colormatrix=bt2020nc:master-display=G(13250,34500)B(7500,3000)R(34000,16000)WP(15635,16450)L(10000000,50):max-cll=1000,400")
	out, err := pressed(t, in, Same)
	if err != nil {
		t.Fatal(err)
	}
	tl, _ := look(context.Background())
	f, _ := os.Open(out)
	defer f.Close()
	i, err := tl.probe(context.Background(), f)
	if err != nil || !i.HDR || !i.Deep || !strings.Contains(i.Master, "L(10000000,50)") || !strings.Contains(i.Master, "max-cll=1000,400") {
		t.Fatalf("%+v %v", i, err)
	}
}

// The check is what the original's life depends on, so it is given bad files on purpose.
func TestTheCheckCatches(t *testing.T) {
	in := full(t, "a.mkv")
	good, err := pressed(t, in, Same)
	if err != nil {
		t.Fatal(err)
	}
	tl, _ := look(context.Background())
	a, _ := os.Open(in)
	defer a.Close()
	was, _ := tl.probe(context.Background(), a)
	try := func(what, p string) {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		err = tl.check(context.Background(), &Job{}, a, f, was)
		t.Logf("%s: %v", what, err)
		if err == nil {
			t.Errorf("%s was let through", what)
		}
	}
	edit := func(args ...string) string { // with the flags set again, so that each is caught for what it is
		return film(t, "x.mkv", append([]string{"-i", good, "-map", "0", "-c", "copy", "-disposition:a:0", flags(was, "audio", 0), "-disposition:a:1", flags(was, "audio", 1)}, args...)...)
	}
	try("no French", edit("-map", "-0:a:1"))
	try("no subtitles", edit("-map", "-0:s"))
	try("no font", edit("-map", "-0:t"))
	try("no chapters", edit("-map_chapters", "-1"))
	try("wrong language", edit("-metadata:s:a:1", "language=ger"))
	try("cut short", edit("-t", "30"))
	try("smaller picture", edit("-c:v", "libx264", "-preset", "ultrafast", "-vf", "scale=640:360"))
	try("another film", edit("-c:v", "libx264", "-preset", "ultrafast", "-vf", "negate"))
	try("green blocks for a while", edit("-c:v", "libx264", "-preset", "ultrafast", "-vf", "noise=alls=100:allf=t:enable='between(t,30,33)',hue=h=90:enable='between(t,30,33)',geq=lum='random(1)*255':cb=128:cr=128:enable='between(t,30,33)'"))
	b, _ := os.ReadFile(good)
	half := filepath.Join(t.TempDir(), "half")
	os.WriteFile(half, b[:len(b)/2], 0o600)
	try("half a file", half)
	for i := len(b) / 2; i < len(b)/2+200000 && i < len(b); i++ {
		b[i] ^= 0x5a
	}
	os.WriteFile(half, b, 0o600)
	try("damaged middle", half)
	os.WriteFile(half, nil, 0o600)
	try("empty", half)
}

func TestInterlaced(t *testing.T) {
	in := film(t, "i.mkv", "-f", "lavfi", "-i", "testsrc2=s=720x576:r=50:d=12", "-vf", "interlace,setparams=field_mode=tff", "-c:v", "mpeg2video", "-flags", "+ildct+ilme", "-b:v", "15M")
	if _, err := pressed(t, in, Same); err != nil {
		t.Error(err)
	}
}

func TestPauseAndCancel(t *testing.T) {
	in := full(t, "a.mkv")
	a, _ := os.Open(in)
	defer a.Close()
	b, _ := os.Create(filepath.Join(t.TempDir(), "o"))
	defer b.Close()
	ctx, stop := context.WithCancel(context.Background())
	j := &Job{}
	j.Pause(true)
	end := make(chan error, 1)
	go func() { end <- Make(ctx, j, a, b, in, Same) }()
	time.Sleep(3 * time.Second)
	if p, s := j.Now(); p != "pressing" || s > 0 {
		t.Errorf("a paused job got on with it: %s %v", p, s)
	}
	stop()
	select {
	case err := <-end:
		if err != context.Canceled {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a paused job could not be stopped")
	}
}

// A "film" that is really a list naming somebody else's files must not be opened at all.
func TestAPlaylistIsNotAFilm(t *testing.T) {
	good := full(t, "a.mkv")
	for what, body := range map[string]string{
		"concat": "ffconcat version 1.0\nfile " + good + "\n",
		"hls":    "#EXTM3U\n#EXT-X-TARGETDURATION:40\n#EXTINF:40,\nfile://" + good + "\n#EXT-X-ENDLIST\n",
		"text":   "root:x:0:0:root:/root:/bin/sh\n",
	} {
		p := filepath.Join(t.TempDir(), "b.mkv")
		os.WriteFile(p, []byte(body), 0o600)
		_, err := pressed(t, p, Same)
		t.Log(what, err)
		if err == nil {
			t.Error(what, "was opened")
		}
	}
}
