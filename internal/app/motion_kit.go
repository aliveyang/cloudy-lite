package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// motionHover is the only transition left: a short color fade for hover and
// press feedback. Geometry never moves.
var motionHover = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}

// motionInstant is for framework APIs that require an Animation but have no
// instant variant. It ends on the next frame and never springs.
var motionInstant = ui.Animation{Duration: time.Nanosecond}

// overlayPaneSpec is a floating pane placed over the app.
type overlayPaneSpec struct {
	key    string
	full   ui.Rect // where it is; with no height, as tall as its content
	guess  float32 // how tall it is before its content has been laid out
	radius float32
	onDark bool
}

// overlayPane builds a pane where it is, holding the body fill fills.
func (a *app) overlayPane(c *ui.Context, s overlayPaneSpec, fill func(body ui.Element)) (shape, body ui.Element) {
	full := s.full
	if full.H <= 0 {
		full.H = max(s.guess, 40)
	}
	shape = ui.Box(c.Key(s.key+"-glass")).Absolute().Left(full.X).Top(full.Y).Size(full.W, full.H).Clip()
	a.pane(shape, s.radius, s.onDark)
	shape.Children(func() {
		body = ui.Column(c.Key(s.key + "-body")).Absolute().Left(0).Top(0).Width(full.W)
		if s.full.H > 0 {
			body.Height(full.H)
		}
		fill(body)
	})
	return shape, body
}

// popoverPanel builds a static panel placed by the framework.
func (a *app) popoverPanel(c *ui.Context, key string, radius, width, height float32, fill func(body ui.Element)) {
	panel := ui.Column(c.Key(key + "-panel")).AlignItems(ui.Stretch).Width(width)
	if height > 0 {
		panel.Height(height)
	}
	a.pane(panel, radius, false)
	panel.Children(func() {
		body := ui.Column(c.Key(key + "-body")).Width(width)
		if height > 0 {
			body.Height(height)
		}
		fill(body)
	})
}

// shutPanel notes that a press outside put the named pane away.
func (a *app) shutPanel(key string) {
	if a.panelShutAt == nil {
		a.panelShutAt = map[string]time.Time{}
	}
	a.panelShutAt[key] = time.Now()
}

// panelJustShut reports whether a press outside just put the pane away.
func (a *app) panelJustShut(key string) bool {
	return time.Since(a.panelShutAt[key]) < 300*time.Millisecond
}

// indexOrPlay is a song's number in its list, or, under the pointer, the
// play button in its place.
func (a *app) indexOrPlay(c *ui.Context, row ui.Element, n int, hovered bool, ink, faint ui.Color) {
	ui.Box(c.Key("lead")).Size(26, 18).Children(func() {
		if !hovered {
			ui.Row(c.Key("n")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "%d", n).FontSize(13).FontFeatures("tnum").TextColor(faint)
			})
			return
		}
		ui.Row(c.Key("play")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPlay).Size(13, 13).TextColor(ink)
		})
	})
}
