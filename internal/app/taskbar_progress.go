package app

import (
	"time"

	"github.com/egoist/mygo"
)

// progressSteps is how finely the taskbar button shows the song's progress:
// finer than its few dozen pixels, and coarse enough that a second does not
// always move it.
const progressSteps = 1000

// A progressShown is what the taskbar button shows of the song: how far it
// has played, in steps, and whether it is paused.
type progressShown struct {
	on     bool
	paused bool
	step   int
}

// syncProgress shows on the taskbar button how far the song has played, if
// the listener wants it to: yellow while it is paused. It tells the taskbar
// only of a change.
func (a *app) syncProgress() {
	if a.win == nil || a.pl == nil {
		a.stopProgress()
		return
	}
	var want progressShown
	if d := a.pl.Duration(); a.settings.TaskbarProgress && a.hasSong() && d > 0 {
		at := min(max(float64(a.pl.Position())/float64(d), 0), 1)
		want = progressShown{on: true, paused: !a.pl.Playing() && !a.pl.Loading(), step: int(at * progressSteps)}
	}
	if want == a.progressAt {
		a.followProgress()
		return
	}
	a.progressAt = want
	switch {
	case !want.on:
		a.win.SetProgressBar(mygo.ProgressBar{})
	case want.paused:
		a.win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressPaused, Value: float64(want.step) / progressSteps})
	default:
		a.win.SetProgressBar(mygo.ProgressBar{State: mygo.ProgressNormal, Value: float64(want.step) / progressSteps})
	}
	a.followProgress()
}

// progressDue reports whether the taskbar's progress has to move on its
// own: only while a song plays, as a paused one stays where it is.
func progressDue(on, hasSong, playing bool, d time.Duration) bool {
	return on && hasSong && playing && d > 0
}

// followProgress moves the taskbar's progress on every second while a song
// plays, whether the window draws or not. Paused, stopped or with the
// setting off, it leaves no timer behind.
func (a *app) followProgress() {
	if a.win == nil || a.pl == nil ||
		!progressDue(a.settings.TaskbarProgress, a.hasSong(), a.pl.Playing(), a.pl.Duration()) {
		a.stopProgress()
		return
	}
	if a.progressTimer != nil {
		return
	}
	a.progressGen++
	gen := a.progressGen
	a.progressTimer = time.AfterFunc(time.Second, func() {
		mygo.RunOnMain(func() {
			if gen != a.progressGen {
				return
			}
			a.progressTimer = nil
			a.syncProgress()
		})
	})
}

// stopProgress stops the taskbar's clock, as the app quits.
func (a *app) stopProgress() {
	a.progressGen++
	if a.progressTimer != nil {
		a.progressTimer.Stop()
		a.progressTimer = nil
	}
}
