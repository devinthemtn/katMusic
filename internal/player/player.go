// Package player wraps libmpv as an audio-only playback engine.
//
// go-mpv is built with the `nocgo` tag, so libmpv is loaded at run time
// (libmpv.so.2 on Linux, libmpv-2.dll next to the exe on Windows).
package player

import (
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"time"

	"github.com/gen2brain/go-mpv"
)

// Status is the playback state reported to listeners.
type Status struct {
	Path     string  `json:"path"`
	Paused   bool    `json:"paused"`
	Idle     bool    `json:"idle"` // nothing loaded
	Duration float64 `json:"duration"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
	Speed    float64 `json:"speed"` // 1 = normal; pitch stays natural
}

// Callbacks are invoked from the player's event goroutine. They must not block.
type Callbacks struct {
	OnStatus   func(Status)
	OnPosition func(pos, duration float64)
	OnEnded    func() // the track played to the end
	OnError    func(path string, err error)
}

// Player is one mpv instance. Its methods are safe for concurrent use.
type Player struct {
	m  *mpv.Mpv
	cb Callbacks

	mu      sync.Mutex
	status  Status
	pos     float64
	lastPos time.Time
	done    chan struct{}

	gainMu sync.Mutex
	gain   float64 // dB, as last set by SetGain
}

// Property observation IDs.
const (
	obsPause uint64 = iota + 1
	obsDuration
	obsTimePos
	obsVolume
	obsMute
	obsIdle
	obsPath
	obsSpeed
)

// New creates and starts the player.
func New(cb Callbacks) (*Player, error) {
	ao := "pipewire,pulse,alsa,"
	if runtime.GOOS == "windows" {
		ao = "wasapi,"
	}
	return newPlayer(cb, ao)
}

// NewSilent creates a player with no audio output that still plays in real
// time (mpv's "null" output), for tests.
func NewSilent(cb Callbacks) (*Player, error) { return newPlayer(cb, "null") }

func newPlayer(cb Callbacks, ao string) (*Player, error) {
	m := mpv.New()
	opts := [][2]string{
		{"config", "no"},
		{"terminal", "no"},
		{"vid", "no"},
		{"audio-display", "no"},
		{"idle", "yes"},
		{"gapless-audio", "weak"},
		{"replaygain", "track"},
		{"hr-seek", "yes"}, // exact seeks: chapters start where they say
		{"volume-max", "100"},
		{"input-default-bindings", "no"},
		{"ytdl", "no"},
	}
	opts = append(opts, [2]string{"ao", ao})
	for _, o := range opts {
		if err := m.SetOptionString(o[0], o[1]); err != nil {
			m.TerminateDestroy()
			return nil, fmt.Errorf("mpv option %s=%s: %w", o[0], o[1], err)
		}
	}
	if err := m.Initialize(); err != nil {
		m.TerminateDestroy()
		return nil, fmt.Errorf("mpv initialize: %w", err)
	}

	observe := []struct {
		id   uint64
		name string
		f    mpv.Format
	}{
		{obsPause, "pause", mpv.FormatFlag},
		{obsDuration, "duration", mpv.FormatDouble},
		{obsTimePos, "time-pos", mpv.FormatDouble},
		{obsVolume, "volume", mpv.FormatDouble},
		{obsMute, "mute", mpv.FormatFlag},
		{obsIdle, "idle-active", mpv.FormatFlag},
		{obsPath, "path", mpv.FormatString},
		{obsSpeed, "speed", mpv.FormatDouble},
	}
	for _, o := range observe {
		if err := m.ObserveProperty(o.id, o.name, o.f); err != nil {
			m.TerminateDestroy()
			return nil, fmt.Errorf("observe %s: %w", o.name, err)
		}
	}

	p := &Player{m: m, cb: cb, done: make(chan struct{}), status: Status{Idle: true, Volume: 100, Speed: 1}}
	go p.loop()
	return p, nil
}

// Close shuts mpv down.
func (p *Player) Close() {
	p.m.Command([]string{"quit"})
	<-p.done
	p.m.TerminateDestroy()
}

// Load starts playing path from the beginning (or from start seconds).
func (p *Player) Load(path string, start float64) error {
	// The start position is set as an option rather than passed to loadfile:
	// loadfile's arguments differ between mpv 0.37 (url flags options) and
	// 0.38+ (url flags index options). "none" clears an earlier start.
	v := "none"
	if start > 0 {
		v = strconv.FormatFloat(start, 'f', 3, 64)
	}
	if err := p.m.SetPropertyString("start", v); err != nil {
		return fmt.Errorf("mpv start=%s: %w", v, err)
	}
	return p.m.Command([]string{"loadfile", path, "replace"})
}

// Stop unloads the current file.
func (p *Player) Stop() error { return p.m.Command([]string{"stop"}) }

// SetPaused pauses or resumes.
func (p *Player) SetPaused(paused bool) error {
	v := "no"
	if paused {
		v = "yes"
	}
	return p.m.SetPropertyString("pause", v)
}

// TogglePause flips the pause state.
func (p *Player) TogglePause() error { return p.m.Command([]string{"cycle", "pause"}) }

// Seek jumps to an absolute position in seconds.
func (p *Player) Seek(seconds float64) error {
	return p.m.Command([]string{"seek", strconv.FormatFloat(seconds, 'f', 2, 64), "absolute"})
}

// SetVolume sets the volume, 0–100.
func (p *Player) SetVolume(v float64) error {
	v = max(0, min(100, v))
	return p.m.SetPropertyString("volume", strconv.FormatFloat(v, 'f', 1, 64))
}

// SetGain sets an extra volume adjustment in dB for what plays, on top of
// ReplayGain and the volume. It is an audio filter, so the volume slider
// still reads the same; an unchanged value leaves the filter chain alone.
func (p *Player) SetGain(db float64) error {
	db = max(-12, min(12, db))
	p.gainMu.Lock()
	defer p.gainMu.Unlock()
	if db == p.gain {
		return nil
	}
	af := ""
	if db != 0 {
		af = "@kgain:lavfi=[volume=" + strconv.FormatFloat(db, 'f', 1, 64) + "dB]"
	}
	if err := p.m.SetPropertyString("af", af); err != nil {
		return fmt.Errorf("mpv af=%s: %w", af, err)
	}
	p.gain = db
	return nil
}

// SetSpeed sets the playback speed (0.25–4). mpv's default scaletempo2
// filter keeps the pitch natural.
func (p *Player) SetSpeed(v float64) error {
	v = max(0.25, min(4, v))
	return p.m.SetPropertyString("speed", strconv.FormatFloat(v, 'f', 3, 64))
}

// SetMuted mutes or unmutes.
func (p *Player) SetMuted(m bool) error {
	v := "no"
	if m {
		v = "yes"
	}
	return p.m.SetPropertyString("mute", v)
}

// Status returns the latest state.
func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status
}

// Position returns the current position in seconds.
func (p *Player) Position() float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pos
}

func (p *Player) loop() {
	defer close(p.done)
	for {
		e := p.m.WaitEvent(-1)
		switch e.EventID {
		case mpv.EventShutdown:
			return
		case mpv.EventPropertyChange:
			p.onProperty(e.ReplyUserdata, e.Property())
		case mpv.EventEnd:
			ef := e.EndFile()
			switch ef.Reason {
			case mpv.EndFileEOF:
				if p.cb.OnEnded != nil {
					p.cb.OnEnded()
				}
			case mpv.EndFileError:
				if p.cb.OnError != nil {
					p.cb.OnError(p.Status().Path, ef.Error)
				}
			}
		}
	}
}

func (p *Player) onProperty(id uint64, prop mpv.EventProperty) {
	var path string
	if id == obsPath && prop.Data != nil {
		path = p.stringProperty("path")
	}
	p.mu.Lock()
	s := &p.status
	changed := true
	switch id {
	case obsPause:
		s.Paused = flag(prop.Data)
	case obsDuration:
		s.Duration = num(prop.Data)
	case obsVolume:
		s.Volume = num(prop.Data)
	case obsMute:
		s.Muted = flag(prop.Data)
	case obsIdle:
		s.Idle = flag(prop.Data)
		if s.Idle {
			p.pos = 0
		}
	case obsPath:
		s.Path = path
	case obsSpeed:
		if v := num(prop.Data); v > 0 {
			s.Speed = v
		}
	case obsTimePos:
		changed = false
		p.pos = num(prop.Data)
		// throttle position updates to ~4 per second
		now := time.Now()
		if now.Sub(p.lastPos) < 250*time.Millisecond {
			p.mu.Unlock()
			return
		}
		p.lastPos = now
		pos, dur := p.pos, s.Duration
		p.mu.Unlock()
		if p.cb.OnPosition != nil {
			p.cb.OnPosition(pos, dur)
		}
		return
	default:
		changed = false
	}
	st := *s
	p.mu.Unlock()
	if changed && p.cb.OnStatus != nil {
		p.cb.OnStatus(st)
	}
}

// MpvVersion returns libmpv's version, e.g. "mpv 0.37.0".
func (p *Player) MpvVersion() string { return p.stringProperty("mpv-version") }

// stringProperty reads a string property. String values in property-change
// events can't be used: go-mpv's nocgo build decodes them wrongly (it reads
// mpv's char** as a char*), so they're read again with GetProperty, which
// decodes them properly.
func (p *Player) stringProperty(name string) string {
	v, err := p.m.GetProperty(name, mpv.FormatString)
	if err != nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

// flag converts an mpv FormatFlag value (int) to bool; nil (property
// unavailable) is false.
func flag(v any) bool {
	i, ok := v.(int)
	return ok && i != 0
}

// num converts an mpv FormatDouble value; nil (property unavailable) is 0.
func num(v any) float64 {
	f, _ := v.(float64)
	return f
}
