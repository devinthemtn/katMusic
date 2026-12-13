package player

// Engine is what plays the queue: the local mpv player, or a cast device.
// Both report through Callbacks.
type Engine interface {
	Load(path string, start float64) error
	Stop() error
	SetPaused(paused bool) error
	TogglePause() error
	Seek(seconds float64) error
	SetVolume(v float64) error
	SetSpeed(v float64) error
	SetMuted(m bool) error
	Status() Status
	Position() float64
	Close()
}

var _ Engine = (*Player)(nil)
