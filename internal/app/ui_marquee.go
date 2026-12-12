package app

import "github.com/egoist/mygo/ui"

// A title too long for its room slides, as players show one: it waits a
// moment at its start, slides left until its end shows, waits, and slides
// back. It does so a few times after it first shows, and again whenever the
// pointer comes over it, rather than for ever, which would keep the window
// drawing frames for nothing.

// marqueeLine is text on one line in the room it is given. Lite never
// scrolls it: a title too long is simply clipped to its room.
func (a *app) marqueeLine(c *ui.Context, key, text string, size float32, weight int, spacing float32) (box, label ui.Element) {
	box = ui.Box(c.Key(key)).Shrink(1).MinWidth(0).ClipX()
	box.Children(func() {
		label = ui.Text(c, text).FontSize(size).FontWeight(weight).LetterSpacing(spacing).SingleLine()
	})
	return box, label
}
