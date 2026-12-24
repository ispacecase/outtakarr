package demo

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"strings"

	"github.com/ispacecase/reclaimarr/internal/adapter"
)

// Nobody made posters for films that do not exist, so the demo paints its own: a scene picked from the words in
// the title, a palette, and a little film grain.
type rgb [3]float64

func hex(n uint32) rgb {
	return rgb{float64(n>>16) / 255, float64(n>>8&255) / 255, float64(n&255) / 255}
}
func mix(a, b rgb, t float64) rgb {
	t = min(1, max(0, t))
	return rgb{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// edge is 0 before a, 1 after b, and soft in between.
func edge(a, b, x float64) float64         { t := min(1, max(0, (x-a)/(b-a))); return t * t * (3 - 2*t) }
func under(line, y float64) float64        { return edge(line-.0025, line+.0025, y) }
func disc(x, y, cx, cy, r float64) float64 { return 1 - edge(r-.003, r+.003, math.Hypot(x-cx, y-cy)) }
func box(x, y, l, t, r, b float64) float64 {
	return edge(l-.002, l+.002, x) * (1 - edge(r-.002, r+.002, x)) * edge(t-.002, t+.002, y) * (1 - edge(b-.002, b+.002, y))
}
func hash(x, y float64) float64 {
	v := math.Sin(x*127.1+y*311.7) * 43758.5453
	return v - math.Floor(v)
}
func noise(x float64) float64 {
	i := math.Floor(x)
	return hash(i, 1) + (hash(i+1, 1)-hash(i, 1))*edge(0, 1, x-i)
}
func ridge(x float64) float64 {
	return noise(x)*.55 + noise(x*2.1+9)*.28 + noise(x*4.7+3)*.12 + noise(x*13)*.05
}

// person is a small standing figure, feet at y.
func person(x, y, cx, feet, tall float64) float64 {
	head := disc(x, y, cx, feet-tall*.9, tall*.095)
	w := tall * (.12 + .06*edge(feet-tall*.8, feet-tall*.3, y))
	coat := box(x, y, cx-w, feet-tall*.79, cx+w, feet-tall*.24)
	legs := max(box(x, y, cx-tall*.1, feet-tall*.3, cx-tall*.02, feet), box(x, y, cx+tall*.02, feet-tall*.3, cx+tall*.1, feet))
	return max(head, coat, legs)
}

// Each palette runs sky, glow, light, middle ground, dark.
var palettes = [][5]rgb{
	{hex(0x1D3A4A), hex(0xE9A15F), hex(0xFBE3B4), hex(0x2F5563), hex(0x0E1D27)},
	{hex(0x6B2D3A), hex(0xE98A5B), hex(0xF9D8A8), hex(0x7F3B3F), hex(0x210F18)},
	{hex(0x14213D), hex(0x4F6D8F), hex(0xF0E6CF), hex(0x26395C), hex(0x090F1E)},
	{hex(0xC9B79A), hex(0xEFE1C4), hex(0xB4412C), hex(0x8D8468), hex(0x2C2A26)},
	{hex(0x24453B), hex(0x9DB58A), hex(0xF1EBC5), hex(0x3C6552), hex(0x0D1D19)},
	{hex(0x3B2A55), hex(0xD0708A), hex(0xFFD9B8), hex(0x5A3D70), hex(0x150E24)},
	{hex(0x8FA9B3), hex(0xDCE3DF), hex(0xF7F3E6), hex(0x5F7C88), hex(0x1F2D35)},
	{hex(0xA8431F), hex(0xF0A63C), hex(0xFFE6A6), hex(0x7C2D18), hex(0x240D0A)},
	{hex(0x0F4C5C), hex(0x6FB1A8), hex(0xF6E8C8), hex(0x1E6470), hex(0x08222B)},
	{hex(0x2B2B33), hex(0x8D8A8E), hex(0xEFEDE6), hex(0x4A4A55), hex(0x101015)},
	{hex(0x743C1E), hex(0xD9B073), hex(0xF8EBCB), hex(0x91592F), hex(0x26150C)},
	{hex(0x3E5C94), hex(0xF2B7A0), hex(0xFFF0DA), hex(0x5974A3), hex(0x141F3B)},
}

type scene func(x, y float64, p [5]rgb, s [4]float64) rgb // x runs 0 to 1, y 0 to 1.5, s is four throws of the dice

var scenes = map[string]scene{
	"sea": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		hz, cx := .86+s[0]*.12, .25+s[1]*.5
		bx := x - (cx + .24 - s[1]*.48)
		if y < hz {
			c := mix(p[0], p[1], math.Pow(y/hz, 1.8))
			c = mix(c, p[2], disc(x, y, cx, hz-.1-s[2]*.3, .1+s[3]*.07))
			sail := max(edge(0, .003, bx-.004)*under(hz-.13+bx*1.7, y), edge(0, .003, -bx-.004)*under(hz-.1-bx*2.2, y))
			return mix(c, p[4], sail*(1-under(hz-.014, y)))
		}
		d := (y - hz) / (1.5 - hz)
		c := mix(mix(p[1], p[3], .55), p[4], math.Pow(d, .6))
		wob := math.Sin(y*(160-90*d)+math.Sin(x*9+y*20)*1.4) * (.5 + .5*noise(x*8+y*50))
		c = mix(c, p[2], edge(.1, .5, wob)*edge(.13+d*.2, .02, math.Abs(x-cx))*(.9-.5*d))
		hull := box(bx, y, -.045+max(0, y-hz)*.5, hz-.01, .05-max(0, y-hz)*.6, hz+.018)
		return mix(c, p[4], hull)
	},
	"peaks": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(p[0], p[1], y/.95)
		c = mix(c, p[2], disc(x, y, .3+s[1]*.45, .35+s[0]*.2, .09+s[2]*.06))
		for i := range 5 {
			f := float64(i)
			line := .62 + f*.17 - ridge(x*(1.6+f*.7)+f*17+s[3]*40)*(.42-f*.05)
			k := mix(mix(p[1], p[3], .35+f*.22), p[4], f*.25)
			c = mix(c, mix(k, p[1], .5*edge(0, .4, y-line)*(1-f*.2)), under(line, y))
		}
		return mix(c, p[4], person(x, y, .2+s[2]*.6, 1.34, .075))
	},
	"city": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(p[0], p[1], math.Pow(y/1.2, 1.5))
		c = mix(c, p[2], .95*disc(x, y, .2+s[0]*.6, .3+s[1]*.15, .085))
		for i := range 3 {
			f := float64(i)
			w := .085 + f*.035
			col := math.Floor((x + s[2] + f*.37) / w)
			top := .55 + f*.2 + hash(col, f+3)*.34
			in := under(top, y)
			c = mix(c, mix(p[3], p[4], f*.5), in)
			gx, gy := (x+s[2]+f*.37)/w-col, math.Mod(y, .034)/.034
			wx := math.Mod(gx*(3+f), 1)
			lit := hash(col*7+math.Floor(gx*(3+f)), math.Floor(y/.034)+f*31)
			if lit > .72 && gy > .3 && gy < .75 && wx > .28 && wx < .74 && y > top+.03 {
				c = mix(c, p[2], .85*in)
			}
		}
		return c
	},
	"road": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		hz := .78 + s[0]*.1
		if y < hz {
			c := mix(p[0], p[1], math.Pow(y/hz, 1.6))
			c = mix(c, p[2], disc(x, y, .5, hz-.03, .2+s[1]*.08))
			return mix(c, p[3], under(hz-.02-ridge(x*3+s[2]*30)*.1, y))
		}
		d := (y - hz) / (1.5 - hz)
		bend := (s[3] - .5) * .5 * math.Pow(1-d, 2)
		half := .012 + d*.42
		c := mix(p[3], mix(p[3], p[4], .55), d)
		off := math.Abs(x - .5 - bend)
		c = mix(c, p[4], 1-edge(half-.004, half+.004, off))
		if math.Mod(1/(d+.09), 1.1) < .55 {
			c = mix(c, p[2], 1-edge(half*.03, half*.03+.003, off))
		}
		return c
	},
	"trees": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(mix(p[1], p[2], .5), p[1], y)
		c = mix(c, p[2], .9*disc(x, y, .5+(s[0]-.5)*.5, .5, .15))
		for i := range 4 {
			f := float64(i)
			w := .2 - f*-.03
			cell := math.Floor(x/w + f*.4 + s[1])
			mid := (cell + .5 + (hash(cell, f)-.5)*.6 - f*.4 - s[1]) * w
			th := .008 + f*.011 + .004*noise(y*5+cell)
			lean := (hash(cell, f+9) - .5) * .06 * y
			k := mix(p[1], mix(p[3], p[4], f*.33), .3+f*.23)
			c = mix(c, k, 1-edge(th-.003, th+.003, math.Abs(x-mid-lean)))
			c = mix(c, k, under(1.02+f*.12+noise(x*6+f*5)*.06, y))
		}
		return mix(c, p[4], person(x, y, .5+(s[0]-.5)*.5, 1.2, .16))
	},
	"door": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(p[3], p[4], .35+.5*math.Hypot(x-.5, (y-.7)*.7))
		l, r := .36+(s[0]-.5)*.2, .6+(s[0]-.5)*.2
		fl := 1.02
		if y > fl {
			c = mix(p[4], p[3], .15)
			d := y - fl
			sk := d * (s[1] - .5) * .9
			beam := edge(l+sk-d*.25-.01, l+sk-d*.25+.01, x) * (1 - edge(r+sk+d*.25-.01, r+sk+d*.25+.01, x))
			c = mix(c, p[1], beam*(1-d*1.3))
		}
		c = mix(c, mix(p[2], p[1], (y-.4)*.9), box(x, y, l, .4, r, fl))
		mid := (l + r) / 2
		c = mix(c, p[4], person(x, y, mid, fl+.05, .36))
		if d := y - fl - .05; d > 0 {
			c = mix(c, p[4], (1-edge(.03+d*.08, .04+d*.09, math.Abs(x-mid-d*(s[1]-.5)*.9)))*.9)
		}
		return c
	},
	"space": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(p[4], p[0], y/2.4)
		if h := hash(math.Floor(x*170), math.Floor(y*170)); h > .994 {
			c = mix(c, p[2], (h-.994)*160)
		}
		cx, cy, r := .5+(s[0]-.5)*.5, 1.02+s[1]*.25, .42+s[2]*.2
		d := math.Hypot(x-cx, y-cy)
		c = mix(c, p[1], .5*math.Exp(-max(0, d-r)*16))
		band := mix(p[1], p[3], .5+.5*math.Sin((y+x*.25)*34+noise(x*5+y*7)*4))
		lit := edge(-.6, .9, ((x-cx)*-.6-(y-cy)*.8)/r)
		c = mix(c, mix(p[4], mix(band, p[2], .35*lit), lit), disc(x, y, cx, cy, r))
		return mix(c, p[2], disc(x, y, .2+s[3]*.6, .3, .035))
	},
	"rings": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c, cx, cy := p[1], .5, .72
		for i := 7; i >= 0; i-- {
			f := float64(i)
			o := .035 * (7 - f)
			k := []rgb{p[2], p[0], p[1], p[3]}[(i+int(s[1]*4))%4]
			c = mix(c, k, disc(x, y, cx+o*(s[2]-.5)*1.6, cy+o*(s[3]-.2), .07+f*.075))
		}
		return mix(c, p[4], person(x, y, cx+.245*(s[2]-.5)*1.6, cy+.245*(s[3]-.2)+.055, .1))
	},
	"blinds": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(p[3], p[4], y/1.5)
		k := y + (x-.5)*(.25+s[0]*.3)
		if y > .22 && y < 1.32 {
			c = mix(c, mix(p[2], p[1], y*.7), edge(.0, .12, math.Sin(k*62))*edge(.1, .16, x)*(1-edge(.84, .9, x)))
		}
		head := disc(x, y, .56, .72, .135)
		hat := max(box(x, y, .37, .625, .75, .65), box(x, y, .455, .5, .665, .64))
		body := under(.9+math.Pow(math.Abs(x-.56)*1.5, 2.4), y)
		return mix(c, p[4], max(head, hat, body))
	},
	"house": func(x, y float64, p [5]rgb, s [4]float64) rgb {
		c := mix(p[0], p[1], math.Pow(y/1.15, 1.3))
		for i := range 3 {
			f := float64(i)
			b := noise(x*(3+f*2)+f*11+s[1]*20)*.1 + .3 + f*.17
			c = mix(c, p[2], .35*edge(b, b+.02, y)*(1-edge(b+.03, b+.1, y)))
		}
		hill := 1.18 - .16*math.Exp(-math.Pow((x-.62+s[0]*.25)*2.6, 2))
		c = mix(c, mix(p[3], p[4], (y-hill)*2.2), under(hill, y))
		hx := .62 - s[0]*.25
		c = mix(c, p[4], max(box(x, y, hx-.07, .93, hx+.07, 1.04), under(.86+math.Abs(x-hx)*.75, y)*(1-under(.932, y)), box(x, y, hx+.03, .85, hx+.05, .93)))
		return mix(c, p[2], box(x, y, hx-.035, .965, hx-.005, 1.0))
	},
}

var about = []struct{ scene, words string }{
	{"sea", "harbor bay sea salt tide marseille water river reservoir fathom ferryman lighthouse drift drown swim island boat"},
	{"space", "orbit moon star jupiter north signal zero comet planet aurora light"},
	{"road", "road mile highway outbound northbound reckoning parking desert drive train rail luggage ticket bus reno motel nowhere"},
	{"trees", "orchard garden wood forest season bee moth understory weeds marigold autumn thaw feathers tomatoes"},
	{"peaks", "mountain hill ridge peak snow ice winter maps cartographer kingdom reservoir crown emperor"},
	{"house", "house home neighbors bell bakers county widow daughter bakery supper"},
	{"blinds", "alibi coroner forger night desk detective noir smoke lies money dust second clause penny pretender"},
	{"city", "city street avenue arcade hotel switchboard broadcast radio assembly office neon county undertow"},
	{"door", "stranger last understudy ghost interpreter sleepwalker room paper runner patience intermission theater ministry"},
}

func sceneFor(name string, r func(int) int) scene {
	low := strings.ToLower(name)
	for _, a := range about {
		for _, w := range strings.Fields(a.words) {
			if strings.Contains(low, w) {
				return scenes[a.scene]
			}
		}
	}
	return scenes[[]string{"rings", "door", "city", "peaks", "rings", "blinds"}[r(6)]]
}

func poster(name string) []byte {
	r := roll("poster " + name)
	for range 5 {
		r(7)
	}
	p, sc := palettes[r(len(palettes))], sceneFor(name, r)
	s := [4]float64{}
	for i := range s {
		s[i] = float64(r(1000)) / 1000
	}
	const w, h = 400, 600
	m := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u, v := (float64(x)+.5)/w, (float64(y)+.5)/w
			c := sc(u, v, p, s)
			g := (hash(float64(x), float64(y))-.5)*.05 - .16*math.Pow(math.Hypot(u-.5, (v-.75)/1.5)*1.3, 3)
			px := [3]uint8{}
			for i := range px {
				px[i] = uint8(255 * min(1, max(0, c[i]+g)))
			}
			m.SetRGBA(x, y, color.RGBA{px[0], px[1], px[2], 255})
		}
	}
	var b bytes.Buffer
	jpeg.Encode(&b, m, &jpeg.Options{Quality: 90})
	return b.Bytes()
}

func (s mg) Art(_ context.Context, id string) ([]byte, error) {
	s.w.mu.Lock()
	name := ""
	for _, t := range s.w.TitlesL {
		if t.Conn == s.id && t.ID == id {
			name = t.Name
		}
	}
	s.w.mu.Unlock()
	if name == "" {
		return nil, adapter.ErrUnsupported
	}
	return poster(name), nil
}
