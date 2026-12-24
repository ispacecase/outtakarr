package press

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

type Stream struct {
	Index     int    `json:"index"`
	Kind      string `json:"codec_type"`
	Codec     string `json:"codec_name"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Channels  int    `json:"channels"`
	Pix       string `json:"pix_fmt"`
	Field     string `json:"field_order"`
	Primaries string `json:"color_primaries"`
	Transfer  string `json:"color_transfer"`
	Space     string `json:"color_space"`
	Range     string `json:"color_range"`
	Packets   string `json:"nb_read_packets"`
	Tags      map[string]string
	Is        map[string]int `json:"disposition"`
	Side      []side         `json:"side_data_list"`
}

type side struct {
	Type    string          `json:"side_data_type"`
	Profile int             `json:"dv_profile"`
	Compat  int             `json:"dv_bl_signal_compatibility_id"`
	RX      string          `json:"red_x"`
	RY      string          `json:"red_y"`
	GX      string          `json:"green_x"`
	GY      string          `json:"green_y"`
	BX      string          `json:"blue_x"`
	BY      string          `json:"blue_y"`
	WX      string          `json:"white_point_x"`
	WY      string          `json:"white_point_y"`
	Min     string          `json:"min_luminance"`
	Max     string          `json:"max_luminance"`
	CLL     json.RawMessage `json:"max_content"`
	FALL    json.RawMessage `json:"max_average"`
}

func (s *Stream) says() string {
	k := map[string]string{"audio": "sound", "subtitle": "subtitles"}[s.Kind]
	if k == "" {
		k = s.Kind
	}
	if l := s.Tags["language"]; l != "" && l != "und" {
		k += " (" + l + ")"
	}
	return k
}

// flags are what a player goes by when it picks a track.
func (s *Stream) flags() string {
	var on []string
	for _, k := range slices.Sorted(maps.Keys(s.Is)) {
		if s.Is[k] != 0 {
			on = append(on, k)
		}
	}
	if len(on) == 0 {
		return "0"
	}
	return strings.Join(on, "+")
}

type Info struct {
	Streams  []*Stream
	V        *Stream // the film itself, not a cover picture
	Length   float64
	Chapters int
	Deep     bool // ten bits per color
	Laced    bool
	HDR      bool
	Master   string // how bright its makers' screen was, the way x265 wants to hear it
	dolby    *side
	plus     bool // HDR10+
}

func (t *tools) ask(ctx context.Context, f *os.File, args ...string) ([]byte, error) {
	var b bytes.Buffer
	err := run(ctx, nil, &b, []*os.File{f}, t.ffprobe, append(append([]string{"-v", "error", "-of", "json"}, args...), "-i", fd(0))...)
	return b.Bytes(), err
}

func (t *tools) probe(ctx context.Context, f *os.File) (*Info, error) {
	b, err := t.ask(ctx, f, "-show_streams", "-show_format", "-show_chapters")
	if err != nil {
		return nil, err
	}
	var x struct {
		Streams  []*Stream
		Chapters []json.RawMessage
		Format   struct{ Duration string }
	}
	if err := json.Unmarshal(b, &x); err != nil {
		return nil, err
	}
	i := &Info{Chapters: len(x.Chapters)}
	i.Length, _ = strconv.ParseFloat(x.Format.Duration, 64)
	for _, s := range x.Streams {
		if s.Kind == "data" || s.Kind == "" { // timecodes and the like, which most containers do not keep
			continue
		}
		i.Streams = append(i.Streams, s)
		if s.Kind == "video" && s.Is["attached_pic"] == 0 && i.V == nil {
			i.V = s
		}
	}
	if i.V == nil || i.Length <= 0 || i.V.Width == 0 {
		return nil, errors.New("there is no video in it that can be read")
	}
	i.Deep = strings.Contains(i.V.Pix, "10") || strings.Contains(i.V.Pix, "12")
	i.Laced = slices.Contains([]string{"tt", "bb", "tb", "bt"}, i.V.Field)
	i.HDR = i.V.Transfer == "smpte2084" || i.V.Transfer == "arib-std-b67"
	sides := i.V.Side
	if i.HDR { // the rest is only said by the pictures themselves
		if b, err := t.ask(ctx, f, "-select_streams", "V:0", "-read_intervals", "%+#1", "-show_frames"); err == nil {
			var y struct {
				Frames []struct {
					Side []side `json:"side_data_list"`
				}
			}
			if json.Unmarshal(b, &y) == nil && len(y.Frames) > 0 {
				sides = append(sides, y.Frames[0].Side...)
			}
		}
	}
	for n, s := range sides {
		switch {
		case strings.HasPrefix(s.Type, "DOVI") || strings.HasPrefix(s.Type, "Dolby"):
			if i.dolby == nil || s.Profile > 0 {
				i.dolby = &sides[n]
			}
		case strings.Contains(s.Type, "2094-40") || strings.Contains(s.Type, "HDR10+"):
			i.plus = true
		case strings.HasPrefix(s.Type, "Mastering display") && s.Max != "" && !strings.Contains(i.Master, "master-display"):
			i.Master = strings.Trim(i.Master+fmt.Sprintf(":master-display=G(%d,%d)B(%d,%d)R(%d,%d)WP(%d,%d)L(%d,%d)", frac(s.GX, 5e4), frac(s.GY, 5e4), frac(s.BX, 5e4), frac(s.BY, 5e4), frac(s.RX, 5e4), frac(s.RY, 5e4), frac(s.WX, 5e4), frac(s.WY, 5e4), frac(s.Max, 1e4), frac(s.Min, 1e4)), ":")
		case strings.HasPrefix(s.Type, "Content light") && !strings.Contains(i.Master, "max-cll"):
			i.Master = strings.Trim(i.Master+":max-cll="+strings.Trim(string(s.CLL), `"`)+"\\,"+strings.Trim(string(s.FALL), `"`), ":")
		}
	}
	i.Master = strings.ReplaceAll(i.Master, `\,`, ",")
	return i, nil
}

// frac reads "34000/50000" in units of one part in k.
func frac(s string, k float64) int {
	a, b, _ := strings.Cut(s, "/")
	x, _ := strconv.ParseFloat(a, 64)
	y, err := strconv.ParseFloat(b, 64)
	if err != nil || y == 0 {
		y = 1
	}
	return int(math.Round(x / y * k))
}

// Refuse names what makes a file one to leave alone.
func (i *Info) Refuse(ten bool) string {
	switch {
	case i.dolby != nil && i.dolby.Profile == 5:
		return "It is Dolby Vision without an ordinary picture underneath, and would come out in the wrong colors."
	case i.HDR && !i.Deep || i.HDR && !ten:
		return "Its bright and dark colors (HDR) could not be kept on this machine."
	}
	return ""
}

func (i *Info) loses() (out []string) {
	if i.dolby != nil {
		out = append(out, "Dolby Vision goes. The ordinary HDR picture stays.")
	}
	if i.plus {
		out = append(out, "HDR10+ goes. The ordinary HDR picture stays.")
	}
	if i.Laced {
		out = append(out, "Its interlaced picture is turned into a normal one.")
	}
	return
}

// differs names the first thing that should be the same in both and is not.
func differs(a, b *Info) error {
	if len(a.Streams) != len(b.Streams) {
		return fmt.Errorf("the new file has %d tracks and the old one %d", len(b.Streams), len(a.Streams))
	}
	for n, s := range a.Streams {
		t := b.Streams[n]
		film := s == a.V
		switch {
		case s.Kind != t.Kind, !film && s.Codec != t.Codec:
			return fmt.Errorf("its %s became something else", s.says())
		case s.Channels != t.Channels, s.Kind != "video" && lang(s) != lang(t):
			return fmt.Errorf("its %s is not the same", s.says())
		case s.Kind != "video" && s.Tags["title"] != t.Tags["title"], s.Is["default"] != t.Is["default"] && s.Kind != "video", s.Is["forced"] != t.Is["forced"]:
			return fmt.Errorf("its %s lost its name or its place", s.says())
		case film && t != b.V:
			return errors.New("the film is not where it was in the file")
		case film && (s.Width != t.Width || s.Height != t.Height):
			return fmt.Errorf("the picture is %d by %d and was %d by %d", t.Width, t.Height, s.Width, s.Height)
		}
	}
	switch {
	case math.Abs(a.Length-b.Length) > max(1.5, a.Length*.002):
		return fmt.Errorf("the new file runs %.0f seconds and the old one %.0f", b.Length, a.Length)
	case a.Chapters != b.Chapters:
		return errors.New("its chapters did not come across")
	case a.HDR && (a.V.Transfer != b.V.Transfer || a.V.Primaries != b.V.Primaries):
		return errors.New("it lost its HDR colors")
	case strings.Contains(a.Master, "master-display") && !strings.Contains(b.Master, "master-display"):
		return errors.New("it lost what HDR screens need to know about it")
	case a.Deep && !b.Deep:
		return errors.New("it lost some of its color depth")
	}
	return nil
}

func lang(s *Stream) string {
	if l := s.Tags["language"]; l != "und" {
		return l
	}
	return ""
}

func (t *tools) packets(ctx context.Context, j *Job, f *os.File) (map[int]int, error) {
	var b bytes.Buffer
	if err := run(ctx, &j.Held, &b, []*os.File{f}, t.ffprobe, "-v", "error", "-of", "json", "-count_packets", "-show_entries", "stream=index,nb_read_packets", "-i", fd(0)); err != nil {
		return nil, err
	}
	var x struct{ Streams []*Stream }
	if err := json.Unmarshal(b.Bytes(), &x); err != nil {
		return nil, err
	}
	out := map[int]int{}
	for _, s := range x.Streams {
		out[s.Index], _ = strconv.Atoi(s.Packets)
	}
	return out, nil
}
