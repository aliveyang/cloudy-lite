package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Without motion the menu shows and goes at once.
func TestAccountMenuWithoutMotion(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.profile = &netease.Profile{UserID: 1, Nickname: "小明"}
	tt := ui.NewTester(a.view, 1000, 700)
	tt.Frame()
	tt.Click("小明")
	tt.Frame()
	tt.Frame()
	if !tt.HasText("退出登录…") {
		t.Fatal("not open")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Frame()
	if tt.HasText("退出登录…") {
		t.Fatal("without motion the menu should go at once")
	}
}
