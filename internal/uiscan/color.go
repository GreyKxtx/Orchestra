package uiscan

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// rgb is a colour that cannot be seen through.
type rgb [3]uint8

func (c rgb) String() string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// contrast is that of WCAG 2: from 1 to 21.
func contrast(a, b rgb) float64 {
	x, y := luminance(a), luminance(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

func luminance(c rgb) float64 {
	var l [3]float64
	for i, v := range c {
		if f := float64(v) / 255; f <= 0.04045 {
			l[i] = f / 12.92
		} else {
			l[i] = math.Pow((f+0.055)/1.055, 2.4)
		}
	}
	return 0.2126*l[0] + 0.7152*l[1] + 0.0722*l[2]
}

// parseColor reads a colour as CSS writes it. It is not one for what can be
// seen through, for what the page around decides, and for ways to write it
// that are not known here.
func parseColor(s string) (rgb, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if c, ok := names[s]; ok {
		return rgb{uint8(c >> 16), uint8(c >> 8), uint8(c)}, true
	}
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		return parseHex(hex)
	}
	name, rest, ok := strings.Cut(s, "(")
	rest, ends := strings.CutSuffix(rest, ")")
	if !ok || !ends || strings.ContainsAny(rest, "()") {
		return rgb{}, false
	}
	parts := strings.FieldsFunc(rest, func(r rune) bool { return r == ',' || r == '/' || r <= ' ' })
	if len(parts) < 3 || len(parts) > 4 || len(parts) == 4 && !strings.ContainsAny(rest, ",/") {
		return rgb{}, false
	}
	if len(parts) == 4 {
		if a, ok := amount(parts[3], 1); !ok || a < 0.999 {
			return rgb{}, false
		}
	}
	// What 100% is of each part; an angle has none.
	scale := map[string][3]float64{
		"rgb": {255, 255, 255}, "rgba": {255, 255, 255}, "hsl": {0, 1, 1}, "hsla": {0, 1, 1}, "hwb": {0, 1, 1}, "oklch": {1, 0.4, 0}, "oklab": {1, 0.4, 0.4},
	}[name]
	var v [3]float64
	for i, p := range parts[:3] {
		if scale[i] == 0 {
			v[i], ok = angle(p)
		} else {
			v[i], ok = amount(p, scale[i])
		}
		if !ok {
			return rgb{}, false
		}
	}
	switch name {
	case "rgb", "rgba":
		return rounded(v[0]/255, v[1]/255, v[2]/255), true
	case "hsl", "hsla":
		s, l := part(parts[1], v[1]), part(parts[2], v[2])
		c := (1 - math.Abs(2*l-1)) * s
		return hue(v[0], func(x float64) float64 { return x*c + l - c/2 }), true
	case "hwb":
		white, black := part(parts[1], v[1]), part(parts[2], v[2])
		if sum := white + black; sum >= 1 {
			return rounded(white/sum, white/sum, white/sum), true
		}
		return hue(v[0], func(x float64) float64 { return x*(1-white-black) + white }), true
	case "oklch":
		sin, cos := math.Sincos(v[2] * math.Pi / 180)
		return oklab(v[0], v[1]*cos, v[1]*sin), true
	case "oklab":
		return oklab(v[0], v[1], v[2]), true
	}
	return rgb{}, false
}

// part is a share of the whole; without commas "50" may stand for "50%".
func part(text string, v float64) float64 {
	if !strings.HasSuffix(text, "%") {
		v /= 100
	}
	return min(max(v, 0), 1)
}

func parseHex(s string) (rgb, bool) {
	if len(s) == 3 || len(s) == 4 {
		var long strings.Builder
		for i := range len(s) {
			long.WriteString(s[i:i+1] + s[i:i+1])
		}
		s = long.String()
	}
	if len(s) == 8 && s[6:] == "ff" {
		s = s[:6]
	}
	n, err := strconv.ParseUint(s, 16, 32)
	if err != nil || len(s) != 6 {
		return rgb{}, false
	}
	return rgb{uint8(n >> 16), uint8(n >> 8), uint8(n)}, true
}

// amount is a number, or a percentage of whole.
func amount(s string, whole float64) (float64, bool) {
	number, percent := strings.CutSuffix(s, "%")
	f, err := strconv.ParseFloat(number, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if percent {
		f = f / 100 * whole
	}
	return f, true
}

func angle(s string) (float64, bool) {
	if s == "none" {
		return 0, true
	}
	for _, unit := range []struct {
		name    string
		degrees float64
	}{{"deg", 1}, {"turn", 360}, {"grad", 0.9}, {"rad", 180 / math.Pi}, {"", 1}} {
		if number, ok := strings.CutSuffix(s, unit.name); ok {
			f, ok := amount(number, 0)
			return f * unit.degrees, ok
		}
	}
	return 0, false
}

func rounded(r, g, b float64) (c rgb) {
	for i, v := range []float64{r, g, b} {
		c[i] = uint8(math.Round(min(max(v, 0), 1) * 255))
	}
	return c
}

// hue gives the pure colour of an angle, each part of it changed by f.
func hue(h float64, f func(float64) float64) rgb {
	if h = math.Mod(h, 360); h < 0 {
		h += 360
	}
	at := func(shift float64) float64 {
		k := math.Mod(h/60+shift, 6)
		return min(max(math.Abs(k-3)-1, 0), 1)
	}
	return rounded(f(at(0)), f(at(4)), f(at(2)))
}

func oklab(l, a, b float64) rgb {
	x, y, z := l+0.3963377774*a+0.2158037573*b, l-0.1055613458*a-0.0638541728*b, l-0.0894841775*a-1.2914855480*b
	x, y, z = x*x*x, y*y*y, z*z*z
	light := func(v float64) float64 {
		if v <= 0.0031308 {
			return 12.92 * v
		}
		return 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return rounded(light(4.0767416621*x-3.3077115913*y+0.2309699292*z), light(-1.2684380046*x+2.6097574011*y-0.3413193965*z),
		light(-0.0041960863*x-0.7034186147*y+1.7076147010*z))
}

// names are the colours CSS has words for.
var names = map[string]uint32{
	"aliceblue": 0xf0f8ff, "antiquewhite": 0xfaebd7, "aqua": 0x00ffff, "aquamarine": 0x7fffd4, "azure": 0xf0ffff, "beige": 0xf5f5dc, "bisque": 0xffe4c4,
	"black": 0x000000, "blanchedalmond": 0xffebcd, "blue": 0x0000ff, "blueviolet": 0x8a2be2, "brown": 0xa52a2a, "burlywood": 0xdeb887, "cadetblue": 0x5f9ea0,
	"chartreuse": 0x7fff00, "chocolate": 0xd2691e, "coral": 0xff7f50, "cornflowerblue": 0x6495ed, "cornsilk": 0xfff8dc, "crimson": 0xdc143c, "cyan": 0x00ffff,
	"darkblue": 0x00008b, "darkcyan": 0x008b8b, "darkgoldenrod": 0xb8860b, "darkgray": 0xa9a9a9, "darkgreen": 0x006400, "darkgrey": 0xa9a9a9,
	"darkkhaki": 0xbdb76b, "darkmagenta": 0x8b008b, "darkolivegreen": 0x556b2f, "darkorange": 0xff8c00, "darkorchid": 0x9932cc, "darkred": 0x8b0000,
	"darksalmon": 0xe9967a, "darkseagreen": 0x8fbc8f, "darkslateblue": 0x483d8b, "darkslategray": 0x2f4f4f, "darkslategrey": 0x2f4f4f,
	"darkturquoise": 0x00ced1, "darkviolet": 0x9400d3, "deeppink": 0xff1493, "deepskyblue": 0x00bfff, "dimgray": 0x696969, "dimgrey": 0x696969,
	"dodgerblue": 0x1e90ff, "firebrick": 0xb22222, "floralwhite": 0xfffaf0, "forestgreen": 0x228b22, "fuchsia": 0xff00ff, "gainsboro": 0xdcdcdc,
	"ghostwhite": 0xf8f8ff, "gold": 0xffd700, "goldenrod": 0xdaa520, "gray": 0x808080, "green": 0x008000, "greenyellow": 0xadff2f, "grey": 0x808080,
	"honeydew": 0xf0fff0, "hotpink": 0xff69b4, "indianred": 0xcd5c5c, "indigo": 0x4b0082, "ivory": 0xfffff0, "khaki": 0xf0e68c, "lavender": 0xe6e6fa,
	"lavenderblush": 0xfff0f5, "lawngreen": 0x7cfc00, "lemonchiffon": 0xfffacd, "lightblue": 0xadd8e6, "lightcoral": 0xf08080, "lightcyan": 0xe0ffff,
	"lightgoldenrodyellow": 0xfafad2, "lightgray": 0xd3d3d3, "lightgreen": 0x90ee90, "lightgrey": 0xd3d3d3, "lightpink": 0xffb6c1, "lightsalmon": 0xffa07a,
	"lightseagreen": 0x20b2aa, "lightskyblue": 0x87cefa, "lightslategray": 0x778899, "lightslategrey": 0x778899, "lightsteelblue": 0xb0c4de,
	"lightyellow": 0xffffe0, "lime": 0x00ff00, "limegreen": 0x32cd32, "linen": 0xfaf0e6, "magenta": 0xff00ff, "maroon": 0x800000, "mediumaquamarine": 0x66cdaa,
	"mediumblue": 0x0000cd, "mediumorchid": 0xba55d3, "mediumpurple": 0x9370db, "mediumseagreen": 0x3cb371, "mediumslateblue": 0x7b68ee,
	"mediumspringgreen": 0x00fa9a, "mediumturquoise": 0x48d1cc, "mediumvioletred": 0xc71585, "midnightblue": 0x191970, "mintcream": 0xf5fffa,
	"mistyrose": 0xffe4e1, "moccasin": 0xffe4b5, "navajowhite": 0xffdead, "navy": 0x000080, "oldlace": 0xfdf5e6, "olive": 0x808000, "olivedrab": 0x6b8e23,
	"orange": 0xffa500, "orangered": 0xff4500, "orchid": 0xda70d6, "palegoldenrod": 0xeee8aa, "palegreen": 0x98fb98, "paleturquoise": 0xafeeee,
	"palevioletred": 0xdb7093, "papayawhip": 0xffefd5, "peachpuff": 0xffdab9, "peru": 0xcd853f, "pink": 0xffc0cb, "plum": 0xdda0dd, "powderblue": 0xb0e0e6,
	"purple": 0x800080, "rebeccapurple": 0x663399, "red": 0xff0000, "rosybrown": 0xbc8f8f, "royalblue": 0x4169e1, "saddlebrown": 0x8b4513,
	"salmon": 0xfa8072, "sandybrown": 0xf4a460, "seagreen": 0x2e8b57, "seashell": 0xfff5ee, "sienna": 0xa0522d, "silver": 0xc0c0c0, "skyblue": 0x87ceeb,
	"slateblue": 0x6a5acd, "slategray": 0x708090, "slategrey": 0x708090, "snow": 0xfffafa, "springgreen": 0x00ff7f, "steelblue": 0x4682b4, "tan": 0xd2b48c,
	"teal": 0x008080, "thistle": 0xd8bfd8, "tomato": 0xff6347, "turquoise": 0x40e0d0, "violet": 0xee82ee, "wheat": 0xf5deb3, "white": 0xffffff,
	"whitesmoke": 0xf5f5f5, "yellow": 0xffff00, "yellowgreen": 0x9acd32,
}
