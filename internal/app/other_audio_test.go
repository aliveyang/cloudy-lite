package app

import (
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

type fakeOtherAudioMonitor struct {
	device  string
	stopped bool
	emit    func(bool)
}

func (f *fakeOtherAudioMonitor) SetDevice(id string) { f.device = id }
func (f *fakeOtherAudioMonitor) Stop()               { f.stopped = true }

func setupOtherAudioTestApp(t *testing.T) (*app, *fakeOtherAudioMonitor) {
	t.Helper()
	if !otherAudioSupported {
		t.Skip("other audio monitor is Windows-only")
	}
	a := newTestApp()
	a.live = true
	a.settings = defaultSettings()
	a.settings.OtherAudioDebounceMs = 0
	a.settings.OtherAudioResumeMs = 0
	a.volume = 0.8
	a.pl.SetVolume(a.volume)
	a.pl.Changed = func() { a.onOtherAudioPlayerChanged() }

	var mon *fakeOtherAudioMonitor
	orig := newOtherAudioMonitor
	newOtherAudioMonitor = func(deviceID string, onChange func(bool)) otherAudioMonitor {
		mon = &fakeOtherAudioMonitor{device: deviceID, emit: onChange}
		return mon
	}
	t.Cleanup(func() {
		a.stopOtherAudio()
		newOtherAudioMonitor = orig
	})

	// Put player into a playing state using a placeholder loading track.
	a.pl.PlayQueue([]netease.Track{{ID: 1, Name: "Test", Duration: 180000}}, 0)
	if !a.pl.Playing() {
		t.Fatal("expected player to be playing")
	}
	return a, mon
}

func TestOtherAudioPauseAndResume(t *testing.T) {
	a, _ := setupOtherAudioTestApp(t)
	a.settings.OtherAudioMode = otherAudioPause
	a.syncOtherAudio()

	a.onOtherAudioSignal(true)
	if a.pl.Playing() {
		t.Fatal("expected playback to auto-pause when other audio starts")
	}
	if !a.otherAudio.autoPaused {
		t.Fatal("expected autoPaused to be true")
	}

	a.onOtherAudioSignal(false)
	if !a.pl.Playing() {
		t.Fatal("expected playback to auto-resume when other audio stops")
	}
	if a.otherAudio.autoPaused {
		t.Fatal("expected autoPaused to be cleared after resume")
	}
}

func TestOtherAudioAlreadyPausedDoesNotAutoResume(t *testing.T) {
	a, _ := setupOtherAudioTestApp(t)
	a.settings.OtherAudioMode = otherAudioPause
	a.syncOtherAudio()

	// Listener manually pauses first.
	a.pl.TogglePlay()
	if a.pl.Playing() {
		t.Fatal("expected player to be paused")
	}

	a.onOtherAudioSignal(true)
	a.onOtherAudioSignal(false)
	if a.pl.Playing() {
		t.Fatal("must not auto-resume when listener had already paused")
	}
}

func TestOtherAudioManualResumeSuppressesCurrentRound(t *testing.T) {
	a, _ := setupOtherAudioTestApp(t)
	a.settings.OtherAudioMode = otherAudioPause
	a.syncOtherAudio()

	a.onOtherAudioSignal(true)
	if a.pl.Playing() {
		t.Fatal("expected auto-pause")
	}

	// Listener manually clicks play during auto-pause.
	a.pl.TogglePlay()
	if !a.pl.Playing() {
		t.Fatal("expected manual resume to play")
	}
	if a.otherAudio.autoPaused || !a.otherAudio.suppressed {
		t.Fatalf("want autoPaused=false suppressed=true, got %v %v", a.otherAudio.autoPaused, a.otherAudio.suppressed)
	}

	// Other audio ends -> suppression resets.
	a.onOtherAudioSignal(false)
	if a.otherAudio.suppressed {
		t.Fatal("expected suppressed to reset when other audio ends")
	}

	// Next round of other audio auto-pauses again.
	a.onOtherAudioSignal(true)
	if a.pl.Playing() {
		t.Fatal("expected auto-pause on subsequent other audio round")
	}
}

func TestOtherAudioDuckingAndVolumePreservation(t *testing.T) {
	a, _ := setupOtherAudioTestApp(t)
	a.settings.OtherAudioMode = otherAudioDuck
	a.settings.OtherAudioDuck = 0.30
	a.syncOtherAudio()

	a.onOtherAudioSignal(true)
	if !a.pl.Playing() {
		t.Fatal("duck mode should keep playback running")
	}
	if !a.otherAudioDucked() || a.pl.Duck() != 0.30 {
		t.Fatalf("want ducked at 0.30, got ducked=%v factor=%v", a.otherAudioDucked(), a.pl.Duck())
	}
	if a.volume != 0.8 || a.settings.Volume != 0.8 {
		t.Fatalf("saved/base volume must stay 0.8, got %v / %v", a.volume, a.settings.Volume)
	}

	// Listener adjusts base volume while ducked: keeps ducking ratio.
	a.volume = 0.6
	a.pl.SetVolume(a.volume)
	if a.pl.Duck() != 0.30 {
		t.Fatalf("duck factor should remain 0.30 after volume change, got %v", a.pl.Duck())
	}

	// Other audio stops -> ducking restored.
	a.onOtherAudioSignal(false)
	if a.otherAudioDucked() || a.pl.Duck() != 1 {
		t.Fatalf("want duck restored to 1, got ducked=%v factor=%v", a.otherAudioDucked(), a.pl.Duck())
	}

	// Manually pausing while ducked clears ducking and does not auto-resume.
	a.onOtherAudioSignal(true)
	if !a.otherAudioDucked() {
		t.Fatal("expected ducked")
	}
	a.pl.TogglePlay()
	if a.otherAudioDucked() || a.pl.Duck() != 1 {
		t.Fatalf("manual pause while ducked should clear ducking, got ducked=%v factor=%v", a.otherAudioDucked(), a.pl.Duck())
	}
	a.onOtherAudioSignal(false)
	if a.pl.Playing() {
		t.Fatal("must not auto-resume after manual pause in duck mode")
	}
}

func TestOtherAudioModeSwitchAndExclusiveDisable(t *testing.T) {
	a, _ := setupOtherAudioTestApp(t)
	a.settings.OtherAudioMode = otherAudioPause
	a.syncOtherAudio()

	a.onOtherAudioSignal(true)
	if a.pl.Playing() {
		t.Fatal("expected auto-pause")
	}

	// Switching from pause to duck resumes playback and applies ducking.
	a.settings.OtherAudioMode = otherAudioDuck
	a.settings.OtherAudioDuck = 0.25
	a.syncOtherAudio()
	if !a.pl.Playing() || !a.otherAudioDucked() || a.pl.Duck() != 0.25 {
		t.Fatalf("switch pause->duck: playing=%v ducked=%v factor=%v", a.pl.Playing(), a.otherAudioDucked(), a.pl.Duck())
	}

	// Enabling exclusive mode disables feature and restores volume immediately.
	a.settings.Exclusive = true
	a.syncOtherAudio()
	if a.otherAudioDucked() || a.pl.Duck() != 1 {
		t.Fatalf("exclusive mode should restore ducking, got ducked=%v factor=%v", a.otherAudioDucked(), a.pl.Duck())
	}
}

func TestOtherAudioDebounceFiltersShortSpike(t *testing.T) {
	a, _ := setupOtherAudioTestApp(t)
	a.settings.OtherAudioMode = otherAudioPause
	a.settings.OtherAudioDebounceMs = 80
	a.settings.OtherAudioResumeMs = 80
	a.syncOtherAudio()

	// Brief spike shorter than debounce must not pause playback.
	a.onOtherAudioSignal(true)
	if !a.pl.Playing() {
		t.Fatal("must not pause immediately when debounce > 0")
	}
	a.onOtherAudioSignal(false)
	time.Sleep(110 * time.Millisecond)
	a.flushPosts()
	if !a.pl.Playing() {
		t.Fatal("cancelled debounce must not pause playback")
	}
}

func TestOtherAudioSettingsPersistence(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")

	// Legacy file without new fields inherits defaults.
	legacy, _ := json.Marshal(map[string]any{"volume": 0.7})
	if err := writeFileAtomic(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if s.OtherAudioMode != otherAudioOff || s.otherAudioDuck() != defaultOtherAudioDuck ||
		s.OtherAudioDebounceMs != defaultOtherAudioDebounceMs || s.OtherAudioResumeMs != defaultOtherAudioResumeMs {
		t.Fatalf("unexpected defaults from legacy file: %+v", s)
	}

	// Explicit 0 ms ("立即") must round-trip without reverting to defaults.
	s.OtherAudioMode = otherAudioDuck
	s.OtherAudioDuck = 0.40
	s.OtherAudioDebounceMs = 0
	s.OtherAudioResumeMs = 0
	s.save()
	reloaded := loadSettingsFrom(path)
	if reloaded.OtherAudioMode != otherAudioDuck || reloaded.OtherAudioDuck != 0.40 ||
		reloaded.OtherAudioDebounceMs != 0 || reloaded.OtherAudioResumeMs != 0 {
		t.Fatalf("reloaded settings mismatch: %+v", reloaded)
	}
}

func TestOtherAudioSettingsUIAndTooltip(t *testing.T) {
	if !otherAudioSupported {
		t.Skip("other audio settings UI is Windows-only")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.open, a.settingsView.tab = true, settingsPlayback

	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()

	// Switch to 降音: duck slider and delay menus appear.
	a.settings.OtherAudioMode = otherAudioDuck
	tt.Frame()
	if _, ok := tt.Find("降音后音量"); !ok {
		t.Fatal("expected 降音后音量 row in duck mode")
	}
	if _, ok := tt.Find("触发防抖"); !ok {
		t.Fatal("expected 触发防抖 row in duck mode")
	}
	if _, ok := tt.Find("恢复延迟"); !ok {
		t.Fatal("expected 恢复延迟 row in duck mode")
	}

	// Switch to 暂停: duck slider hides, delay menus stay.
	a.settings.OtherAudioMode = otherAudioPause
	tt.Frame()
	if _, ok := tt.Find("降音后音量"); ok {
		t.Fatal("降音后音量 should be hidden in pause mode")
	}
	if _, ok := tt.Find("触发防抖"); !ok {
		t.Fatal("expected 触发防抖 row in pause mode")
	}

	// While ducked, bottom bar volume button reflects ducked tooltip.
	a.settingsView.open = false
	a.otherAudio.autoDucked = true
	tt.Frame()
	if _, ok := tt.Find("音量（已为其他音频降音）"); !ok {
		t.Fatal("expected ducked volume tooltip on player bar")
	}
}

func TestOtherAudioLinuxPactlParser(t *testing.T) {
	infoOut := "Server Name: PulseAudio (on PipeWire 1.2.0)\nDefault Sink: alsa_output.pci.analog\n"
	sinksOut := "42\talsa_output.pci.analog\tPipeWire\ts32le 2ch 48000Hz\tRUNNING\n45\tbluez_output.headset\tPipeWire\ts16le 2ch 48000Hz\tIDLE\n"

	defSink := parsePactlDefaultSink(infoOut)
	if defSink != "alsa_output.pci.analog" {
		t.Fatalf("default sink = %q", defSink)
	}
	sinks := parsePactlShortSinks(sinksOut)
	if idx := resolvePactlSinkIndex("", defSink, sinks); idx != "42" {
		t.Fatalf("resolved default sink = %q, want 42", idx)
	}
	if idx := resolvePactlSinkIndex("bluez_output.headset", defSink, sinks); idx != "45" {
		t.Fatalf("resolved chosen sink = %q, want 45", idx)
	}

	const sample = `Sink Input #10
	Sink: 42
	Corked: no
	Mute: no
	Volume: front-left: 65536 / 100% / 0.00 dB,   front-right: 65536 / 100% / 0.00 dB
	Properties:
		application.name = "Cloudy Lite"
		application.process.id = "1000"

Sink Input #11
	Sink: 42
	Corked: yes
	Mute: no
	Volume: front-left: 65536 / 100% / 0.00 dB
	Properties:
		application.name = "Firefox"
		application.process.id = "2000"

Sink Input #12
	Sink: 42
	Corked: no
	Mute: no
	Volume: front-left: 65536 / 100% / 0.00 dB
	Properties:
		application.name = "notify-osd"
		application.process.id = "2001"
		media.role = "event"

Sink Input #13
	Sink: 45
	Corked: no
	Mute: no
	Volume: front-left: 65536 / 100% / 0.00 dB
	Properties:
		application.name = "VLC"
		application.process.id = "2002"
`
	inputs := parsePactlSinkInputs(sample)
	if len(inputs) != 4 {
		t.Fatalf("parsed %d inputs, want 4", len(inputs))
	}
	// On sink 42: #10 is selfPID, #11 is corked, #12 is event notification, #13 is on sink 45 -> none playing.
	if hasOtherLinuxAudio(inputs, 1000, "42") {
		t.Fatal("expected no other audio on sink 42")
	}
	// On sink 45: VLC (#13) is actively playing.
	if !hasOtherLinuxAudio(inputs, 1000, "45") {
		t.Fatal("expected other audio on sink 45")
	}

	// Uncorked but 0% volume or muted should be ignored.
	const silent = `Sink Input #20
	Sink: 42
	Corked: no
	Mute: no
	Volume: front-left: 0 /   0% / -inf dB,   front-right: 0 /   0% / -inf dB
	Properties:
		application.process.id = "3000"

Sink Input #21
	Sink: 42
	Corked: no
	Mute: yes
	Volume: front-left: 65536 / 100% / 0.00 dB
	Properties:
		application.process.id = "3001"
`
	if hasOtherLinuxAudio(parsePactlSinkInputs(silent), 1000, "42") {
		t.Fatal("expected 0% volume and muted sink-inputs to be ignored")
	}

	if !isRelevantPactlEvent("Event 'change' on sink-input #73") ||
		!isRelevantPactlEvent("Event 'change' on server #0") ||
		isRelevantPactlEvent("Event 'change' on client #12") {
		t.Fatal("unexpected event filter result")
	}
}
