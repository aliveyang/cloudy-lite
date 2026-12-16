package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Lite must stay free of shaders, blur and translucent window materials.
// The check reads the source, excluding tests, so a future edit cannot slip
// any of them back in without failing.
func TestLiteHasNoForbiddenVisualEffects(t *testing.T) {
	forbidden := []string{
		"shader." + "MustCompile",
		"Backdrop" + "Blur",
		"glass." + "Paint",
		"plugins/" + "glass",
		"ui." + "Animation{}",
		"ui." + "Animation{",
		"ui." + "Snappy",
		"ui." + "Spring",
		"Spring" + "Options",
		"Animation" + "FrameRate(",
		"Animate" + "Pose",
		"Animate" + "To",
		"Element" + "Transition",
		"ui." + "Motion",
		"ui." + "Smooth",
		"." + "Blur(",
		"Vibrancy" + "Sidebar",
		"Vibrancy" + "GlassClear",
		"time." + "Tick(",
		"xdraw." + "CatmullRom",
	}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "website":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		for _, bad := range forbidden {
			if bad == "ui.Animation{" && strings.HasSuffix(path, "motion_kit.go") {
				continue
			}
			if strings.Contains(text, bad) {
				t.Errorf("%s contains removed visual effect %q", path, bad)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The app has its own identity, so it cannot overwrite or be overwritten by
// upstream Cloudy.
func TestLiteIdentityIsIsolated(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "mygo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Name       string `json:"name"`
		Slug       string `json:"slug"`
		Identifier string `json:"identifier"`
		Updates    any    `json:"updates"`
		Linux      struct {
			WebView *bool `json:"webview"`
		} `json:"linux"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "Cloudy Lite" || cfg.Slug != "cloudy-lite" {
		t.Errorf("identity is %q / %q", cfg.Name, cfg.Slug)
	}
	if cfg.Identifier != "io.github.nya-owo.cloudy-lite" {
		t.Errorf("identifier is %q", cfg.Identifier)
	}
	if cfg.Updates != nil {
		t.Error("mygo.json still has an updates section")
	}
	if cfg.Linux.WebView == nil || *cfg.Linux.WebView {
		t.Error("mygo.json linux.webview must be explicitly false to avoid WebKitGTK dependency")
	}
}

// Expanding lyric export options must stop requesting frames once the dialog
// has settled.
func TestLyricDownloadStopsAnimating(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.openLyricDownload(netease.Track{Name: "song"})
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.lyricDownloadDialog(c) }, 600, 620)
	tt.SetScale(0.3)
	for _, control := range []string{"切换歌词时间戳", "切换歌词翻译", "切换歌词翻译", "切换分离翻译", "切换歌词时间戳", "切换分离翻译"} {
		if err := tt.Click(control); err != nil {
			t.Fatal(err)
		}
		tt.Advance(time.Second)
		tt.Frame()
		if tt.FramePending() {
			t.Fatalf("dialog kept requesting frames after %s settled", control)
		}
	}
}

func playingApp() (*app, *ui.Tester, *int) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 7, Name: "宝船", Artists: []netease.Artist{{Name: "DOUDOU"}}, Duration: 200000}
	a.pl.Cue([]netease.Track{tr})
	var lrc string
	for i := range 12 {
		lrc += "[0" + string(rune('0'+i*10/60)) + ":" + string(rune('0'+i*10%60/10)) + "0.00]一二三四五六\n"
	}
	lines := lyrics.Build(lrc, "", "")
	for i := range lines {
		l := &lines[i]
		l.End = l.At + 5*time.Second
		l.Words = lyrics.SpreadWords(l.Text, l.At, l.End)
	}
	a.pl.SetLyrics(lines)
	a.pl.Hold(0)
	builds := 0
	tt := ui.NewTester(func(c *ui.Context) { builds++; a.view(c) }, 1200, 800)
	return a, tt, &builds
}

// framesAt counts the frames the view asks for over a second, at 60 a
// second, with playback held at pos.
func framesAt(a *app, tt *ui.Tester, pos time.Duration) int {
	a.pl.Seek(pos)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	return asked
}

// Playback is near 0 fps: the plain page, the lyrics and the queue all stay
// still except when the progress moves a pixel or a lyric line changes.
func TestLitePlaybackFrameBudget(t *testing.T) {
	a, tt, _ := playingApp()
	tt.SetPreferences(ui.Preferences{})
	if n := framesAt(a, tt, 12*time.Second); n > 3 {
		t.Errorf("a page under the player: %d frames a second", n)
	}
	a.nowPlaying = true
	for _, pane := range []int{paneLyrics, paneQueue} {
		a.npPane = pane
		if n := framesAt(a, tt, 12*time.Second); n > 3 {
			t.Errorf("Now Playing pane %d: %d frames a second", pane, n)
		}
	}
}

// The daily card is on the home page while music plays: its record, sleeve
// and sheen must stay still, so the page asks for no frames of its own.
func TestLiteDailyCardStaysStill(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.daily = []netease.Track{{ID: 1, Name: "每日", Album: netease.Album{Name: "专辑"}, Duration: 200000}}
	a.pl.Cue(a.daily)
	a.pl.Hold(0)
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		a.dailyCard(c, time.Now(), false)
	}, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	asked := 0
	for range 60 {
		tt.Advance(time.Second / 60)
		if tt.FramePending() {
			asked++
			tt.Frame()
		}
	}
	if asked > 3 {
		t.Errorf("the daily card asked for %d frames in a second while playing", asked)
	}
}

// Closing Now Playing is instant and never loses where the playlist was.
func TestNowPlayingRestoresHiddenPlaylist(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := make([]netease.Track, 200)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(i + 1), Name: "Track", Duration: 200000}
	}
	a.route = route{page: pagePlaylist, id: 7}
	a.playlists[7] = &netease.Playlist{ID: 7, Name: "Playlist", Tracks: tracks, TrackCount: len(tracks)}
	a.pl.Cue(tracks[:2])
	a.pl.SetLyrics(nil)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	a.trackList.ScrollTo(25, ui.Start)
	tt.Frame()
	first, _ := a.trackList.Visible()
	if first <= 0 {
		t.Fatal("playlist did not scroll")
	}
	a.nowPlaying = true
	tt.Frame()
	a.nowPlaying = false
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if got, _ := a.trackList.Visible(); got != first {
		t.Fatalf("playlist first visible row changed from %v to %v", first, got)
	}
}
