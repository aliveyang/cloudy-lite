package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
)

func TestPlaylistDiskCacheRoundTripAndEviction(t *testing.T) {
	dir := t.TempDir()
	origDir := playlistCacheDir
	playlistCacheDir = func() (string, error) { return dir, nil }
	defer func() { playlistCacheDir = origDir }()

	now := time.Now().Truncate(time.Second)
	uid := int64(42)

	pl := netease.Playlist{
		ID:          1001,
		Name:        "纯音",
		SpecialType: 5,
		Tracks:      []netease.Track{{ID: 1, Name: "空空"}},
	}
	b, err := json.Marshal(playlistDiskEntry{
		Version:  playlistCacheVersion,
		UID:      uid,
		SavedAt:  now,
		Playlist: pl,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := playlistCacheFile(dir, uid, pl.ID)
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}

	got, ok := loadPlaylistDisk(uid, pl.ID, now.Add(time.Hour))
	if !ok || got == nil || got.Name != "纯音" || len(got.Tracks) != 1 {
		t.Fatalf("expected valid playlist shard, got ok=%v pl=%+v", ok, got)
	}
	// Wrong UID must not match.
	if _, ok := loadPlaylistDisk(99, pl.ID, now.Add(time.Hour)); ok {
		t.Fatal("playlist shard leaked across accounts")
	}
	// Expired shard must not load.
	if _, ok := loadPlaylistDisk(uid, pl.ID, now.Add(playlistCacheTTL+time.Minute)); ok {
		t.Fatal("expired playlist shard should not load")
	}

	// Verify LRU eviction keeps liked playlist pinned and enforces playlistCacheMaxFiles.
	for i := int64(2000); i < 2000+playlistCacheMaxFiles+4; i++ {
		item := netease.Playlist{ID: i, Name: fmt.Sprintf("P%d", i), Tracks: []netease.Track{{ID: i, Name: "S"}}}
		raw, err := json.Marshal(playlistDiskEntry{
			Version:  playlistCacheVersion,
			UID:      uid,
			SavedAt:  now,
			Playlist: item,
		})
		if err != nil {
			t.Fatal(err)
		}
		p := playlistCacheFile(dir, uid, i)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		ts := now.Add(time.Duration(i-2000) * time.Second)
		_ = os.Chtimes(p, ts, ts)
	}
	// Set liked playlist mtime oldest to verify pinning protects it from eviction.
	old := now.Add(-time.Hour)
	_ = os.Chtimes(path, old, old)
	playlistCacheMu.Lock()
	prunePlaylistCacheLocked(dir, uid, pl.ID)
	playlistCacheMu.Unlock()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > playlistCacheMaxFiles {
		t.Fatalf("expected at most %d cached playlists, got %d", playlistCacheMaxFiles, len(entries))
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("pinned liked playlist should survive eviction, err=%v", err)
	}

	// clearPlaylistCache removes the directory cleanly.
	a := newTestApp()
	a.clearPlaylistCache()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("expected playlist cache dir removed, stat err=%v", err)
	}
}

func TestSignedInSameAccountPreservesPlaylists(t *testing.T) {
	a := newTestApp()
	a.applyStartupCache(&startupCache{
		Version: startupCacheVersion,
		SavedAt: time.Now(),
		Profile: &netease.Profile{UserID: 7, Nickname: "Alice"},
		Mine:    []netease.Playlist{{ID: 101, Name: "纯音"}},
	})
	a.playlists[101] = &netease.Playlist{ID: 101, Name: "纯音", Tracks: []netease.Track{{ID: 1, Name: "空空"}}}

	a.signedIn(&netease.Profile{UserID: 7, Nickname: "Alice"})
	if a.playlists[101] == nil || len(a.playlists[101].Tracks) != 1 {
		t.Fatal("same-account signedIn should preserve loaded playlists")
	}

	a.signedIn(&netease.Profile{UserID: 99, Nickname: "Bob"})
	if a.playlists[101] != nil {
		t.Fatal("account switch should clear previous account playlists")
	}
}

func TestBootTraceLifecycleHitchRing(t *testing.T) {
	bt := &bootTrace{}
	bt.begin()
	// Simulate past the 5s startup window.
	bt.mu.Lock()
	bt.start = time.Now().Add(-10 * time.Second)
	bt.mu.Unlock()

	// Below hitchThreshold (32ms) is ignored after boot.
	bt.noteFrame(20 * time.Millisecond)
	if got := bt.recentHitches(); len(got) != 0 {
		t.Fatalf("expected 0 hitches for 20ms frame, got %d", len(got))
	}

	// Overflow the ring buffer and verify cap + chronological order.
	for i := range hitchRingSize + 10 {
		bt.noteFrame(time.Duration(40+i) * time.Millisecond)
	}
	got := bt.recentHitches()
	if len(got) != hitchRingSize {
		t.Fatalf("expected ring size %d, got %d", hitchRingSize, len(got))
	}
	if got[0].took != 50*time.Millisecond || got[len(got)-1].took != time.Duration(40+hitchRingSize+9)*time.Millisecond {
		t.Fatalf("unexpected ring bounds: first=%v last=%v", got[0].took, got[len(got)-1].took)
	}
}

func TestAdvancedSyncSettingsHelpers(t *testing.T) {
	var zero settings
	if zero.focusRefreshGap() != 60*time.Second {
		t.Fatalf("default focusRefreshGap = %v", zero.focusRefreshGap())
	}
	if zero.pollPersonalGap() != 3*time.Minute {
		t.Fatalf("default pollPersonalGap = %v", zero.pollPersonalGap())
	}
	if zero.trayWarmDelay() != 3*time.Minute {
		t.Fatalf("default trayWarmDelay = %v", zero.trayWarmDelay())
	}

	custom := settings{FocusRefreshSec: 120, PollPersonalMin: -1, TrayWarmMin: -1}
	if custom.focusRefreshGap() != 120*time.Second || custom.pollPersonalGap() != 0 || custom.trayWarmDelay() != 0 {
		t.Fatalf("custom settings helpers mismatch: %v %v %v", custom.focusRefreshGap(), custom.pollPersonalGap(), custom.trayWarmDelay())
	}
}

func TestArtCacheLRUPromotesOnPeek(t *testing.T) {
	c := newArtCache(func(func()) {})
	c.limit = 30
	c.add("a", &artwork{size: 10})
	c.add("b", &artwork{size: 10})
	c.add("c", &artwork{size: 10})
	// Touch "a" so "b" becomes least recently used.
	c.peek("a")
	c.add("d", &artwork{size: 10}) // triggers trim to 22 -> evicts "b" and "c"
	if c.art["a"] == nil || c.art["d"] == nil {
		t.Fatalf("expected promoted 'a' and new 'd' to remain in LRU cache")
	}
	if c.art["b"] != nil {
		t.Fatalf("expected least recently used 'b' to be evicted")
	}
}

// One account's cache budget is not spent on another account's shards.
func TestPlaylistCachePruneOnlyCountsAccount(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	write := func(uid, id int64, at time.Time) string {
		t.Helper()
		raw, err := json.Marshal(playlistDiskEntry{
			Version:  playlistCacheVersion,
			UID:      uid,
			SavedAt:  at,
			Playlist: netease.Playlist{ID: id, Tracks: []netease.Track{{ID: id}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		p := playlistCacheFile(dir, uid, id)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}
	other := write(99, 1, now.Add(-time.Hour))
	for i := range playlistCacheMaxFiles + 3 {
		write(42, 500+int64(i), now.Add(time.Duration(i)*time.Second))
	}
	playlistCacheMu.Lock()
	prunePlaylistCacheLocked(dir, 42, 0)
	playlistCacheMu.Unlock()
	if _, err := os.Stat(other); err != nil {
		t.Fatal("another account's shard was pruned")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	mine := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "42_") {
			mine++
		}
	}
	if mine != playlistCacheMaxFiles {
		t.Fatalf("kept %d shards for uid 42, want %d", mine, playlistCacheMaxFiles)
	}
}

// A save snapshotted before a clear must not write after it; a current save
// still writes.
func TestPlaylistCacheSaveAfterClearIsDropped(t *testing.T) {
	dir := t.TempDir()
	origDir := playlistCacheDir
	playlistCacheDir = func() (string, error) { return dir, nil }
	defer func() { playlistCacheDir = origDir }()
	a := newTestApp()
	entry := playlistDiskEntry{
		Version:  playlistCacheVersion,
		UID:      42,
		SavedAt:  time.Now(),
		Playlist: netease.Playlist{ID: 1001, Tracks: []netease.Track{{ID: 1}}},
	}
	stale := a.playlistCacheEpochNow()
	a.clearPlaylistCache()
	a.savePlaylistCacheEntry(entry, stale, 0)
	if _, err := os.Stat(playlistCacheFile(dir, 42, 1001)); !os.IsNotExist(err) {
		t.Fatalf("a save overtaken by clear wrote its shard, stat err=%v", err)
	}
	a.savePlaylistCacheEntry(entry, a.playlistCacheEpochNow(), 0)
	if _, ok := loadPlaylistDisk(42, 1001, time.Now()); !ok {
		t.Fatal("a current save did not write the shard")
	}
}

// A long focus cooldown must not suppress the shorter polling interval.
func TestPollGapNotSuppressedByLongerFocusGap(t *testing.T) {
	last := time.Now()
	if refreshDue(last, last.Add(time.Minute), 5*time.Minute) {
		t.Fatal("five-minute focus gap let a refresh through after one minute")
	}
	if !refreshDue(last, last.Add(time.Minute), time.Minute) {
		t.Fatal("one-minute poll gap did not let a refresh through after one minute")
	}
}
