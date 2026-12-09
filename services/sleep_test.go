package services

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"katmusic/internal/player"
	"katmusic/internal/queue"
)

// silentService is a PlayerService on mpv's silent output with the 6 s test
// file queued twice, playing the first.
func silentService(t *testing.T) *PlayerService {
	t.Helper()
	s := &PlayerService{q: queue.New()}
	p, err := player.NewSilent(player.Callbacks{OnEnded: func() { go s.advance(true) }})
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	s.p = p
	t.Cleanup(p.Close)
	t.Cleanup(s.CancelSleep) // runs first: no timer may outlive mpv
	file := filepath.Join("..", "internal", "player", "testdata", "chapters.m4b")
	tr := queue.Track{Path: file, Title: "t", Duration: 6}
	s.q.Set([]queue.Track{tr, tr}, 0)
	p.SetVolume(80)
	if err := s.playCurrent(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "playing", func() bool { st := p.Status(); return !st.Idle && !st.Paused && p.Position() > 0 })
	return s
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(8 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestSleepTimerFadesAndPauses(t *testing.T) {
	s := silentService(t)
	s.SetSleepTimer(2.0 / 60) // two seconds: all of it is fade
	if st := s.GetSleep(); !st.Active || st.AtEnd {
		t.Fatalf("sleep status %+v", st)
	}
	time.Sleep(1200 * time.Millisecond)
	if v := s.p.Status().Volume; v >= 79 || v <= 0 {
		t.Errorf("volume mid-fade %.1f, want between 0 and 80", v)
	}
	waitFor(t, "pause", func() bool { return s.p.Status().Paused })
	waitFor(t, "volume restored", func() bool { return math.Abs(s.p.Status().Volume-80) < 0.5 })
	if st := s.GetSleep(); st.Active {
		t.Errorf("still active: %+v", st)
	}
}

// The track plays to its very end; the next one is then loaded, paused.
func TestSleepAtEndOfTrack(t *testing.T) {
	s := silentService(t)
	s.SleepAtEnd()
	time.Sleep(4 * time.Second)
	if v := s.p.Status().Volume; v >= 79 {
		t.Errorf("volume %.1f near the end, want it fading", v)
	}
	waitFor(t, "the next track, paused", func() bool {
		st := s.p.Status()
		return s.q.Snapshot().Current == 1 && st.Paused && !st.Idle
	})
	time.Sleep(500 * time.Millisecond)
	if pos := s.p.Position(); pos > 0.5 || !s.p.Status().Paused {
		t.Errorf("next track at %.2f s, paused=%v; want paused at the start", pos, s.p.Status().Paused)
	}
	waitFor(t, "volume restored", func() bool { return math.Abs(s.p.Status().Volume-80) < 0.5 })
	if st := s.GetSleep(); st.Active {
		t.Errorf("still active: %+v", st)
	}
}

func TestCancelSleepRestoresVolume(t *testing.T) {
	s := silentService(t)
	s.SetSleepTimer(3.0 / 60)
	waitFor(t, "fade", func() bool { return s.p.Status().Volume < 75 })
	s.CancelSleep()
	waitFor(t, "volume restored", func() bool { return math.Abs(s.p.Status().Volume-80) < 0.5 })
	time.Sleep(4 * time.Second) // well past when it would have fired
	if s.p.Status().Paused {
		t.Error("paused after cancel")
	}
}
