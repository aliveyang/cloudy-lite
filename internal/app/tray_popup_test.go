package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

type testTrayPopup struct {
	visible, destroyed bool
	invalidations      int
	pending            []func()
	close              func(*mygo.CloseEvent)
}

func (w *testTrayPopup) Show()            { w.visible = true }
func (w *testTrayPopup) Hide()            { w.visible = false }
func (w *testTrayPopup) Destroy()         { w.destroyed = true }
func (w *testTrayPopup) Invalidate()      { w.invalidations++ }
func (w *testTrayPopup) Update(fn func()) { w.pending = append(w.pending, fn) }
func (w *testTrayPopup) flush() {
	for _, fn := range w.pending {
		fn()
	}
	w.pending = nil
}

func trayPopupFixture(t *testing.T) (*app, *ui.Tester, *[]*testTrayPopup) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.DeskX, a.settings.DeskY = 1, 1
	a.tray = &mygo.Tray{}
	all := []*testTrayPopup{}
	realFactory, realHost := newTrayPopupWindow, trayHost
	trayHost = func() (uintptr, bool) { return 0, false }
	newTrayPopupWindow = func(opts mygo.FlyoutOptions, close func(*mygo.CloseEvent)) trayPopupWindow {
		if opts.Tray != a.tray || opts.Parent != nil || !opts.Focusable || !opts.Hidden || opts.Shadow || opts.Content == nil {
			t.Fatal("menu must be an independent focusable tray flyout with its own content")
		}
		w := &testTrayPopup{close: close}
		all = append(all, w)
		return w
	}
	t.Cleanup(func() { newTrayPopupWindow, trayHost = realFactory, realHost })
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		if a.trayPopup != nil {
			a.trayPopupView(c)
		}
	}, trayPopupWidth, trayPopupHeight)
	return a, tt, &all
}

// Tray clicks must close before dispatching playback, queue, like and lyrics actions.
func TestTrayPopupCommands(t *testing.T) {
	a, tt, windows := trayPopupFixture(t)
	a.pl.Cue([]netease.Track{{ID: 7, Name: "宝船"}})
	a.profile = &netease.Profile{UserID: 1}
	out := audio.NewPlayer(&silence{})
	out.SetVolume(0)
	out.Play()
	a.pl.Attach(out)
	t.Cleanup(func() { out.Close() })
	click := func(label string) {
		t.Helper()
		a.toggleTrayPopup()
		tt.Frame()
		w := (*windows)[len(*windows)-1]
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.trayPopup != nil || w.visible || w.destroyed || len(w.pending) != 1 {
			t.Fatal("click must hide now and defer destruction/action until after the frame")
		}
		w.flush()
		if !w.destroyed {
			t.Fatal("closed menu retained its renderer")
		}
	}
	// The player's buttons act and leave the menu open, for the next
	// press (#212).
	press := func(label string) {
		t.Helper()
		if a.trayPopup == nil {
			a.toggleTrayPopup()
			tt.Frame()
		}
		w := (*windows)[len(*windows)-1]
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if a.trayPopup == nil || !w.visible || w.destroyed {
			t.Fatalf("%s closed the menu", label)
		}
	}
	press("暂停")
	if a.pl.Playing() {
		t.Fatal("tray did not pause")
	}
	press("播放")
	if !a.pl.Playing() {
		t.Fatal("tray did not play again")
	}
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()
	a.toggleTrayPopup()
	tt.Frame()
	if !tt.Focused("打开Cloudy") {
		t.Fatal("menu has no initial keyboard focus")
	}
	for _, next := range []string{"喜欢", "上一首", "暂停"} {
		tt.Key(0, ui.KeyDown)
		if !tt.Focused(next) {
			t.Fatalf("Down did not reach %s", next)
		}
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if a.pl.Playing() || a.trayPopup == nil {
		t.Fatal("Space did not pause, leaving the menu open")
	}
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()

	realLike := likeSong
	requests := make(chan bool, 2)
	likeSong = func(id int64, like bool) error {
		if id != 7 {
			t.Errorf("wrong liked song %d", id)
		}
		requests <- like
		return nil
	}
	defer func() { likeSong = realLike }()
	press("喜欢")
	flushTestLike(a, 7)
	if !<-requests || !a.isLiked(a.pl.Current()) {
		t.Fatal("tray did not like the song")
	}
	a.likeAnswered(a.accountGen, 7, true, nil)
	press("取消喜欢")
	flushTestLike(a, 7)
	if <-requests || a.isLiked(a.pl.Current()) {
		t.Fatal("tray did not unlike the song")
	}
	a.likeAnswered(a.accountGen, 7, false, nil)
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()
	before := a.settings.DeskLyrics
	click("桌面歌词")
	if a.settings.DeskLyrics == before {
		t.Fatal("tray did not toggle desktop lyrics")
	}
	click("锁定桌面歌词")
	if !a.settings.DeskLock {
		t.Fatal("tray did not lock desktop lyrics")
	}
	click("解锁桌面歌词")
	if a.settings.DeskLock {
		t.Fatal("tray did not unlock desktop lyrics")
	}

	// Missing local fixtures keep queue dispatch offline; the current track
	// changes synchronously before any decoder result is posted.
	missing := filepath.Join(t.TempDir(), "absent.mp3")
	a.pl.Cue([]netease.Track{{ID: 1, Name: "first", LocalPath: missing}, {ID: 2, Name: "second", LocalPath: missing}})
	press("下一首")
	if a.pl.Current().ID != 2 {
		t.Fatal("tray did not advance the queue")
	}
	press("上一首")
	if a.pl.Current().ID != 1 {
		t.Fatal("tray did not go back")
	}

	if dir := os.Getenv("TRAY_FRAMES"); dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if a.trayPopup == nil {
			a.toggleTrayPopup()
		}
		for _, dark := range []bool{false, true} {
			tt.SetDark(dark)
			name := "tray-light-100.png"
			if dark {
				tt.SetScale(1.25)
				name = "tray-dark-125.png"
			}
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
		a.closeTrayPopup()
		(*windows)[len(*windows)-1].flush()
	}
}

// Repeated right-click, outside dismissal and Escape must release only their own popup.
func TestTrayPopupLifecycle(t *testing.T) {
	a, tt, windows := trayPopupFixture(t)
	if a.win != nil {
		t.Fatal("fixture must exercise a menu without a main window")
	}
	a.toggleTrayPopup()
	first := (*windows)[0]
	if !first.visible {
		t.Fatal("right click did not show the menu independently")
	}
	a.redraw()
	if first.invalidations == 0 {
		t.Fatal("open menu did not follow state redraws")
	}
	a.toggleTrayPopup()
	if a.trayPopup != nil || first.visible {
		t.Fatal("second right click left the menu open")
	}
	first.flush()
	a.toggleTrayPopup()
	second := (*windows)[1]
	first.close(&mygo.CloseEvent{})
	if a.trayPopup != second {
		t.Fatal("stale dismissal closed a newer menu")
	}
	second.close(&mygo.CloseEvent{}) // The native focusable-flyout dismissal callback.
	if a.trayPopup != nil || second.visible {
		t.Fatal("outside dismissal left a zombie menu")
	}
	second.flush()
	a.toggleTrayPopup()
	tt.Frame()
	third := (*windows)[2]
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.trayPopup != nil || third.visible {
		t.Fatal("Escape did not hide the menu")
	}
	third.flush()
	if !first.destroyed || !second.destroyed || !third.destroyed {
		t.Fatal("popup windows leaked")
	}
	a.toggleTrayPopup()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame() // Default "open Cloudy" is safe with no main window.
	fourth := (*windows)[3]
	fourth.flush()
	if a.trayPopup != nil || !fourth.destroyed {
		t.Fatal("Enter did not dispatch and close")
	}
	a.quitting = true
	a.toggleTrayPopup()
	if a.trayPopup != nil || len(*windows) != 4 {
		t.Fatal("quitting opened a new popup")
	}
}

// The tray menu is a solid card; from the overflow of hidden icons it does not
// take the keyboard, which would fold the overflow away from it.
func TestTrayPopupSolid(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.tray = &mygo.Tray{}
	var got mygo.FlyoutOptions
	realFactory, realHost := newTrayPopupWindow, trayHost
	t.Cleanup(func() { newTrayPopupWindow, trayHost = realFactory, realHost })
	trayHost = func() (uintptr, bool) { return 1, true }
	newTrayPopupWindow = func(opts mygo.FlyoutOptions, close func(*mygo.CloseEvent)) trayPopupWindow {
		got = opts
		return &testTrayPopup{close: close}
	}
	a.toggleTrayPopup()
	if got.Focusable || got.Shadow || got.Vibrancy != "" {
		t.Fatalf("overflow tray menu options: %+v", got)
	}
	if got.Gap != trayPopupGap-trayPopupMargin {
		t.Fatalf("card is %d DIPs from the icon", got.Gap+trayPopupMargin)
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		if a.trayPopup != nil {
			a.trayPopupView(c)
		}
	}, trayPopupWidth, trayPopupHeight)
	tt.Frame()
	if _, ok := tt.Find("下一首"); !ok {
		t.Fatal("tray menu lost its commands")
	}
	a.closeTrayPopup()
	a.toggleTrayPopup()
	if a.trayPopup == nil {
		t.Fatal("a right click after closing did not reopen the menu")
	}
	a.closeTrayPopup()
	a.trayPopupClosed = time.Now() // as a press outside, on the icon, closes it
	a.toggleTrayPopup()
	if a.trayPopup != nil {
		t.Fatal("a right click right after a dismissal reopened the menu")
	}
}

// The tray menu opens beside the right-click point, flipping horizontally or
// vertically near monitor edges while keeping the full 24 DIP shadow inside mon.
func TestTrayPopupPos(t *testing.T) {
	mon := mygo.Rectangle{X: 0, Y: 0, Width: 2560, Height: 1440}
	win := mygo.Rectangle{Width: trayPopupWidth, Height: trayPopupHeight}
	cardW, cardH := trayPopupWidth-2*trayPopupMargin, trayPopupHeight-2*trayPopupMargin

	// Top taskbar click away from right edge: card left aligns to click.X,
	// outer window stays inside mon.Y so the top shadow is not clipped.
	pos := trayPopupPos(mygo.Point{X: 2208, Y: 15}, win, mon)
	if pos.X+trayPopupMargin != 2208 || pos.Y != mon.Y {
		t.Fatalf("top taskbar pos = %+v, want cardLeft=2208 winY=%d", pos, mon.Y)
	}

	// Overflow icon click below top bar: opens right below click.Y without
	// being pushed down by WorkArea or icon-cell margins.
	pos = trayPopupPos(mygo.Point{X: 2100, Y: 62}, win, mon)
	if pos.X+trayPopupMargin != 2100 || pos.Y+trayPopupMargin != 62+trayClickGap {
		t.Fatalf("overflow click pos = %+v, want card=(2100,%d)", pos, 62+trayClickGap)
	}

	// Click near right edge: flips leftward so card right aligns to click.X.
	pos = trayPopupPos(mygo.Point{X: 2420, Y: 62}, win, mon)
	if cardRight := pos.X + trayPopupMargin + cardW; cardRight != 2420 || pos.X+trayPopupWidth > mon.Width {
		t.Fatalf("right-edge pos = %+v (cardRight=%d), want cardRight=2420 inside mon", pos, cardRight)
	}

	// Bottom-right taskbar click: flips upward and leftward.
	mon1080 := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	pos = trayPopupPos(mygo.Point{X: 1780, Y: 1056}, win, mon1080)
	if cardRight, cardBottom := pos.X+trayPopupMargin+cardW, pos.Y+trayPopupMargin+cardH; cardRight != 1780 || cardBottom != 1056-trayClickGap {
		t.Fatalf("bottom-right pos = %+v (card max %d,%d), want (1780,%d)", pos, cardRight, cardBottom, 1056-trayClickGap)
	}

	// Negative-coordinate secondary display: flips up and left inside negMon.
	negMon := mygo.Rectangle{X: -1920, Y: -1080, Width: 1920, Height: 1080}
	pos = trayPopupPos(mygo.Point{X: -100, Y: -24}, win, negMon)
	if pos.X < negMon.X || pos.X+trayPopupWidth > negMon.X+negMon.Width || pos.Y < negMon.Y || pos.Y+trayPopupHeight > negMon.Y+negMon.Height {
		t.Fatalf("negative monitor pos = %+v escaped %+v", pos, negMon)
	}
	if cardRight, cardBottom := pos.X+trayPopupMargin+cardW, pos.Y+trayPopupMargin+cardH; cardRight != -100 || cardBottom != -24-trayClickGap {
		t.Fatalf("negative monitor card max = (%d,%d), want (-100,%d)", cardRight, cardBottom, -24-trayClickGap)
	}

	// Extreme corners: outer 24 DIP shadow window never leaves monitor bounds.
	tl := trayPopupPos(mygo.Point{X: 5, Y: 5}, win, mon)
	br := trayPopupPos(mygo.Point{X: 2555, Y: 1435}, win, mon)
	if tl.X != 0 || tl.Y != 0 || br.X+trayPopupWidth != mon.Width || br.Y+trayPopupHeight != mon.Height {
		t.Fatalf("corner clamp tl=%+v br=%+v outside %+v", tl, br, mon)
	}
}

// The tray popup opens instantly on both first open and reopen.
func TestTrayPopupEnterMotion(t *testing.T) {
	t.Skip("Lite opens the tray popup instantly")
	a, tt, windows := trayPopupFixture(t)
	openAndSettle := func(name string) {
		t.Helper()
		a.toggleTrayPopup()
		tt.Frame()
		if !tt.FramePending() {
			t.Fatalf("%s: enter animation did not start on frame 1", name)
		}
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
		if tt.FramePending() {
			t.Fatalf("%s: enter animation kept requesting frames", name)
		}
	}
	openAndSettle("first full open")
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()

	openAndSettle("reopen full")
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()

	openAndSettle("lite open")
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()

	a.toggleTrayPopup()
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("motion off must not schedule enter frames")
	}
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
	tt.Frame()

	// Transform origin follows the click point relative to the placed card.
	mon := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	win := mygo.Rectangle{Width: trayPopupWidth, Height: trayPopupHeight}
	cases := []struct {
		click mygo.Point
		want  ui.Point
	}{
		{mygo.Point{X: 400, Y: 60}, ui.Point{X: 0, Y: 0}},    // opens down-right
		{mygo.Point{X: 1850, Y: 60}, ui.Point{X: 1, Y: 0}},   // flips down-left
		{mygo.Point{X: 1850, Y: 1050}, ui.Point{X: 1, Y: 1}}, // flips up-left
		{mygo.Point{X: 100, Y: 1050}, ui.Point{X: 0, Y: 1}},  // flips up-right
	}
	for _, tc := range cases {
		pos := trayPopupPos(tc.click, win, mon)
		if got := trayPopupOrigin(tc.click, pos); got != tc.want {
			t.Fatalf("click %+v (pos %+v): origin = %+v, want %+v", tc.click, pos, got, tc.want)
		}
	}
}

// Issue #73: on a second monitor at another scale the menu was measured in
// one monitor's DIPs and placed in another's. Placed in the pixels of the
// monitor under the cursor, it opens above a click on its taskbar, whole.
func TestTrayMenuPlacedInTheClickedMonitorsPixels(t *testing.T) {
	for _, dpi := range []int{96, 120, 144, 192} {
		// A click on the taskbar, 20 px above the bottom of a 2560×1440 monitor.
		click, mon := trayLocal(1200, 1420, 2560, 1440, dpi)
		pos := trayPopupPos(click, mygo.Rectangle{Width: trayPopupWidth, Height: trayPopupHeight}, mon)
		top, bottom := trayPx(pos.Y, dpi), trayPx(pos.Y+trayPopupHeight, dpi)
		if top < 0 || bottom > 1440 {
			t.Fatalf("dpi %d: menu %d..%d px, outside the monitor's 0..1440", dpi, top, bottom)
		}
		if cardBottom := trayPx(pos.Y+trayPopupHeight-trayPopupMargin, dpi); cardBottom > 1420 {
			t.Fatalf("dpi %d: card ends at %d px, below the click at 1420", dpi, cardBottom)
		}
	}
}

// Dragging the tray popup volume slider and toggling mute adjust volume while
// keeping the popup open and leaving zero pending frames at rest.
func TestTrayPopupVolume(t *testing.T) {
	a, tt, windows := trayPopupFixture(t)
	a.volume = 0.5
	a.pl.SetVolume(a.volume)
	a.toggleTrayPopup()
	tt.Frame()
	if !tt.HasText("50%") {
		t.Fatalf("initial volume text missing: %q", tt.Texts())
	}
	r, ok := tt.Find("音量")
	if !ok {
		t.Fatal("tray volume slider not found")
	}
	cy := r.Y + r.H/2
	tt.Press(r.X+r.W*0.2, cy)
	tt.Move(r.X+r.W*0.8, cy)
	tt.Release(r.X+r.W*0.8, cy)
	tt.Frame()
	if a.trayPopup == nil {
		t.Fatal("dragging volume closed the tray popup")
	}
	if a.volume <= 0.65 {
		t.Fatalf("dragging right did not raise volume: got %.2f", a.volume)
	}
	beforeMute := a.volume
	if err := tt.Click("静音"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.volume != 0 || a.trayPopup == nil {
		t.Fatalf("mute failed: volume=%.2f open=%v", a.volume, a.trayPopup != nil)
	}
	if err := tt.Click("取消静音"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.volume != beforeMute || a.trayPopup == nil {
		t.Fatalf("unmute failed: got %.2f want %.2f open=%v", a.volume, beforeMute, a.trayPopup != nil)
	}
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("tray popup left pending animation frames after volume interaction")
	}
	a.closeTrayPopup()
	(*windows)[len(*windows)-1].flush()
}
