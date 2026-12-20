package app

import (
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

type pageKind int

const (
	pageHome pageKind = iota
	pageDaily
	pageCharts
	pagePlaylist
	pageSearch
	pageFM
	pageArtist
	pageAlbum
	pageUser
	pagePodcast
	pagePodcasts
	pageDownloads
	pageRecent
	pageCloud
	pageStyle // the day's songs in the styles picked
	pageLocal // the listener's own music, in the folders they chose
	// pageHistoryDaily shows the past daily recommendations NetEase keeps.
	pageHistoryDaily
)

type route struct {
	page pageKind
	// id is the playlist, artist, album, user or podcast the page shows.
	id int64
	// query and kind are what a search page searched for.
	query string
	kind  netease.SearchType
}

// app is the state both windows show. Everything in it is read and changed
// on the main thread: by the views, and by goroutines through post.
type app struct {
	// scrobbleStart is the song whose start NetEase was told, for its end
	// to follow (scrobble.go); zero when none.
	scrobbleStart netease.ScrobblePlay

	savingCover bool // a cover fetch or save dialog is already in progress

	// automation is the socket tools on this computer operate the app
	// through, always (automation_server.go).
	automation *automationServer

	win  *mygo.Window
	tray *mygo.Tray // the icon in the menu bar or notification area, while it shows
	art  *artCache
	pl   *player.Player
	pal  palette

	otherAudio otherAudioCtrl

	trayPopup trayPopupWindow // Windows' independent, short-lived tray menu
	// trayPopupDone stops watching for a press outside it, and trayPopupClosed
	// is when a press outside last closed it.
	trayPopupDone   chan struct{}
	trayPopupClosed time.Time

	// thumbsAt is what the taskbar thumbnail shows (thumbbar.go),
	// thumbDark whether the taskbar is dark, and altTab whether Alt+Tab is
	// open (thumbswitch_windows.go).
	thumbsAt  *thumbState
	thumbDark bool
	altTab    bool

	route   route
	history []route
	forward []route // the pages gone back from, the last first to go to

	profile    *netease.Profile
	accountGen int // rejects results from an earlier login, including the same account
	// loginDone is closed as another login takes the place of the one in
	// accountGen: work sent in steps stops, not to go on as another account.
	loginDone chan struct{}
	// privAsked is when NetEase was last asked what may be played of a
	// song, and queueRechecked when the queue was (playable_recheck.go).
	privAsked map[int64]time.Time
	// privKnown is what NetEase last said may be played of songs, by ID,
	// for lists kept without it.
	privKnown map[int64]netease.Privilege
	// vip is the memberships of who is signed in, the highest first
	// (vip_tags.go).
	vip []netease.Membership
	// vipKnown is whether vip is what NetEase said for this sign-in, rather
	// than not asked yet or not answered: only then are levels locked.
	vipKnown bool
	// openWithOn is whether Cloudy is among the apps that open songs, as
	// the settings last asked the system; nil, not asked yet.
	openWithOn     *bool
	queueRechecked time.Time
	mine, saved    []netease.Playlist // the listener's playlists: made, and saved
	savingPl       map[int64]bool     // the playlists whose saving or its end is on its way
	recPlaylists   []netease.Playlist // the day's playlists picked for the listener
	recOpen        bool               // 今日为你推荐 shows all of them
	myAlbums       []netease.AlbumProfile
	myAlbumsErr    string
	myAlbumsBusy   bool
	login          loginState
	accountOpen    bool           // the dropdown of the account row shows
	accountMenuH   float32        // the account menu's full height, as last laid out
	accountShut    time.Time      // when a press outside put the account menu away
	naming         nameDialog     // the name of a playlist asked for
	deleting       deleteDialog   // whether to delete a playlist, asked
	signingOut     bool           // whether to sign out, asked
	liked          map[int64]bool // the songs the listener likes
	likeEdits      map[int64]*likeEdit
	likeNext       time.Time   // earliest next individual song request
	hearts         []madeHeart // given here lately, nil until read
	likeRevision   int         // local edits newer than a personal-data request
	likeBatches    int         // bulk requests still being sent
	librarySync    librarySync
	playlistAt     map[int64]time.Time
	redCounts      map[int64]*redCountState
	queueTakeOut   []netease.Track // songs to take out of the queue as it is built next
	queueRowsBuilt bool            // a queue's rows were built this frame, to take them out with
	chorus         chorusState     // where songs' choruses are (chorus.go)
	toast          string          // a message to show once
	toastAs        string          // what the toast says the state of, to take the place of the last
	picked         pickedUp        // the song a login picked up, waiting to play

	// The episodes the listener likes, and doesn't, as far as NetEase has
	// answered, and those asked about: see ui_like.go.
	likedPrograms, askedPrograms map[int64]bool

	daily             []netease.Track
	featured          []netease.Playlist
	playlistFilter    int
	playlistPill      ui.Rect
	filteredPlaylists [len(playlistFilters)]*playlistBrowseData
	charts            []netease.Playlist
	homeErr           string
	homeLoading       bool
	homeGen           int       // counts loads of the home page, to drop what an old one gives
	homeAt            time.Time // when what the home page shows was asked for

	playlists     map[int64]*netease.Playlist
	playlistsFull map[int64]bool // loaded from a complete answer, not cache or stage 1
	loadingPl     map[int64]bool
	plErr         map[int64]string
	artists       map[int64]*artistData
	artistTab     int // what an artist's page lists: artistHot, artistLatest, artistAlbums or artistEvents
	albums        map[int64]*albumData
	users         map[int64]*userData
	podcasts      map[int64]*podcastData
	podcastTab    *podcastTab // the podcasts tab's lists
	trackList     ui.ListState
	trackRow      []int // the row of trackList each song shown is at
	groupRow      []int // the row of trackList each album's title is at, sorted by album
	rowsCache     trackRowsCache
	batch         batchSelection
	// Where the page and the sidebar are scrolled, kept while Now Playing
	// covers them, unbuilt.
	pageScroll ui.ScrollState
	// listScroll is where the list of songs is scrolled, which its floating
	// buttons move (listFloats); listBox is where it shows, and listLocate
	// the row it goes to, set right where the first step fell short, or -1.
	listScroll ui.ScrollState
	listBox    ui.Rect
	listLocate int
	listAim    int // the row to head for, once it knows where it starts, or 0
	listWait   int // frames until then
	navScroll  ui.ScrollState
	scrolled   route // the page trackList and pageScroll are of

	mineCollapsed, savedCollapsed bool
	mineSidebar                   mineSidebar
	albumsCollapsed               bool
	mineView                      mineView // the search on the listener's page, and the kinds opened on it

	query        string
	searchBox    ui.Handle
	filterBox    ui.Handle             // the search among a playlist's songs
	searches     map[route]*searchData // the results of each search, by its page
	pageSeen     map[route]time.Time   // when each page kept loaded last showed (trimPageCaches)
	searched     route                 // the search last shown, which the sidebar goes back to
	suggestions  suggestState          // what the search field's query may be after
	suggestShown suggestShown          // what the search field's popup showed last, as it goes

	nowPlaying bool
	npFull     bool       // Now Playing taking the whole screen
	fullHintAt time.Time  // when the bubble telling of F11 first showed in this run
	sysAccent  string     // the desktop's accent as #RRGGBB, "" where it has none
	sysOpaque  bool       // the desktop asks for opaque surfaces: Windows's transparency effects off
	npOpen     bool       // Now Playing as it last showed: open or not
	mem        memRelease // memory given back when the app is quiet (releaseSoon)
	npPane     int        // paneLyrics, paneQueue, paneProgram or paneWiki
	// postQ holds the functions goroutines post for the main thread. They
	// run in batches so results arriving together draw one frame.
	postQ          *postQueue
	live           bool // true once the app is running with a live main loop (even while NewWindow builds frame 1)
	saves          *sessionSaves
	resumes        *resumeSaves
	settingsSaves  *settingsSaves
	cacheSaves     *startupCacheSaves
	bootPerf       *bootTrace
	bootFromCache  bool
	bootCacheUID   int64
	scansStarted   bool
	fontPreloaded  bool
	viewportH      float32
	artFrameBudget int
	artDeferred    bool
	artDeferStreak int
	dpiScale       float32
	// npComments is whether the comments are out, in their drawer at
	// the right of Now Playing (ui_comment_drawer.go).
	npComments   bool
	npDrawer     float32 // how far out the drawer is, eased, 0 to 1
	npPaneTop    float32 // how far the cover beside the pane starts below its top
	lyricScroll  ui.ScrollState
	lyricFollow  lyricFollow
	lyricWheel   float32   // the wheel over a lyric value, short of a step
	lyricWheelAt time.Time // when it last turned, its value not kept yet
	lyricAt      int
	lyricDots    lyricDots // the dots through a break in the lyrics (#428)
	lyricTrack   int64
	// deskLit is how many characters of the line sung standing on the
	// desktop have been sung, while it is laid out, or -1 (deskColumn).
	deskLit      float32
	queueList    ui.ListState
	queueAt      int             // the row of the queue pane last scrolled to, -1 while it is hidden
	more         moreState       // what 1.2.13's additions keep (more_state.go)
	loginKnown   *bool           // whether the app starts at login, once asked
	sideDragging bool            // the sidebar's edge is being dragged
	shownTracks  []netease.Track // the songs the page lists now, for choosing among them
	recent       recentState     // the songs played on this computer
	cloud        cloudState      // the listener's music cloud drive
	up           uploadState     // the songs going up to the cloud drive
	outputList   outputList      // the audio outputs, as last listed
	comments     commentState
	tabCount     rollState // the count on the comments' tab, as it rolls

	fmMode        int           // the FM mode chosen, in fmModes
	radioStarting string        // the radio asked for its first songs, or ""
	playGen       int           // counts what was asked to play once loaded (play_request.go)
	playlistPlay  *playlistPlay // the playlist to play once it has loaded, if one is

	volume      float64
	volumeOpen  bool        // the volume popover of the player bar shows
	volumeHover hoverOpen   // how the pointer opened it, and when it last was over it
	effects     effectsView // the pane of the sound effects
	auto        autoState   // the effects chosen for the song playing
	mutedFrom   float64
	volumeSave  *time.Timer // keeps the volume a moment after it last moved

	// underTop and underBottom say whether the page has content under its
	// bars, which show their scroll edges then.
	underTop, underBottom bool
	barScrub              scrubState
	npScrub               scrubState
	glowColor             ui.Color             // the color of Now Playing's glow, from the cover's
	menu                  paneMenu             // the menu open, if one is (ui_pane.go)
	npPill                ui.Rect              // where the tab chosen is, in the row of tabs
	barBox                ui.Rect              // where the player bar is, which Now Playing grows from
	barSpot, npSpot       ui.Rect              // the bar's cover and Now Playing's
	uiFrame               uint64               // the views built so far, for telling a rebuilt view from one kept
	panelShutAt           map[string]time.Time // when a press outside last put a named pane away
	dialogsUp             int                  // how many dialogs this frame built so far
	pageDir               int                  // the way the page last changed: 1 in, -1 back, 0 across
	feedback              feedbackState        // the message being written, in the settings
	roam                  *roamer              // what deals the songs of styles
	deskWin               *mygo.Window         // the window that floats, once opened
	appIconKey            string               // which icon the taskbar or Dock was given (syncAppIcon)
	customIconAt          time.Time            // when the listener's own icon was last chosen, to read it again
	deskBtn               ui.Rect              // the player bar's button of the desktop lyrics, while it shows
	deskLineAt            ui.Rect              // where the desktop lyrics laid out their line last
	deskClock             lyricClock           // the desktop lyrics' clock, kept for layout parity
	desk                  deskState            // the desktop lyrics' unlock button, and what they keep out of the way of
	sleep                 sleepState           // the timer that pauses the music
	keys                  shortcutState        // the global keys and the menu keys
	npPointer             bool                 // the pointer is over Now Playing
	restoreY              float32              // how far to scroll the page coming back
	keeps                 []pageKeep           // how the pages back and forward were left (nav_keep.go)
	keepRow               int                  // the row of trackList to show at the top, coming back, or 0
	dlLayout              downloadLayoutView   // the settings' rows of how downloads are laid out
	selectPlain           bool                 // paneSelect is a value and its ⌄, as the settings' rows have it
	localFiles            atomic.Value         // the listener's files the player plays songs from (local_match.go)
	plView                plView               // how the playlist open is searched and sorted
	headGone              float32              // how far the page's header has scrolled away
	sideColor             ui.Color             // what the sidebar shows, as it eases
	playSpot              ui.Rect              // where the play button last built is
	npArt                 *artwork             // the cover whose colors Now Playing shows
	quiet                 quietState           // the quiet parts of the song playing, for its hot comments
	quitting              bool

	settings     settings
	settingsView settingsView    // the settings panel
	shownLines   shownCache      // the lyrics shown, without credits if hidden
	support      supportState    // the support page (支持 Cloudy), under 关于
	cacheUsed    int64           // the bytes the song cache takes, -1 until measured
	otherUsed    int64           // and the pictures' (art_disk.go)
	fontList     []uiFont        // the fonts on offer here (fontChoices)
	fontsLoaded  map[string]bool // the fonts of files registered, by id (loadFont)

	// The songs saved to disk, the ones on their way there, and where both
	// are kept.
	dl  downloadState
	lib localLibrary
	// The covers and lyrics the listener chose for their playlists and songs.
	ownCovers ownCovers
	ownLyrics ownLyricsIndex
	opened    *openedFiles // the songs opened with Cloudy, coming in
	// playlistCacheEpoch drops cache reads and saves overtaken by a clear.
	playlistCacheEpoch atomic.Value // uint64

	restored     bool        // playback picked up where it was left
	savedSession string      // the session as last kept
	sessionDue   bool        // a save of the session is due
	resume       resumeState // where playlists were left (#145)

	style         styleState   // the day's songs in the styles picked
	deck          deckState    // the home page's calendar of the daily and style cards
	hist          historyDaily // the past daily recommendations NetEase keeps
	deckDrawer    bool         // the settings' drawer of what the calendar holds is open
	deckSort      deckSort     // a page dragged to a new place in that drawer
	sideDrawer    bool         // the settings' drawer of what the sidebar shows is open
	sideSort      sideSort     // an item dragged to a new place in it
	homeDrawer    bool         // the settings' drawer of the home page's sections is open
	homeSort      sideSort     // a section dragged to a new place in it
	queueAdding   bool         // the queue's drawer of playlists to add it to is open
	radar         radarState   // NetEase's radars on the home page
	lyricDownload lyricDownloadState
	progressAt    progressShown // what the taskbar button last showed of the song
	progressTimer *time.Timer   // moves it while a song plays
	progressGen   int           // drops a tick overtaken by another
}

// postBatchDelay is how long functions posted together wait to run as one
// frame: long enough to gather a burst of completions, shorter than a frame
// at 60 a second.
const postBatchDelay = 16 * time.Millisecond

// postQueue is the batch goroutines post for the main thread.
type postQueue struct {
	mu        sync.Mutex
	fns       []func()
	scheduled bool
}

// post runs fn on the main thread with the other functions posted around
// the same time, then syncs the taskbar and redraws the windows once.
// Without a window, as in tests, it drops fn.
//
// A post is not ordered against a direct mygo.RunOnMain call: code that
// needs one to happen before the other must not mix them.
func (a *app) post(fn func()) {
	if (!a.live && a.win == nil) || a.postQ == nil {
		return
	}
	q := a.postQ
	q.mu.Lock()
	q.fns = append(q.fns, fn)
	if !q.scheduled {
		q.scheduled = true
		time.AfterFunc(postBatchDelay, func() { mygo.RunOnMain(a.flushPosts) })
	}
	q.mu.Unlock()
}

// flushPosts runs the functions posted since the last batch on the main
// thread, then draws once for all of them.
func (a *app) flushPosts() {
	q := a.postQ
	if q == nil {
		return
	}
	q.mu.Lock()
	fns := q.fns
	q.fns = nil
	q.scheduled = false
	q.mu.Unlock()
	if len(fns) == 0 {
		return
	}
	for _, fn := range fns {
		fn()
	}
	a.syncThumbs()
	a.redraw()
}

// postQuiet returns a post that runs fn on the main thread but redraws
// only if shown, asked there, says what fn changed is on screen: progress
// every tenth of a second that nothing shows wakes no window.
func (a *app) postQuiet(shown func() bool) func(func()) {
	return func(fn func()) {
		if a.win == nil {
			return
		}
		mygo.RunOnMain(func() {
			fn()
			if shown() {
				a.redraw()
			}
		})
	}
}

func (a *app) redraw() {
	if a.trayPopup != nil {
		a.trayPopup.Invalidate()
	}
	if a.win != nil && a.win.IsVisible() {
		a.win.Invalidate()
	}
	if a.deskWin != nil && a.deskWin.IsVisible() {
		a.deskWin.Invalidate()
	}
}

// shotHook, when set, drives the app to check its design.
var shotHook func(a *app)

func (a *app) showMain() {
	if automationQuiet() {
		// The AI's press, which leaves the window where it is.
		return
	}
	if a.win != nil {
		if a.win.IsMinimized() {
			a.win.Restore()
		}
		a.win.Show()
		a.win.Focus()
		// From the menu bar alone the app may be inactive.
		mygo.App.Focus()
	}
}

// Run runs the app until it quits.
func Run() error {
	if err := prepareIsolatedProfile(); err != nil {
		return err
	}
	a := &app{
		playlists:     map[int64]*netease.Playlist{},
		loadingPl:     map[int64]bool{},
		plErr:         map[int64]string{},
		postQ:         &postQueue{},
		saves:         &sessionSaves{},
		resumes:       &resumeSaves{},
		settingsSaves: &settingsSaves{},
		cacheSaves:    &startupCacheSaves{},
		bootPerf:      &bootTrace{},
		artists:       map[int64]*artistData{},
		albums:        map[int64]*albumData{},
		users:         map[int64]*userData{},
		podcasts:      map[int64]*podcastData{},
		podcastTab:    &podcastTab{},
		searches:      map[route]*searchData{},
		lyricAt:       -1,
		queueAt:       -1,
		cacheUsed:     -1,
		otherUsed:     -1,
	}
	a.bootPerf.begin()
	// One Cloudy at a time: launched again, it shows the window of the one
	// running, from the tray too, and goes. An update starts the new
	// version after the old one let go of the lock.
	if !mygo.App.RequestSingleInstanceLock() {
		return nil
	}
	mygo.App.OnSecondInstance(func(args []string, _ string) {
		// Started out of sight (the MCP server, in the background): the
		// window stays where it is.
		if !hasArg(args, "--hidden") {
			a.showMain()
		}
	})
	a.listenForOpenedFiles()
	if !isolatedProfile {
	}
	// After the lock, and in the data directory where it stays.
	startCrashLog()
	mygo.App.SetLanguages(appLanguage)
	mygo.App.WhenReady(func() {
		a.live = true
		a.bootPerf.mark("when-ready")
		a.settings = loadSettings()
		if isolatedProfile {
			a.settings.GlobalKeys = false
			a.settings.Volume = isolatedVolume()
		}
		a.sideFold()
		netease.StartDiagLog(mygo.App.Version())
		a.applyOutput()
		a.settings.applyAppearance()
		a.loadUIFont()
		a.npPane = a.lyricsPaneChosen()
		// Before the window: on Windows it lays out its content as it is
		// made, and the view asks the player what plays.
		a.art = newArtCache(a.post)
		a.art.onFirstLoad = func() { a.bootPerf.mark("first-cover") }
		if dir := otherCacheDir(a.settings.CacheFolder); dir != "" {
			a.art.disk = newArtDisk(dir, int64(a.settings.OtherCacheMB)<<20)
		}
		a.pl = player.New(a.post)
		a.pl.PodcastSpeed = a.settings.PodcastSpeed
		a.pl.SetEffects(a.currentEffects(), false)
		a.pl.Quality = func() string { return a.settings.Quality }
		a.useMoreWords()
		a.useOwnLyrics()
		a.useOwnCovers()
		a.pl.Normalize = func() bool { return a.settings.Normalize }
		a.pl.Crossfade = a.crossfade
		a.pl.Cache = newSongCache(a.settings.CacheFolder, a.settings.CacheMB)
		go func() {
			loud := openLoudness()
			curves := openCurves()
			a.post(func() {
				if a.pl != nil {
					a.pl.Loud = loud
					a.pl.Curves = curves
				}
			})
		}()
		go player.DropStreamSpools()
		a.pl.LocalFile = a.localFileFor
		a.noteDownloadsAtStart()
		if !isolatedProfile {
			if a.restoreStartupCache() {
				a.bootPerf.mark("cache-restored")
			}
		}
		a.pl.Listened = func(t netease.Track, played time.Duration, ended bool) {
			a.listened(t, played, ended)
			a.remember(t, played, ended)
		}
		a.pl.Leaving = a.noteSpot
		a.pl.SongStopped = func() {
			a.sleep.minutes = 0
			a.toast = "定时结束，本首播完后已暂停"
		}
		a.pl.Changed = func() {
			a.onOtherAudioPlayerChanged()
			a.keepSession()
			a.followResume()
			a.autoFollow()
			a.syncThumbs()
			a.scrobbleStarted()
			a.wakeDeskWatch()
			a.wakeQuiet()
			a.releaseTraySong()
			// 暂停后的桌面歌词已停止定时刷新，恢复播放时需唤醒其他窗口。
			a.redraw()
		}
		a.volume = a.settings.Volume
		a.pl.SetVolume(a.volume)
		a.syncOtherAudio()
		startHidden := a.startsHidden()
		a.art.setHidden(startHidden)
		if startHidden {
			a.mem.trayHidden = true
			a.hushQuiet()
		}
		if d := mygo.Screen.PrimaryDisplay(); d.ScaleFactor > 0 {
			a.dpiScale = float32(d.ScaleFactor)
		}
		a.win = mygo.NewWindow(mygo.WindowOptions{
			Title:         mygo.App.Name(),
			Width:         1180,
			Height:        780,
			MinWidth:      880,
			MinHeight:     580,
			StateKey:      "main",
			TitleBarStyle: mygo.TitleBarHidden,
			// As tall as the edge over a page (Linux, Windows).
			TitleBarHeight: buttonsHeight,
			// Inset from the corner, within the sidebar, as macOS 26's
			// apps with a sidebar place them.
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Vibrancy:             mygo.VibrancyNone,
			BackgroundColor:      "light-dark(#ffffff, #141416)",
			Content:              ui.View(a.view),
			// Started at login, as the listener asked: to the tray.
			Hidden: startHidden,
		})
		a.bootPerf.mark("window-created")
		if d := mygo.Screen.DisplayMatching(a.win.Bounds()); d.ScaleFactor > 0 {
			a.dpiScale = float32(d.ScaleFactor)
		}
		a.setMenu()
		if isolatedProfile {
			// Signed out, whoever is signed in to the listener's Cloudy.
			a.signedIn(nil)
			quitWithParent()
		} else {
			a.boot()
		}
		a.syncAutomation()
		a.applyGlobalKeys()
		a.watchAltTab()
		// From the menu bar alone, the Dock icon shows while the window
		// does.
		a.syncDock()
		a.win.OnShow(func() {
			a.mem.trayHidden = false
			a.cancelTrayHard()
			a.wakeQuiet()
			a.art.setHidden(false)
			a.syncDock()
			a.redraw()
		})
		a.win.OnHide(func() {
			a.syncDock()
			a.releaseHidden(true)
		})
		// Shown or switched to the morning after, it shows the new day's.
		a.win.OnFocus(func() {
			a.freshenPersonal()
			a.recheckQueue(false)
		})
		a.win.OnBlur(func() {
			a.releaseAfter(blurDelay, eventWorth)
		})
		a.win.OnMinimize(func() {
			a.releaseHidden(false)
		})
		a.win.OnRestore(func() {
			a.mem.trayHidden = false
			a.cancelTrayHard()
			a.wakeQuiet()
			a.art.setHidden(false)
			a.redraw()
		})
		a.listenForDrops()
		a.watchQuiet()
		a.schedulePostHomeFallback()
		a.applyTray()
		a.applyDeskLyrics()
		mygo.Screen.OnDisplaysChanged(func() { a.post(a.refitFloats) })
		// The thumbnail's buttons, and their glyphs as the taskbar turns
		// light or dark.
		a.readTaskbarDark()
		a.readSysAccent()
		mygo.Theme.OnUpdated(func() {
			a.post(func() {
				a.readTaskbarDark()
				a.readSysAccent()
			})
		})
		// A window restored in full screen (by a run that ended in it) is
		// known to be, so that F11 takes it out.
		a.npFull = a.win.IsFullScreen()
		if shotHook != nil {
			shotHook(a)
		}
		// Closing the window hides it: music plays on, and the Dock icon
		// or the tray's brings it back. A Linux desktop without a tray
		// has neither, so there closing it quits, as it does wherever the
		// listener asked for that (settings.CloseQuits).
		a.win.OnClose(func(e *mygo.CloseEvent) {
			if a.quitting {
				return
			}
			e.PreventDefault()
			if !a.settings.CloseQuits && (runtime.GOOS == "darwin" || a.tray != nil) {
				a.hideMain()
			} else {
				mygo.App.Quit()
			}
		})
		// The player and window exist from here: start the taskbar clock
		// once, then let player changes keep it going.
		a.followProgress()
	})
	keep := func() {
		a.settings.Volume = a.volume
		a.flushSettingsSave()
		a.saveSession()
	}
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		a.flushPosts()
		a.stopProgress()
		a.stopOtherAudio()
		a.stopAutomation()
		// Out of full screen before the window's state is kept, or the
		// next run opens in it.
		a.setNpFull(false)
		a.quitting = true
		keep()
	})
	// Windows ending the session (shutting down, signing out) ends the app
	// without a quit: what was kept would be lost, the volume back at 80%
	// at every start (a viewer, 1.3.2).
	mygo.App.OnQuit(func() {
		if !a.quitting {
			a.quitting = true
			keep()
		}
	})
	// Windows leaves an icon in the notification area after its app until
	// the pointer passes over it.
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		a.closeTrayPopup()
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnActivate(func(bool) { a.showMain() })
	return mygo.App.Run()
}
