package services

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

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
	EventSleep    = "player:sleep"
)

// NowPlaying is the player status plus the current track.
type NowPlaying struct {
	player.Status
	Track *queue.Track `json:"track"`
	// Context is "" for music, or "book:<id>" while an audiobook plays.
	Context string `json:"context"`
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
	p   player.Engine // out, except in tests
	out *output       // the local player, or a cast device

	// OnDuration, if set, is told each track's length once mpv knows it.
	OnDuration func(path string, d float64)
	gainFor    func(path string) float64 // see SetGainSource
	observers  []PlayerObserver
	lastDur    string // path whose duration was last reported
	books      BookController
	errRun     atomic.Int32 // files that failed to play in a row

	mu           sync.Mutex
	ctx          string       // see NowPlaying.Context
	musicShuffle bool         // music's shuffle/repeat, kept while a book plays
	musicRepeat  queue.Repeat //
	sleep        sleepState

	cast castState
}

// BookController drives playback while an audiobook is the context: next,
// previous and skipping move by chapter and across the book's files.
type BookController interface {
	NextChapter() error
	PrevChapter() error
	SkipBy(offset float64) error
	// ChapterRemaining is the media time left in the current chapter, and
	// whether the chapter ends where its file ends.
	ChapterRemaining() (left float64, fileEnd, ok bool)
	Ended() // the book's last file played to the end
	Save()  // record where the book is now
	Leave() // Save, then forget the book: music takes over
}

// MpvVersion returns libmpv's version, "" before the player has started.
// (A function, so it isn't bound to the frontend.)
func MpvVersion(s *PlayerService) string {
	if s.out == nil {
		return ""
	}
	return s.out.local.MpvVersion()
}

// AttachBooks hands chapter navigation to b while a book plays, and lets b
// follow playback to save each book's position. Call before the app runs.
// (A function, so it isn't bound to the frontend.)
func AttachBooks(s *PlayerService, b *BookService) {
	h := bookHooks{b}
	s.books = h
	s.observers = append(s.observers, h)
}

// SetGainSource tells the player where each file's volume adjustment (dB)
// comes from. Call before the app runs. (A function, so it isn't bound to
// the frontend.)
func SetGainSource(s *PlayerService, f func(path string) float64) { s.gainFor = f }

// GainChanged re-applies the volume adjustment if the file playing locally
// is one of paths, or whatever plays when paths is nil (the adjustments
// became readable). (A function, so it isn't bound to the frontend.)
func GainChanged(s *PlayerService, paths []string) {
	if s.out == nil {
		return
	}
	cur := s.out.local.Status().Path
	if cur == "" {
		return
	}
	if paths == nil || slices.Contains(paths, cur) {
		s.out.applyGain(cur)
	}
}

// RetagQueue refreshes the queue entries for path from its tags, after they
// were edited, and tells both windows. A book's entries are left alone: their
// titles are chapter titles. (A function, so it isn't bound to the frontend.)
//
// If path is playing here, it is reloaded where it was: the tag write may
// have moved the audio inside the file under mpv. The reload also makes mpv
// report a fresh status, from its own event goroutine, with the new tags.
func RetagQueue(s *PlayerService, path string) {
	if s.context() != "" {
		return
	}
	if s.q.Retag(meta.Track(path)) {
		s.queueChanged()
	}
	if s.out == nil || s.out.casting() != nil {
		return
	}
	local := s.out.local
	if st := local.Status(); st.Idle || st.Path != path {
		return
	}
	if err := s.out.localLoad(path, local.Position()); err != nil {
		slog.Warn("reloading after a tag edit", "path", path, "err", err)
	}
}

// NewPlayerService creates the service. mpv starts in ServiceStartup.
func NewPlayerService(cfg *config.Store) *PlayerService {
	return &PlayerService{cfg: cfg, q: queue.New()}
}

// ServiceStartup starts mpv and restores the last session (paused).
func (s *PlayerService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	cb := player.Callbacks{
		OnStatus: func(st player.Status) {
			if !st.Idle && st.Path != "" && st.Duration > 0 {
				s.errRun.Store(0) // a file opened fine
				s.q.UpdateDuration(st.Path, st.Duration)
				if s.OnDuration != nil && s.lastDur != st.Path {
					s.lastDur = st.Path
					go s.OnDuration(st.Path, st.Duration) // a DB write: not on mpv's event loop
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
			go s.skipBroken()
		},
	}
	s.out = &output{gainFor: s.gainFor}
	local, err := player.New(s.out.gate(cb))
	if err != nil {
		return err
	}
	s.out.local = local
	s.cast.cb = cb
	s.p = s.out
	p := s.p

	c := s.cfg.Get()
	p.SetVolume(c.Volume)
	sess := c.Session
	s.ctx = sess.Context
	s.musicShuffle, s.musicRepeat = sess.MusicShuffle, sess.MusicRepeat
	if s.musicRepeat == "" {
		s.musicRepeat = queue.RepeatOff
	}
	if sess.Context != "" && sess.Speed > 0 {
		p.SetSpeed(sess.Speed)
	}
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
	ctx := s.context()
	if ctx != "" && s.books != nil {
		s.books.Save()
	}
	snap := s.q.Snapshot()
	st := s.p.Status()
	pos := s.p.Position()
	casting := s.out != nil && s.out.casting() != nil
	s.mu.Lock()
	vol := st.Volume
	if s.sleep.fadeFrom > 0 { // quitting mid-fade: keep the real volume
		vol = s.sleep.fadeFrom
	}
	if casting { // that's the speaker's volume: keep this computer's
		vol = s.out.local.Status().Volume
	}
	s.endSleepLocked(false) // before mpv closes
	musicShuffle, musicRepeat := s.musicShuffle, s.musicRepeat
	s.mu.Unlock()
	s.cfg.Update(func(c *config.Config) {
		c.Volume = vol
		c.Session = config.Session{
			Queue:        snap.Tracks,
			Current:      snap.Current,
			Position:     pos,
			Shuffle:      snap.Shuffle,
			Repeat:       snap.Repeat,
			Context:      ctx,
			Speed:        st.Speed,
			MusicShuffle: musicShuffle,
			MusicRepeat:  musicRepeat,
		}
	})
	// Saved here: the app's OnShutdown hooks run before services stop, so
	// a save there would miss the session.
	if err := s.cfg.Save(); err != nil {
		slog.Error("saving the session", "err", err)
	}
	s.p.Close() // stops casting, too
	if s.out != nil {
		s.stopCastServer()
	}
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
	s.leaveBook()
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
	s.leaveBook()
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
	s.leaveBook()
	s.q.Set(tracks, max(0, min(start, len(tracks)-1)))
	s.queueChanged()
	return s.playCurrent()
}

// EnqueueTracks appends already-known tracks to the queue.
func (s *PlayerService) EnqueueTracks(tracks []queue.Track) error {
	if len(tracks) == 0 {
		return nil
	}
	s.leaveBook()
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
	s.leaveBook()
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

// Next skips to the next track (the next chapter in a book).
func (s *PlayerService) Next() error {
	if b := s.bookCtl(); b != nil {
		return b.NextChapter()
	}
	return s.advance(false)
}

// Prev restarts the track if more than 3 s in, otherwise goes back one
// (chapters, in a book).
func (s *PlayerService) Prev() error {
	if b := s.bookCtl(); b != nil {
		return b.PrevChapter()
	}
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

// RemoveMany removes several queue entries by index. A book's files can't be
// removed: the queue is the book while it plays.
func (s *PlayerService) RemoveMany(indices []int) error {
	if s.context() != "" {
		return fmt.Errorf("an audiobook's files can't be removed from the queue")
	}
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
	s.leaveBook()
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

// SeekBy moves by offset seconds. Seeking past the end skips to the next
// track; in a book it moves across the book's files.
func (s *PlayerService) SeekBy(offset float64) error {
	if b := s.bookCtl(); b != nil {
		return b.SkipBy(offset)
	}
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

// SetShuffle turns shuffle on or off (books always play in order).
// While a book plays (always in order) it sets music's shuffle instead, which
// comes back when music plays again: "Shuffle" on a playlist then works even
// when a book was playing.
func (s *PlayerService) SetShuffle(on bool) {
	if s.context() != "" {
		s.mu.Lock()
		s.musicShuffle = on
		s.mu.Unlock()
		return
	}
	s.q.SetShuffle(on)
	s.queueChanged()
}

// SetRepeat sets the repeat mode: "off", "all" or "one". While a book plays
// it sets music's repeat mode instead, like SetShuffle.
func (s *PlayerService) SetRepeat(mode string) {
	r := queue.Repeat(mode)
	if s.context() != "" {
		s.mu.Lock()
		s.musicRepeat = r
		s.mu.Unlock()
		return
	}
	s.q.SetRepeat(r)
	s.queueChanged()
}

// ---- internals ----

// skipBroken moves past a file that couldn't be played. When every file in
// the queue has failed in a row (a missing drive, say) it stops, rather than
// going round forever with repeat on.
func (s *PlayerService) skipBroken() {
	if n := int(s.errRun.Add(1)); n >= s.q.Len() {
		s.errRun.Store(0)
		s.p.Stop()
		emit(EventError, "Stopped: none of the queued files could be played")
		return
	}
	if _, ok := s.q.Next(false); !ok { // like "next": repeat-one doesn't retry it
		s.queueChanged()
		s.p.Stop()
		return
	}
	s.queueChanged()
	if err := s.playCurrent(); err != nil {
		slog.Warn("playing the next file", "err", err)
	}
}

// advance moves to the next track; auto means the previous one finished.
func (s *PlayerService) advance(auto bool) error {
	if auto && s.endOfFileSleep() {
		// the sleep timer was waiting for this: move on, but paused
		t, ok := s.q.Next(true)
		s.queueChanged()
		if !ok {
			err := s.p.Stop()
			if b := s.bookCtl(); b != nil {
				b.Ended()
			}
			return err
		}
		if err := s.p.SetPaused(true); err != nil {
			return err
		}
		return s.p.Load(t.Path, 0)
	}
	if _, ok := s.q.Next(auto); !ok {
		if auto {
			s.queueChanged()
			err := s.p.Stop()
			if b := s.bookCtl(); b != nil {
				b.Ended()
			}
			return err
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
	np := NowPlaying{Status: st, Context: s.context()}
	if t, ok := s.q.Current(); ok && !st.Idle {
		np.Track = &t
	}
	return np
}

// context returns the playback context ("" for music).
func (s *PlayerService) context() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctx
}

// bookCtl returns the book controller while a book is the context.
func (s *PlayerService) bookCtl() BookController {
	if s.books != nil && s.context() != "" {
		return s.books
	}
	return nil
}

// playBook makes ctx (a book) the context and plays its files from
// tracks[idx] at start seconds, at speed. Books play in order, so music's
// shuffle and repeat are put aside until music plays again.
func (s *PlayerService) playBook(ctx string, tracks []queue.Track, idx int, start, speed float64) error {
	if len(tracks) == 0 {
		return fmt.Errorf("the book has no files")
	}
	idx = max(0, min(idx, len(tracks)-1))
	s.mu.Lock()
	if s.ctx == "" {
		snap := s.q.Snapshot()
		s.musicShuffle, s.musicRepeat = snap.Shuffle, snap.Repeat
	}
	s.ctx = ctx
	s.mu.Unlock()
	s.cancelSleepAtEnd()
	s.q.SetShuffle(false)
	s.q.SetRepeat(queue.RepeatOff)
	s.q.Set(tracks, idx)
	s.queueChanged()
	s.p.SetSpeed(speed)
	if err := s.p.Load(tracks[idx].Path, start); err != nil {
		return err
	}
	return s.p.SetPaused(false)
}

// leaveBook ends book playback before music plays: the book's position is
// saved, its files leave the queue, and speed, shuffle and repeat go back to
// music's.
func (s *PlayerService) leaveBook() {
	if s.context() == "" {
		return
	}
	if s.books != nil {
		s.books.Leave()
	}
	s.mu.Lock()
	s.ctx = ""
	shuffle, repeat := s.musicShuffle, s.musicRepeat
	s.mu.Unlock()
	s.cancelSleepAtEnd()
	s.p.Stop()
	s.p.SetSpeed(1)
	s.q.Clear()
	s.q.SetShuffle(shuffle)
	s.q.SetRepeat(repeat)
	s.queueChanged()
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
	application.RegisterEvent[SleepStatus](EventSleep)
}
