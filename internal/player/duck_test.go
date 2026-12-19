package player

import (
	"math"
	"testing"
)

func TestPlayerDuckTargetGain(t *testing.T) {
	p := New(func(func()) {})
	p.SetVolume(1.0)
	if got := p.targetGain(); got != 1 {
		t.Fatalf("full volume gain = %v, want 1", got)
	}

	p.SetVolume(0.8)
	base := p.targetGain()
	p.SetDuck(0.25, 0)
	if got := p.Duck(); got != 0.25 {
		t.Fatalf("Duck() = %v, want 0.25", got)
	}
	want := base * 0.25 * 0.25
	if got := p.targetGain(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("ducked gain = %v, want %v", got, want)
	}

	// Changing user volume while ducked updates the base while keeping duck ratio.
	p.SetVolume(0.6)
	want = 0.6 * 0.6 * 0.25 * 0.25
	if got := p.targetGain(); math.Abs(got-want) > 1e-9 {
		t.Fatalf("ducked gain after SetVolume = %v, want %v", got, want)
	}

	// Restoring duck returns to exact full gain at 100% volume.
	p.SetVolume(1.0)
	p.SetDuck(1, 0)
	if got := p.targetGain(); got != 1 {
		t.Fatalf("restored full volume gain = %v, want 1", got)
	}
}
