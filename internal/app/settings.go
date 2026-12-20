package app

import (
	"encoding/json"
	"log"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/player"
)

// settings are the listener's choices, kept in settings.json in the user
// data directory.
type settings struct {
	// DeckOrder is the order of the calendar's pages, by deckID, those not
	// in it after; DeckOff the pages the listener took out of it.
	DeckOrder []string `json:"deckOrder,omitempty"`
	DeckOff   []string `json:"deckOff,omitempty"`
	// Quality is the level of the streams: standard, higher, exhigh,
	// lossless or hires.
	Quality string `json:"quality"`
	// Appearance is light, dark, or system to follow the system.
	Appearance string `json:"appearance"`
	// Font is the font of the app's text (uiFonts): empty for the default.
	Font string `json:"font,omitempty"`
	// LyricFont is the font of the lyrics, in Now Playing and on the
	// desktop, the same ids as Font: empty follows Font.
	LyricFont string `json:"lyricFont,omitempty"`
	// FontLatin and FontJa are the fonts of the app's Latin letters and
	// digits and of its Japanese, LyricFontLatin and LyricFontJa the
	// lyrics' (fontLangs): empty follows Font, or LyricFont.
	FontLatin      string `json:"fontLatin,omitempty"`
	FontJa         string `json:"fontJa,omitempty"`
	LyricFontLatin string `json:"lyricFontLatin,omitempty"`
	LyricFontJa    string `json:"lyricFontJa,omitempty"`
	// AlbumGrid shows the albums of local music and downloads sorted by
	// album as a grid of covers rather than a list (ui_album_grid.go).
	AlbumGrid bool `json:"albumGrid,omitempty"`
	// NpGear is which of 播放页 and 歌词 Now Playing's gear opens at:
	// "nowPlaying" or "lyrics", the one last looked at from there, or ""
	// for the one of the tab showing (a viewer, 2026-12-10).
	NpGear string `json:"npGear,omitempty"`
	// AccentCover takes the accent from the cover playing: else the app's red.
	AccentCover bool `json:"accentCover"`
	// Accent is the color the listener gave the app, #RRGGBB, or empty for
	// the app's red: the light and the dark take their own shade of it, and
	// the window and the sidebar a breath of it.
	Accent string `json:"accent,omitempty"`
	// WallHall is the hall of the thanks wall the support page last showed;
	// a later one, opened since, is shown arriving once.
	WallHall int `json:"wallHall,omitempty"`
	// AlbumSort is how the albums the listener saved are listed: by time,
	// name or artist; empty for the time.
	AlbumSort string `json:"albumSort,omitempty"`
	// GlobalKeys has the shortcuts work from any app.
	GlobalKeys bool `json:"globalKeys"`
	// Shortcuts are the listener's own global shortcuts, by action id; an
	// action absent here uses its defaults.
	Shortcuts map[string]string `json:"shortcuts,omitempty"`
	// LyricScale is the size of lyrics, of their size as designed: 0 for 1.
	LyricScale float64 `json:"lyricScale,omitempty"`
	// NpCalm fades Now Playing's controls while it is left alone.
	NpCalm bool `json:"npCalm"`
	// MoreWords looks for word-timed lyrics elsewhere (the AMLL TTML
	// database, Kugou) for songs NetEase times only by line.
	MoreWords bool `json:"moreWords"`
	// LyricShift is how many milliseconds a song's lyrics run early, by its
	// ID, where they don't keep time with it.
	LyricShift map[int64]int `json:"lyricShift,omitempty"`
	// DeskLyrics shows the lyrics in a window of their own, over the others,
	// at DeskX and DeskY, or at the foot of the screen, DeskScale of their
	// size as designed. DeskLock lets the pointer through them.
	DeskLyrics bool    `json:"deskLyrics"`
	DeskLock   bool    `json:"deskLock"`
	DeskStyle  string  `json:"deskStyle,omitempty"`
	DeskScale  float64 `json:"deskScale,omitempty"`
	DeskX      int     `json:"deskX,omitempty"`
	DeskY      int     `json:"deskY,omitempty"`
	// DeskOverFullscreen keeps the desktop lyrics showing while a game or
	// a video is full screen in front; off, they hide until it leaves, for
	// a window over a full-screen game costs it frames.
	DeskOverFullscreen bool `json:"deskOverFullscreen,omitempty"`
	// DeskVertical stands the desktop lyrics up, character under character,
	// the line sung on the right and the one under it to its left.
	DeskVertical bool `json:"deskVertical,omitempty"`
	// DeskHideStopped hides the desktop lyrics while nothing plays, paused
	// or stopped, and shows them again as it plays.
	DeskHideStopped bool `json:"deskHideStopped,omitempty"`
	// DeskTrans shows a line's translation under it on the desktop, and
	// DeskRoman how it reads in Latin letters (音译), both at once if both
	// are on.
	// DeskNext shows the line that follows when neither is shown.
	DeskTrans bool `json:"deskTrans"`
	DeskRoman bool `json:"deskRoman,omitempty"`
	DeskNext  bool `json:"deskNext"`
	// DeskColor is the color the desktop lyrics light in: "" for the
	// cover's, "accent" for the app's, else one of deskColors.
	DeskColor string `json:"deskColor,omitempty"`
	// ChorusMarks shows the choruses on the progress bars (#94): off
	// unless turned on, also for those updating.
	ChorusMarks bool `json:"chorusMarks,omitempty"`
	// DeskFont is the desktop lyrics' own font, "" for the lyrics'.
	DeskFont string `json:"deskFont,omitempty"`
	// DeskDown keeps the desktop lyrics down on the desktop, under the
	// other windows, as the mini window's 固定在桌面 does (#233).
	DeskDown bool `json:"deskDown,omitempty"`
	// DeskNoUnlock shows no unlock button over locked lyrics, for a pointer
	// passing over them in a game not to unlock them (#255): the tray's
	// menu, the shortcut or the settings unlock them.
	DeskNoUnlock bool `json:"deskNoUnlock,omitempty"`
	// DeskAlign is where lying lyrics' lines line up: "" in the middle,
	// "left" or "right", for lyrics by a screen's edge to grow away from it
	// (#173).
	DeskAlign string `json:"deskAlign,omitempty"`
	// DeskOpacity is how opaque the lyrics are, their tools not: 0 for
	// whole, else from deskOpacityMin to 1 (#173).
	DeskOpacity float64 `json:"deskOpacity,omitempty"`
	// HideCredits leaves the lines naming who made a song, as 作词 and
	// 作曲, out of the lyrics shown.
	HideCredits bool `json:"hideCredits,omitempty"`
	// UIZoom is how much larger than as designed the window shows
	// everything: 0 for 1.
	UIZoom float64 `json:"uiZoom,omitempty"`
	// TaskbarProgress shows how far the song has played on the window's
	// taskbar button.
	TaskbarProgress bool `json:"taskbarProgress,omitempty"`
	// Volume is where the volume was left, from 0 to 1.
	Volume float64 `json:"volume"`
	// Normalize evens out the loudness of tracks, by what NetEase
	// measured of each.
	Normalize bool `json:"normalize"`
	// Crossfade fades each song out as it ends into the next fading in,
	// over CrossfadeSec seconds (0 for 3).
	Crossfade    bool `json:"crossfade,omitempty"`
	CrossfadeSec int  `json:"crossfadeSec,omitempty"`
	// ClickAdds plays a song clicked in a list after the one playing, the
	// queue left as it was, instead of the list becoming the queue. Search
	// always adds, whatever this says.
	ClickAdds bool `json:"clickAdds,omitempty"`
	// HotComments shows a song's hot comments in its quiet parts, in
	// place of the lyrics (quietComment): the listener turns it on.
	HotComments bool `json:"hotComments"`
	// HotAll shows the hot comments all through the song, in place of
	// the lyrics, as NetEase’s 心动乐评 does, not only in its quiet parts.
	HotAll bool `json:"hotAll,omitempty"`
	// AppIcon is where the app's icon shows on macOS (appIcons); elsewhere
	// it is always in the notification area.
	AppIcon string `json:"appIcon"`
	// IconLook is the app's icon as it runs (iconLooks): "" the gradient,
	// "solid", or "custom", the listener's own picture.
	IconLook string `json:"iconLook,omitempty"`
	// CacheMB is how many megabytes the songs kept on disk may take; 0
	// keeps none.
	CacheMB int `json:"cacheMB"`
	// DownloadFolder is where the songs they download are kept; empty for
	// the Cloudy Downloads folder among their music.
	DownloadFolder string `json:"downloadFolder,omitempty"`
	// CacheFolder is the folder the songs played are kept in, in a folder of
	// their own; empty for the app's cache directory.
	CacheFolder string `json:"cacheFolder,omitempty"`
	// OtherCacheMB is how many megabytes the pictures kept on disk may
	// take, the covers and avatars (art_disk.go), apart from the songs'.
	OtherCacheMB int `json:"otherCacheMB"`
	// SideOrder is the order of the sidebar's entries and groups, by
	// sideItem id; SideHidden those it does not show, and SideFolded the
	// groups that start folded (side_custom.go).
	SideOrder  []string `json:"sideOrder,omitempty"`
	SideHidden []string `json:"sideHidden,omitempty"`
	SideFolded []string `json:"sideFolded,omitempty"`
	// HomeOrder is the order of the home page's sections, by homeSection
	// id; HomeHidden those it does not show (#228).
	HomeOrder  []string `json:"homeOrder,omitempty"`
	HomeHidden []string `json:"homeHidden,omitempty"`
	// LocalFolders are the folders of the listener's own music, which the
	// 本地音乐 page lists and watches.
	LocalFolders []string `json:"localFolders,omitempty"`
	// SearchHistory keeps submitted keywords, most recent first.
	SearchHistory []string `json:"searchHistory,omitempty"`
	// LyricTrans shows the translation under each line of lyrics. Off is
	// kept too.
	LyricTrans bool `json:"lyricTrans"`
	// LyricRoman shows over each line how it reads in Latin letters (音译),
	// as the desktop lyrics do (DeskRoman), for the lyrics that have it.
	LyricRoman bool `json:"lyricRoman,omitempty"`
	// DownloadQuality is the level songs download at; empty for Quality.
	DownloadQuality string `json:"downloadQuality,omitempty"`
	// DownloadDirs and DownloadName lay downloads out in DownloadFolder:
	// the folders a song goes in, and its file's name, templates of
	// download.Layout (#83). Empty, in the folder itself, as
	// "{artist} - {title}".
	DownloadDirs string `json:"downloadDirs,omitempty"`
	DownloadName string `json:"downloadName,omitempty"`
	// PreferLocal plays a NetEase song from a file of the local music
	// folders or the download folder of the same title and artist, as long
	// within 2 s, rather than from the network (#84). Off by default: a
	// file of the same name may be another take.
	PreferLocal bool `json:"preferLocal,omitempty"`
	// StartHidden opens the app to the tray, its window hidden, when it
	// starts as the listener logs in.
	StartHidden bool `json:"startHidden,omitempty"`
	// CloseQuits quits the app as its window is closed, rather than hiding
	// it to the tray with the music playing on.
	CloseQuits bool `json:"closeQuits,omitempty"`
	// PodcastSpeed is how fast episodes play, their pitch kept: 0 for 1.
	PodcastSpeed float64 `json:"podcastSpeed,omitempty"`
	// OutputDevice is the endpoint ID of the output music plays through;
	// empty for the system's default, which it follows.
	OutputDevice string `json:"outputDevice,omitempty"`
	// Exclusive has music play through the output alone, at each track's
	// rate: WASAPI's exclusive mode on Windows, hog mode on macOS.
	Exclusive bool `json:"exclusive,omitempty"`
	// OtherAudioMode pauses or ducks playback when another app plays audio
	// on the same output device (Windows): "", "pause", or "duck".
	OtherAudioMode string `json:"otherAudioMode,omitempty"`
	// OtherAudioDuck is the target perceived volume ratio when ducked (0.05..0.80).
	OtherAudioDuck float64 `json:"otherAudioDuck,omitempty"`
	// OtherAudioDebounceMs is how long other audio must play before triggering (ms).
	OtherAudioDebounceMs int `json:"otherAudioDebounceMs"`
	// OtherAudioResumeMs is how long after other audio stops before resuming (ms).
	OtherAudioResumeMs int `json:"otherAudioResumeMs"`
	// SidebarWidth is how wide the listener dragged the sidebar, 0 for its
	// own width; SidebarSize how large its rows are: "", large or huge.
	SidebarWidth int    `json:"sidebarWidth,omitempty"`
	SidebarSize  string `json:"sidebarSize,omitempty"`
	// SidebarAll lists every playlist and album in the sidebar, rather than
	// the first few with a way to the listener's page for the rest.
	SidebarAll bool `json:"sidebarAll,omitempty"`
	// SidebarPlaylistOrder keeps the order of created playlists by account.
	SidebarPlaylistOrder map[int64][]int64 `json:"sidebarPlaylistOrder,omitempty"`
	// SidebarRecent lists the listener's own playlists in the sidebar by
	// when they were last played on this computer, the latest first, 我喜欢的
	// 音乐 still at the top, rather than in SidebarPlaylistOrder (#195).
	SidebarRecent bool `json:"sidebarRecent,omitempty"`
	// PlaylistSort is how the listener's page lists playlists: empty for
	// NetEase's own order, name or songs.
	PlaylistSort string `json:"playlistSort,omitempty"`
	// Scrobble tells NetEase of the songs played, for them to count in the
	// listener's listening: off unless they turn it on, as NetEase does not
	// document it.
	Scrobble bool `json:"scrobble,omitempty"`
	// Effects shape the sound, from the preset EffectsPreset names, or
	// "custom" once a band moved.
	Effects       player.Effects `json:"effects"`
	EffectsPreset string         `json:"effectsPreset,omitempty"`
	// FocusRefreshSec is the minimum gap between focus-triggered personal
	// library refreshes (0 for defaultFocusRefreshSec).
	FocusRefreshSec int `json:"focusRefreshSec,omitempty"`
	// PollPersonalMin is the background polling interval in minutes while
	// the window is visible (0 for defaultPollPersonalMin, -1 to disable).
	PollPersonalMin int `json:"pollPersonalMin,omitempty"`
	// TrayWarmMin is how many minutes page and cover caches stay warm after
	// hiding to the tray before L2 hard eviction (0 for defaultTrayWarmMin,
	// -1 for immediate hard eviction).
	TrayWarmMin int `json:"trayWarmMin,omitempty"`

	path    string // where they were loaded from, and are saved to
	pathErr error  // startup could not locate the profile, unlike deliberately unsaved defaults
	// loaded is whether they came from a file: the app ran here before.
	loaded bool
}

const (
	defaultFocusRefreshSec = 60
	defaultPollPersonalMin = 3
	defaultTrayWarmMin     = 3
)

func (s *settings) focusRefreshGap() time.Duration {
	sec := s.FocusRefreshSec
	if sec <= 0 {
		sec = defaultFocusRefreshSec
	}
	return time.Duration(sec) * time.Second
}

func (s *settings) pollPersonalGap() time.Duration {
	if s.PollPersonalMin < 0 {
		return 0
	}
	mins := s.PollPersonalMin
	if mins == 0 {
		mins = defaultPollPersonalMin
	}
	return time.Duration(mins) * time.Minute
}

func (s *settings) trayWarmDelay() time.Duration {
	if s.TrayWarmMin < 0 {
		return 0
	}
	mins := s.TrayWarmMin
	if mins == 0 {
		mins = defaultTrayWarmMin
	}
	return time.Duration(mins) * time.Minute
}

func defaultSettings() settings {
	return settings{
		GlobalKeys: true, Quality: "exhigh", Appearance: "system", Volume: 0.8, Normalize: true,
		AppIcon: "dock-and-menubar", CacheMB: 2048, OtherCacheMB: 200,
		LyricTrans: true, NpCalm: true, MoreWords: true, DeskTrans: true, DeskNext: true,
		OtherAudioDuck: defaultOtherAudioDuck, OtherAudioDebounceMs: defaultOtherAudioDebounceMs, OtherAudioResumeMs: defaultOtherAudioResumeMs,
		FocusRefreshSec: defaultFocusRefreshSec, PollPersonalMin: defaultPollPersonalMin, TrayWarmMin: defaultTrayWarmMin,
	}
}

func settingsPath() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// loadSettings reads the settings, or returns the defaults.
func loadSettings() settings {
	s := defaultSettings()
	if path, err := settingsPath(); err == nil {
		s = loadSettingsFrom(path)
	} else {
		log.Println("settings:", err)
		s.pathErr = err
	}
	return s
}

// loadSettingsFrom reads the settings at path, or returns the defaults. A
// file that does not parse is moved aside to settings.json.bad first, so
// the next save, of the defaults, does not lose what it held for good.
func loadSettingsFrom(path string) settings {
	s := defaultSettings()
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &s); err != nil {
			log.Println("settings:", err)
			os.Rename(path, path+".bad")
			s = defaultSettings()
		} else {
			s.loaded = true
		}
	}
	s.path = path
	return s
}

// settingsSaves debounces and serializes the settings writes that changes
// make, so a burst of toggles writes once and never on the main thread.
type settingsSaves struct {
	mu    sync.Mutex
	timer *time.Timer
	wg    sync.WaitGroup
}

// settingsWrite orders one settings file's writes: the latest save to
// start wins, whether synchronous or in the background.
type settingsWrite struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	gen     uint64
	written uint64
}

// settingsWrites keeps the write order of each settings file apart.
var settingsWrites struct {
	mu    sync.Mutex
	paths map[string]*settingsWrite
}

func settingsWriteFor(path string) *settingsWrite {
	settingsWrites.mu.Lock()
	defer settingsWrites.mu.Unlock()
	if settingsWrites.paths == nil {
		settingsWrites.paths = map[string]*settingsWrite{}
	}
	w := settingsWrites.paths[path]
	if w == nil {
		w = &settingsWrite{}
		settingsWrites.paths[path] = w
	}
	return w
}

func nextSettingsGen(path string) uint64 {
	w := settingsWriteFor(path)
	w.mu.Lock()
	w.gen++
	gen := w.gen
	w.mu.Unlock()
	return gen
}

// clone copies the parts of the settings a save reads, so that a later
// change on the main thread cannot race it.
func (s settings) clone() settings {
	s.DeckOrder = slices.Clone(s.DeckOrder)
	s.DeckOff = slices.Clone(s.DeckOff)
	s.Shortcuts = maps.Clone(s.Shortcuts)
	s.LyricShift = maps.Clone(s.LyricShift)
	s.SideOrder = slices.Clone(s.SideOrder)
	s.SideHidden = slices.Clone(s.SideHidden)
	s.SideFolded = slices.Clone(s.SideFolded)
	s.HomeOrder = slices.Clone(s.HomeOrder)
	s.HomeHidden = slices.Clone(s.HomeHidden)
	s.LocalFolders = slices.Clone(s.LocalFolders)
	s.SearchHistory = slices.Clone(s.SearchHistory)
	if s.SidebarPlaylistOrder != nil {
		order := make(map[int64][]int64, len(s.SidebarPlaylistOrder))
		for id, rows := range s.SidebarPlaylistOrder {
			order[id] = slices.Clone(rows)
		}
		s.SidebarPlaylistOrder = order
	}
	return s
}

// save keeps the settings where they were loaded from; defaults that were
// never loaded, as in tests, are not saved.
func (s settings) save() error {
	gen := nextSettingsGen(s.path)
	return s.saveGen(gen)
}

func (s settings) saveGen(gen uint64) error {
	path := s.path
	if path == "" {
		return s.pathErr
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	w := settingsWriteFor(path)
	w.writeMu.Lock()
	defer w.writeMu.Unlock()
	w.mu.Lock()
	if gen < w.written {
		w.mu.Unlock()
		return nil
	}
	w.mu.Unlock()
	if err := writeFileAtomic(path, b, 0o600); err != nil {
		log.Println("settings:", err)
		return err
	}
	w.mu.Lock()
	w.written = gen
	w.mu.Unlock()
	return nil
}

// saveSettingsSoon keeps the settings once changes stop for a moment.
func (a *app) saveSettingsSoon() {
	if a.settings.path == "" {
		return
	}
	if a.settingsSaves == nil {
		if err := a.settings.save(); err != nil {
			log.Println("settings:", err)
		}
		return
	}
	a.settingsSaves.mu.Lock()
	if a.settingsSaves.timer != nil {
		a.settingsSaves.timer.Stop()
	}
	a.settingsSaves.timer = time.AfterFunc(250*time.Millisecond, func() {
		mygo.RunOnMain(a.saveSettingsNow)
	})
	a.settingsSaves.mu.Unlock()
}

// saveSettingsNow snapshots and writes the settings without blocking the
// main thread on the file.
func (a *app) saveSettingsNow() {
	if a.settingsSaves == nil {
		return
	}
	a.settingsSaves.mu.Lock()
	a.settingsSaves.timer = nil
	a.settingsSaves.wg.Add(1)
	s := a.settings.clone()
	a.settingsSaves.mu.Unlock()
	gen := nextSettingsGen(s.path)
	go func() {
		defer a.settingsSaves.wg.Done()
		if err := s.saveGen(gen); err != nil {
			log.Println("settings:", err)
		}
	}()
}

// flushSettingsSave writes the latest settings and waits for the writes to
// finish, as the app quits.
func (a *app) flushSettingsSave() {
	if a.settingsSaves == nil {
		if a.settings.path != "" {
			if err := a.settings.save(); err != nil {
				log.Println("settings:", err)
			}
		}
		return
	}
	a.settingsSaves.mu.Lock()
	if a.settingsSaves.timer != nil {
		a.settingsSaves.timer.Stop()
		a.settingsSaves.timer = nil
	}
	a.settingsSaves.mu.Unlock()
	a.settingsSaves.wg.Wait()
	if a.settings.path != "" {
		if err := a.settings.save(); err != nil {
			log.Println("settings:", err)
		}
	}
}

// applyAppearance makes the windows light, dark, or follow the system.
func (s settings) applyAppearance() {
	switch s.Appearance {
	case "light":
		mygo.Theme.SetSource(mygo.ThemeLight)
	case "dark":
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

// qualityLevel is the stream level NetEase names a quality by.
var qualityLevels = []struct{ level, label string }{
	{"standard", "标准（128k）"},
	{"higher", "较高（192k）"},
	{"exhigh", "极高（320k）"},
	{"lossless", "无损（FLAC）"},
	{"hires", "Hi-Res"},
	{"jymaster", "超清母带"},
}

// cacheLimits are the sizes the song cache may take, in megabytes.
var cacheLimits = []struct {
	mb    int
	label string
}{
	{0, "关闭"},
	{1024, "1 GB"},
	{2048, "2 GB"},
	{5120, "5 GB"},
	{10240, "10 GB"},
}
