package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// moreState holds what 1.2.13's additions keep between frames.
type moreState struct {
	npCalm npCalmState // how long Now Playing has been left alone
	// queue is the queue's popover over the player bar.
	queue struct {
		open bool
		list ui.ListState
		at   int // as app.queueAt
	}
	// social is the comments of the album, playlist or podcast shown.
	social pageSocial
	// rowActs is the song whose row's buttons opened the menu open (#245).
	rowActs int64
	// numbers are the album places of NetEase songs whose copies lacked
	// them, as songs kept before 1.2.13 do (album_numbers.go).
	numbers numberCache
	// gridCols is how many cards a line of the album grid held.
	gridCols int
	// intro is the dialog of an introduction; introCache, the artists'.
	intro      introView
	introCache map[int64]artistIntro
	// wiki is the 百科 of the song playing, for Now Playing.
	wiki wikiState
	// npPaneW is how wide Now Playing's pane beside the cover was laid
	// out, for the lyrics' type to grow with it.
	npPaneW float32
	// npPortrait is whether Now Playing was laid out tall, its cover and
	// controls over the lyrics, and npHeadH how tall that head came out
	// awake, for the lyrics under it to stay put as the view calms.
	npPortrait bool
	npHeadH    float32
	// volumeAt is when Now Playing's volume last moved, for its percent
	// to show a moment (npVolume).
	volumeAt time.Time
}
