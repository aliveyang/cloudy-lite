package app

import (
	"testing"
	"time"
)

func TestProgressFollowsOnlyWhilePlaying(t *testing.T) {
	cases := []struct {
		name              string
		on, song, playing bool
		d                 time.Duration
		want              bool
	}{
		{"playing", true, true, true, time.Minute, true},
		{"off", false, true, true, time.Minute, false},
		{"paused", true, true, false, time.Minute, false},
		{"no song", true, false, true, time.Minute, false},
		{"no duration", true, true, true, 0, false},
	}
	for _, c := range cases {
		if got := progressDue(c.on, c.song, c.playing, c.d); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

// The player is made inside WhenReady; a clock started before that must not
// dereference it.
func TestProgressWithoutPlayerDoesNotPanic(t *testing.T) {
	a := newTestApp()
	a.settings.TaskbarProgress = true
	a.win = nil
	a.pl = nil
	a.followProgress()
	if a.progressTimer != nil {
		a.stopProgress()
		t.Fatal("left a progress timer without a player")
	}
}
