package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// npLyricSpacing is the letter spacing of Now Playing's lyrics.
const npLyricSpacing = -0.4

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

func lerp[T ~float32 | ~float64](a, b, k T) T { return a + (b-a)*k }

func luminance(c ui.Color) float32 {
	return (0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)) / 255
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func hsvColor(h, s, v float64) ui.Color {
	h = math.Mod(h, 360)
	if h < 0 {
		h += 360
	}
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch {
	case h < 60:
		r, g, b = c, x, 0
	case h < 120:
		r, g, b = x, c, 0
	case h < 180:
		r, g, b = 0, c, x
	case h < 240:
		r, g, b = 0, x, c
	case h < 300:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return ui.RGB(uint8((r+m)*255), uint8((g+m)*255), uint8((b+m)*255))
}

func coverRect(r ui.Rect, w, h float32) ui.Rect {
	return ui.Rect{X: r.X + (r.W-w)/2, Y: r.Y + (r.H-h)/2, W: w, H: h}
}

func (a *app) deskStandRoom() float32 { return deskVH - deskToolsRoom }
