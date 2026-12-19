package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func TestStartupCacheRoundTripAndTTL(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "startup_cache.json")
	origPath := startupCachePath
	startupCachePath = func() (string, error) { return path, nil }
	defer func() { startupCachePath = origPath }()

	now := time.Now().Truncate(time.Second)
	snap := startupCache{
		Version: startupCacheVersion,
		SavedAt: now.Add(-2 * 24 * time.Hour),
		Profile: &netease.Profile{UserID: 42, Nickname: "Tester"},
		Mine:    []netease.Playlist{{ID: 1, Name: "Liked"}},
		Featured: []netease.Playlist{
			{ID: 10, Name: "Featured"},
		},
		Charts: []netease.Playlist{
			{ID: 20, Name: "Chart"},
		},
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	got, ok := loadStartupCache(now)
	if !ok || got.Profile == nil || got.Profile.UserID != 42 || len(got.Featured) != 1 {
		t.Fatalf("expected valid cache within TTL, got ok=%v cache=%+v", ok, got)
	}

	// Expired after 7 days.
	if _, ok := loadStartupCache(now.Add(6 * 24 * time.Hour)); ok {
		t.Fatalf("expected cache older than 7 days to expire")
	}

	// Clearing removes the cache file.
	a := newTestApp()
	a.clearStartupCache()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("expected cache file removed, stat err=%v", err)
	}
}

func TestStartupCacheRevalidateNoFlicker(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "startup_cache.json")
	origPath := startupCachePath
	startupCachePath = func() (string, error) { return path, nil }
	defer func() { startupCachePath = origPath }()

	origFetchHome := fetchHome
	fetchHome = func(bool) homeReply { return homeReply{err: errors.New("offline")} }
	defer func() { fetchHome = origFetchHome }()

	a := newTestApp()
	a.applyStartupCache(&startupCache{
		Version:      startupCacheVersion,
		SavedAt:      time.Now(),
		Profile:      &netease.Profile{UserID: 7, Nickname: "Alice"},
		Mine:         []netease.Playlist{{ID: 101, Name: "My List"}},
		Featured:     []netease.Playlist{{ID: 201, Name: "Cached Featured"}},
		Charts:       []netease.Playlist{{ID: 301, Name: "Cached Chart"}},
		RecPlaylists: []netease.Playlist{{ID: 401, Name: "Cached Rec"}},
	})

	// Same-account boot must keep cached content in place (no blank flicker).
	a.signedIn(&netease.Profile{UserID: 7, Nickname: "Alice"})
	if len(a.featured) != 1 || len(a.charts) != 1 || len(a.mine) != 1 || len(a.recPlaylists) != 1 {
		t.Fatalf("same-account signedIn cleared cached startup state: featured=%d charts=%d mine=%d rec=%d",
			len(a.featured), len(a.charts), len(a.mine), len(a.recPlaylists))
	}

	// Offline refresh failure must preserve the cached home data rather than showing an error page.
	a.homeAnswered(a.homeGen, time.Now(), homeReply{err: errors.New("offline")})
	if a.homeErr != "" || len(a.featured) != 1 {
		t.Fatalf("offline error should preserve cached home, err=%q featured=%d", a.homeErr, len(a.featured))
	}

	// Switching to another account clears the previous account's cached data.
	a.signedIn(&netease.Profile{UserID: 99, Nickname: "Bob"})
	if len(a.featured) != 0 || len(a.mine) != 0 {
		t.Fatalf("account switch should clear old cached data, featured=%d mine=%d", len(a.featured), len(a.mine))
	}
}

func TestArtReleaseBatchedSingleTimer(t *testing.T) {
	origSchedule := scheduleArtRelease
	origRelease := releaseArtPixels
	defer func() {
		scheduleArtRelease = origSchedule
		releaseArtPixels = origRelease
	}()

	var scheduled int
	var trigger func()
	scheduleArtRelease = func(_ time.Duration, fn func()) *time.Timer {
		scheduled++
		trigger = fn
		return time.NewTimer(time.Hour)
	}
	var released int
	releaseArtPixels = func(*ui.Bitmap) {
		released++
	}

	c := newArtCache(func(fn func()) { fn() })
	c.scheduleRelease(&ui.Bitmap{})
	c.scheduleRelease(&ui.Bitmap{})
	c.scheduleRelease(&ui.Bitmap{})

	if scheduled != 1 {
		t.Fatalf("expected 1 batched release timer, got %d", scheduled)
	}
	if trigger == nil {
		t.Fatal("expected release callback")
	}
	trigger()
	if released != 3 {
		t.Fatalf("expected all 3 bitmaps released in one flush, got %d", released)
	}
	// A subsequent load starts a fresh batch.
	c.scheduleRelease(&ui.Bitmap{})
	if scheduled != 2 {
		t.Fatalf("expected a new timer after previous batch flushed, got %d", scheduled)
	}
}

func TestCardCoverPxFollowsDPI(t *testing.T) {
	a := newTestApp()
	cases := []struct {
		scale float32
		want  int
	}{
		{0, 240},
		{1.0, 240},
		{1.25, 240},
		{1.5, 320},
		{2.0, 400},
	}
	for _, tc := range cases {
		a.dpiScale = tc.scale
		if got := a.cardCoverPx(); got != tc.want {
			t.Errorf("dpiScale=%.2f: got %d, want %d", tc.scale, got, tc.want)
		}
	}
}

func TestViewportCoverGatingFirstFrameBudget(t *testing.T) {
	a := newTestApp()
	a.viewportH = 780
	a.artFrameBudget = 0

	var zeroBox ui.Element
	allowed := 0
	for range 30 {
		if a.shouldLoadCover(zeroBox) {
			allowed++
		}
	}
	if allowed != firstFrameCoverBudget {
		t.Fatalf("first-frame unknown-bounds budget: got %d, want %d", allowed, firstFrameCoverBudget)
	}
	if !a.artDeferred {
		t.Fatalf("expected artDeferred=true when unknown-bounds covers exceed budget")
	}
}

func TestPeekLiveSkipsFailedAndPromotesGone(t *testing.T) {
	c := newArtCache(func(func()) {})
	c.add("https://example.com/fail.jpg", &artwork{failed: true, retryAt: time.Now().Add(time.Minute)})
	if got := c.peekLive("https://example.com/fail.jpg"); got != nil {
		t.Fatalf("peekLive must return nil for failed artwork so retries can run")
	}

	okArt := &artwork{size: 100}
	c.add("https://example.com/ok.jpg", okArt)
	c.letGo(map[string]bool{"https://example.com/ok.jpg": true})
	if got := c.peekLive("https://example.com/ok.jpg"); got != okArt {
		t.Fatalf("peekLive should return live artwork from weak cache")
	}
	if _, promoted := c.art["https://example.com/ok.jpg"]; !promoted {
		t.Fatalf("peekLive should promote weak-cache hit back into c.art")
	}
}

func TestSignedInClearsVIPOnSignOut(t *testing.T) {
	a := newTestApp()
	a.vip = []netease.Membership{{}}
	a.vipKnown = true
	a.signedIn(nil)
	if len(a.vip) != 0 || a.vipKnown {
		t.Fatalf("signedIn(nil) must clear VIP state, got vip=%v known=%v", a.vip, a.vipKnown)
	}
}

func TestApplyRestoredSessionDoesNotClobberActiveQueue(t *testing.T) {
	a := newTestApp()
	initialGen := a.pl.QueueGeneration()
	// Simulate user starting playback before async session restore completes.
	a.pl.Restore(player.Session{
		Queue: []netease.Track{{ID: 999, Name: "Active"}},
		Order: []int{0},
		At:    0,
	})
	stale := playbackSession{}
	stale.Queue = []netease.Track{{ID: 1, Name: "Old"}}
	stale.Order = []int{0}
	a.applyRestoredSession(`{"queue":[{"id":1}]}`, stale, initialGen)
	if cur := a.pl.Current(); cur == nil || cur.ID != 999 {
		t.Fatalf("stale async session restore clobbered active queue: cur=%+v", cur)
	}
}

// Regression: on Windows, NewWindow builds frame 1 before assigning a.win;
// post() must queue work while a.live is true so frame-1 artwork callbacks are
// not dropped and stranded in artCache.busy forever.
func TestPostQueuesWhenLiveBeforeWindowAssigned(t *testing.T) {
	a := newTestApp()
	a.live = true
	a.win = nil
	a.postQ.scheduled = true // prevent timer from calling mygo.RunOnMain in unit test
	ran := false
	a.post(func() { ran = true })
	a.flushPosts()
	if !ran {
		t.Fatal("expected post() to enqueue callback when a.live is true even while a.win is nil")
	}
}
