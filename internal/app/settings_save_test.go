package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// Settings changes are written in the background, and flushing writes the
// latest state before the app quits.
func TestSettingsSaveInBackground(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	a := newTestApp()
	a.settings = loadSettingsFrom(path)
	a.settings.Volume = 0.42
	a.settings.Appearance = "dark"
	a.saveSettingsNow()
	a.settingsSaves.wg.Wait()

	var got settings
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Volume != 0.42 || got.Appearance != "dark" {
		t.Fatalf("saved volume %v appearance %q", got.Volume, got.Appearance)
	}

	a.settings.Appearance = "light"
	a.saveSettingsSoon()
	a.flushSettingsSave()
	b, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Appearance != "light" {
		t.Fatalf("flushed appearance %q, want light", got.Appearance)
	}
}

// A snapshot begun later must not lose to one begun before it, even when
// the older write reaches the disk last.
func TestSettingsSaveDropsStaleSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	s := loadSettingsFrom(path)
	old, next := s, s
	old.Volume = 0.2
	next.Volume = 0.8
	oldGen := nextSettingsGen(path)
	nextGen := nextSettingsGen(path)
	if err := next.saveGen(nextGen); err != nil {
		t.Fatal(err)
	}
	if err := old.saveGen(oldGen); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got settings
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Volume != 0.8 {
		t.Fatalf("saved volume %v, want the newer 0.8", got.Volume)
	}
}
