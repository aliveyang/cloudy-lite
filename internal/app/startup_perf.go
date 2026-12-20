package app

import (
	"sync"
	"time"

	"netease-music-mygo/internal/netease"
)

const (
	hitchRingSize  = 50
	hitchThreshold = 32 * time.Millisecond
)

type frameHitch struct {
	at   time.Time
	took time.Duration
}

// bootTrace records startup milestone timings, initial 5s slow frames (>16ms),
// and a lightweight full-lifecycle ring buffer of severe hitches (>32ms).
// Zero-value is a no-op (e.g. tests).
type bootTrace struct {
	mu       sync.Mutex
	start    time.Time
	seen     map[string]bool
	jankCnt  int
	hitches  [hitchRingSize]frameHitch
	hitchPos int
	hitchLen int
	lastLog  time.Time
}

func (b *bootTrace) begin() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.start = time.Now()
	b.seen = map[string]bool{}
	b.jankCnt = 0
	b.hitchPos = 0
	b.hitchLen = 0
	b.lastLog = time.Time{}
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

// noteFrame logs frames exceeding 16ms during the first 5 seconds after launch,
// and records severe hitches (>32ms) into a fixed-size ring buffer throughout
// the app's lifecycle.
func (b *bootTrace) noteFrame(d time.Duration) {
	if b == nil || d <= 16*time.Millisecond {
		return
	}
	now := time.Now()
	b.mu.Lock()
	if b.start.IsZero() {
		b.mu.Unlock()
		return
	}
	elapsed := now.Sub(b.start)
	if elapsed <= 5*time.Second && b.jankCnt < 20 {
		b.jankCnt++
		b.mu.Unlock()
		netease.DiagNote("boot slow-frame +%dms took=%dms", elapsed.Milliseconds(), d.Milliseconds())
		return
	}
	if d < hitchThreshold {
		b.mu.Unlock()
		return
	}
	b.hitches[b.hitchPos] = frameHitch{at: now, took: d}
	b.hitchPos = (b.hitchPos + 1) % hitchRingSize
	if b.hitchLen < hitchRingSize {
		b.hitchLen++
	}
	shouldLog := b.lastLog.IsZero() || now.Sub(b.lastLog) >= 5*time.Second
	if shouldLog {
		b.lastLog = now
	}
	b.mu.Unlock()
	if shouldLog {
		netease.DiagNote("ui hitch +%dms took=%dms", elapsed.Milliseconds(), d.Milliseconds())
	}
}

// recentHitches returns the recorded severe frame hitches in chronological order.
func (b *bootTrace) recentHitches() []frameHitch {
	if b == nil {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hitchLen == 0 {
		return nil
	}
	out := make([]frameHitch, b.hitchLen)
	start := (b.hitchPos - b.hitchLen + hitchRingSize) % hitchRingSize
	for i := range b.hitchLen {
		out[i] = b.hitches[(start+i)%hitchRingSize]
	}
	return out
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

// startPostHomeWork triggers deferred disk scans, menu index preloads, and
// secondary font preloading once the home screen has settled.
func (a *app) startPostHomeWork() {
	if a.scansStarted || a.win == nil {
		return
	}
	a.scansStarted = true
	a.preloadOwnLyricsAsync()
	a.preloadOwnCoversAsync()
	a.loadDownloads(false)
	a.loadLibraryLater()
	a.scanDownloadsSoon()
	a.preloadSecondaryFonts()
}
