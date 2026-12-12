package app

import "github.com/egoist/mygo/ui"

// The desktop lyrics' options of #233, #255 and #173: kept on the desktop,
// no unlock button, where the lines line up, and how opaque they are.

// deskOpacityMin is the least DeskOpacity: fainter, the lyrics are hard to
// find on the screen at all.
const deskOpacityMin = 0.3

// deskOpacity is how opaque the lyrics are.
func (a *app) deskOpacity() float32 {
	if o := a.settings.DeskOpacity; o > 0 {
		return float32(max(deskOpacityMin, min(o, 1)))
	}
	return 1
}

// deskAlign is where lying lines line up.
func (a *app) deskAlign() ui.Align {
	switch a.settings.DeskAlign {
	case "left":
		return ui.Start
	case "right":
		return ui.End
	}
	return ui.Center
}

// deskAligns are DeskAlign's choices, as the panel offers them.
var deskAligns = []struct{ id, label string }{{"left", "靠左"}, {"", "居中"}, {"right", "靠右"}}

// sinkDesk puts the lyrics back under the other windows, kept on the
// desktop, their unlock button just over them: both under the others.
func (a *app) sinkDesk() {
	if !a.settings.DeskDown || a.deskWin == nil {
		return
	}
	if u := a.desk.unlockWin; u != nil && u.IsVisible() {
		sinkWindow(u.NativeHandle())
	}
	sinkWindow(a.deskWin.NativeHandle())
}

// deskPill is the capsule behind lying lyrics, fill, as wide and tall as
// they are, going from the line before's size to the new one's as the line
// changes, rather than jumping (#173): anchored to the side the lines line
// up by, grown downward.
func (a *app) deskPill(body ui.Element, fill ui.Color, align ui.Align) {
	const radius = 26
	b := body.LayoutBounds()
	if b.W <= 0 {
		body.Radius(radius).Background(fill)
		return
	}
	w, h := b.W, b.H
	body.Draw(func(p *ui.Painter, r ui.Rect) {
		x := r.X + (r.W-w)/2
		switch align {
		case ui.Start:
			x = r.X
		case ui.End:
			x = r.X + r.W - w
		}
		p.Fill(ui.Rect{X: x, Y: r.Y, W: w, H: h}, fill, min(radius, h/2))
	})
}
