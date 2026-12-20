package app

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/player"
)

// Where playback was left is kept in session.json in the user data
// directory: on quitting, and every little while as it plays, in case the
// app does not get to quit.

var sessionPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// playbackSession keeps the queue and its playlist source in the same file.
type playbackSession struct {
	player.Session
	Playlist *resumeSource `json:"playlist,omitempty"`
}

// sessionSaves keeps the song queue's writes in order while marshalling and
// writing off the main thread. The latest save to start wins.
type sessionSaves struct {
	mu      sync.Mutex
	writeMu sync.Mutex
	wg      sync.WaitGroup
	gen     uint64
	written uint64
}

func (a *app) sessionSaved() string {
	if a.saves == nil {
		return a.savedSession
	}
	a.saves.mu.Lock()
	defer a.saves.mu.Unlock()
	return a.savedSession
}

func (a *app) setSessionSaved(s string) {
	if a.saves == nil {
		a.savedSession = s
		return
	}
	a.saves.mu.Lock()
	a.savedSession = s
	a.saves.mu.Unlock()
}

func (a *app) waitSessionSaves() {
	if a.saves != nil {
		a.saves.wg.Wait()
	}
	a.waitResumeSaves()
}

// saveSession keeps where playback is, if it moved on since last kept,
// and drops the kept file once the queue is emptied.
func (a *app) saveSession() {
	a.waitSessionSaves()
	a.followResume()
	a.saveResume()
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.sessionSaved() != "" {
			path, err := sessionPath()
			if err != nil {
				return
			}
			if err := os.Remove(path); err == nil || os.IsNotExist(err) {
				a.setSessionSaved("")
			}
		}
		return
	}
	snapshot := playbackSession{Session: s}
	if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
		snapshot.Playlist = &resumeSource{ID: r.from, Songs: r.songs}
	}
	b, err := json.Marshal(snapshot)
	if err != nil || string(b) == a.sessionSaved() {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if writeFileAtomic(path, b, 0o600) == nil {
		a.setSessionSaved(string(b))
	}
}

// saveSessionAsync keeps the session without marshalling or writing it on
// the main thread: a copy of the queue and its source is taken here, and
// the latest save to start wins if several are on their way.
func (a *app) saveSessionAsync() {
	if a.saves == nil {
		a.saveSession()
		return
	}
	a.followResume()
	a.saveResumeAsync()
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.sessionSaved() != "" {
			a.saveSession()
		}
		return
	}
	s.Queue = slices.Clone(s.Queue)
	s.Order = slices.Clone(s.Order)
	snapshot := playbackSession{Session: s}
	if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
		snapshot.Playlist = &resumeSource{ID: r.from, Songs: maps.Clone(r.songs)}
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	a.saves.mu.Lock()
	a.saves.gen++
	gen := a.saves.gen
	a.saves.wg.Add(1)
	a.saves.mu.Unlock()
	go func() {
		defer a.saves.wg.Done()
		b, err := json.Marshal(snapshot)
		if err != nil {
			return
		}
		a.saves.writeMu.Lock()
		defer a.saves.writeMu.Unlock()
		a.saves.mu.Lock()
		if gen < a.saves.written {
			a.saves.mu.Unlock()
			return
		}
		if string(b) == a.savedSession {
			a.saves.written = gen
			a.saves.mu.Unlock()
			return
		}
		a.saves.mu.Unlock()
		if writeFileAtomic(path, b, 0o600) != nil {
			return
		}
		a.saves.mu.Lock()
		a.saves.written = gen
		a.savedSession = string(b)
		a.saves.mu.Unlock()
	}()
}

// sessionEvery is how long after playback changed, and how often as it
// plays, the session is kept.
const sessionEvery = 30 * time.Second

// keepSession saves the session a while after playback changed, and every
// while again as it plays. Paused, nothing is due, and the app sleeps.
func (a *app) keepSession() {
	if len(a.pl.Queue()) == 0 {
		a.saveSession()
		return
	}
	if a.sessionDue {
		return
	}
	a.sessionDue = true
	sessionAfter(sessionEvery, func() {
		a.sessionDue = false
		a.saveSessionAsync()
		if a.pl.Playing() {
			a.keepSession()
		}
	})
}

// sessionAfter runs fn on the main thread after d, without redrawing a
// window as Update would.
var sessionAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// restoreSession picks up playback where it was left, paused, once the
// listener's session is back: the songs they may play depend on it.
func (a *app) restoreSession() {
	if a.restored {
		return
	}
	a.restored = true
	path, err := sessionPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s playbackSession
	if json.Unmarshal(b, &s) != nil {
		return
	}
	a.applyRestoredSession(string(b), s, a.pl.QueueGeneration())
}

// restoreSessionAsync reads and parses session.json off the main thread on
// live windows so large queues do not stall startup frames.
func (a *app) restoreSessionAsync() {
	if a.restored {
		return
	}
	if a.win == nil {
		a.restoreSession()
		return
	}
	a.restored = true
	queueGen := a.pl.QueueGeneration()
	path, err := sessionPath()
	if err != nil {
		return
	}
	go func() {
		b, err := os.ReadFile(path)
		if err != nil {
			return
		}
		var s playbackSession
		if json.Unmarshal(b, &s) != nil {
			return
		}
		raw := string(b)
		spots, resumeRaw := readResumeFile()
		a.post(func() {
			a.applyLoadedResume(spots, resumeRaw)
			a.applyRestoredSession(raw, s, queueGen)
		})
	}()
}

func (a *app) applyRestoredSession(raw string, s playbackSession, expectedQueueGen uint64) {
	if a.pl.QueueGeneration() != expectedQueueGen || len(a.pl.Queue()) > 0 {
		return
	}
	a.setSessionSaved(raw)
	if !a.pl.Restore(s.Session) {
		return
	}
	a.loadResume()
	r := &a.resume
	r.from, r.songs, r.gen = 0, nil, a.pl.RadioGeneration()
	r.queueGen = a.pl.QueueGeneration()
	if p := s.Playlist; s.Radio == "" && p != nil && p.ID > 0 && len(p.Songs) > 0 {
		r.from, r.songs = p.ID, p.Songs
	}
	// Kept from the last run, the songs say what the listener could play
	// then: a membership renewed since lets them play more.
	if a.win != nil {
		time.AfterFunc(400*time.Millisecond, func() {
			a.post(func() { a.recheckQueue(true) })
		})
	} else {
		a.recheckQueue(true)
	}
	if s.Radio != "" && a.pl.Current() != nil {
		a.pl.AttachRadio(s.Radio, a.radioFeed(s.Radio))
	}
}
