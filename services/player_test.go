package services

import (
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"katmusic/internal/player"
	"katmusic/internal/queue"
)

// A queue of files that can't be played, with repeat on, stops after one
// round instead of going round forever.
func TestBrokenFilesStop(t *testing.T) {
	s := &PlayerService{q: queue.New()}
	var errors atomic.Int32
	p, err := player.NewSilent(player.Callbacks{
		OnError: func(string, error) { errors.Add(1); go s.skipBroken() },
		OnEnded: func() { go s.advance(true) },
	})
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	s.p = p
	t.Cleanup(p.Close)
	dir := t.TempDir()
	var tracks []queue.Track
	for _, n := range []string{"a.mp3", "b.mp3", "c.mp3"} {
		tracks = append(tracks, queue.Track{Path: filepath.Join(dir, n)})
	}
	s.q.Set(tracks, 0)
	s.q.SetRepeat(queue.RepeatAll)
	if err := s.playCurrent(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	n := errors.Load()
	time.Sleep(1000 * time.Millisecond)
	if n < 3 || errors.Load() != n {
		t.Fatalf("errors: %d then %d; want 3 and then no more", n, errors.Load())
	}
	if !p.Status().Idle {
		t.Error("not stopped")
	}
}

func TestBookQueueCantBeEdited(t *testing.T) {
	b, ps, ids := bookRig(t)
	if err := b.PlayChapter(ids["Multi"], 0); err != nil {
		t.Fatal(err)
	}
	if err := ps.RemoveMany([]int{1}); err == nil {
		t.Error("removing a book's file from the queue was allowed")
	}
	if n := ps.q.Len(); n != 2 {
		t.Errorf("queue has %d files, want 2", n)
	}
}

// Shuffle and repeat chosen while a book plays apply to music: they're what
// comes back when music plays again.
func TestShuffleDuringBookAppliesToMusic(t *testing.T) {
	b, ps, ids := bookRig(t)
	if err := b.PlayChapter(ids["Multi"], 0); err != nil {
		t.Fatal(err)
	}
	ps.SetShuffle(true)
	ps.SetRepeat("all")
	if s := ps.q.Snapshot(); s.Shuffle || s.Repeat != queue.RepeatOff {
		t.Fatalf("the book's queue changed: shuffle %v repeat %q", s.Shuffle, s.Repeat)
	}
	ps.leaveBook()
	if s := ps.q.Snapshot(); !s.Shuffle || s.Repeat != queue.RepeatAll {
		t.Errorf("after the book: shuffle %v repeat %q; want true and all", s.Shuffle, s.Repeat)
	}
}
