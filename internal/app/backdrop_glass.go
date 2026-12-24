package app

import (
	"image"
	"math"

	"github.com/egoist/mygo/ui"
)

// 青鸟's backdrop is a sheet of glass with the cover's colors faint in it:
// always as pale and as deep as the last cover's, so that its mood and the
// contrast of what is on it hold, and tinted by the cover, its upper part
// from the cover's and its foot from the cover's foot, as a wash of
// watercolor would be. A grey cover leaves the glass its own cool green.

// The glass before a cover tints it: its hue, how much of the cover's light
// and dark shows through it, and how bright the window's light is across
// its top. Its captions read over it at 4.5:1 under any cover
// (TestCaptionsReadOverTheBackdrop).
const (
	glassHue   = 186
	glassWash  = 0.04
	glassLight = 0.04
	// glassTake is how far the glass goes to a colorful cover's color.
	glassTake = 0.9
)

// glassColors returns the top and foot of 青鸟's glass for a cover, or for
// one of tint while there is none: pale enough to feel like air, still dark
// enough for white.
func glassColors(art *artwork, tint ui.Color) (top, foot ui.Color) {
	sky, ground := tint, tint
	if art != nil && !art.failed && art.sky.A > 0 {
		sky, ground = art.sky, art.ground
	}
	return glassOf(hsvColor(glassHue, 0.20, 0.36), tint, sky), glassOf(hsvColor(glassHue, 0.24, 0.25), tint, ground)
}

// glassOf tints base, a glass, with a cover's main color and that of one
// part of it, half and half, keeping the glass's own lightness. It blends
// in Oklab, where the way between two colors passes through grey: going
// round the hues instead, a red cover's glass came out khaki, the yellow
// between it and the glass's green.
func glassOf(base, tint, part ui.Color) ui.Color {
	l, a, b := oklab(base)
	da, db := 0.0, 0.0
	for _, c := range []ui.Color{tint, part} {
		_, ca, cb := oklab(c)
		chroma := math.Hypot(ca, cb)
		if chroma == 0 {
			continue
		}
		// A cover with little color of its own tints little.
		k := glassTake * float64(smoothstep(0.01, 0.06, float32(chroma))) / 2
		want := min(chroma*0.8, glassChroma(math.Atan2(cb, ca)*180/math.Pi)) / chroma
		da += (ca*want - a) * k
		db += (cb*want - b) * k
	}
	return oklabColor(l, a+da, b+db)
}

// glassChroma is the most chroma the glass takes at hue h, in Oklab's
// degrees. Warm hues turn to mud as they darken, so they take little; blue
// and teal stay clear, and take more.
func glassChroma(h float64) float64 {
	stops := [...]struct{ h, c float64 }{
		{0, 0.056}, {30, 0.048}, {70, 0.034}, {110, 0.036}, {150, 0.044}, {200, 0.060}, {260, 0.064}, {310, 0.056}, {360, 0.056},
	}
	h = math.Mod(h+360, 360)
	for i := 1; i < len(stops); i++ {
		if from, to := stops[i-1], stops[i]; h <= to.h {
			return from.c + (to.c-from.c)*(h-from.h)/(to.h-from.h)
		}
	}
	return stops[0].c
}

// oklab returns c in Oklab (Björn Ottosson's): its lightness, and how green
// or red and how blue or yellow it is.
func oklab(c ui.Color) (l, a, b float64) {
	lin := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.04045 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	r, g, bl := lin(c.R), lin(c.G), lin(c.B)
	lc := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*bl)
	mc := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*bl)
	sc := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*bl)
	return 0.2104542553*lc + 0.7936177850*mc - 0.0040720468*sc,
		1.9779984951*lc - 2.4285922050*mc + 0.4505937099*sc,
		0.0259040371*lc + 0.7827717662*mc - 0.8086757660*sc
}

// oklabColor is the color at l, a and b in Oklab, or the nearest of the
// screen's to it.
func oklabColor(l, a, b float64) ui.Color {
	lc := l + 0.3963377774*a + 0.2158037573*b
	mc := l - 0.1055613458*a - 0.0638541728*b
	sc := l - 0.0894841775*a - 1.2914855480*b
	lc, mc, sc = lc*lc*lc, mc*mc*mc, sc*sc*sc
	gamma := func(v float64) uint8 {
		v = min(1, max(0, v))
		if v <= 0.0031308 {
			v *= 12.92
		} else {
			v = 1.055*math.Pow(v, 1/2.4) - 0.055
		}
		return uint8(v*255 + 0.5)
	}
	return ui.RGB(
		gamma(4.0767416621*lc-3.3077115913*mc+0.2309699292*sc),
		gamma(-1.2684380046*lc+2.6097574011*mc-0.3413193965*sc),
		gamma(-0.0041960863*lc-0.7034186147*mc+1.7076147010*sc))
}

// partColors returns the main colors of the upper and the lower part of a
// cover, for the glass.
func partColors(img image.Image) (sky, ground ui.Color) {
	small := shrink(img, 24)
	return dominantColor(small.SubImage(image.Rect(0, 0, 24, 11))), dominantColor(small.SubImage(image.Rect(0, 13, 24, 24)))
}
