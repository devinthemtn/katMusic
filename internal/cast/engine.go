package cast

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"sync"
	"time"

	"katmusic/internal/player"
)

// defaultMediaReceiver is Google's stock receiver app, which plays a URL.
const defaultMediaReceiver = "CC1AD845"

// Media is what the device is told about a file: where to fetch it, and what
// to show while it plays (speakers with a screen display it).
type Media struct {
	URL         string
	ContentType string
	Title       string
	Artist      string
	Album       string
	ArtURL      string
	Duration    float64 // used until the device reports its own
}

// Config sets up an Engine.
type Config struct {
	Device Device
	// Resolve turns a local path into Media. An error means the file can't be
	// cast (an unsupported format, say); it's reported through OnError.
	Resolve   func(path string) (Media, error)
	Callbacks player.Callbacks
	// OnLost is called, once, when the device goes away or another app takes
	// it over. It isn't called after Close.
	OnLost func(error)
}

// Engine plays on a Cast device. It implements player.Engine, so the queue
// drives it the same way as the local player.
type Engine struct {
	cfg Config
	c   *conn

	mu           sync.Mutex
	sessionID    string // the receiver app's session
	transportID  string // where media commands go
	mediaSession int    // 0 when nothing is loaded
	loadReq      int    // requestId of the latest LOAD
	status       player.Status
	pos          float64   // position at posAt
	posAt        time.Time //
	playing      bool      // advancing (not paused, buffering or idle)
	wantPaused   bool      // pause state for the next LOAD
	closed       bool
	lostOnce     sync.Once
	stop         chan struct{}
}

var _ player.Engine = (*Engine)(nil)

// Connect opens the device and starts the Default Media Receiver on it.
func Connect(ctx context.Context, cfg Config) (*Engine, error) {
	e := &Engine{
		cfg:    cfg,
		status: player.Status{Idle: true, Volume: 100, Speed: 1},
		stop:   make(chan struct{}),
	}
	addr := net.JoinHostPort(cfg.Device.Host, strconv.Itoa(cfg.Device.Port))
	c, err := dial(ctx, addr, e.handle, func(err error) { e.lost(err) })
	if err != nil {
		return nil, fmt.Errorf("connecting to %s: %w", cfg.Device.Name, err)
	}
	e.c = c
	if err := e.launch(ctx); err != nil {
		c.close()
		return nil, fmt.Errorf("starting playback on %s: %w", cfg.Device.Name, err)
	}
	go e.ticker()
	return e, nil
}

// launch starts the receiver app (or joins it, if it's already running) and
// connects to its transport.
func (e *Engine) launch(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	m, err := e.c.request(ctx, e.c.newRequestID(), receiverID, nsReceiver,
		map[string]any{"type": "LAUNCH", "appId": defaultMediaReceiver})
	for {
		if err != nil {
			return err
		}
		var h header
		json.Unmarshal([]byte(m.Payload), &h)
		if h.Type == "LAUNCH_ERROR" {
			return errors.New("the device refused to start the media receiver")
		}
		if app, ok := findApp(m.Payload); ok && app.TransportID != "" {
			e.mu.Lock()
			e.sessionID, e.transportID = app.SessionID, app.TransportID
			e.mu.Unlock()
			return e.c.connect(app.TransportID)
		}
		// still starting: ask again shortly
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		m, err = e.c.request(ctx, e.c.newRequestID(), receiverID, nsReceiver, map[string]any{"type": "GET_STATUS"})
	}
}

// ---- incoming messages ----

type receiverStatus struct {
	Status struct {
		Applications []application `json:"applications"`
		Volume       *struct {
			Level *float64 `json:"level"`
			Muted *bool    `json:"muted"`
		} `json:"volume"`
	} `json:"status"`
}

type application struct {
	AppID       string `json:"appId"`
	SessionID   string `json:"sessionId"`
	TransportID string `json:"transportId"`
}

func findApp(payload string) (application, bool) {
	var rs receiverStatus
	if json.Unmarshal([]byte(payload), &rs) != nil {
		return application{}, false
	}
	for _, a := range rs.Status.Applications {
		if a.AppID == defaultMediaReceiver {
			return a, true
		}
	}
	return application{}, false
}

type mediaStatus struct {
	MediaSessionID int     `json:"mediaSessionId"`
	PlayerState    string  `json:"playerState"` // IDLE, PLAYING, PAUSED, BUFFERING
	IdleReason     string  `json:"idleReason"`  // FINISHED, CANCELLED, INTERRUPTED, ERROR
	CurrentTime    float64 `json:"currentTime"`
	PlaybackRate   float64 `json:"playbackRate"`
	Media          *struct {
		Duration float64 `json:"duration"`
	} `json:"media"`
}

// handle runs on the read goroutine for every message.
func (e *Engine) handle(m message, h header) {
	switch m.Namespace {
	case nsReceiver:
		if h.Type == "RECEIVER_STATUS" {
			e.onReceiverStatus(m.Payload)
		}
	case nsMedia:
		switch h.Type {
		case "MEDIA_STATUS":
			var ms struct {
				Status []mediaStatus `json:"status"`
			}
			if json.Unmarshal([]byte(m.Payload), &ms) == nil {
				e.onMediaStatus(h.RequestID, ms.Status)
			}
		case "LOAD_FAILED", "INVALID_REQUEST":
			e.mu.Lock()
			mine := h.RequestID != 0 && h.RequestID == e.loadReq
			path := e.status.Path
			e.mu.Unlock()
			if mine && e.cfg.Callbacks.OnError != nil {
				e.cfg.Callbacks.OnError(path, errors.New("the speaker couldn't play the file"))
			}
		}
	case nsConnection:
		e.mu.Lock()
		fromApp := m.Source == e.transportID
		e.mu.Unlock()
		if h.Type == "CLOSE" && fromApp {
			go e.lost(errors.New("the speaker closed the session"))
		}
	}
}

func (e *Engine) onReceiverStatus(payload string) {
	var rs receiverStatus
	if json.Unmarshal([]byte(payload), &rs) != nil {
		return
	}
	e.mu.Lock()
	if e.sessionID != "" {
		running := false
		for _, a := range rs.Status.Applications {
			if a.SessionID == e.sessionID {
				running = true
			}
		}
		if !running {
			e.mu.Unlock()
			go e.lost(errors.New("another app took over the speaker"))
			return
		}
	}
	changed := false
	if v := rs.Status.Volume; v != nil {
		if v.Level != nil {
			if vol := math.Round(*v.Level*1000) / 10; vol != e.status.Volume {
				e.status.Volume, changed = vol, true
			}
		}
		if v.Muted != nil && *v.Muted != e.status.Muted {
			e.status.Muted, changed = *v.Muted, true
		}
	}
	st := e.status
	e.mu.Unlock()
	if changed {
		e.notify(st)
	}
}

func (e *Engine) onMediaStatus(reqID int, list []mediaStatus) {
	e.mu.Lock()
	if reqID != 0 && reqID == e.loadReq && len(list) > 0 {
		e.mediaSession = list[0].MediaSessionID // the reply to our LOAD
	}
	var ms *mediaStatus
	for i := range list {
		if list[i].MediaSessionID == e.mediaSession && e.mediaSession != 0 {
			ms = &list[i]
		}
	}
	if ms == nil {
		e.mu.Unlock()
		return // about an older item, or nothing loaded
	}
	var ended bool
	var failed error
	s := &e.status
	now := time.Now()
	switch ms.PlayerState {
	case "IDLE":
		e.playing = false
		switch ms.IdleReason {
		case "INTERRUPTED": // replaced by a newer LOAD; its status follows
			e.mu.Unlock()
			return
		case "FINISHED":
			ended = true
		case "ERROR":
			failed = errors.New("the speaker stopped with an error")
		}
		e.mediaSession = 0
		s.Idle, s.Paused = true, false
		e.pos, e.posAt = 0, now
	case "PLAYING", "BUFFERING", "PAUSED":
		s.Idle = false
		s.Paused = ms.PlayerState == "PAUSED"
		e.playing = ms.PlayerState == "PLAYING"
		e.pos, e.posAt = ms.CurrentTime, now
		if ms.PlaybackRate > 0 {
			s.Speed = ms.PlaybackRate
		}
		if ms.Media != nil && ms.Media.Duration > 0 {
			s.Duration = ms.Media.Duration
		}
	default:
		e.mu.Unlock()
		return
	}
	st := *s
	path := s.Path
	pos := e.pos
	e.mu.Unlock()

	e.notify(st)
	if e.cfg.Callbacks.OnPosition != nil {
		e.cfg.Callbacks.OnPosition(pos, st.Duration)
	}
	switch {
	case ended && e.cfg.Callbacks.OnEnded != nil:
		e.cfg.Callbacks.OnEnded()
	case failed != nil && e.cfg.Callbacks.OnError != nil:
		e.cfg.Callbacks.OnError(path, failed)
	}
}

// ticker reports the position four times a second while playing, and asks
// the device for its status every few seconds to correct drift.
func (e *Engine) ticker() {
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	n := 0
	for {
		select {
		case <-e.stop:
			return
		case <-e.c.done:
			return
		case <-t.C:
		}
		n++
		e.mu.Lock()
		playing, session, transport := e.playing, e.mediaSession, e.transportID
		dur := e.status.Duration
		e.mu.Unlock()
		if playing && e.cfg.Callbacks.OnPosition != nil {
			e.cfg.Callbacks.OnPosition(e.Position(), dur)
		}
		if session != 0 && n%20 == 0 {
			e.c.send(transport, nsMedia, map[string]any{
				"type": "GET_STATUS", "mediaSessionId": session, "requestId": e.c.newRequestID(),
			})
		}
	}
}

func (e *Engine) notify(st player.Status) {
	if e.cfg.Callbacks.OnStatus != nil {
		e.cfg.Callbacks.OnStatus(st)
	}
}

func (e *Engine) lost(err error) {
	e.mu.Lock()
	closed := e.closed
	e.mu.Unlock()
	if closed {
		return
	}
	e.lostOnce.Do(func() {
		if e.cfg.OnLost != nil {
			e.cfg.OnLost(err)
		}
	})
}

// ---- player.Engine ----

// Load tells the device to fetch and play path from start seconds. It waits
// for the device to accept the request; a file the device can't play is
// reported through OnError, like the local player does.
func (e *Engine) Load(path string, start float64) error {
	m, err := e.cfg.Resolve(path)
	if err != nil {
		if e.cfg.Callbacks.OnError != nil {
			go e.cfg.Callbacks.OnError(path, err)
		}
		return nil
	}
	id := e.c.newRequestID()
	e.mu.Lock()
	e.loadReq = id
	e.mediaSession = 0
	s := &e.status
	s.Path, s.Idle, s.Paused, s.Duration = path, false, e.wantPaused, m.Duration
	e.pos, e.posAt, e.playing = start, time.Now(), false
	autoplay, rate, transport := !e.wantPaused, s.Speed, e.transportID
	st := *s
	e.mu.Unlock()
	e.notify(st)

	meta := map[string]any{"metadataType": 3} // MusicTrackMediaMetadata
	if m.Title != "" {
		meta["title"] = m.Title
	}
	if m.Artist != "" {
		meta["artist"] = m.Artist
	}
	if m.Album != "" {
		meta["albumName"] = m.Album
	}
	if m.ArtURL != "" {
		meta["images"] = []map[string]any{{"url": m.ArtURL}}
	}
	media := map[string]any{
		"contentId":   m.URL,
		"contentType": m.ContentType,
		"streamType":  "BUFFERED",
		"metadata":    meta,
	}
	if m.Duration > 0 {
		media["duration"] = m.Duration
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	_, err = e.c.request(ctx, id, transport, nsMedia, map[string]any{
		"type":         "LOAD",
		"media":        media,
		"autoplay":     autoplay,
		"currentTime":  start,
		"playbackRate": rate,
	})
	return err
}

// mediaCmd sends a command for the loaded item; without one it does nothing.
func (e *Engine) mediaCmd(typ string, extra map[string]any) error {
	e.mu.Lock()
	session, transport := e.mediaSession, e.transportID
	e.mu.Unlock()
	if session == 0 {
		return nil
	}
	p := map[string]any{"type": typ, "mediaSessionId": session, "requestId": e.c.newRequestID()}
	for k, v := range extra {
		p[k] = v
	}
	return e.c.send(transport, nsMedia, p)
}

// Stop unloads the item.
func (e *Engine) Stop() error {
	err := e.mediaCmd("STOP", nil)
	e.mu.Lock()
	e.mediaSession, e.loadReq = 0, 0
	s := &e.status
	s.Idle, s.Paused, s.Path, s.Duration = true, false, "", 0
	e.pos, e.playing = 0, false
	st := *s
	e.mu.Unlock()
	e.notify(st)
	return err
}

// SetPaused pauses or resumes. Before anything is loaded it sets whether the
// next Load starts paused.
func (e *Engine) SetPaused(paused bool) error {
	e.mu.Lock()
	e.wantPaused = paused
	loaded := !e.status.Idle
	if loaded && e.status.Paused != paused {
		e.pos, e.posAt = e.positionLocked(), time.Now()
		e.status.Paused = paused
		e.playing = false // until the device confirms it's playing
	}
	st := e.status
	e.mu.Unlock()
	if !loaded {
		return nil
	}
	e.notify(st)
	if paused {
		return e.mediaCmd("PAUSE", nil)
	}
	return e.mediaCmd("PLAY", nil)
}

// TogglePause flips the pause state.
func (e *Engine) TogglePause() error { return e.SetPaused(!e.Status().Paused) }

// Seek jumps to an absolute position.
func (e *Engine) Seek(seconds float64) error {
	e.mu.Lock()
	e.pos, e.posAt = max(0, seconds), time.Now()
	e.mu.Unlock()
	return e.mediaCmd("SEEK", map[string]any{"currentTime": max(0, seconds)})
}

// SetVolume sets the device's volume, 0–100.
func (e *Engine) SetVolume(v float64) error {
	v = max(0, min(100, v))
	e.mu.Lock()
	e.status.Volume = v
	st := e.status
	e.mu.Unlock()
	e.notify(st)
	return e.c.send(receiverID, nsReceiver, map[string]any{
		"type": "SET_VOLUME", "volume": map[string]any{"level": v / 100}, "requestId": e.c.newRequestID(),
	})
}

// SetMuted mutes or unmutes the device.
func (e *Engine) SetMuted(m bool) error {
	e.mu.Lock()
	e.status.Muted = m
	st := e.status
	e.mu.Unlock()
	e.notify(st)
	return e.c.send(receiverID, nsReceiver, map[string]any{
		"type": "SET_VOLUME", "volume": map[string]any{"muted": m}, "requestId": e.c.newRequestID(),
	})
}

// SetSpeed sets the playback rate. The Default Media Receiver allows 0.5–2.
func (e *Engine) SetSpeed(v float64) error {
	v = max(0.5, min(2, v))
	e.mu.Lock()
	e.pos, e.posAt = e.positionLocked(), time.Now()
	e.status.Speed = v
	st := e.status
	e.mu.Unlock()
	e.notify(st)
	return e.mediaCmd("SET_PLAYBACK_RATE", map[string]any{"playbackRate": v})
}

// Status returns the latest state.
func (e *Engine) Status() player.Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.status
}

// Position estimates the position from the device's last report.
func (e *Engine) Position() float64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.positionLocked()
}

func (e *Engine) positionLocked() float64 {
	p := e.pos
	if e.playing {
		p += time.Since(e.posAt).Seconds() * e.status.Speed
	}
	if d := e.status.Duration; d > 0 && p > d {
		p = d
	}
	return p
}

// Close stops the receiver app on the device and disconnects. OnLost isn't
// called.
func (e *Engine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	session := e.sessionID
	e.mu.Unlock()
	close(e.stop)
	if session != "" {
		e.c.send(receiverID, nsReceiver, map[string]any{
			"type": "STOP", "sessionId": session, "requestId": e.c.newRequestID(),
		})
	}
	e.c.close()
}

// Device returns the device this engine plays on.
func (e *Engine) Device() Device { return e.cfg.Device }
