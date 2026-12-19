//go:build windows

package app

import (
	"math"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const otherAudioSupported = true

const (
	clsctxAll            = 23
	coinitMultithreaded  = 0x0
	eRender              = 0
	eConsole             = 0
	audioSessionActive   = 1
	audioSessionExpired  = 2
	hresultOK            = 0
	hresultNoInterface   = 0x80004002
	hresultPointer       = 0x80004003
	otherAudioPeakMin    = 0.001 // ~ -60 dBFS, filters silent active sessions
	otherAudioPollPeriod = 100 * time.Millisecond
)

var (
	clsidMMDeviceEnumerator = windows.GUID{Data1: 0xBCDE0395, Data2: 0xE52F, Data3: 0x467C, Data4: [8]byte{0x8E, 0x3D, 0xC4, 0x57, 0x92, 0x91, 0x69, 0x2E}}
	iidIUnknown             = windows.GUID{Data1: 0x00000000, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	iidIMMDeviceEnumerator  = windows.GUID{Data1: 0xA95664D2, Data2: 0x9614, Data3: 0x4F35, Data4: [8]byte{0xA7, 0x46, 0xDE, 0x8D, 0xB6, 0x36, 0x17, 0xE6}}
	iidIMMNotification      = windows.GUID{Data1: 0x7991EEC9, Data2: 0x7E89, Data3: 0x4D85, Data4: [8]byte{0x83, 0x90, 0x6C, 0x70, 0x3C, 0xEC, 0x60, 0xC0}}
	iidAudioSessionManager2 = windows.GUID{Data1: 0x77AA99A0, Data2: 0x1BD6, Data3: 0x484F, Data4: [8]byte{0x8B, 0xC7, 0x2C, 0x65, 0x4C, 0x9A, 0x9B, 0x6F}}
	iidAudioSessionNotify   = windows.GUID{Data1: 0x641DD20B, Data2: 0x4D41, Data3: 0x49CC, Data4: [8]byte{0xAB, 0xA3, 0x17, 0x4B, 0x94, 0x77, 0xBB, 0x08}}
	iidAudioSessionControl2 = windows.GUID{Data1: 0xBFB7FF88, Data2: 0x7239, Data3: 0x4FC9, Data4: [8]byte{0x8F, 0xA2, 0x07, 0xC9, 0x50, 0xBE, 0x9C, 0x6D}}
	iidAudioSessionEvents   = windows.GUID{Data1: 0x24918ACC, Data2: 0x64B3, Data3: 0x37C1, Data4: [8]byte{0x8C, 0xA9, 0x74, 0xA6, 0x6E, 0x99, 0x57, 0xA8}}
	iidAudioMeterInfo       = windows.GUID{Data1: 0xC02216F6, Data2: 0x8C67, Data3: 0x4B5B, Data4: [8]byte{0x9D, 0x00, 0xD0, 0x08, 0xE7, 0x3E, 0x00, 0x64}}
	iidSimpleAudioVolume    = windows.GUID{Data1: 0x87CE5498, Data2: 0x68D6, Data3: 0x44E5, Data4: [8]byte{0x92, 0x15, 0x6D, 0xA4, 0x7E, 0xF8, 0x83, 0xD8}}
)

const (
	comKindDeviceNotify  = 1
	comKindSessionNotify = 2
	comKindSessionEvents = 3
)

// oaCallbackObj is a COM callback object pinned in Go memory until its COM
// reference count reaches zero.
type oaCallbackObj struct {
	vtbl   uintptr
	token  uintptr
	kind   uint32
	refs   int32
	pinner runtime.Pinner
}

var (
	oaVtblOnce        sync.Once
	deviceNotifyVtbl  [8]uintptr
	sessionNotifyVtbl [4]uintptr
	sessionEventsVtbl [10]uintptr

	oaMonitorMu  sync.RWMutex
	oaMonitors   = map[uintptr]*winOtherAudioMonitor{}
	oaNextToken  atomic.Uintptr
	oaCallbackMu sync.Mutex
	oaCallbacks  = map[*oaCallbackObj]struct{}{}
)

func initOAVtables() {
	oaVtblOnce.Do(func() {
		qi := syscall.NewCallback(oaQueryInterface)
		addRef := syscall.NewCallback(oaAddRef)
		release := syscall.NewCallback(oaRelease)

		deviceNotifyVtbl = [8]uintptr{
			qi,
			addRef,
			release,
			syscall.NewCallback(oaDeviceStateChanged),
			syscall.NewCallback(oaDeviceAddedOrRemoved),
			syscall.NewCallback(oaDeviceAddedOrRemoved),
			syscall.NewCallback(oaDefaultDeviceChanged),
			syscall.NewCallback(oaDevicePropChanged),
		}
		sessionNotifyVtbl = [4]uintptr{
			qi,
			addRef,
			release,
			syscall.NewCallback(oaSessionCreated),
		}
		sessionEventsVtbl = [10]uintptr{
			qi,
			addRef,
			release,
			syscall.NewCallback(oaSessionNoop3),
			syscall.NewCallback(oaSessionNoop3),
			syscall.NewCallback(oaSessionVolumeChanged),
			syscall.NewCallback(oaSessionNoop5),
			syscall.NewCallback(oaSessionNoop3),
			syscall.NewCallback(oaSessionStateChanged),
			syscall.NewCallback(oaSessionDisconnected),
		}
	})
}

func newOACallback(vtbl *uintptr, token uintptr, kind uint32) *oaCallbackObj {
	obj := &oaCallbackObj{
		vtbl:  uintptr(unsafe.Pointer(vtbl)),
		token: token,
		kind:  kind,
		refs:  1,
	}
	obj.pinner.Pin(obj)
	oaCallbackMu.Lock()
	oaCallbacks[obj] = struct{}{}
	oaCallbackMu.Unlock()
	return obj
}

func oaQueryInterface(this *oaCallbackObj, riid *windows.GUID, ppv **oaCallbackObj) uintptr {
	if ppv == nil {
		return hresultPointer
	}
	*ppv = nil
	if this == nil || riid == nil {
		return hresultNoInterface
	}
	want := *riid
	match := want == iidIUnknown
	switch this.kind {
	case comKindDeviceNotify:
		match = match || want == iidIMMNotification
	case comKindSessionNotify:
		match = match || want == iidAudioSessionNotify
	case comKindSessionEvents:
		match = match || want == iidAudioSessionEvents
	}
	if !match {
		return hresultNoInterface
	}
	*ppv = this
	oaAddRef(this)
	return hresultOK
}

func oaAddRef(this *oaCallbackObj) uintptr {
	if this == nil {
		return 0
	}
	return uintptr(atomic.AddInt32(&this.refs, 1))
}

func oaRelease(this *oaCallbackObj) uintptr {
	if this == nil {
		return 0
	}
	r := atomic.AddInt32(&this.refs, -1)
	if r <= 0 {
		oaCallbackMu.Lock()
		if _, ok := oaCallbacks[this]; ok {
			delete(oaCallbacks, this)
			this.pinner.Unpin()
		}
		oaCallbackMu.Unlock()
		return 0
	}
	return uintptr(r)
}

func lookupOAMonitor(this *oaCallbackObj) *winOtherAudioMonitor {
	if this == nil {
		return nil
	}
	oaMonitorMu.RLock()
	m := oaMonitors[this.token]
	oaMonitorMu.RUnlock()
	return m
}

func oaDeviceStateChanged(this *oaCallbackObj, _, _ uintptr) uintptr {
	if m := lookupOAMonitor(this); m != nil {
		m.signalRebind()
	}
	return hresultOK
}

func oaDeviceAddedOrRemoved(this *oaCallbackObj, _ uintptr) uintptr {
	if m := lookupOAMonitor(this); m != nil {
		m.signalRebind()
	}
	return hresultOK
}

func oaDefaultDeviceChanged(this *oaCallbackObj, flow, role, _ uintptr) uintptr {
	if uint32(flow) == eRender && uint32(role) == eConsole {
		if m := lookupOAMonitor(this); m != nil {
			m.signalRebind()
		}
	}
	return hresultOK
}

func oaDevicePropChanged(_, _, _, _ uintptr) uintptr { return hresultOK }

func oaSessionCreated(this *oaCallbackObj, _ uintptr) uintptr {
	if m := lookupOAMonitor(this); m != nil {
		m.signalRescan()
	}
	return hresultOK
}

func oaSessionNoop3(_, _, _ uintptr) uintptr        { return hresultOK }
func oaSessionNoop5(_, _, _, _, _ uintptr) uintptr  { return hresultOK }

func oaSessionVolumeChanged(this *oaCallbackObj, _, _, _ uintptr) uintptr {
	if m := lookupOAMonitor(this); m != nil {
		m.signalState()
	}
	return hresultOK
}

func oaSessionStateChanged(this *oaCallbackObj, _ uintptr) uintptr {
	if m := lookupOAMonitor(this); m != nil {
		m.signalState()
	}
	return hresultOK
}

func oaSessionDisconnected(this *oaCallbackObj, _ uintptr) uintptr {
	if m := lookupOAMonitor(this); m != nil {
		m.signalRescan()
	}
	return hresultOK
}

func oaCallHR(o *comObject, method int, args ...uintptr) uintptr {
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, uintptr(unsafe.Pointer(o)))
	all = append(all, args...)
	hr, _, _ := syscall.SyscallN(o.vtable[method], all...)
	return hr
}

type trackedSession struct {
	ctrl       *comObject
	meter      *comObject
	vol        *comObject
	registered bool
}

type winOtherAudioMonitor struct {
	token    uintptr
	selfPID  uint32
	onChange func(bool)

	stopCh   chan struct{}
	doneCh   chan struct{}
	rebindCh chan struct{}
	rescanCh chan struct{}
	stateCh  chan struct{}
	deviceCh chan string

	stopOnce sync.Once
}

func startOtherAudioMonitor(deviceID string, onChange func(bool)) otherAudioMonitor {
	initOAVtables()
	m := &winOtherAudioMonitor{
		token:    oaNextToken.Add(1),
		selfPID:  uint32(os.Getpid()),
		onChange: onChange,
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
		rebindCh: make(chan struct{}, 1),
		rescanCh: make(chan struct{}, 1),
		stateCh:  make(chan struct{}, 1),
		deviceCh: make(chan string, 1),
	}
	oaMonitorMu.Lock()
	oaMonitors[m.token] = m
	oaMonitorMu.Unlock()

	go m.run(deviceID)
	return m
}

func (m *winOtherAudioMonitor) SetDevice(deviceID string) {
	select {
	case <-m.stopCh:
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

func (m *winOtherAudioMonitor) Stop() {
	m.stopOnce.Do(func() {
		oaMonitorMu.Lock()
		delete(oaMonitors, m.token)
		oaMonitorMu.Unlock()
		close(m.stopCh)
	})
	<-m.doneCh
}

func (m *winOtherAudioMonitor) signalRebind() {
	select {
	case m.rebindCh <- struct{}{}:
	default:
	}
}

func (m *winOtherAudioMonitor) signalRescan() {
	select {
	case m.rescanCh <- struct{}{}:
	default:
	}
}

func (m *winOtherAudioMonitor) signalState() {
	select {
	case m.stateCh <- struct{}{}:
	default:
	}
}

func (m *winOtherAudioMonitor) run(deviceID string) {
	defer close(m.doneCh)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := coInitializeEx.Call(0, coinitMultithreaded)
	if int32(hr) >= 0 {
		defer coUninitialize.Call()
	}

	var enumerator *comObject
	hr, _, _ = coCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsctxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&enumerator)),
	)
	if int32(hr) < 0 || enumerator == nil {
		return
	}
	defer enumerator.release()

	devNotify := newOACallback(&deviceNotifyVtbl[0], m.token, comKindDeviceNotify)
	defer oaRelease(devNotify)
	if err := enumerator.call(6, uintptr(unsafe.Pointer(devNotify))); err == nil {
		defer enumerator.call(7, uintptr(unsafe.Pointer(devNotify)))
	}

	sessNotify := newOACallback(&sessionNotifyVtbl[0], m.token, comKindSessionNotify)
	defer oaRelease(sessNotify)

	sessEvents := newOACallback(&sessionEventsVtbl[0], m.token, comKindSessionEvents)
	defer oaRelease(sessEvents)

	var (
		mgr         *comObject
		sessions    []trackedSession
		lastAudible bool
		ticker      *time.Ticker
		tickCh      <-chan time.Time
	)

	stopTicker := func() {
		if ticker != nil {
			ticker.Stop()
			ticker = nil
			tickCh = nil
		}
	}
	defer stopTicker()

	setAudible := func(audible bool) {
		if audible == lastAudible {
			return
		}
		lastAudible = audible
		if m.onChange != nil {
			m.onChange(audible)
		}
	}

	clearSessions := func() {
		for _, s := range sessions {
			if s.registered {
				_ = s.ctrl.call(11, uintptr(unsafe.Pointer(sessEvents)))
			}
			if s.vol != nil {
				s.vol.release()
			}
			if s.meter != nil {
				s.meter.release()
			}
			if s.ctrl != nil {
				s.ctrl.release()
			}
		}
		sessions = nil
	}

	unbind := func() {
		stopTicker()
		clearSessions()
		if mgr != nil {
			_ = mgr.call(7, uintptr(unsafe.Pointer(sessNotify)))
			mgr.release()
			mgr = nil
		}
	}
	defer unbind()

	evaluate := func() {
		activeCount := 0
		audible := false
		for _, s := range sessions {
			var state uint32
			if err := s.ctrl.call(3, uintptr(unsafe.Pointer(&state))); err != nil {
				continue
			}
			if state != audioSessionActive {
				continue
			}
			activeCount++
			if audible {
				continue
			}
			if s.vol != nil {
				var muted int32
				if err := s.vol.call(6, uintptr(unsafe.Pointer(&muted))); err == nil && muted != 0 {
					continue
				}
				var level float32
				if err := s.vol.call(4, uintptr(unsafe.Pointer(&level))); err == nil && level <= otherAudioPeakMin {
					continue
				}
			}
			if s.meter != nil {
				var peakBits uint32
				if err := s.meter.call(3, uintptr(unsafe.Pointer(&peakBits))); err == nil {
					if math.Float32frombits(peakBits) > otherAudioPeakMin {
						audible = true
					}
					continue
				}
			}
			audible = true
		}
		if activeCount > 0 {
			if ticker == nil {
				ticker = time.NewTicker(otherAudioPollPeriod)
				tickCh = ticker.C
			}
		} else {
			stopTicker()
		}
		setAudible(audible)
	}

	rescan := func() {
		clearSessions()
		if mgr == nil {
			stopTicker()
			setAudible(false)
			return
		}
		var enum *comObject
		if err := mgr.call(5, uintptr(unsafe.Pointer(&enum))); err != nil || enum == nil {
			stopTicker()
			setAudible(false)
			return
		}
		defer enum.release()

		var count int32
		if err := enum.call(3, uintptr(unsafe.Pointer(&count))); err != nil || count <= 0 {
			stopTicker()
			setAudible(false)
			return
		}
		for i := int32(0); i < count; i++ {
			var ctrl *comObject
			if err := enum.call(4, uintptr(i), uintptr(unsafe.Pointer(&ctrl))); err != nil || ctrl == nil {
				continue
			}
			var state uint32
			if err := ctrl.call(3, uintptr(unsafe.Pointer(&state))); err == nil && state == audioSessionExpired {
				ctrl.release()
				continue
			}
			var ctrl2 *comObject
			if err := ctrl.call(comQueryInterface, uintptr(unsafe.Pointer(&iidAudioSessionControl2)), uintptr(unsafe.Pointer(&ctrl2))); err == nil && ctrl2 != nil {
				isSys := oaCallHR(ctrl2, 15) == hresultOK
				var pid uint32
				_ = ctrl2.call(14, uintptr(unsafe.Pointer(&pid)))
				ctrl2.release()
				if isSys || pid == m.selfPID {
					ctrl.release()
					continue
				}
			}
			var meter *comObject
			_ = ctrl.call(comQueryInterface, uintptr(unsafe.Pointer(&iidAudioMeterInfo)), uintptr(unsafe.Pointer(&meter)))
			var vol *comObject
			_ = ctrl.call(comQueryInterface, uintptr(unsafe.Pointer(&iidSimpleAudioVolume)), uintptr(unsafe.Pointer(&vol)))
			reg := ctrl.call(10, uintptr(unsafe.Pointer(sessEvents))) == nil
			sessions = append(sessions, trackedSession{
				ctrl:       ctrl,
				meter:      meter,
				vol:        vol,
				registered: reg,
			})
		}
		evaluate()
	}

	bind := func() {
		unbind()
		var dev *comObject
		if deviceID != "" {
			if wide, err := windows.UTF16PtrFromString(deviceID); err == nil {
				_ = enumerator.call(5, uintptr(unsafe.Pointer(wide)), uintptr(unsafe.Pointer(&dev)))
			}
		}
		if dev == nil {
			_ = enumerator.call(4, eRender, eConsole, uintptr(unsafe.Pointer(&dev)))
		}
		if dev == nil {
			setAudible(false)
			return
		}
		defer dev.release()

		if err := dev.call(3, uintptr(unsafe.Pointer(&iidAudioSessionManager2)), clsctxAll, 0, uintptr(unsafe.Pointer(&mgr))); err != nil || mgr == nil {
			mgr = nil
			setAudible(false)
			return
		}
		_ = mgr.call(6, uintptr(unsafe.Pointer(sessNotify)))
		rescan()
	}

	bind()

	for {
		select {
		case <-m.stopCh:
			return
		case nextDev := <-m.deviceCh:
			if nextDev != deviceID {
				deviceID = nextDev
				bind()
			}
		case <-m.rebindCh:
			bind()
		case <-m.rescanCh:
			rescan()
		case <-m.stateCh:
			evaluate()
		case <-tickCh:
			evaluate()
		}
	}
}
