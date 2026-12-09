// Package media connects katMusic to the operating system's media controls:
// MPRIS on Linux (media keys, desktop widgets, playerctl) and
// SystemMediaTransportControls on Windows (the media overlay, Quick Settings,
// media keys).
package media

// Status is the playback state.
type Status string

const (
	Playing Status = "Playing"
	Paused  Status = "Paused"
	Stopped Status = "Stopped"
)

// Loop is the repeat mode, named as MPRIS names them.
type Loop string

const (
	LoopNone     Loop = "None"
	LoopTrack    Loop = "Track"
	LoopPlaylist Loop = "Playlist"
)

// Track describes what's playing.
type Track struct {
	Path     string
	Title    string
	Artist   string
	Album    string
	Duration float64 // seconds
	ArtPath  string  // a local image file, or ""
}

// State is everything the OS controls display.
type State struct {
	Status  Status
	Track   *Track  // nil when nothing is loaded
	Volume  float64 // 0–1
	Shuffle bool
	Loop    Loop
	CanNext bool
	CanPrev bool
}

// Handler is what the OS controls can ask the player to do. Any field may be
// nil; the matching capability is then reported as unsupported.
type Handler struct {
	PlayPause   func()
	Play        func()
	Pause       func()
	Stop        func()
	Next        func()
	Prev        func()
	Seek        func(offset float64) // relative, seconds
	SetPosition func(pos float64)    // absolute, seconds
	SetVolume   func(v float64)      // 0–1
	SetShuffle  func(on bool)
	SetLoop     func(l Loop)
	Raise       func() // show the main window
	Quit        func()
}

// Controls is a running OS integration.
type Controls interface {
	// Update publishes new state. Cheap to call often; unchanged fields are not re-sent.
	Update(State)
	// Position publishes the playback position in seconds. seeked marks a jump
	// (user seek) rather than normal progress.
	Position(pos float64, seeked bool)
	Close() error
}

// nop is used where there is no OS integration.
type nop struct{}

func (nop) Update(State)           {}
func (nop) Position(float64, bool) {}
func (nop) Close() error           { return nil }
