package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/cast"
	"katmusic/internal/player"
)

// EventCast is sent when casting starts, stops or is being set up.
const EventCast = "cast:state"

// CastState says where playback is going.
type CastState struct {
	// Device is the speaker playing, nil when playing locally.
	Device *cast.Device `json:"device"`
	// Connecting names a speaker being connected to, "" otherwise.
	Connecting string `json:"connecting"`
}

// output is the player.Engine the PlayerService drives. It forwards to the
// local mpv player, or to a cast device while casting, so everything above
// it (queue, books, sleep timer, media keys) works the same either way.
type output struct {
	local *player.Player
	// gainFor gives a file's volume adjustment in dB (nil: none). Only the
	// local player applies it; a cast device has no per-track gain.
	gainFor func(path string) float64

	mu     sync.RWMutex
	remote *cast.Engine
}

// localLoad loads path on the local player with its volume adjustment.
func (o *output) localLoad(path string, start float64) error {
	o.applyGain(path)
	return o.local.Load(path, start)
}

// applyGain sets the local player's volume adjustment to path's.
func (o *output) applyGain(path string) {
	if o.gainFor == nil {
		return
	}
	if err := o.local.SetGain(o.gainFor(path)); err != nil {
		slog.Warn("volume adjustment", "err", err)
	}
}

func (o *output) cur() player.Engine {
	o.mu.RLock()
	defer o.mu.RUnlock()
	if o.remote != nil {
		return o.remote
	}
	return o.local
}

// casting returns the cast engine in use, or nil.
func (o *output) casting() *cast.Engine {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.remote
}

// swap makes e (nil: the local player) the active output and returns the
// cast engine it replaced, if any.
func (o *output) swap(e *cast.Engine) *cast.Engine {
	o.mu.Lock()
	defer o.mu.Unlock()
	old := o.remote
	o.remote = e
	return old
}

// gate passes the local player's callbacks on only while it's the active
// output: while casting, mpv is stopped and its events mean nothing.
func (o *output) gate(cb player.Callbacks) player.Callbacks {
	active := func() bool { return o.casting() == nil }
	return player.Callbacks{
		OnStatus: func(st player.Status) {
			if active() && cb.OnStatus != nil {
				cb.OnStatus(st)
			}
		},
		OnPosition: func(pos, dur float64) {
			if active() && cb.OnPosition != nil {
				cb.OnPosition(pos, dur)
			}
		},
		OnEnded: func() {
			if active() && cb.OnEnded != nil {
				cb.OnEnded()
			}
		},
		OnError: func(path string, err error) {
			if active() && cb.OnError != nil {
				cb.OnError(path, err)
			}
		},
	}
}

func (o *output) Load(path string, start float64) error {
	if e := o.casting(); e != nil {
		return e.Load(path, start)
	}
	return o.localLoad(path, start)
}
func (o *output) Stop() error                { return o.cur().Stop() }
func (o *output) SetPaused(p bool) error     { return o.cur().SetPaused(p) }
func (o *output) TogglePause() error         { return o.cur().TogglePause() }
func (o *output) Seek(seconds float64) error { return o.cur().Seek(seconds) }
func (o *output) SetVolume(v float64) error  { return o.cur().SetVolume(v) }
func (o *output) SetSpeed(v float64) error   { return o.cur().SetSpeed(v) }
func (o *output) SetMuted(m bool) error      { return o.cur().SetMuted(m) }
func (o *output) Status() player.Status      { return o.cur().Status() }
func (o *output) Position() float64          { return o.cur().Position() }

// Close stops casting, if casting, and shuts the local player down.
func (o *output) Close() {
	if e := o.swap(nil); e != nil {
		e.Close()
	}
	o.local.Close()
}

// castState holds the PlayerService's casting bits.
type castState struct {
	mu         sync.Mutex // serializes CastTo / StopCasting
	cb         player.Callbacks
	devices    map[string]cast.Device // from the last search
	server     *castServer
	connecting string
}

// ---- methods exposed to the frontend ----

// ListCastDevices searches the network for speakers (Google Home / Nest,
// speaker groups, Chromecasts) for a few seconds.
func (s *PlayerService) ListCastDevices() ([]cast.Device, error) {
	devs, err := cast.Discover(context.Background(), 3*time.Second)
	if err != nil {
		return nil, err
	}
	s.cast.mu.Lock()
	if s.cast.devices == nil {
		s.cast.devices = map[string]cast.Device{}
	}
	for _, d := range devs {
		s.cast.devices[d.ID] = d
	}
	s.cast.mu.Unlock()
	if devs == nil {
		devs = []cast.Device{}
	}
	return devs, nil
}

// GetCastState says whether, and where, playback is being cast.
func (s *PlayerService) GetCastState() CastState {
	s.cast.mu.Lock()
	connecting := s.cast.connecting
	s.cast.mu.Unlock()
	return s.castState(connecting)
}

// CastTo moves playback to the speaker with this id (from ListCastDevices),
// keeping the track, position and pause state.
func (s *PlayerService) CastTo(id string) error {
	if s.out == nil {
		return errors.New("the player isn't running")
	}
	s.cast.mu.Lock()
	defer s.cast.mu.Unlock()
	dev, ok := s.cast.devices[id]
	if !ok {
		return errors.New("that speaker wasn't found; search again")
	}
	if e := s.out.casting(); e != nil && e.Device().ID == id {
		return nil
	}
	// A speaker on another network interface needs a server on that
	// interface. The current one keeps serving the speaker that's playing
	// until the new one has connected, so a failed switch changes nothing.
	srv, fresh, err := s.castServerFor(dev)
	if err != nil {
		return fmt.Errorf("can't serve music to %s: %w", dev.Name, err)
	}
	connected := false
	if fresh {
		defer func() {
			if !connected {
				srv.close()
			}
		}()
	}

	s.cast.connecting = dev.Name
	emit(EventCast, s.castState(dev.Name))
	defer func() {
		s.cast.connecting = ""
		emit(EventCast, s.castState(""))
	}()

	var eng *cast.Engine
	var engMu sync.Mutex
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	e, err := cast.Connect(ctx, cast.Config{
		Device:    dev,
		Resolve:   s.castResolver(srv),
		Callbacks: s.cast.cb,
		OnLost: func(err error) {
			engMu.Lock()
			e := eng
			engMu.Unlock()
			go s.castLost(e, err)
		},
	})
	if err != nil {
		return err
	}
	connected = true
	engMu.Lock()
	eng = e
	engMu.Unlock()

	// hand playback over: what's playing now, and where
	st, pos := s.p.Status(), s.p.Position()
	if old := s.out.swap(e); old != nil {
		old.Close()
	} else {
		s.out.local.Stop()
	}
	if fresh {
		if s.cast.server != nil {
			s.cast.server.close() // its speaker was just closed
		}
		s.cast.server = srv
	}
	slog.Info("casting", "device", dev.Name, "model", dev.Model, "addr", dev.Host)
	e.SetPaused(st.Paused)
	if !st.Idle && st.Path != "" {
		e.SetSpeed(st.Speed)
		return e.Load(st.Path, pos)
	}
	s.cast.cb.OnStatus(e.Status())
	return nil
}

// StopCasting brings playback back to this computer, where it left off.
func (s *PlayerService) StopCasting() error {
	if s.out == nil {
		return nil
	}
	s.cast.mu.Lock()
	defer s.cast.mu.Unlock()
	e := s.out.casting()
	if e == nil {
		return nil
	}
	s.backToLocal(e, false)
	emit(EventCast, s.castState(""))
	return nil
}

// ---- internals ----

// castLost handles a speaker going away: playback comes back here, paused.
func (s *PlayerService) castLost(e *cast.Engine, err error) {
	s.cast.mu.Lock()
	defer s.cast.mu.Unlock()
	if e == nil || s.out.casting() != e {
		return // already switched away from it
	}
	slog.Warn("cast device lost", "device", e.Device().Name, "err", err)
	s.backToLocal(e, true)
	emit(EventError, fmt.Sprintf("Lost %s (%v); paused here instead", e.Device().Name, err))
	emit(EventCast, s.castState(""))
}

// backToLocal stops casting on e and resumes on the local player at the same
// place. Call with s.cast.mu held.
func (s *PlayerService) backToLocal(e *cast.Engine, pause bool) {
	st, pos := e.Status(), e.Position()
	s.out.swap(nil)
	e.Close()
	local := s.out.local
	local.SetPaused(st.Paused || pause)
	local.SetSpeed(st.Speed)
	if !st.Idle && st.Path != "" {
		if err := s.out.localLoad(st.Path, pos); err != nil {
			slog.Warn("resuming locally", "err", err)
		}
		return
	}
	s.cast.cb.OnStatus(local.Status())
}

// castServerFor returns a file server the device can reach. fresh is true
// when it had to start a new one, on another network interface: the caller
// then owns it until it becomes s.cast.server (or closes it).
func (s *PlayerService) castServerFor(dev cast.Device) (srv *castServer, fresh bool, err error) {
	ip, err := localIPFor(dev.Host)
	if err != nil {
		return nil, false, err
	}
	if s.cast.server != nil && s.cast.server.ip == ip {
		return s.cast.server, false, nil
	}
	srv, err = startCastServer(ip)
	if err != nil {
		return nil, false, err
	}
	return srv, true, nil
}

// castResolver describes a queued file to the speaker.
func (s *PlayerService) castResolver(srv *castServer) func(string) (cast.Media, error) {
	return func(path string) (cast.Media, error) {
		ct, err := castContentType(path)
		if err != nil {
			return cast.Media{}, err
		}
		u, art := srv.trackURL(path)
		m := cast.Media{URL: u, ArtURL: art, ContentType: ct}
		for _, t := range s.q.Snapshot().Tracks {
			if t.Path == path {
				m.Title, m.Artist, m.Album, m.Duration = t.Title, t.Artist, t.Album, t.Duration
				break
			}
		}
		return m, nil
	}
}

func (s *PlayerService) castState(connecting string) CastState {
	st := CastState{Connecting: connecting}
	if s.out != nil {
		if e := s.out.casting(); e != nil {
			d := e.Device()
			st.Device = &d
		}
	}
	return st
}

// stopCastServer shuts the file server down (at exit).
func (s *PlayerService) stopCastServer() {
	s.cast.mu.Lock()
	defer s.cast.mu.Unlock()
	if s.cast.server != nil {
		s.cast.server.close()
		s.cast.server = nil
	}
}

func init() {
	application.RegisterEvent[CastState](EventCast)
}
