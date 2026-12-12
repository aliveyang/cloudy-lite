package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/player"
)

// lyricClock is kept only so the desktop lyrics' position lookup has the
// same shape as before; Lite reads the player's position directly.
type lyricClock struct{}

// lyricNowOn is the position the desktop lyrics show: the player's own,
// without between-frame smoothing.
func (a *app) lyricNowOn(_ *lyricClock, _ time.Time, pl *player.Player) time.Duration {
	return pl.Position()
}

// deskScrollLine lays a long line statically, from its start: Lite does
// not slide a line as it is sung.
func (a *app) deskScrollLine(c *ui.Context, main deskMain, pos time.Duration, look deskLook) ui.Element {
	return a.deskLine(c, "main-scroll", main.text, main.words, pos, main.size, look, true, false)
}

// deskScrollColumn lays a standing long line statically, from its start.
func (a *app) deskScrollColumn(c *ui.Context, main deskMain, chars []rune, colors []ui.Color, pos time.Duration, room float32, look deskLook) ui.Element {
	return a.deskColumns(c, "main-scroll", chars, func(i int) ui.Color {
		if i < len(colors) {
			return colors[i]
		}
		return look.sung
	}, main.size, 800, room, look, true)
}

// deskFaded keeps a color as it is: Lite has no sliding fade at the ends
// of a long line.
func deskFaded(c ui.Color, _ float32) ui.Color { return c }

// deskEdgeFaded keeps an edge color as it is, as deskFaded.
func deskEdgeFaded(c ui.Color, _ float32) ui.Color { return c }
