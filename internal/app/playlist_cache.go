package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

const (
	playlistCacheVersion  = 1
	playlistCacheTTL      = 7 * 24 * time.Hour
	playlistCacheMaxFiles = 16
	playlistCacheMaxBytes = 10 << 20 // 10 MB per account cap
)

var playlistCacheDir = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathCache)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "playlist-cache"), nil
}

type playlistDiskEntry struct {
	Version  int              `json:"version"`
	UID      int64            `json:"uid"`
	SavedAt  time.Time        `json:"savedAt"`
	Playlist netease.Playlist `json:"playlist"`
}

var playlistCacheMu sync.Mutex

func (a *app) playlistCacheEpochNow() uint64 {
	v, _ := a.playlistCacheEpoch.Load().(uint64)
	return v
}

func (a *app) cacheUID() int64 {
	if a.profile != nil {
		return a.profile.UserID
	}
	return a.bootCacheUID
}

func playlistCacheFile(dir string, uid, id int64) string {
	return filepath.Join(dir, fmt.Sprintf("%d_%d.json", uid, id))
}

func loadPlaylistDisk(uid, id int64, now time.Time) (*netease.Playlist, bool) {
	if id <= 0 {
		return nil, false
	}
	dir, err := playlistCacheDir()
	if err != nil {
		return nil, false
	}
	path := playlistCacheFile(dir, uid, id)
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	var entry playlistDiskEntry
	if json.Unmarshal(b, &entry) != nil {
		return nil, false
	}
	if entry.Version != playlistCacheVersion || entry.UID != uid || entry.SavedAt.IsZero() {
		return nil, false
	}
	if now.Sub(entry.SavedAt) > playlistCacheTTL || len(entry.Playlist.Tracks) == 0 {
		return nil, false
	}
	// Touch mtime so LRU eviction keeps recently opened playlists.
	_ = os.Chtimes(path, now, now)
	pl := entry.Playlist
	return &pl, true
}

// loadPlaylistCacheAsync reads a sharded playlist JSON off the main thread for
// instant SWR rendering while the network refresh runs in parallel.
func (a *app) loadPlaylistCacheAsync(id int64) {
	if a.win == nil || isolatedProfile || id <= 0 || a.playlists[id] != nil {
		return
	}
	uid := a.cacheUID()
	gen := a.accountGen
	epoch := a.playlistCacheEpochNow()
	go func() {
		pl, ok := loadPlaylistDisk(uid, id, time.Now())
		if !ok {
			return
		}
		a.post(func() {
			if gen != a.accountGen || epoch != a.playlistCacheEpochNow() || a.playlists[id] != nil {
				return
			}
			a.playlists[id] = pl
			a.markPlaylistFull(id, false)
			delete(a.plErr, id)
		})
	}()
}

// savePlaylistCacheAsync persists a playlist shard off the main thread and
// enforces the file count and byte budget via LRU eviction.
func (a *app) savePlaylistCacheAsync(pl *netease.Playlist) {
	if a.win == nil || isolatedProfile || pl == nil || pl.ID <= 0 || len(pl.Tracks) == 0 {
		return
	}
	uid := a.cacheUID()
	epoch := a.playlistCacheEpochNow()
	likedID := int64(0)
	for _, m := range a.mine {
		if m.SpecialType == 5 {
			likedID = m.ID
			break
		}
	}
	if pl.SpecialType == 5 {
		likedID = pl.ID
	}
	snap := *pl
	snap.Tracks = slices.Clone(pl.Tracks)
	snap.TrackIDs = slices.Clone(pl.TrackIDs)
	entry := playlistDiskEntry{
		Version:  playlistCacheVersion,
		UID:      uid,
		SavedAt:  time.Now(),
		Playlist: snap,
	}
	go a.savePlaylistCacheEntry(entry, epoch, likedID)
}

// savePlaylistCacheEntry writes a shard unless a clear overtook the snapshot.
func (a *app) savePlaylistCacheEntry(entry playlistDiskEntry, epoch uint64, likedID int64) {
	dir, err := playlistCacheDir()
	if err != nil {
		return
	}
	b, err := json.Marshal(entry)
	if err != nil {
		return
	}
	playlistCacheMu.Lock()
	defer playlistCacheMu.Unlock()
	if epoch != a.playlistCacheEpochNow() {
		return
	}
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	path := playlistCacheFile(dir, entry.UID, entry.Playlist.ID)
	if writeFileAtomic(path, b, 0o600) != nil {
		return
	}
	prunePlaylistCacheLocked(dir, entry.UID, likedID)
}

func prunePlaylistCacheLocked(dir string, uid, likedID int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type item struct {
		path    string
		size    int64
		modTime time.Time
		pinned  bool
	}
	likedName := fmt.Sprintf("%d_%d.json", uid, likedID)
	prefix := fmt.Sprintf("%d_", uid)
	var files []item
	var total int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), prefix) || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		files = append(files, item{
			path:    filepath.Join(dir, e.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
			pinned:  likedID > 0 && e.Name() == likedName,
		})
		total += info.Size()
	}
	if len(files) <= playlistCacheMaxFiles && total <= playlistCacheMaxBytes {
		return
	}
	// Oldest first; pinned (liked songs) last so it is evicted only if alone over cap.
	slices.SortFunc(files, func(x, y item) int {
		if x.pinned != y.pinned {
			if x.pinned {
				return 1
			}
			return -1
		}
		return x.modTime.Compare(y.modTime)
	})
	kept := len(files)
	for _, f := range files {
		if kept <= playlistCacheMaxFiles && total <= playlistCacheMaxBytes {
			break
		}
		_ = os.Remove(f.path)
		kept--
		total -= f.size
	}
}

// clearPlaylistCache removes all cached playlist shards on sign-out or account switch.
func (a *app) clearPlaylistCache() {
	a.playlistCacheEpoch.Store(a.playlistCacheEpochNow() + 1)
	dir, err := playlistCacheDir()
	if err != nil {
		return
	}
	remove := func() {
		playlistCacheMu.Lock()
		defer playlistCacheMu.Unlock()
		_ = os.RemoveAll(dir)
	}
	if a.win != nil {
		go remove()
	} else {
		remove()
	}
}
