// Package press makes a video file smaller with ffmpeg, and proves that nothing but picture data was given up.
// It is handed open files and never opens a path of the owner's itself.
package press

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// Studio is what a machine can do about it.
type Studio struct {
	Ready bool   `json:"ready"`
	Why   string `json:"why,omitempty"` // when it cannot
	With  string `json:"with,omitempty"`
	Card  bool   `json:"card,omitempty"` // a graphics card does the work
}

// Levels, from careful to small.
const (
	Same  = "same"  // meant to look the same
	Small = "small" // gives up some more
)

type encoder struct {
	name, device, says string
	card, ten          bool // ten: it can keep ten bits per color
}

type tools struct {
	ffmpeg, ffprobe string
	major           int
	enc             encoder
}

// ErrNoGain ends a job that would only cost quality.
var ErrNoGain = errors.New("it would not get smaller this way")

var ErrNone = errors.New("this needs the program ffmpeg, which is not on this machine")

var found struct {
	sync.Mutex
	at  time.Time
	t   *tools
	err error
}

// look finds ffmpeg and the best encoder that really works, by having it make something. What a program says it can
// do and what the machine under it can do are two things.
func look(ctx context.Context) (*tools, error) {
	found.Lock()
	defer found.Unlock()
	if found.t != nil || found.err != nil && time.Since(found.at) < time.Minute {
		return found.t, found.err
	}
	t, err := search(ctx)
	if ctx.Err() == nil {
		found.at, found.t, found.err = time.Now(), t, err
	}
	return t, err
}

func search(ctx context.Context) (*tools, error) {
	t := &tools{}
	home, _ := os.UserHomeDir()
	for _, dir := range append(filepath.SplitList(os.Getenv("PATH")), filepath.Join(home, ".local/bin"), filepath.Join(home, "bin"), "/usr/lib/jellyfin-ffmpeg", "/usr/local/bin", "/usr/bin") {
		a, b := filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "ffprobe")
		if x, err := exec.CommandContext(ctx, a, "-hide_banner", "-version").Output(); err == nil {
			if _, err := exec.CommandContext(ctx, b, "-hide_banner", "-version").Output(); err != nil {
				continue
			}
			t.ffmpeg, t.ffprobe, t.major = a, b, 99
			if m := regexp.MustCompile(`version n?(\d+)\.`).FindSubmatch(x); m != nil {
				t.major, _ = strconv.Atoi(string(m[1]))
			}
			break
		}
	}
	if t.ffmpeg == "" {
		return nil, ErrNone
	}
	try := []encoder{{name: "hevc_nvenc", says: "the NVIDIA graphics card", card: true}}
	nodes, _ := filepath.Glob("/dev/dri/renderD*")
	for _, d := range nodes {
		try = append(try, encoder{name: "hevc_vaapi", device: d, says: "the graphics card", card: true})
	}
	if len(nodes) > 0 {
		try = append(try, encoder{name: "hevc_qsv", says: "the graphics card", card: true})
	}
	try = append(try, encoder{name: "libx265", says: "the processor"})
	for _, e := range try {
		if t.works(ctx, e, false) {
			t.enc = e
			t.enc.ten = t.works(ctx, e, true)
			return t, nil
		}
	}
	return nil, errors.New("the ffmpeg on this machine cannot make H.265 video")
}

func (t *tools) works(ctx context.Context, e encoder, ten bool) bool {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	a := append([]string{"-nostdin", "-v", "error"}, e.before()...)
	a = append(a, "-f", "lavfi", "-i", "testsrc2=s=640x360:r=24:d=0.5", "-vf", e.filter(ten, false), "-c:v", e.name)
	a = append(a, e.quality(Same, ten, 1)...)
	return exec.CommandContext(ctx, t.ffmpeg, append(a, "-f", "null", "-")...).Run() == nil
}

func (e encoder) before() []string {
	if e.device != "" {
		return []string{"-vaapi_device", e.device}
	}
	return nil
}

func (e encoder) filter(ten, laced bool) string {
	f := map[bool]string{false: "yuv420p", true: "yuv420p10le"}[ten]
	if e.card {
		f = map[bool]string{false: "nv12", true: "p010le"}[ten]
	}
	f = "format=" + f
	if laced {
		f = "bwdif=mode=send_frame," + f
	}
	if e.device != "" {
		f += ",hwupload"
	}
	return f
}

// quality holds the picture steady and lets the size follow. The numbers were chosen by looking, see TestLooks.
func (e encoder) quality(level string, ten bool, threads int) []string {
	small := level == Small
	pick := func(a, b string) string {
		if small {
			return b
		}
		return a
	}
	switch e.name {
	case "hevc_nvenc":
		return []string{"-preset", "p5", "-rc", "vbr", "-cq", pick("23", "29"), "-b:v", "0", "-profile:v", map[bool]string{false: "main", true: "main10"}[ten]}
	case "hevc_vaapi":
		return []string{"-rc_mode", "CQP", "-qp", pick("23", "28")}
	case "hevc_qsv":
		return []string{"-preset", "slow", "-global_quality", pick("23", "28")}
	}
	return []string{"-preset", "medium", "-crf", pick("21", "26"), "-x265-params", "log-level=error:pools=" + strconv.Itoa(threads)}
}

func Look(ctx context.Context) Studio {
	t, err := look(ctx)
	if err != nil {
		return Studio{Why: err.Error()}
	}
	return Studio{Ready: true, With: t.enc.says, Card: t.enc.card}
}

// half the machine at most: it is somebody's media server first.
func half() int { return max(1, runtime.NumCPU()/2) }

// Held is a process that can be told to wait.
type Held struct {
	mu   sync.Mutex
	pid  int
	wait bool
}

func (h *Held) set(pid int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pid = pid; pid > 0 && h.wait {
		unix.Kill(pid, unix.SIGSTOP)
	}
}

func (h *Held) Pause(on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.wait = on; h.pid > 0 {
		unix.Kill(h.pid, map[bool]unix.Signal{true: unix.SIGSTOP, false: unix.SIGCONT}[on])
	}
}

func (h *Held) Paused() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.wait }

// careful puts limits before every file that is read. What calls itself a film could be a playlist naming other files on
// this machine, and their contents would end up in the picture. So only real containers, and only the file itself.
func careful(args []string) (out []string) {
	for _, a := range args {
		if a == "-i" {
			out = append(out, "-protocol_whitelist", "file", "-format_whitelist", "matroska,webm,mov,mp4,m4a,3gp,3g2,mj2,avi,mpegts,mpeg,mpegvideo,asf,flv,ogg")
		}
		out = append(out, a)
	}
	return
}

// run starts one program at the very back of the queue for processor and disk, and takes it down with us.
func run(ctx context.Context, h *Held, out io.Writer, files []*os.File, prog string, args ...string) error {
	done := make(chan error, 1)
	go func() {
		// Priority belongs to a thread on Linux, and what a thread starts takes it over. This one is given up for it:
		// it stays until the program ends, because the program is also told to end with it, and then it is thrown away.
		runtime.LockOSThread()
		unix.Setpriority(unix.PRIO_PROCESS, 0, 19)
		unix.Syscall(unix.SYS_IOPRIO_SET, 1, 0, 3<<13) // idle: only when nobody else wants the disk
		c := exec.Command(prog, careful(args)...)
		c.ExtraFiles, c.Stdout = files, out
		c.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
		c.Env = append(os.Environ(), "LC_ALL=C", "AV_LOG_FORCE_NOCOLOR=1")
		said := &tail{}
		c.Stderr = said
		if err := c.Start(); err != nil {
			done <- err
			return
		}
		if h != nil {
			h.set(c.Process.Pid)
		}
		ended := make(chan struct{})
		go func() {
			select {
			case <-ctx.Done():
				c.Process.Kill() // a stopped process dies of this too
			case <-ended:
			}
		}()
		err := c.Wait()
		close(ended)
		if h != nil {
			h.set(0)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		} else if err != nil {
			err = fmt.Errorf("ffmpeg could not do it: %s", said.last(err.Error()))
		} else if out == nil && said.b.Len() > 0 {
			err = Complaint{strings.TrimSpace(said.b.String())}
		}
		done <- err
	}()
	return <-done
}

// Complaint is said by a program that finished anyway.
type Complaint struct{ Text string }

func (c Complaint) Error() string { return c.Text[strings.LastIndex(c.Text, "\n")+1:] }

// tail keeps the end of what a program says.
type tail struct{ b bytes.Buffer }

func (t *tail) Write(p []byte) (int, error) {
	if t.b.Len() > 64<<10 {
		t.b.Next(32 << 10)
	}
	return t.b.Write(p)
}

func (t *tail) last(or string) string {
	ls := strings.Split(strings.TrimSpace(t.b.String()), "\n")
	s := strings.TrimSpace(ls[len(ls)-1])
	if s == "" {
		return or
	}
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// fd is how a child sees the n-th file it was given.
func fd(n int) string { return "/proc/self/fd/" + strconv.Itoa(3+n) }

// Job is one file being made smaller. Everything it shows is safe to read while it runs.
type Job struct {
	Held
	mu     sync.Mutex
	part   string
	share  float64
	cancel context.CancelFunc
}

func (j *Job) Now() (part string, share float64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.part, j.share
}
func (j *Job) at(part string, share float64) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.part, j.share = part, min(max(share, 0), 1)
}

// Suits says whether a file's name can stay when it is made smaller, and what kind of file it has to be otherwise.
func Suits(name string) (kind string, keep bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mkv":
		return "matroska", true
	case ".mp4", ".m4v":
		return "mp4", true
	}
	return "matroska", false
}

// video builds what every encode here has in common.
func (t *tools) video(i *Info, level string, threads int) []string {
	e, ten := t.enc, i.Deep && t.enc.ten
	a := []string{"-c:V:0", e.name, "-filter:V:0", e.filter(ten, i.Laced)}
	q := e.quality(level, ten, threads)
	if e.name == "libx265" && i.Master != "" {
		q[len(q)-1] += ":hdr10=1:" + i.Master
	}
	a = append(a, q...)
	if e.card { // some cards write their own headers into the film. The file has to carry those, not the promised ones.
		a = append(a, "-bsf:V:0", "extract_extradata")
	}
	for k, v := range map[string]string{"-color_primaries:V:0": i.V.Primaries, "-color_trc:V:0": i.V.Transfer, "-colorspace:V:0": i.V.Space, "-color_range:V:0": i.V.Range} {
		if v != "" && v != "unknown" {
			a = append(a, k, v)
		}
	}
	return a
}

func (t *tools) timing() []string { // frames keep the moments they had
	if t.major < 6 {
		return []string{"-vsync", "passthrough"}
	}
	return []string{"-fps_mode", "passthrough"}
}

// Make writes a smaller version of in to out, then checks it. The original is only ever read.
func Make(ctx context.Context, j *Job, in, out *os.File, name, level string) error {
	t, err := look(ctx)
	if err != nil {
		return err
	}
	i, err := t.probe(ctx, in)
	if err != nil {
		return err
	}
	if why := i.Refuse(t.enc.ten); why != "" {
		return errors.New(why)
	}
	kind, _ := Suits(name)
	a := append([]string{"-nostdin", "-hide_banner", "-v", "error", "-nostats", "-progress", "pipe:1", "-y"}, t.enc.before()...)
	a = append(a, "-threads", strconv.Itoa(half()), "-i", fd(0), "-map", "0", "-map", "-0:d", "-ignore_unknown", "-c", "copy", "-map_metadata", "0", "-map_chapters", "0")
	a = append(a, t.video(i, level, half())...)
	a = append(a, t.timing()...)
	for _, s := range []string{"BPS", "BPS-eng", "NUMBER_OF_BYTES", "NUMBER_OF_BYTES-eng", "NUMBER_OF_FRAMES", "NUMBER_OF_FRAMES-eng"} { // what the old picture measured
		a = append(a, "-metadata:s:V:0", s+"=")
	}
	for n, s := range i.Streams { // ffmpeg has its own ideas about which track comes first, and they are not the owner's
		a = append(a, "-disposition:"+strconv.Itoa(n), s.flags())
	}
	a = append(a, "-max_muxing_queue_size", "9999")
	if kind == "mp4" {
		a = append(a, "-tag:V:0", "hvc1", "-movflags", "+faststart")
	}
	a = append(a, "-f", kind, fd(1))
	was, err := in.Stat()
	if err != nil {
		return err
	}
	j.at("pressing", 0)
	inner, give := context.WithCancelCause(ctx)
	defer give(nil)
	w := follow(func(k string, n float64) {
		switch {
		case k == "out_time_us" && i.Length > 0:
			j.at("pressing", n/1e6/i.Length)
		case k == "total_size" && int64(n) >= was.Size():
			give(ErrNoGain)
		}
	})
	err = run(inner, &j.Held, w, []*os.File{in, out}, t.ffmpeg, a...)
	w.Close()
	if err != nil {
		if e := context.Cause(inner); e != nil {
			return e
		}
		return err
	}
	if now, err := out.Stat(); err != nil {
		return err
	} else if now.Size() >= was.Size() {
		return ErrNoGain
	}
	if err := out.Sync(); err != nil {
		return err
	}
	j.at("checking", 0)
	return t.check(ctx, j, in, out, i)
}

// follow reads what ffmpeg says about how far it is.
func follow(f func(key string, n float64)) *io.PipeWriter {
	r, w := io.Pipe()
	go func() {
		s := bufio.NewScanner(r)
		for s.Scan() {
			k, v, _ := strings.Cut(s.Text(), "=")
			if n, err := strconv.ParseFloat(v, 64); err == nil {
				f(k, n)
			}
		}
		io.Copy(io.Discard, r)
	}()
	return w
}

// check holds the new file against the old one. Whatever was not meant to change has to be there, to the packet.
func (t *tools) check(ctx context.Context, j *Job, in, out *os.File, was *Info) error {
	now, err := t.probe(ctx, out)
	if err != nil {
		return fmt.Errorf("the new file cannot be read: %w", err)
	}
	if err := differs(was, now); err != nil {
		return err
	}
	a, err := t.packets(ctx, j, in)
	if err != nil {
		return err
	}
	j.at("checking", .15)
	b, err := t.packets(ctx, j, out)
	if err != nil {
		return err
	}
	j.at("checking", .2)
	for n, s := range was.Streams {
		x, y := a[s.Index], b[now.Streams[n].Index]
		if s.Kind == "video" && s.Index == was.V.Index {
			if y < x-max(3, x/200) {
				return fmt.Errorf("the new file has %d pictures and the old one %d", y, x)
			}
		} else if x != y && s.Kind != "attachment" {
			return fmt.Errorf("its %s did not come across whole", s.says())
		}
	}
	// Then watch both side by side to the end. A file that opens can be broken in the middle, and a graphics card
	// can write a whole film of green blocks that every player calls fine.
	like, err := t.alike(ctx, &j.Held, out, in, was.Laced, func(at float64) { j.at("checking", .2+.8*at/was.Length) })
	if err != nil {
		return err
	}
	if like < .8 {
		return errors.New("the picture does not look enough like the old one")
	}
	j.at("checking", 1)
	return nil
}

var seen = regexp.MustCompile(`^n:(\d+) .*All:([0-9.]+)`)

// alike plays two files next to each other and says how close they stay: 1 is the same picture. It is an error if any
// one stretch is something else altogether, however good the rest.
func (t *tools) alike(ctx context.Context, h *Held, a, b *os.File, laced bool, at func(secs float64)) (float64, error) {
	args := []string{"-nostdin", "-hide_banner", "-v", "error", "-nostats", "-progress", "pipe:1"}
	for n := range 2 {
		args = append(args, "-threads", strconv.Itoa(half()), "-i", fd(n))
	}
	old := "null"
	if laced {
		old = "bwdif=mode=send_frame"
	}
	// Paired by the moment they are shown. The nudge is less than a frame: containers round time differently.
	args = append(args, "-lavfi", "[0:V:0]setpts=PTS-STARTPTS+0.01/TB[a];[1:V:0]"+old+",setpts=PTS-STARTPTS[b];[a][b]ssim=stats_file=-", "-an", "-sn", "-dn", "-f", "null", "-")
	var sum, last float64
	var count int
	var recent []float64
	bad := -1.0
	r, w := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		s := bufio.NewScanner(r)
		for s.Scan() {
			if m := seen.FindStringSubmatch(s.Text()); m != nil {
				v, _ := strconv.ParseFloat(m[2], 64)
				sum, count, recent = sum+v, count+1, append(recent, v)
				if len(recent) > 24 {
					recent = recent[1:]
				}
				mean := 0.0
				for _, x := range recent {
					mean += x / float64(len(recent))
				}
				if len(recent) == 24 && mean < .5 && bad < 0 {
					bad = last
				}
			} else if v, ok := strings.CutPrefix(s.Text(), "out_time_us="); ok {
				if n, err := strconv.ParseFloat(v, 64); err == nil {
					if last = n / 1e6; at != nil {
						at(last)
					}
				}
			}
		}
		io.Copy(io.Discard, r)
	}()
	err := run(ctx, h, w, []*os.File{a, b}, t.ffmpeg, args...)
	w.Close()
	<-done
	switch {
	case err != nil:
		return 0, fmt.Errorf("the new file does not play to the end: %w", err)
	case count == 0:
		return 0, errors.New("the two pictures could not be compared")
	case bad >= 0:
		return 0, fmt.Errorf("the picture is not the same film around %s in", time.Duration(bad*float64(time.Second)).Round(time.Second))
	}
	return sum / float64(count), nil
}

// Taste is what a short try at a file says about the whole of it.
type Taste struct {
	Size   int64    `json:"size"` // likely
	Secs   float64  `json:"secs"` // likely time, checking included
	Length float64  `json:"length"`
	Like   float64  `json:"like"` // how close the picture stays, 1 is the same
	Loses  []string `json:"loses,omitempty"`
	Refuse string   `json:"refuse,omitempty"`
	With   string   `json:"with"`
	Codec  string   `json:"codec"`
	Sound  int      `json:"sound"`
	Subs   int      `json:"subs"`
	Before []byte   `json:"before,omitempty"` // the same moment, as it is and as it would be
	After  []byte   `json:"after,omitempty"`
}

// Try makes a few seconds from three places smaller, for real, in a folder of its own. dir is removed by the caller.
func Try(ctx context.Context, in *os.File, size int64, level, dir string) (*Taste, error) {
	t, err := look(ctx)
	if err != nil {
		return nil, err
	}
	i, err := t.probe(ctx, in)
	if err != nil {
		return nil, err
	}
	o := &Taste{Length: i.Length, With: t.enc.says, Codec: i.V.Codec, Loses: i.loses(), Refuse: i.Refuse(t.enc.ten)}
	for _, s := range i.Streams {
		switch s.Kind {
		case "audio":
			o.Sound++
		case "subtitle":
			o.Subs++
		}
	}
	if o.Refuse != "" {
		return o, nil
	}
	const secs = 8.0
	from := []float64{.2, .5, .8}
	if i.Length < 4*secs {
		from = []float64{0}
	}
	var had, has int64
	var spent time.Duration
	var tried, like float64
	for n, p := range from {
		one, err := func() (err error) {
			a, err := os.Create(filepath.Join(dir, "a.mkv"))
			if err != nil {
				return err
			}
			defer a.Close()
			b, err := os.Create(filepath.Join(dir, "b.mkv"))
			if err != nil {
				return err
			}
			defer b.Close()
			long := strconv.FormatFloat(secs, 'f', 0, 64)
			if err := quiet(run(ctx, nil, nil, []*os.File{in, a}, t.ffmpeg, "-nostdin", "-v", "error", "-y", "-ss", strconv.FormatFloat(i.Length*p, 'f', 3, 64), "-i", fd(0), "-t", long, "-map", "0:V:0", "-map", "0:a?", "-c", "copy", "-f", "matroska", fd(1))); err != nil {
				return err
			}
			args := append([]string{"-nostdin", "-v", "error", "-y"}, t.enc.before()...)
			args = append(args, "-threads", strconv.Itoa(half()), "-i", fd(0), "-map", "0", "-c", "copy")
			args = append(append(args, t.video(i, level, half())...), t.timing()...)
			t0 := time.Now()
			if err := quiet(run(ctx, nil, nil, []*os.File{a, b}, t.ffmpeg, append(args, "-f", "matroska", fd(1))...)); err != nil {
				return err
			}
			x, _ := a.Stat()
			y, _ := b.Stat()
			had, has = had+x.Size(), has+y.Size()
			cut, err := t.probe(ctx, a)
			if err != nil {
				return err
			}
			tried += cut.Length
			s, err := t.alike(ctx, nil, b, a, i.Laced, nil)
			if err != nil {
				return err
			}
			like += s
			spent += time.Since(t0)
			if n == len(from)/2 {
				if o.Before, err = t.still(ctx, a, cut.Length/2); err == nil {
					o.After, err = t.still(ctx, b, cut.Length/2)
				}
			}
			return err
		}(), error(nil)
		if err == nil {
			err = one
		}
		if err != nil {
			return nil, err
		}
	}
	if had == 0 || tried == 0 {
		return nil, errors.New("nothing could be read from the middle of it")
	}
	o.Size = int64(float64(size) * float64(has) / float64(had))
	o.Secs = spent.Seconds() / tried * i.Length // making and checking
	o.Like = like / float64(len(from))
	return o, nil
}

func quiet(err error) error { // a warning about a cut piece says nothing about the file
	if errors.As(err, new(Complaint)) {
		return nil
	}
	return err
}

func (t *tools) still(ctx context.Context, f *os.File, at float64) ([]byte, error) {
	var b bytes.Buffer
	err := run(ctx, nil, &b, []*os.File{f}, t.ffmpeg, "-nostdin", "-v", "error", "-ss", strconv.FormatFloat(at, 'f', 3, 64), "-i", fd(0), "-map", "0:V:0", "-frames:v", "1", "-vf", "scale='min(1280,iw)':-2,format=yuvj420p", "-q:v", "3", "-f", "mjpeg", "pipe:1")
	return b.Bytes(), err
}
