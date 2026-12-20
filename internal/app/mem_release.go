package app

import (
	"log"
	"runtime/debug"
	"runtime/metrics"
	"time"

	"github.com/egoist/mygo"
)

// Left to itself, Go collects an idle heap only every two minutes, and
// gives the pages it frees back to Windows slowly, keeping a heap's worth
// more than it uses; the renderer frees a canvas's texture only once the
// canvas is collected. So what a page or a view took stays counted
// against the app long after it goes. debug.FreeOSMemory collects at once
// and hands the free pages back: the app calls it when it is quiet.
const (
	// releaseDelay is how long after a heavy view goes (Now Playing
	// closed, the desk lyrics or the mini player shut) that the memory
	// goes back: past the frames that let go of it, and late enough that
	// turning it on and off again in quick turns pays once.
	releaseDelay = 1500 * time.Millisecond
	// hiddenDelay is how long after the window hides or minimizes: past
	// the two seconds after which its renderer frees its frame.
	hiddenDelay = 2500 * time.Millisecond
	// trayReleaseDelay is how long after a song changes in the tray before
	// the memory it left goes back, past any skips that follow.
	trayReleaseDelay = 5 * time.Second
	// blurDelay is how long after the window loses the focus to another.
	blurDelay = 3 * time.Second
	// pageDelay is how long after the last change of page, browsing having
	// stopped there.
	pageDelay = 5 * time.Second
	// quietEvery is how often the app looks whether memory it no longer
	// uses has piled up without any of the above, as when it is left open
	// and playing for hours.
	quietEvery = 30 * time.Second
	// quietGap and eventGap are how long after memory last went back that
	// such a look, or a blur or page change, may send it back again.
	quietGap = time.Minute
	eventGap = 15 * time.Second
	// quietWorth and eventWorth are the least memory that sending back
	// takes, for a look or for a blur or page change to do it.
	quietWorth = 16 << 20
	eventWorth = 8 << 20
)

// memRelease is when memory last went back, and the release on its way.
type memRelease struct {
	t           *time.Timer
	pending     bool
	worth       uint64 // the least memory the release on its way needs to get back; 0, any
	last        time.Time
	count       int         // how many times memory went back, for the mem scene
	quiet       *time.Timer // the next look for memory piled up
	quietGen    int         // drops a quiet tick overtaken by another
	hushed      bool        // hidden to the tray: no look until shown
	trayHidden  bool
	trayOnly    bool        // the release on its way is only for a hidden tray
	trayHard    *time.Timer // L2 hard eviction timer after tray warm window expires
	trayHardGen int         // drops a stale L2 eviction timer when shown again
}

// releaseSoon gives back the memory of a view just gone, once
// releaseDelay passes with no other release asked for. Call it on the
// main thread, as all of these.
func (a *app) releaseSoon() { a.releaseAfter(releaseDelay, 0) }

// releaseTraySong gives back the memory a song change left in the tray,
// once the listener has stopped skipping. Shown, quietCheck already looks.
func (a *app) releaseTraySong() {
	if !a.mem.trayHidden || a.mem.pending {
		return
	}
	a.releaseAfter(trayReleaseDelay, eventWorth)
	a.mem.trayOnly = true
}

// releaseAfter gives back the memory the app no longer uses, once d
// passes with no other release asked for, if at least worth bytes of it
// would go (any for 0) and, unless worth is 0, eventGap passed since it
// last went back.
func (a *app) releaseAfter(d time.Duration, worth uint64) {
	m := &a.mem
	m.trayOnly = false
	if m.pending {
		m.worth = min(m.worth, worth)
	} else {
		m.pending, m.worth = true, worth
	}
	if a.win == nil {
		// No window, no main thread to run it on: as in tests.
		return
	}
	if m.t == nil {
		m.t = time.AfterFunc(d, func() { mygo.RunOnMain(a.releaseDue) })
	} else {
		m.t.Reset(d)
	}
}

// releaseDue runs the release on its way, when its time comes.
func (a *app) releaseDue() {
	m := &a.mem
	if !m.pending {
		return
	}
	m.pending = false
	if m.trayOnly && !a.mem.trayHidden {
		m.trayOnly = false
		return
	}
	m.trayOnly = false
	if m.worth > 0 && (time.Since(m.last) < eventGap || reclaimable() < m.worth) {
		return
	}
	a.freeOSMemory()
}

// quietCheck gives back the memory piled up, unused, when quietEvery
// finds quietWorth of it quietGap after it last went back.
func (a *app) quietCheck() {
	m := &a.mem
	if m.pending || time.Since(m.last) < quietGap || reclaimable() < quietWorth {
		return
	}
	a.freeOSMemory()
}

// watchQuiet has quietCheck look every quietEvery for as long as the app
// is shown, and not while it sits hidden in the tray.
func (a *app) watchQuiet() {
	a.scheduleQuiet()
}

// scheduleQuiet has the next quietCheck run after quietEvery, unless one
// is already due or the app is hushed.
func (a *app) scheduleQuiet() {
	if a.mem.quiet != nil || a.mem.hushed {
		return
	}
	a.mem.quietGen++
	gen := a.mem.quietGen
	a.mem.quiet = time.AfterFunc(quietEvery, func() {
		mygo.RunOnMain(func() {
			if gen != a.mem.quietGen {
				return
			}
			a.quietTick()
		})
	})
}

// quietTick is a look for memory piled up, then the next one.
func (a *app) quietTick() {
	a.mem.quiet = nil
	if a.mem.hushed {
		return
	}
	a.quietCheck()
	if a.mem.trayHidden {
		a.hushQuiet()
		return
	}
	a.scheduleQuiet()
}

// hushQuiet stops the quiet looks, as the app hides to the tray.
func (a *app) hushQuiet() {
	a.mem.hushed = true
	a.mem.quietGen++
	if a.mem.quiet != nil {
		a.mem.quiet.Stop()
		a.mem.quiet = nil
	}
}

// wakeQuiet lets the quiet looks run again, as the app is shown or what
// plays changes.
func (a *app) wakeQuiet() {
	if a.mem.trayHidden {
		return
	}
	a.mem.hushed = false
	a.scheduleQuiet()
}

// releaseHidden lets go of what a hidden window has no use for, then gives
// the memory back. Hidden to the tray, caches stay warm for trayWarmDelay
// (L1) so quick restores reopen menus and playlists instantaneously; once
// that warm window expires (or immediately when TrayWarmMin < 0), L2 hard
// eviction trims covers down to hiddenArtLimit and drops non-active pages.
func (a *app) releaseHidden(tray bool) {
	if tray {
		a.mem.trayHidden = true
		a.hushQuiet()
		a.trimPageCaches()
		a.trimAutoCache()
		a.releaseAfter(hiddenDelay, 0)
		warm := a.settings.trayWarmDelay()
		if warm <= 0 {
			a.releaseHiddenHard()
			return
		}
		a.scheduleTrayHard(warm)
		return
	}
	a.trimPageCaches()
	a.trimAutoCache()
	a.releaseAfter(hiddenDelay, 0)
}

func (a *app) scheduleTrayHard(d time.Duration) {
	a.cancelTrayHard()
	a.mem.trayHardGen++
	gen := a.mem.trayHardGen
	if a.win == nil {
		return
	}
	a.mem.trayHard = time.AfterFunc(d, func() {
		mygo.RunOnMain(func() {
			if gen != a.mem.trayHardGen || !a.mem.trayHidden {
				return
			}
			a.mem.trayHard = nil
			a.releaseHiddenHard()
		})
	})
}

func (a *app) cancelTrayHard() {
	a.mem.trayHardGen++
	if a.mem.trayHard != nil {
		a.mem.trayHard.Stop()
		a.mem.trayHard = nil
	}
}

// releaseHiddenHard performs L2 eviction for a window that has stayed
// hidden in the tray past the warm window.
func (a *app) releaseHiddenHard() {
	if !a.mem.trayHidden {
		return
	}
	a.art.setHidden(true)
	a.trimPageCachesHard()
	a.art.sweepGone()
	for i := range a.filteredPlaylists {
		if i != a.playlistFilter {
			a.filteredPlaylists[i] = nil
		}
	}
	a.trimAutoCache()
	a.releaseAfter(hiddenDelay, 0)
}

// hiddenArtLimit is how many bytes of covers the cache keeps while the
// window is hidden to the tray.
const hiddenArtLimit = 4 << 20

// setHidden keeps the tray budget in effect even for covers that finish
// loading after the window has gone away.
func (c *artCache) setHidden(hidden bool) {
	c.limit = artLimit
	if hidden {
		c.limit = hiddenArtLimit
		if c.size > c.limit {
			c.trim(c.limit)
		}
	}
}

func (a *app) freeOSMemory() {
	a.mem.last = time.Now()
	a.mem.count++
	// Off the main thread: collecting takes a few milliseconds that the
	// window's frames need not wait for.
	go func() {
		start := time.Now()
		debug.FreeOSMemory()
		if d := time.Since(start); d > 50*time.Millisecond {
			log.Printf("memory: FreeOSMemory took %v", d)
		}
	}()
}

// reclaimable is how many bytes of the heap a collection would free and
// give back: the garbage made since the last one, and the pages freed
// that Go still holds.
func reclaimable() uint64 {
	s := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(s)
	for _, x := range s {
		if x.Value.Kind() != metrics.KindUint64 {
			return 0
		}
	}
	objects, live, free := s[0].Value.Uint64(), s[1].Value.Uint64(), s[2].Value.Uint64()
	var garbage uint64
	if objects > live {
		garbage = objects - live
	}
	return garbage + free
}
