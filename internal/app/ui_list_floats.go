package app

import "github.com/egoist/mygo/ui"

// listFloatAway is how many rows a list is scrolled past before its button
// back to the top shows.
const listFloatAway = 12

// listFloats are the two small round buttons at the lower right of a list
// of songs, over the rows: back to the top, once scrolled well away from
// it, and under it, to the song playing, when it is in the list and out of
// view. Long playlists and the daily songs had no way back but scrolling
// (viewers, 1.3.1).
func (a *app) listFloats(c *ui.Context, bottom float32, grid bool) {
	first, last := a.trackList.Visible()
	if last < first {
		return
	}
	// Where the rows' heights put the song playing falls short of it
	// (album titles are taller), so the list steps there once it has laid
	// out a frame.
	if a.listAim > 0 {
		if a.listWait--; a.listWait <= 0 {
			// Rows are of a height, nearly all: as many rows from those in
			// view as it is, by the height they take.
			rowH := a.listBox.H / float32(last-first+1)
			y := a.listScroll.Y + (float32(a.listAim)-float32(first+last)/2)*rowH
			a.listScroll.X, a.listScroll.Y = 0, max(0, min(y, a.listScroll.MaxY))
			a.listLocate, a.listAim = a.listAim, 0
		}
	}
	if a.listLocate > 0 && !a.listScroll.Scrolling() {
		if row := a.listLocate; row < first || row > last {
			a.trackList.ScrollTo(row, ui.Center)
		}
		a.listLocate = -1
	}
	top := first > listFloatAway
	locate := -1
	if cur := a.pl.Current(); cur != nil && !grid {
		for i, tr := range a.shownTracks {
			if tr.ID == cur.ID && i < len(a.trackRow) {
				if row := a.trackRow[i]; row < first || row > last {
					locate = row
				}
				break
			}
		}
	}
	if !top && locate < 0 {
		return
	}
	p := a.pal
	ui.Column(c.Key("list-floats")).Absolute().Right(pagePad).Bottom(bottom + 16).Gap(10).Children(func() {
		float := func(key string, label string, icon *ui.SVG, turn float32) ui.Element {
			b := ui.ButtonBase(c.Key(key)).Size(40, 40).Center().Radius(999).TextColor(p.text.Alpha(0.8)).
				FocusRing(false).Label(label).Tooltip(label)
			a.pane(b, 20, false)
			if b.Hovered() {
				b.TextColor(p.text)
			}
			b.Children(func() { ui.Icon(c, icon).Size(16, 16).Rotate(turn) })
			return b
		}
		// Both go there at once. The list takes a ScrollState only while
		// it moves (trackRowsGrouped), from where it shows.
		if top && float("to-top", "回到顶部", iconDown, 180).Clicked() {
			a.listLocate, a.listAim = -1, 0
			a.listScroll = ui.ScrollState{}
			a.trackList.ScrollTo(0, ui.Start)
		}
		if locate >= 0 && float("to-playing", "定位到正在播放", iconLocate, 0).Clicked() {
			// Held where it is until the list says where that is (listAim).
			a.listScroll = ui.ScrollState{}
			a.listLocate, a.listAim, a.listWait = -1, locate, 2
		}
	})
}
