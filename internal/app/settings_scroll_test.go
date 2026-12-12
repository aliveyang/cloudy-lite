package app

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Scrolling settings must keep the viewport's text as glyphs, not a resampled image.
func TestSettingsScrollKeepsDirectText(t *testing.T) {
	t.Skip("Lite settings pages are shorter; direct-text rendering is covered by the shared scroll view")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsView.open, a.settingsView.tab = true, settingsStorage
	tt := ui.NewTester(a.view, 1332, 849)
	tt.Frame()
	tt.Advance(time.Second)
	pane, ok := tt.Find("下载与缓存设置项")
	if !ok {
		t.Fatal("settings viewport missing")
	}
	tt.Scroll(pane.X+50, pane.Y+pane.H/2, 0, 320)
	tt.Advance(time.Second)
	tt.Frame()
	if a.settingsView.scroll[settingsStorage].Y <= 24 {
		t.Fatal("settings did not scroll past the edge fade")
	}
	// The pinned Tester's display list exposes whether the middle of the
	// viewport still has text coverage in the final scene. Read only: no unsafe.
	glyphs := reflect.ValueOf(tt).Elem().FieldByName("h").Elem().FieldByName("last").Elem().FieldByName("Glyphs")
	direct := 0
	for i := 0; i < glyphs.Len(); i++ {
		g := glyphs.Index(i)
		x, y := g.FieldByName("X").Float(), g.FieldByName("Y").Float()
		if x > float64(pane.X+18) && x < float64(pane.X+pane.W-30) && y > float64(pane.Y+60) && y < float64(pane.Y+pane.H-30) {
			direct++
		}
	}
	if direct < 30 {
		t.Fatalf("scrolled viewport text was flattened into an image: direct glyphs=%d", direct)
	}
	before := a.settings.PreferLocal
	if err := tt.Click("优先播放本地同名歌曲"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.PreferLocal == before {
		t.Fatal("scrolled switch did not toggle")
	}
	tt.Scroll(pane.X+50, pane.Y+pane.H/2, 0, -1000)
	tt.Advance(time.Second)
	tt.Frame()
	if a.settingsView.scroll[settingsStorage].Y != 0 {
		t.Fatal("settings failed to return to top")
	}
}
