package css

import (
	"math"
	"strconv"
	"strings"

	"golang.org/x/image/colornames"
)

// Color is an sRGB color. The zero value has A == 0 and means "no color",
// which is also what CSS "transparent" amounts to.
type Color struct{ R, G, B, A uint8 }

// RGB returns an opaque color.
func RGB(r, g, b uint8) Color { return Color{r, g, b, 255} }

// IsSet reports whether c is anything but fully transparent.
func (c Color) IsSet() bool { return c.A != 0 }

// ParseColor understands hex, rgb(), rgba(), hsl(), hsla() and named colors.
// ok is false if v is not a color at all.
func ParseColor(v string) (c Color, ok bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	if hex, found := strings.CutPrefix(v, "#"); found {
		return parseHex(hex)
	}
	if name, args, found := strings.Cut(v, "("); found {
		return parseFunc(strings.TrimSpace(name), strings.TrimSuffix(args, ")"))
	}
	switch v {
	case "transparent":
		return Color{}, true
	case "rebeccapurple":
		return RGB(0x66, 0x33, 0x99), true
	}
	if n, found := colornames.Map[v]; found {
		return RGB(n.R, n.G, n.B), true
	}
	return Color{}, false
}

// ParseLegacyColor reads bgcolor and <font color>, where "#" is optional.
func ParseLegacyColor(v string) (Color, bool) {
	if c, ok := ParseColor(v); ok {
		return c, true
	}
	return parseHex(strings.TrimSpace(v))
}

func parseHex(h string) (Color, bool) {
	if len(h) == 3 || len(h) == 4 {
		var long []byte
		for i := 0; i < len(h); i++ {
			long = append(long, h[i], h[i])
		}
		h = string(long)
	}
	if len(h) == 6 {
		h += "ff"
	}
	n, err := strconv.ParseUint(h, 16, 32)
	if err != nil || len(h) != 8 {
		return Color{}, false
	}
	return Color{uint8(n >> 24), uint8(n >> 16), uint8(n >> 8), uint8(n)}, true
}

func parseFunc(name, args string) (Color, bool) {
	f := strings.FieldsFunc(args, func(r rune) bool { return r == ',' || r == '/' || r == ' ' })
	if len(f) != 3 && len(f) != 4 {
		return Color{}, false
	}
	// num reads a number; percentages are scaled so that 100% is full.
	num := func(s string, full float64) float64 {
		s = strings.TrimSuffix(s, "deg")
		pct := strings.HasSuffix(s, "%")
		v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
		if err != nil || math.IsNaN(v) {
			return 0
		}
		if pct {
			v = v / 100 * full
		}
		return v
	}
	alpha := 1.0
	if len(f) == 4 {
		alpha = num(f[3], 1)
	}
	switch name {
	case "rgb", "rgba":
		return Color{to8(num(f[0], 255) / 255), to8(num(f[1], 255) / 255), to8(num(f[2], 255) / 255), to8(alpha)}, true
	case "hsl", "hsla":
		c := fromHSL(num(f[0], 360), num(f[1], 1), num(f[2], 1))
		c.A = to8(alpha)
		return c, true
	}
	return Color{}, false
}

func to8(f float64) uint8 { return uint8(math.Round(min(max(f, 0), 1) * 255)) }

// Over blends c on top of an opaque background.
func (c Color) Over(bg Color) Color {
	a := float64(c.A) / 255
	mix := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*a + float64(y)*(1-a))) }
	return RGB(mix(c.R, bg.R), mix(c.G, bg.G), mix(c.B, bg.B))
}

// Neutral reports whether c is a grey, give or take a slight tint.
func (c Color) Neutral() bool {
	return max(c.R, c.G, c.B)-min(c.R, c.G, c.B) < 20
}

// Luminance is the WCAG relative luminance, 0 for black to 1 for white.
func (c Color) Luminance() float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.04045 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// Contrast is the WCAG contrast ratio, from 1 (same) to 21 (black on white).
func Contrast(a, b Color) float64 {
	x, y := a.Luminance(), b.Luminance()
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// Readable returns fg with its lightness changed just enough to reach the
// wanted contrast on bg. Hue and saturation are kept, so a dark blue becomes
// a light blue and not grey.
func Readable(fg, bg Color, want float64) Color {
	if Contrast(fg, bg) >= want {
		return fg
	}
	h, s, l := fg.hsl()
	end := 0.0 // move towards black or white, whichever can contrast more
	if Contrast(RGB(255, 255, 255), bg) > Contrast(RGB(0, 0, 0), bg) {
		end = 1
	}
	near, far := l, end // invariant: far is readable (or the best there is)
	for range 12 {
		mid := (near + far) / 2
		if Contrast(fromHSL(h, s, mid), bg) >= want {
			far = mid
		} else {
			near = mid
		}
	}
	return fromHSL(h, s, far)
}

func (c Color) hsl() (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	hi, lo := max(r, g, b), min(r, g, b)
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	s = d / (1 - math.Abs(2*l-1))
	switch hi {
	case r:
		h = math.Mod((g-b)/d+6, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h * 60, s, l
}

func fromHSL(h, s, l float64) Color {
	s, l = min(max(s, 0), 1), min(max(l, 0), 1)
	h = math.Mod(math.Mod(h, 360)+360, 360) / 60
	c := (1 - math.Abs(2*l-1)) * s
	x := c * (1 - math.Abs(math.Mod(h, 2)-1))
	var r, g, b float64
	switch int(h) {
	case 0:
		r, g = c, x
	case 1:
		r, g = x, c
	case 2:
		g, b = c, x
	case 3:
		g, b = x, c
	case 4:
		r, b = x, c
	default:
		r, b = c, x
	}
	m := l - c/2
	return RGB(to8(r+m), to8(g+m), to8(b+m))
}
