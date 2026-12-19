//go:build linux

package app

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"sync"
	"time"
)

const otherAudioSupported = true

type linuxOtherAudioMonitor struct {
	selfPID  uint32
	onChange func(bool)

	ctx      context.Context
	cancel   context.CancelFunc
	doneCh   chan struct{}
	rescanCh chan struct{}
	deviceCh chan string
	stopOnce sync.Once
}

func startOtherAudioMonitor(deviceID string, onChange func(bool)) otherAudioMonitor {
	if _, err := exec.LookPath("pactl"); err != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := &linuxOtherAudioMonitor{
		selfPID:  uint32(os.Getpid()),
		onChange: onChange,
		ctx:      ctx,
		cancel:   cancel,
		doneCh:   make(chan struct{}),
		rescanCh: make(chan struct{}, 1),
		deviceCh: make(chan string, 1),
	}
	go m.run(deviceID)
	return m
}

func (m *linuxOtherAudioMonitor) SetDevice(deviceID string) {
	select {
	case <-m.ctx.Done():
		return
	default:
	}
	select {
	case m.deviceCh <- deviceID:
	default:
		select {
		case <-m.deviceCh:
		default:
		}
		select {
		case m.deviceCh <- deviceID:
		default:
		}
	}
}

func (m *linuxOtherAudioMonitor) Stop() {
	m.stopOnce.Do(m.cancel)
	<-m.doneCh
}

func (m *linuxOtherAudioMonitor) signalRescan() {
	select {
	case m.rescanCh <- struct{}{}:
	default:
	}
}

func pactlOutput(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "pactl", args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
	out, err := cmd.Output()
	return string(out), err
}

func (m *linuxOtherAudioMonitor) run(deviceID string) {
	defer close(m.doneCh)

	var subWG sync.WaitGroup
	subWG.Add(1)
	go func() {
		defer subWG.Done()
		m.subscribeLoop()
	}()
	defer subWG.Wait()

	var lastAudible bool
	evaluate := func() {
		qctx, cancel := context.WithTimeout(m.ctx, 2*time.Second)
		defer cancel()

		inputsOut, err := pactlOutput(qctx, "list", "sink-inputs")
		if err != nil {
			return
		}
		var targetSink string
		if sinksOut, err := pactlOutput(qctx, "list", "short", "sinks"); err == nil {
			sinks := parsePactlShortSinks(sinksOut)
			var defSink string
			if deviceID == "" {
				if infoOut, err := pactlOutput(qctx, "info"); err == nil {
					defSink = parsePactlDefaultSink(infoOut)
				}
			}
			targetSink = resolvePactlSinkIndex(deviceID, defSink, sinks)
		}
		audible := hasOtherLinuxAudio(parsePactlSinkInputs(inputsOut), m.selfPID, targetSink)
		if audible != lastAudible {
			lastAudible = audible
			if m.onChange != nil {
				m.onChange(audible)
			}
		}
	}

	evaluate()

	for {
		select {
		case <-m.ctx.Done():
			return
		case nextDev := <-m.deviceCh:
			if nextDev != deviceID {
				deviceID = nextDev
				evaluate()
			}
		case <-m.rescanCh:
			evaluate()
		}
	}
}

func (m *linuxOtherAudioMonitor) subscribeLoop() {
	for {
		if m.ctx.Err() != nil {
			return
		}
		cmd := exec.CommandContext(m.ctx, "pactl", "subscribe")
		cmd.Env = append(os.Environ(), "LC_ALL=C", "LANG=C")
		stdout, err := cmd.StdoutPipe()
		if err != nil || cmd.Start() != nil {
			select {
			case <-m.ctx.Done():
				return
			case <-time.After(3 * time.Second):
				continue
			}
		}
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			if isRelevantPactlEvent(sc.Text()) {
				m.signalRescan()
			}
		}
		_ = cmd.Wait()
		select {
		case <-m.ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}
