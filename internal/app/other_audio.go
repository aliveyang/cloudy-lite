package app

import "time"

const (
	otherAudioOff   = ""
	otherAudioPause = "pause"
	otherAudioDuck  = "duck"

	defaultOtherAudioDuck       = 0.25
	minOtherAudioDuck           = 0.05
	maxOtherAudioDuck           = 0.80
	defaultOtherAudioDebounceMs = 500
	defaultOtherAudioResumeMs   = 1500

	otherAudioDuckDown = 250 * time.Millisecond
	otherAudioDuckUp   = 400 * time.Millisecond
)

var (
	otherAudioDebounceChoices = []int{0, 300, 500, 1000, 2000}
	otherAudioResumeChoices   = []int{0, 1000, 1500, 2000, 3000, 5000}
)

type otherAudioMonitor interface {
	SetDevice(deviceID string)
	Stop()
}

// newOtherAudioMonitor starts the OS audio session monitor; tests may stub it.
var newOtherAudioMonitor = startOtherAudioMonitor

// otherAudioCtrl coordinates pausing or ducking playback when another app plays
// audio on the same output device. All fields are touched on the main thread.
type otherAudioCtrl struct {
	mon        otherAudioMonitor
	monGen     int
	deviceID   string
	rawActive  bool
	active     bool
	autoPaused bool
	autoDucked bool
	suppressed bool
	selfAction bool
	timer      *time.Timer
	timerGen   int
}

func (s *settings) otherAudioMode() string {
	switch s.OtherAudioMode {
	case otherAudioPause, otherAudioDuck:
		return s.OtherAudioMode
	default:
		return otherAudioOff
	}
}

func (s *settings) otherAudioModeIndex() int {
	switch s.otherAudioMode() {
	case otherAudioPause:
		return 1
	case otherAudioDuck:
		return 2
	default:
		return 0
	}
}

func (s *settings) setOtherAudioModeIndex(i int) {
	switch i {
	case 1:
		s.OtherAudioMode = otherAudioPause
	case 2:
		s.OtherAudioMode = otherAudioDuck
	default:
		s.OtherAudioMode = otherAudioOff
	}
}

func (s *settings) otherAudioDuck() float64 {
	v := s.OtherAudioDuck
	if v <= 0 {
		return defaultOtherAudioDuck
	}
	if v < minOtherAudioDuck {
		return minOtherAudioDuck
	}
	if v > maxOtherAudioDuck {
		return maxOtherAudioDuck
	}
	return v
}

func (s *settings) otherAudioDebounce() time.Duration {
	if s.OtherAudioDebounceMs < 0 {
		return 0
	}
	return time.Duration(s.OtherAudioDebounceMs) * time.Millisecond
}

func (s *settings) otherAudioResume() time.Duration {
	if s.OtherAudioResumeMs < 0 {
		return 0
	}
	return time.Duration(s.OtherAudioResumeMs) * time.Millisecond
}

func (a *app) otherAudioEnabled() bool {
	if !otherAudioSupported {
		return false
	}
	if a.settings.otherAudioMode() == otherAudioOff {
		return false
	}
	if a.settings.Exclusive && exclusiveOffered {
		return false
	}
	return true
}

func (a *app) otherAudioDucked() bool {
	return a.otherAudio.autoDucked
}

func (c *otherAudioCtrl) cancelTimer() {
	c.timerGen++
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

func (c *otherAudioCtrl) stopMonitor() {
	c.monGen++
	if c.mon != nil {
		c.mon.Stop()
		c.mon = nil
		c.deviceID = ""
	}
}

// syncOtherAudio reconciles the monitor and playback state with the current
// settings, output device, and exclusive mode.
func (a *app) syncOtherAudio() {
	c := &a.otherAudio
	if !a.otherAudioEnabled() {
		c.cancelTimer()
		c.stopMonitor()
		c.rawActive = false
		c.active = false
		c.suppressed = false
		if c.autoDucked {
			c.autoDucked = false
			if a.pl != nil {
				a.pl.SetDuck(1, otherAudioDuckUp)
			}
			a.redraw()
		}
		if c.autoPaused {
			c.autoPaused = false
			if a.pl != nil && !a.pl.Playing() {
				c.selfAction = true
				a.pl.TogglePlay()
				c.selfAction = false
			}
		}
		return
	}

	dev := a.settings.OutputDevice
	if c.mon == nil {
		if a.live {
			c.monGen++
			gen := c.monGen
			c.deviceID = dev
			c.mon = newOtherAudioMonitor(dev, func(playing bool) {
				a.post(func() {
					if a.quitting || a.otherAudio.monGen != gen {
						return
					}
					a.onOtherAudioSignal(playing)
				})
			})
		}
	} else if c.deviceID != dev {
		c.deviceID = dev
		c.mon.SetDevice(dev)
	}

	switch a.settings.otherAudioMode() {
	case otherAudioDuck:
		if c.autoPaused {
			c.autoPaused = false
			if a.pl != nil && !a.pl.Playing() {
				c.selfAction = true
				a.pl.TogglePlay()
				c.selfAction = false
			}
			if c.active && a.pl != nil && a.pl.Playing() {
				c.autoDucked = true
				a.pl.SetDuck(a.settings.otherAudioDuck(), otherAudioDuckDown)
				a.redraw()
			}
		} else if c.autoDucked && a.pl != nil {
			a.pl.SetDuck(a.settings.otherAudioDuck(), 0)
		}
	case otherAudioPause:
		if c.autoDucked {
			c.autoDucked = false
			if a.pl != nil {
				a.pl.SetDuck(1, 0)
			}
			if c.active && !c.suppressed && a.pl != nil && a.pl.Playing() {
				c.autoPaused = true
				c.selfAction = true
				a.pl.TogglePlay()
				c.selfAction = false
			}
			a.redraw()
		}
	}
}

// stopOtherAudio stops the monitor and timers cleanly during app shutdown
// without resuming playback.
func (a *app) stopOtherAudio() {
	c := &a.otherAudio
	c.cancelTimer()
	c.stopMonitor()
	c.rawActive = false
	c.active = false
	c.autoPaused = false
	c.autoDucked = false
	c.suppressed = false
}

// onOtherAudioSignal handles a raw active/inactive signal from the OS monitor,
// applying configured debounce and resume delays.
func (a *app) onOtherAudioSignal(raw bool) {
	if !a.otherAudioEnabled() {
		return
	}
	c := &a.otherAudio
	if raw == c.rawActive {
		return
	}
	c.rawActive = raw
	c.cancelTimer()
	if raw == c.active {
		return
	}
	var delay time.Duration
	if raw {
		delay = a.settings.otherAudioDebounce()
	} else {
		delay = a.settings.otherAudioResume()
	}
	if delay <= 0 {
		a.setOtherAudioActive(raw)
		return
	}
	gen := c.timerGen
	c.timer = time.AfterFunc(delay, func() {
		a.post(func() {
			if a.otherAudio.timerGen != gen {
				return
			}
			a.otherAudio.timer = nil
			a.setOtherAudioActive(raw)
		})
	})
}

func (a *app) setOtherAudioActive(active bool) {
	if !a.otherAudioEnabled() {
		return
	}
	c := &a.otherAudio
	if c.active == active {
		return
	}
	c.active = active
	if active {
		if c.suppressed || a.pl == nil || !a.pl.Playing() {
			return
		}
		switch a.settings.otherAudioMode() {
		case otherAudioPause:
			c.autoPaused = true
			c.selfAction = true
			a.pl.TogglePlay()
			c.selfAction = false
		case otherAudioDuck:
			c.autoDucked = true
			a.pl.SetDuck(a.settings.otherAudioDuck(), otherAudioDuckDown)
			a.redraw()
		}
		return
	}

	c.suppressed = false
	if c.autoPaused {
		c.autoPaused = false
		if a.pl != nil && !a.pl.Playing() {
			c.selfAction = true
			a.pl.TogglePlay()
			c.selfAction = false
		}
	}
	if c.autoDucked {
		c.autoDucked = false
		if a.pl != nil {
			a.pl.SetDuck(1, otherAudioDuckUp)
		}
		a.redraw()
	}
}

// onOtherAudioPlayerChanged observes manual playback changes (UI, hotkeys,
// tray, media keys, track switches) so user intent always takes precedence.
func (a *app) onOtherAudioPlayerChanged() {
	c := &a.otherAudio
	if c.selfAction || a.pl == nil {
		return
	}
	playing := a.pl.Playing()
	if c.autoPaused && playing {
		c.autoPaused = false
		c.suppressed = true
	}
	if c.autoDucked && !playing {
		c.autoDucked = false
		a.pl.SetDuck(1, 0)
		a.redraw()
	}
}

func formatDelayMs(ms int) string {
	if ms <= 0 {
		return "立即"
	}
	if ms%1000 == 0 {
		return fmtInt(ms/1000) + " 秒"
	}
	sec := ms / 1000
	tenth := (ms % 1000) / 100
	return fmtInt(sec) + "." + fmtInt(tenth) + " 秒"
}

func fmtInt(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
