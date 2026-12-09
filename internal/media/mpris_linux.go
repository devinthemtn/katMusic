//go:build linux

package media

import (
	"fmt"
	"hash/fnv"
	"log/slog"
	"net/url"
	"os"
	"sync"

	"github.com/godbus/dbus/v5"
	"github.com/godbus/dbus/v5/introspect"
	"github.com/godbus/dbus/v5/prop"
)

// MPRIS names (https://specifications.freedesktop.org/mpris-spec/latest/).
const (
	busName     = "org.mpris.MediaPlayer2.katmusic"
	objPath     = dbus.ObjectPath("/org/mpris/MediaPlayer2")
	ifaceRoot   = "org.mpris.MediaPlayer2"
	ifacePlayer = "org.mpris.MediaPlayer2.Player"
	noTrack     = dbus.ObjectPath("/org/mpris/MediaPlayer2/TrackList/NoTrack")
)

// Start registers katMusic on the session bus as an MPRIS player.
func Start(h Handler, _ uintptr) (Controls, error) {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, fmt.Errorf("session bus: %w", err)
	}
	m, err := startOn(conn, busName, h)
	if err != nil {
		conn.Close()
		return nil, err
	}
	return m, nil
}

type mpris struct {
	conn  *dbus.Conn
	props *prop.Properties
	h     Handler
	name  string

	mu   sync.Mutex
	last State
	pos  int64 // µs
}

func startOn(conn *dbus.Conn, name string, h Handler) (*mpris, error) {
	m := &mpris{conn: conn, h: h, last: State{Status: Stopped, Volume: 1, Loop: LoopNone}}

	root := &rootObj{m}
	player := &playerObj{m}
	if err := conn.Export(root, objPath, ifaceRoot); err != nil {
		return nil, err
	}
	// MPRIS's "Seek" method is SeekBy in Go (vet reserves Seek for io.Seeker).
	if err := conn.ExportWithMap(player, map[string]string{"SeekBy": "Seek"}, objPath, ifacePlayer); err != nil {
		return nil, err
	}

	props, err := prop.Export(conn, objPath, prop.Map{
		ifaceRoot: {
			"CanQuit":             {Value: h.Quit != nil, Emit: prop.EmitConst},
			"CanRaise":            {Value: h.Raise != nil, Emit: prop.EmitConst},
			"HasTrackList":        {Value: false, Emit: prop.EmitConst},
			"Identity":            {Value: "katMusic", Emit: prop.EmitConst},
			"DesktopEntry":        {Value: "katmusic", Emit: prop.EmitConst},
			"SupportedUriSchemes": {Value: []string{"file"}, Emit: prop.EmitConst},
			"SupportedMimeTypes": {Value: []string{
				"audio/mpeg", "audio/flac", "audio/ogg", "audio/opus", "audio/mp4",
				"audio/aac", "audio/x-wav", "audio/x-ms-wma",
			}, Emit: prop.EmitConst},
		},
		ifacePlayer: {
			"PlaybackStatus": {Value: string(Stopped), Emit: prop.EmitTrue},
			"LoopStatus": {Value: string(LoopNone), Writable: h.SetLoop != nil, Emit: prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					v, ok := c.Value.(string)
					if !ok || (v != string(LoopNone) && v != string(LoopTrack) && v != string(LoopPlaylist)) {
						return prop.ErrInvalidArg
					}
					go h.SetLoop(Loop(v))
					return nil
				}},
			"Rate": {Value: 1.0, Writable: true, Emit: prop.EmitTrue,
				Callback: func(*prop.Change) *dbus.Error { return nil }}, // only 1.0 is supported
			"Shuffle": {Value: false, Writable: h.SetShuffle != nil, Emit: prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					v, ok := c.Value.(bool)
					if !ok {
						return prop.ErrInvalidArg
					}
					go h.SetShuffle(v)
					return nil
				}},
			"Metadata": {Value: metadata(nil), Emit: prop.EmitTrue},
			"Volume": {Value: 1.0, Writable: h.SetVolume != nil, Emit: prop.EmitTrue,
				Callback: func(c *prop.Change) *dbus.Error {
					v, ok := c.Value.(float64)
					if !ok {
						return prop.ErrInvalidArg
					}
					go h.SetVolume(max(0, min(1, v)))
					return nil
				}},
			"Position":      {Value: int64(0), Emit: prop.EmitFalse}, // clients poll it
			"MinimumRate":   {Value: 1.0, Emit: prop.EmitConst},
			"MaximumRate":   {Value: 1.0, Emit: prop.EmitConst},
			"CanGoNext":     {Value: false, Emit: prop.EmitTrue},
			"CanGoPrevious": {Value: false, Emit: prop.EmitTrue},
			"CanPlay":       {Value: h.Play != nil || h.PlayPause != nil, Emit: prop.EmitTrue},
			"CanPause":      {Value: h.Pause != nil || h.PlayPause != nil, Emit: prop.EmitTrue},
			"CanSeek":       {Value: h.SetPosition != nil, Emit: prop.EmitTrue},
			"CanControl":    {Value: true, Emit: prop.EmitConst},
		},
	})
	if err != nil {
		return nil, err
	}
	m.props = props

	playerMethods := introspect.Methods(player)
	for i := range playerMethods {
		if playerMethods[i].Name == "SeekBy" {
			playerMethods[i].Name = "Seek"
		}
	}
	node := &introspect.Node{
		Name: string(objPath),
		Interfaces: []introspect.Interface{
			introspect.IntrospectData,
			prop.IntrospectData,
			{Name: ifaceRoot, Methods: introspect.Methods(root), Properties: props.Introspection(ifaceRoot)},
			{Name: ifacePlayer, Methods: playerMethods, Properties: props.Introspection(ifacePlayer),
				Signals: []introspect.Signal{{Name: "Seeked", Args: []introspect.Arg{{Name: "Position", Type: "x"}}}}},
		},
	}
	if err := conn.Export(introspect.NewIntrospectable(node), objPath, "org.freedesktop.DBus.Introspectable"); err != nil {
		return nil, err
	}

	// Take the well-known name last, once everything answers. A second
	// running instance gets a unique suffix, as the spec suggests.
	reply, err := conn.RequestName(name, dbus.NameFlagDoNotQueue)
	if err != nil {
		return nil, err
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		name = fmt.Sprintf("%s.instance%d", name, os.Getpid())
		if _, err := conn.RequestName(name, dbus.NameFlagDoNotQueue); err != nil {
			return nil, err
		}
	}
	m.name = name
	return m, nil
}

func (m *mpris) Update(s State) {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := m.last
	if s.Status != old.Status {
		m.props.SetMust(ifacePlayer, "PlaybackStatus", string(s.Status))
	}
	if !sameTrack(s.Track, old.Track) {
		m.props.SetMust(ifacePlayer, "Metadata", metadata(s.Track))
	}
	if s.Volume != old.Volume {
		m.props.SetMust(ifacePlayer, "Volume", s.Volume)
	}
	if s.Shuffle != old.Shuffle {
		m.props.SetMust(ifacePlayer, "Shuffle", s.Shuffle)
	}
	if s.Loop != old.Loop {
		m.props.SetMust(ifacePlayer, "LoopStatus", string(s.Loop))
	}
	if s.CanNext != old.CanNext {
		m.props.SetMust(ifacePlayer, "CanGoNext", s.CanNext)
	}
	if s.CanPrev != old.CanPrev {
		m.props.SetMust(ifacePlayer, "CanGoPrevious", s.CanPrev)
	}
	m.last = s
}

func (m *mpris) Position(pos float64, seeked bool) {
	us := int64(pos * 1e6)
	m.mu.Lock()
	m.pos = us
	m.mu.Unlock()
	m.props.SetMust(ifacePlayer, "Position", us)
	if seeked {
		if err := m.conn.Emit(objPath, ifacePlayer+".Seeked", us); err != nil {
			slog.Debug("mpris Seeked", "err", err)
		}
	}
}

func (m *mpris) Close() error {
	m.conn.ReleaseName(m.name)
	return m.conn.Close()
}

func (m *mpris) trackID() dbus.ObjectPath {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.last.Track == nil {
		return noTrack
	}
	return trackID(m.last.Track.Path)
}

// ---- D-Bus objects ----

type rootObj struct{ m *mpris }

func (r *rootObj) Raise() *dbus.Error { return call(r.m.h.Raise) }
func (r *rootObj) Quit() *dbus.Error  { return call(r.m.h.Quit) }

type playerObj struct{ m *mpris }

func (p *playerObj) Next() *dbus.Error     { return call(p.m.h.Next) }
func (p *playerObj) Previous() *dbus.Error { return call(p.m.h.Prev) }
func (p *playerObj) Stop() *dbus.Error     { return call(p.m.h.Stop) }

func (p *playerObj) PlayPause() *dbus.Error {
	if p.m.h.PlayPause != nil {
		return call(p.m.h.PlayPause)
	}
	return nil
}

func (p *playerObj) Play() *dbus.Error {
	if p.m.h.Play != nil {
		return call(p.m.h.Play)
	}
	return nil
}

func (p *playerObj) Pause() *dbus.Error {
	if p.m.h.Pause != nil {
		return call(p.m.h.Pause)
	}
	return nil
}

// SeekBy implements MPRIS Seek: move by offset microseconds.
func (p *playerObj) SeekBy(offset int64) *dbus.Error {
	if f := p.m.h.Seek; f != nil {
		go f(float64(offset) / 1e6)
	}
	return nil
}

// SetPosition jumps to pos microseconds, if trackID is still the current track.
func (p *playerObj) SetPosition(id dbus.ObjectPath, pos int64) *dbus.Error {
	f := p.m.h.SetPosition
	if f == nil || id != p.m.trackID() || pos < 0 {
		return nil // per spec: ignore stale or invalid requests
	}
	go f(float64(pos) / 1e6)
	return nil
}

func (p *playerObj) OpenUri(string) *dbus.Error {
	return dbus.MakeFailedError(fmt.Errorf("OpenUri is not supported"))
}

// call runs f off the D-Bus goroutine so a slow action can't stall the bus.
func call(f func()) *dbus.Error {
	if f != nil {
		go f()
	}
	return nil
}

// ---- helpers ----

func metadata(t *Track) map[string]dbus.Variant {
	if t == nil {
		return map[string]dbus.Variant{"mpris:trackid": dbus.MakeVariant(noTrack)}
	}
	md := map[string]dbus.Variant{
		"mpris:trackid": dbus.MakeVariant(trackID(t.Path)),
		"xesam:title":   dbus.MakeVariant(t.Title),
		"xesam:url":     dbus.MakeVariant(fileURL(t.Path)),
	}
	if t.Artist != "" {
		md["xesam:artist"] = dbus.MakeVariant([]string{t.Artist})
	}
	if t.Album != "" {
		md["xesam:album"] = dbus.MakeVariant(t.Album)
	}
	if t.Duration > 0 {
		md["mpris:length"] = dbus.MakeVariant(int64(t.Duration * 1e6))
	}
	if t.ArtPath != "" {
		md["mpris:artUrl"] = dbus.MakeVariant(fileURL(t.ArtPath))
	}
	return md
}

func trackID(path string) dbus.ObjectPath {
	h := fnv.New64a()
	h.Write([]byte(path))
	return dbus.ObjectPath(fmt.Sprintf("/org/katmusic/track/t%x", h.Sum64()))
}

func fileURL(path string) string {
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func sameTrack(a, b *Track) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
