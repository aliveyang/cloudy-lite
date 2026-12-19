package app

import (
	"sync"
	"time"

	"netease-music-mygo/internal/netease"
)

// bootTrace records startup milestone timings and slow frames during the
// initial 5 seconds to the diagnostic log. Zero-value is a no-op (e.g. tests).
type bootTrace struct {
	mu      sync.Mutex
	start   time.Time
	seen    map[string]bool
	jankCnt int
}

func (b *bootTrace) begin() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.start = time.Now()
	b.seen = map[string]bool{}
	b.jankCnt = 0
	b.mu.Unlock()
}

func (b *bootTrace) mark(stage string) {
	if b == nil {
		return
	}
	b.mu.Lock()
	if b.start.IsZero() || b.seen[stage] {
		b.mu.Unlock()
		return
	}
	b.seen[stage] = true
	ms := time.Since(b.start).Milliseconds()
	b.mu.Unlock()
	netease.DiagNote("boot %s +%dms", stage, ms)
}

func (b *bootTrace) active() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	ok := !b.start.IsZero()
	b.mu.Unlock()
	return ok
}

// noteFrame logs frames exceeding 16ms during the first 5 seconds after launch.
func (b *bootTrace) noteFrame(d time.Duration) {
	if b == nil || d <= 16*time.Millisecond {
		return
	}
	b.mu.Lock()
	if b.start.IsZero() || time.Since(b.start) > 5*time.Second || b.jankCnt >= 20 {
		b.mu.Unlock()
		return
	}
	b.jankCnt++
	ms := time.Since(b.start).Milliseconds()
	b.mu.Unlock()
	netease.DiagNote("boot slow-frame +%dms took=%dms", ms, d.Milliseconds())
}

// postHomeFallbackDelay starts background library/download scans even if the
// home API never responds (e.g., offline startup).
const postHomeFallbackDelay = 15 * time.Second

func (a *app) schedulePostHomeFallback() {
	if a.win == nil {
		return
	}
	time.AfterFunc(postHomeFallbackDelay, func() {
		a.post(a.startPostHomeWork)
	})
}

// startPostHomeWork triggers deferred disk scans and secondary font preloading
// once the home screen has settled, avoiding I/O contention during startup.
func (a *app) startPostHomeWork() {
	if a.scansStarted || a.win == nil {
		return
	}
	a.scansStarted = true
	a.loadLibraryLater()
	a.scanDownloadsSoon()
	a.preloadSecondaryFonts()
}
