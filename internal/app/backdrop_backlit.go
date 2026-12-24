package app

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/egoist/mygo/ui"
)

// 和鸣's backdrop is a stage seen through a long lens: a strong light over
// the line, falling into a dark of the cover's hue, a little of it behind
// the line, and a few lights out of focus around it. The light is over the
// line, not on it: as bright behind it, the gold word was lost in it, and as
// dim as one behind it has to be, the stage was only a grey haze. It is
// painted with the rest of the backdrop, once a song, and crossfades with it.

const (
	// backlitKey is how bright the light over the line is at its middle,
	// and backlitGlow the light behind the line.
	backlitKey  = 0.38
	backlitGlow = 0.13
	// backlitWash is how much of the cover, blurred, shows through.
	backlitWash = 0.07
)

// backlitColors returns the top and the foot of 和鸣's backdrop for a cover
// of tint: its hue, rich and deep. A grey cover stays grey.
func backlitColors(tint ui.Color) (top, foot ui.Color) {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	if s > 0.12 {
		s = min(max(s*1.3, 0.5), 0.75)
	} else {
		s = 0
	}
	return hsvColor(h, s, 0.22), hsvColor(h, min(s*1.05, 0.8), 0.07)
}

// backlitLight is the light from behind: a warm white, a little of the
// cover's hue in it.
func backlitLight(tint ui.Color) ui.Color {
	h, s, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	warm := ui.Hex("#FFE9C8")
	if s <= 0.12 {
		return warm
	}
	return warm.Mix(hsvColor(h, 0.45, 1), 0.3)
}

// drawBacklit paints 和鸣's backdrop in r.
func drawBacklit(p *ui.Painter, r ui.Rect, art *artwork, tint ui.Color) {
	top, foot := backlitColors(tint)
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
		{Color: top, At: 0}, {Color: foot, At: 1},
	}}, 0)
	if art != nil && art.backdrop != nil {
		p.ImageRegion(art.backdrop, ui.Rect{W: 48, H: 48}, coverRect(r, 48, 48), ui.ImageOptions{Tint: white.Alpha(backlitWash)})
	}
	light := backlitLight(tint)
	glow := func(cx, cy, rx, ry float32, alpha float32) {
		at := ui.Rect{X: r.X + (cx-rx)*r.W, Y: r.Y + cy*r.H - ry*r.W, W: 2 * rx * r.W, H: 2 * ry * r.W}
		p.ImageRegion(falloffBitmap(), ui.Rect{}, at, ui.ImageOptions{Tint: light.Alpha(alpha)})
	}
	// The light over the line, wider than high, a brighter heart in it, and
	// a little of it behind the line.
	glow(0.5, 0.02, 0.50, 0.27, backlitKey)
	glow(0.5, 0.00, 0.24, 0.11, backlitKey*0.4)
	glow(0.5, 0.46, 0.42, 0.24, backlitGlow)
	// Lights out of focus, away from the line and from one another, the
	// same for a cover each time it shows: few and large, as a long lens
	// draws them. Seven small faint ones looked like dust on the screen.
	h, sat, _ := hsv(float64(tint.R)/255, float64(tint.G)/255, float64(tint.B)/255)
	own := light // the cover's own hue, in some of them
	if sat > 0.12 {
		own = hsvColor(h, 0.55, 1)
	}
	seed := float64(int(tint.R)*65536 + int(tint.G)*256 + int(tint.B))
	for i, d := range [...]struct{ x, y, size float32 }{
		{0.08, 0.14, 0.11}, {0.27, 0.26, 0.05}, {0.86, 0.20, 0.13}, {0.14, 0.74, 0.07}, {0.79, 0.72, 0.09},
	} {
		k := float64(i)
		size := d.size * r.W * (0.8 + 0.4*lineRandom(seed, k*3+3))
		x := r.X + (d.x+0.12*(lineRandom(seed, k*3+1)-0.5))*r.W
		y := r.Y + (d.y+0.10*(lineRandom(seed, k*3+2)-0.5))*r.H
		color := light
		if i%2 == 0 {
			color = own
		}
		p.ImageRegion(discBitmap(), ui.Rect{}, ui.Rect{X: x - size/2, Y: y - size/2, W: size, H: size},
			ui.ImageOptions{Tint: color.Alpha(0.10 + 0.08*lineRandom(seed, k+40))})
	}
	// Its sides fall away into the dark.
	p.FillGradient(r, ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
		{Color: ui.RGBA(0, 0, 0, 0.35), At: 0}, {Color: ui.RGBA(0, 0, 0, 0), At: 0.3},
		{Color: ui.RGBA(0, 0, 0, 0), At: 0.7}, {Color: ui.RGBA(0, 0, 0, 0.35), At: 1},
	}}, 0)
}

// falloffBitmap is a white light, full at its middle and gone at its edge,
// for MyGo has no radial gradient.
var falloffBitmap = sync.OnceValue(func() *ui.Bitmap {
	return radialBitmap(func(d float64) float64 {
		t := max(0, 1-d)
		return t * t * (3 - 2*t)
	})
})

// discBitmap is a light out of focus: a disc, its edge soft, a little
// brighter at its rim.
var discBitmap = sync.OnceValue(func() *ui.Bitmap {
	return radialBitmap(func(d float64) float64 {
		edge := min(1, max(0, (1-d)/0.12))
		return edge * (0.75 + 0.25*min(1, max(0, (d-0.6)/0.3)))
	})
})

// radialBitmap is 64×64 white pixels, at the alpha f gives for their
// distance from the middle, 1 at the edge.
func radialBitmap(f func(d float64) float64) *ui.Bitmap {
	const n = 64
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := range n {
		for x := range n {
			dx, dy := (float64(x)+0.5)/n*2-1, (float64(y)+0.5)/n*2-1
			a := f(math.Sqrt(dx*dx + dy*dy))
			img.SetNRGBA(x, y, color.NRGBA{255, 255, 255, uint8(math.Round(255 * min(1, max(0, a))))})
		}
	}
	return ui.NewBitmap(img)
}
