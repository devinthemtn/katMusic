package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/config"
	"katmusic/internal/meta"
	"katmusic/internal/player"
	"katmusic/internal/queue"
)

// Event names sent to the frontend.
const (
	EventStatus   = "player:status"
	EventPosition = "player:position"
	EventQueue    = "queue:changed"
	EventError    = "player:error"
)

// NowPlaying is the player status plus the current track.
type NowPlaying struct {
	player.Status
	Track *queue.Track `json:"track"`
}

// Position is sent about four times a second while playing.
type Position struct {
	Pos      float64 `json:"pos"`
	Duration float64 `json:"duration"`
}

// PlayerService is the playback API used by both windows.
type PlayerService struct {
	cfg *config.Store
	q   *queue.Queue
	p   *player.Player

	// OnDuration, if set, is told each track's length once mpv knows it.
	OnDuration func(path string, d float64)
	observers  []PlayerObserver
	lastDur    string // path whose duration was last reported
}

// NewPlayerService creates the service. mpv starts in ServiceStartup.
func NewPlayerService(cfg *config.Store) *PlayerService {
	return &PlayerService{cfg: cfg, q: queue.New()}
}

// ServiceStartup starts mpv and restores the last session (paused).
func (s *PlayerService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	p, err := player.New(player.Callbacks{
		OnStatus: func(st player.Status) {
			if !st.Idle && st.Path != "" && st.Duration > 0 {
				s.q.UpdateDuration(st.Path, st.Duration)
				if s.OnDuration != nil && s.lastDur != st.Path {
					s.lastDur = st.Path
					s.OnDuration(st.Path, st.Duration)
				}
			}
			np := s.nowPlaying(st)
			emit(EventStatus, np)
			for _, o := range s.observers {
				o.PlayerStatus(np)
			}
		},
		OnPosition: func(pos, dur float64) {
			emit(EventPosition, Position{pos, dur})
			for _, o := range s.observers {
				o.PlayerPosition(Position{pos, dur})
			}
		},
		OnEnded: func() { go s.advance(true) },
		OnError: func(path string, err error) {
			slog.Warn("playback error", "path", path, "err", err)
			emit(EventError, fmt.Sprintf("Cannot play %s: %v", path, err))
			go s.advance(true)
		},
	})
	if err != nil {
		return err
	}
	s.p = p

	c := s.cfg.Get()
	p.SetVolume(c.Volume)
	sess := c.Session
	if len(sess.Queue) > 0 {
		s.q.Set(sess.Queue, sess.Current)
		s.q.SetShuffle(sess.Shuffle)
		s.q.SetRepeat(sess.Repeat)
		if t, ok := s.q.Current(); ok {
			p.SetPaused(true)
			p.Load(t.Path, sess.Position)
		}
	} else {
		s.q.SetRepeat(sess.Repeat)
	}
	return nil
}

// ServiceShutdown saves the session and stops mpv.
func (s *PlayerService) ServiceShutdown() error {
	if s.p == nil {
		return nil
	}
	snap := s.q.Snapshot()
	st := s.p.Status()
	pos := s.p.Position()
	s.cfg.Update(func(c *config.Config) {
		c.Volume = st.Volume
		c.Session = config.Session{
			Queue:    snap.Tracks,
			Current:  snap.Current,
			Position: pos,
			Shuffle:  snap.Shuffle,
			Repeat:   snap.Repeat,
		}
	})
	s.p.Close()
	return nil
}

// ---- methods exposed to the frontend ----

// GetNowPlaying returns the current status and track.
func (s *PlayerService) GetNowPlaying() NowPlaying { return s.nowPlaying(s.p.Status()) }

// GetQueue returns the queue.
func (s *PlayerService) GetQueue() queue.Snapshot { return s.q.Snapshot() }

// GetPosition returns the playback position.
func (s *PlayerService) GetPosition() Position {
	return Position{s.p.Position(), s.p.Status().Duration}
}

// PlayPaths replaces the queue with paths (files or folders) and plays from
// the start-th audio file.
func (s *PlayerService) PlayPaths(paths []string, start int) error {
	files := meta.Expand(paths)
	if len(files) == 0 {
		return fmt.Errorf("no playable audio files")
	}
	tracks := make([]queue.Track, len(files))
	for i, f := range files {
		tracks[i] = meta.Track(f)
	}
	s.q.Set(tracks, max(0, min(start, len(tracks)-1)))
	s.queueChanged()
	return s.playCurrent()
}

// Enqueue appends paths (files or folders) to the queue. If nothing was
// queued, playback starts.
func (s *PlayerService) Enqueue(paths []string) error {
	files := meta.Expand(paths)
	if len(files) == 0 {
		return fmt.Errorf("no playable audio files")
	}
	tracks := make([]queue.Track, len(files))
	for i, f := range files {
		tracks[i] = meta.Track(f)
	}
	wasEmpty := s.q.Append(tracks...)
	s.queueChanged()
	if wasEmpty {
		return s.playCurrent()
	}
	return nil
}

// PlayTracks replaces the queue with already-known tracks (e.g. from the
// library) and plays tracks[start].
func (s *PlayerService) PlayTracks(tracks []queue.Track, start int) error {
	if len(tracks) == 0 {
		return nil
	}
	s.q.Set(tracks, max(0, min(start, len(tracks)-1)))
	s.queueChanged()
	return s.playCurrent()
}

// EnqueueTracks appends already-known tracks to the queue.
func (s *PlayerService) EnqueueTracks(tracks []queue.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	wasEmpty := s.q.Append(tracks...)
	s.queueChanged()
	if wasEmpty {
		return s.playCurrent()
	}
	return nil
}

// PlayNext puts tracks right after the current one, in order.
func (s *PlayerService) PlayNext(tracks []queue.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	wasEmpty := s.q.InsertNext(tracks...)
	s.queueChanged()
	if wasEmpty {
		return s.playCurrent()
	}
	return nil
}

// ChooseAndPlay opens a file dialog and plays the selection.
func (s *PlayerService) ChooseAndPlay(enqueue bool) error {
	files, err := application.Get().Dialog.OpenFile().
		SetTitle("Open music").
		CanChooseFiles(true).
		AddFilter("Audio files", meta.DialogPattern()).
		AddFilter("All files", "*").
		PromptForMultipleSelection()
	if err != nil || len(files) == 0 {
		return err
	}
	if enqueue {
		return s.Enqueue(files)
	}
	return s.PlayPaths(files, 0)
}

// ChooseFolderAndPlay opens a folder dialog and plays everything in it.
func (s *PlayerService) ChooseFolderAndPlay(enqueue bool) error {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Open folder").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return err
	}
	if enqueue {
		return s.Enqueue([]string{dir})
	}
	return s.PlayPaths([]string{dir}, 0)
}

// TogglePause plays or pauses. When stopped it restarts the current track.
func (s *PlayerService) TogglePause() error {
	st := s.p.Status()
	if st.Idle {
		if _, ok := s.q.Current(); !ok {
			if _, ok := s.q.Jump(0); !ok {
				return nil
			}
		}
		return s.playCurrent()
	}
	return s.p.TogglePause()
}

// Next skips to the next track.
func (s *PlayerService) Next() error { return s.advance(false) }

// Prev restarts the track if more than 3 s in, otherwise goes back one.
func (s *PlayerService) Prev() error {
	if s.p.Position() > 3 {
		return s.p.Seek(0)
	}
	if _, ok := s.q.Prev(); !ok {
		return nil
	}
	s.queueChanged()
	return s.playCurrent()
}

// JumpTo plays the i-th queue entry.
func (s *PlayerService) JumpTo(i int) error {
	if _, ok := s.q.Jump(i); !ok {
		return nil
	}
	s.queueChanged()
	return s.playCurrent()
}

// RemoveAt removes the i-th queue entry.
func (s *PlayerService) RemoveAt(i int) error { return s.RemoveMany([]int{i}) }

// RemoveMany removes several queue entries by index.
func (s *PlayerService) RemoveMany(indices []int) error {
	sorted := slices.Clone(indices)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	wasCurrent := false
	// highest first, so earlier indices stay valid
	for k := len(sorted) - 1; k >= 0; k-- {
		if s.q.Remove(sorted[k]) {
			wasCurrent = true
		}
	}
	s.queueChanged()
	if wasCurrent {
		if _, ok := s.q.Current(); ok {
			return s.playCurrent()
		}
		return s.p.Stop()
	}
	return nil
}

// ClearQueue stops playback and empties the queue.
func (s *PlayerService) ClearQueue() error {
	s.q.Clear()
	s.queueChanged()
	return s.p.Stop()
}

// Play resumes, or starts the current track if stopped.
func (s *PlayerService) Play() error {
	if s.p.Status().Idle {
		return s.TogglePause()
	}
	return s.p.SetPaused(false)
}

// Pause pauses playback.
func (s *PlayerService) Pause() error { return s.p.SetPaused(true) }

// Stop unloads the track but keeps the queue; Play starts it again.
func (s *PlayerService) Stop() error { return s.p.Stop() }

// SeekBy moves by offset seconds. Seeking past the end skips to the next track.
func (s *PlayerService) SeekBy(offset float64) error {
	st := s.p.Status()
	if st.Idle {
		return nil
	}
	pos := s.p.Position() + offset
	if st.Duration > 0 && pos >= st.Duration {
		return s.Next()
	}
	return s.p.Seek(max(0, pos))
}

// Seek jumps to seconds.
func (s *PlayerService) Seek(seconds float64) error { return s.p.Seek(seconds) }

// SetVolume sets the volume, 0–100.
func (s *PlayerService) SetVolume(v float64) error { return s.p.SetVolume(v) }

// SetMuted mutes or unmutes.
func (s *PlayerService) SetMuted(m bool) error { return s.p.SetMuted(m) }

// SetShuffle turns shuffle on or off.
func (s *PlayerService) SetShuffle(on bool) {
	s.q.SetShuffle(on)
	s.queueChanged()
}

// SetRepeat sets the repeat mode: "off", "all" or "one".
func (s *PlayerService) SetRepeat(mode string) {
	s.q.SetRepeat(queue.Repeat(mode))
	s.queueChanged()
}

// ---- internals ----

// advance moves to the next track; auto means the previous one finished.
func (s *PlayerService) advance(auto bool) error {
	if _, ok := s.q.Next(auto); !ok {
		if auto {
			s.queueChanged()
			return s.p.Stop()
		}
		return nil
	}
	s.queueChanged()
	return s.playCurrent()
}

func (s *PlayerService) playCurrent() error {
	t, ok := s.q.Current()
	if !ok {
		return nil
	}
	if err := s.p.Load(t.Path, 0); err != nil {
		return err
	}
	return s.p.SetPaused(false)
}

func (s *PlayerService) nowPlaying(st player.Status) NowPlaying {
	np := NowPlaying{Status: st}
	if t, ok := s.q.Current(); ok && !st.Idle {
		np.Track = &t
	}
	return np
}

func (s *PlayerService) queueChanged() {
	snap := s.q.Snapshot()
	emit(EventQueue, snap)
	for _, o := range s.observers {
		o.QueueChanged(snap)
	}
}

// PlayerObserver receives player updates in Go (e.g. the OS media controls).
// Calls come from the player's event goroutine and must not block.
type PlayerObserver interface {
	PlayerStatus(NowPlaying)
	PlayerPosition(Position)
	QueueChanged(queue.Snapshot)
}

// ObservePlayer registers o. Call before the app starts (not concurrency-safe).
// A function rather than a method so it isn't bound to the frontend.
func ObservePlayer(s *PlayerService, o PlayerObserver) { s.observers = append(s.observers, o) }

func emit(name string, data any) {
	if app := application.Get(); app != nil {
		app.Event.Emit(name, data)
	}
}

func init() {
	application.RegisterEvent[NowPlaying](EventStatus)
	application.RegisterEvent[Position](EventPosition)
	application.RegisterEvent[queue.Snapshot](EventQueue)
	application.RegisterEvent[string](EventError)
	application.RegisterEvent[string](EventMode)
}
