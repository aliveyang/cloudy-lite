package app

import (
	"fmt"
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

var artFade = ui.Animation{}

// transitionPlaylist supplies enough rows to expose work on the hidden page.
func transitionPlaylist() *app {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := make([]netease.Track, 200)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("Track %03d", i+1), Duration: 200000}
	}
	a.route = route{page: pagePlaylist, id: 7}
	a.playlists[7] = &netease.Playlist{ID: 7, Name: "Playlist", Tracks: tracks, TrackCount: len(tracks)}
	a.pl.Cue(tracks[:2])
	a.pl.SetLyrics(nil)
	return a
}

const motionFrame = 16 * time.Millisecond

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func markArt(a *app, url string, px int) {
	img := image.NewRGBA(image.Rect(0, 0, 64, 64))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 255, 0, 255, 255
	}
	a.art.add(netease.Sized(url, px), &artwork{bmp: ui.NewBitmap(img), tint: ui.RGB(120, 60, 120), used: time.Now(), size: 1})
}

// A mark is where that color shows in a frame, in DIPs, and how much of it.
type mark struct {
	x, y float32
	area int
}

func findMark(img *image.RGBA, s int) mark {
	var sx, sy, n int
	b := img.Bounds()
	for y := 0; y < b.Dy(); y += 2 {
		for x := 0; x < b.Dx(); x += 2 {
			c := img.RGBAAt(x, y)
			if c.R > 170 && c.G < 90 && c.B > 170 {
				sx, sy, n = sx+x, sy+y, n+1
			}
		}
	}
	if n == 0 || s <= 0 {
		return mark{}
	}
	return mark{x: float32(sx/n) / float32(s), y: float32(sy/n) / float32(s), area: n}
}

func grab(tt *ui.Tester) *image.RGBA {
	img := tt.Image()
	own := image.NewRGBA(img.Bounds())
	copy(own.Pix, img.Pix)
	return own
}

func entranceTracks(n int, grouped bool) []netease.Track {
	tracks := make([]netease.Track, n)
	for i := range tracks {
		albumID := int64(1)
		albumName := "Album 01"
		if grouped {
			g := i/3 + 1
			albumID = int64(g)
			albumName = fmt.Sprintf("Album %02d", g)
		}
		tracks[i] = netease.Track{
			ID:       int64(i + 1),
			Name:     fmt.Sprintf("Track %03d", i+1),
			Duration: 200000,
			Album:    netease.Album{ID: albumID, Name: albumName},
			Artists:  []netease.Artist{{ID: 1, Name: "Artist"}},
		}
	}
	return tracks
}

func privateShowContents(tt *ui.Tester) {
	tt.Advance(20 * time.Millisecond)
}

func privateReadMessage(tt *ui.Tester, chat *privateChat, index int) {
	chat.prepareHistoryRows()
	for i, entry := range chat.historyRows {
		if entry.key.kind == privateHistoryMessage && entry.message == index {
			chat.history.ScrollTo(i, ui.Start)
			tt.Frame()
			return
		}
	}
	panic("test message missing")
}

func checkPrivateContactEntrance(t *testing.T, tt *ui.Tester, a *app, viewport *ui.Rect) int {
	return 0
}
