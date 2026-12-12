package app

import (
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// easeRange is 0 up to from and 1 from to, smoothly between.
func easeRange(k, from, to float32) float32 {
	t := clamp01((k - from) / (to - from))
	return t * t * (3 - 2*t)
}

// pageLevel is how deep a page is: those of the sidebar, and what opens from
// them.
func pageLevel(r route) int {
	switch r.page {
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast, pageStyle, pageHistoryDaily:
		return 1
	}
	return 0
}

// scalingBody holds what is in a dialog's panel.
func (a *app) scalingBody(c *ui.Context, fn func()) {
	body := ui.Column(c.Key("scaling-body")).Grow(1).MinHeight(0).AlignItems(ui.Stretch)
	body.Children(fn)
}

// dialog is a DialogBase shown at once.
func (a *app) dialog(c *ui.Context, key string, dim float32, open *bool, fn func(panel ui.Element)) {
	a.dialogProgress(c, key, dim, open, func(panel ui.Element, _ float32, _ bool) { fn(panel) })
}

// Progress belongs to the same channel that paints the dialog. The result
// reports whether the panel was built.
func (a *app) dialogProgress(c *ui.Context, key string, dim float32, open *bool, fn func(panel ui.Element, progress float32, dismissed bool)) bool {
	if !*open {
		return false
	}
	a.dialogsUp++
	shown := true
	ui.DialogBase(c.Key(key), &shown, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, dim))
		fn(panel, 1, !shown)
	})
	if !shown {
		*open = false
	}
	return true
}

// pageCover fills a page's header with its cover: the card's, which a cover
// flying here shows, holds its place until the larger one comes in over it.
func (a *app) pageCover(c *ui.Context, url string) {
	big, small := bitmap(a.art.get(netease.Sized(url, 600), false)), bitmap(a.art.peek(netease.Sized(url, 400)))
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(14)
	in := artIn(box, big)
	if in < 1 && small == nil {
		box.Background(a.pal.hover)
	}
	box.Children(func() {
		if in < 1 {
			artImage(c, small, 14, 1)
		}
		artImage(c, big, 14, in)
	})
}

// navPillMatch is the pill behind the page chosen in the sidebar.
type navPillMatch struct{}

// navRowContent keeps row content above the flat selection tint.
func (a *app) navRowContent(c *ui.Context, button ui.Element, selected bool, padding float32, content func()) {
	button.AlignSelf(ui.Stretch).Children(func() {
		if selected {
			a.navPill(c)
		}
		ui.Row(c.Key("nav-content")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
			PaddingX(padding).Gap(10).AlignItems(ui.Center).PassThrough().Children(content)
	})
}

// navPill is the static pill behind the page chosen.
func (a *app) navPill(c *ui.Context) {
	alpha := float32(0.12)
	if a.pal.dark {
		alpha = 0.16
	}
	ui.Box(c.Key("nav-pill")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(8).PassThrough().Background(a.pal.accent.Alpha(alpha))
}

// coverAccent is the accent the cover playing gives, if it gives one: a
// color of its hue, as rich as an accent needs to be.
func (a *app) coverAccent() (ui.Color, bool) {
	art := a.npArt
	if art == nil || art.failed {
		return ui.Color{}, false
	}
	h, s, _ := hsv(float64(art.tint.R)/255, float64(art.tint.G)/255, float64(art.tint.B)/255)
	if s < 0.12 {
		return ui.Color{}, false
	}
	return hsvColor(h, min(max(s, 0.5), 0.8), 0.8), true
}

// followCover takes the cover playing, which the colors that follow it read
// whether Now Playing shows or not. They stay the last song's while its cover
// loads, rather than going gray between the two.
func (a *app) followCover() {
	tr := a.pl.Current()
	if tr == nil {
		a.npArt = nil
		return
	}
	if art := a.art.get(netease.Sized(tr.Album.PicURL, 600), true); art != nil || tr.Album.PicURL == "" {
		a.npArt = art
	}
}
