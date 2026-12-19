package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

const (
	startupCacheVersion = 1
	startupCacheTTL     = 7 * 24 * time.Hour
)

var startupCachePath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "startup_cache.json"), nil
}

// startupCache stores non-sensitive UI metadata (home sections, basic profile
// display fields, and sidebar playlist summaries) so the next launch can render
// immediately while refreshing in the background.
type startupCache struct {
	Version      int                `json:"version"`
	SavedAt      time.Time          `json:"savedAt"`
	Profile      *netease.Profile   `json:"profile,omitempty"`
	Mine         []netease.Playlist `json:"mine,omitempty"`
	Saved        []netease.Playlist `json:"saved,omitempty"`
	Featured     []netease.Playlist `json:"featured,omitempty"`
	Charts       []netease.Playlist `json:"charts,omitempty"`
	Daily        []netease.Track    `json:"daily,omitempty"`
	RecPlaylists []netease.Playlist `json:"recPlaylists,omitempty"`
}

type startupCacheSaves struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	gen     uint64
	written uint64
}

func loadStartupCache(now time.Time) (*startupCache, bool) {
	path, err := startupCachePath()
	if err != nil {
		return nil, false
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var c startupCache
	if json.Unmarshal(b, &c) != nil {
		return nil, false
	}
	if c.Version != startupCacheVersion || c.SavedAt.IsZero() {
		return nil, false
	}
	if now.Sub(c.SavedAt) > startupCacheTTL {
		return nil, false
	}
	if len(c.Featured) == 0 && len(c.Charts) == 0 && c.Profile == nil {
		return nil, false
	}
	return &c, true
}

func (a *app) restoreStartupCache() bool {
	c, ok := loadStartupCache(time.Now())
	if !ok {
		return false
	}
	a.applyStartupCache(c)
	return true
}

func (a *app) applyStartupCache(c *startupCache) {
	if c == nil {
		return
	}
	a.bootFromCache = true
	if c.Profile != nil {
		p := *c.Profile
		a.profile = &p
		a.bootCacheUID = p.UserID
		a.mine = slices.Clone(c.Mine)
		a.saved = slices.Clone(c.Saved)
	} else {
		a.bootCacheUID = 0
	}
	a.featured = slices.Clone(c.Featured)
	a.charts = slices.Clone(c.Charts)
	a.daily = slices.Clone(c.Daily)
	a.recPlaylists = slices.Clone(c.RecPlaylists)
}

func (a *app) saveStartupCacheAsync() {
	if a.win == nil || isolatedProfile {
		return
	}
	if len(a.featured) == 0 && len(a.charts) == 0 && a.profile == nil {
		return
	}
	path, err := startupCachePath()
	if err != nil {
		return
	}
	snap := startupCache{
		Version:      startupCacheVersion,
		SavedAt:      time.Now(),
		Mine:         slices.Clone(a.mine),
		Saved:        slices.Clone(a.saved),
		Featured:     slices.Clone(a.featured),
		Charts:       slices.Clone(a.charts),
		Daily:        slices.Clone(a.daily),
		RecPlaylists: slices.Clone(a.recPlaylists),
	}
	if a.profile != nil {
		p := *a.profile
		snap.Profile = &p
	}
	if a.cacheSaves == nil {
		a.cacheSaves = &startupCacheSaves{}
	}
	s := a.cacheSaves
	s.mu.Lock()
	s.gen++
	gen := s.gen
	s.mu.Unlock()
	go func() {
		b, err := json.Marshal(snap)
		if err != nil {
			return
		}
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		s.mu.Lock()
		if gen < s.written {
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
		if writeFileAtomic(path, b, 0o600) != nil {
			return
		}
		s.mu.Lock()
		if gen > s.written {
			s.written = gen
		}
		s.mu.Unlock()
	}()
}

func (a *app) clearStartupCache() {
	path, err := startupCachePath()
	if a.cacheSaves != nil {
		s := a.cacheSaves
		s.mu.Lock()
		s.gen++
		clearGen := s.gen
		s.written = clearGen
		s.mu.Unlock()
		if err != nil {
			return
		}
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		s.mu.Lock()
		stillLatest := s.gen == clearGen
		s.mu.Unlock()
		if stillLatest {
			_ = os.Remove(path)
		}
		return
	}
	if err != nil {
		return
	}
	_ = os.Remove(path)
}
