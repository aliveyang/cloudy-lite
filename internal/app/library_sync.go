package app

import (
	"sync"
	"time"

	"netease-music-mygo/internal/netease"
)

const personalRefreshGap = 60 * time.Second

var (
	fetchPlaylist          = netease.PlaylistDetail
	fetchPlaylistStream    = netease.PlaylistDetailStream
	fetchLiked             = netease.LikedIDs
	fetchPersonalPlaylists = netease.UserPlaylists
)

type librarySync struct {
	at     time.Time
	busy   bool
	pollAt time.Time
}

type libraryReply struct {
	liked              []int64
	made, saved        []netease.Playlist
	likesErr, listsErr error
}

// freshenPersonal checks changes made on another device without emptying
// any page. Focus and re-entry share a configurable throttle.
func (a *app) freshenPersonal() {
	a.freshenHome()
	a.refreshLibraryWithin(time.Now(), a.settings.focusRefreshGap())
	if a.route.page == pagePlaylist {
		a.loadPlaylist(a.route.id, false)
	}
}

func (a *app) pollPersonal(now time.Time) {
	if a.mem.trayHidden {
		return
	}
	gap := a.settings.pollPersonalGap()
	if gap <= 0 {
		return
	}
	if now.Sub(a.librarySync.pollAt) < gap {
		return
	}
	a.librarySync.pollAt = now
	a.freshenHome()
	a.refreshLibraryWithin(now, gap)
	if a.route.page == pagePlaylist {
		a.loadPlaylist(a.route.id, false)
	}
}

func (a *app) refreshLibrary(now time.Time) {
	a.refreshLibraryWithin(now, a.settings.focusRefreshGap())
}

func refreshDue(last, now time.Time, gap time.Duration) bool {
	return gap <= 0 || now.Sub(last) >= gap
}

func (a *app) refreshLibraryWithin(now time.Time, gap time.Duration) {
	if a.profile == nil || a.win == nil || a.librarySync.busy || len(a.likeEdits) != 0 || a.likeBatches != 0 || !refreshDue(a.librarySync.at, now, gap) {
		return
	}
	a.librarySync.busy, a.librarySync.at = true, now
	uid, gen, revision := a.profile.UserID, a.accountGen, a.likeRevision
	go func() {
		var r libraryReply
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			r.liked, r.likesErr = fetchLiked(uid)
		}()
		go func() {
			defer wg.Done()
			r.made, r.saved, r.listsErr = fetchPersonalPlaylists(uid)
		}()
		wg.Wait()
		a.post(func() { a.libraryAnswered(gen, revision, r) })
	}()
}

func (a *app) libraryAnswered(gen, revision int, r libraryReply) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	a.librarySync.busy = false
	// A heart changed after this request started. Keep that newer state,
	// including its playlist edits, until the next quiet refresh.
	if revision != a.likeRevision || len(a.likeEdits) != 0 || a.likeBatches != 0 {
		return
	}
	if r.likesErr == nil {
		a.liked = make(map[int64]bool, len(r.liked))
		for _, id := range r.liked {
			a.liked[id] = true
		}
		a.heartsGone(a.liked, time.Now())
	}
	if r.listsErr == nil {
		a.mine, a.saved = r.made, r.saved
		a.saveStartupCacheAsync()
	}
}

func (a *app) isLikedPlaylist(id int64) bool {
	if pl := a.playlists[id]; pl != nil && pl.SpecialType == 5 {
		return true
	}
	for _, pl := range a.mine {
		if pl.ID == id && pl.SpecialType == 5 {
			return true
		}
	}
	return false
}
