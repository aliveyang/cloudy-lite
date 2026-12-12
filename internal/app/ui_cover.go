package app

import (
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type coverKey struct {
	id int64
}

// npCover shows the cover of tr, size across.
func (a *app) npCover(c *ui.Context, tr *netease.Track, art *artwork, size float32) {
	wrap := ui.Box(c.Key(coverKey{id: tr.ID})).Size(size, size).AlignSelf(ui.Start).Label("专辑封面")
	a.coverContext(wrap, tr)
	a.npSpot = wrap.LayoutBounds()
	// A tap closes the view, as the chevron does.
	if wrap.Clicked() {
		a.nowPlaying = false
	}
	wrap.Children(func() {
		box := ui.Box(c).Fill().Radius(14).Border(1, white.Alpha(0.12))
		in := artIn(box, bitmap(art))
		// The bar's small copy holds the place until the larger one comes
		// in over it.
		small := bitmap(a.art.peek(netease.Sized(tr.Album.PicURL, 120)))
		if in < 1 && small == nil {
			box.Background(white.Alpha(0.08))
		}
		box.Children(func() {
			if in < 1 {
				artImage(c, small, 14, 1)
			}
			artImage(c, bitmap(art), 14, in)
		})
	})
}
