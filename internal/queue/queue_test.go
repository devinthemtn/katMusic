package queue

import (
	"fmt"
	"testing"
)

func tracks(n int) []Track {
	out := make([]Track, n)
	for i := range out {
		out[i] = Track{Path: fmt.Sprintf("/m/%d.mp3", i)}
	}
	return out
}

func mustPath(t *testing.T, tr Track, ok bool, want string) {
	t.Helper()
	if !ok {
		t.Fatalf("expected track %s, got none", want)
	}
	if tr.Path != want {
		t.Fatalf("got %s, want %s", tr.Path, want)
	}
}

func TestSequentialRepeatOff(t *testing.T) {
	q := New()
	q.Set(tracks(3), 0)
	tr, ok := q.Current()
	mustPath(t, tr, ok, "/m/0.mp3")
	tr, ok = q.Next(true)
	mustPath(t, tr, ok, "/m/1.mp3")
	tr, ok = q.Next(false)
	mustPath(t, tr, ok, "/m/2.mp3")
	if _, ok := q.Next(true); ok {
		t.Fatal("expected end of queue")
	}
	// cursor stays on the last track
	tr, ok = q.Current()
	mustPath(t, tr, ok, "/m/2.mp3")
	tr, ok = q.Prev()
	mustPath(t, tr, ok, "/m/1.mp3")
	q.Prev()
	tr, ok = q.Prev() // at the start: stays on first
	mustPath(t, tr, ok, "/m/0.mp3")
}

func TestRepeatAllWraps(t *testing.T) {
	q := New()
	q.Set(tracks(2), 1)
	q.SetRepeat(RepeatAll)
	tr, ok := q.Next(true)
	mustPath(t, tr, ok, "/m/0.mp3")
	tr, ok = q.Prev()
	mustPath(t, tr, ok, "/m/1.mp3")
}

func TestRepeatOne(t *testing.T) {
	q := New()
	q.Set(tracks(3), 1)
	q.SetRepeat(RepeatOne)
	tr, ok := q.Next(true)
	mustPath(t, tr, ok, "/m/1.mp3")
	tr, ok = q.Next(false) // manual next still advances
	mustPath(t, tr, ok, "/m/2.mp3")
}

func TestShuffleKeepsCurrentAndVisitsAll(t *testing.T) {
	q := newSeeded(42)
	q.Set(tracks(10), 4)
	q.SetShuffle(true)
	tr, ok := q.Current()
	mustPath(t, tr, ok, "/m/4.mp3")
	seen := map[string]bool{tr.Path: true}
	for {
		tr, ok := q.Next(true)
		if !ok {
			break
		}
		if seen[tr.Path] {
			t.Fatalf("track %s played twice", tr.Path)
		}
		seen[tr.Path] = true
	}
	if len(seen) != 10 {
		t.Fatalf("visited %d tracks, want 10", len(seen))
	}
	// turning shuffle off keeps the current track and resumes natural order
	cur, _ := q.Current()
	q.SetShuffle(false)
	if s := q.Snapshot(); s.Tracks[s.Current].Path != cur.Path {
		t.Fatalf("current changed when unshuffling")
	}
}

func TestAppendToEmptyStarts(t *testing.T) {
	q := New()
	if !q.Append(tracks(2)...) {
		t.Fatal("expected wasEmpty")
	}
	tr, ok := q.Current()
	mustPath(t, tr, ok, "/m/0.mp3")
	if q.Append(Track{Path: "/x.mp3"}) {
		t.Fatal("queue was not empty")
	}
	if n := len(q.Snapshot().Tracks); n != 3 {
		t.Fatalf("len %d", n)
	}
}

func TestRemove(t *testing.T) {
	q := New()
	q.Set(tracks(4), 2)
	// remove before the cursor: current stays the same track
	if q.Remove(0) {
		t.Fatal("removed track was not current")
	}
	tr, ok := q.Current()
	mustPath(t, tr, ok, "/m/2.mp3")
	// remove the current track: cursor moves to the following one
	s := q.Snapshot()
	if !q.Remove(s.Current) {
		t.Fatal("expected current removed")
	}
	tr, ok = q.Current()
	mustPath(t, tr, ok, "/m/3.mp3")
	// remove the current last track: nothing is current
	s = q.Snapshot()
	q.Remove(s.Current)
	if _, ok := q.Current(); ok {
		t.Fatal("expected no current track")
	}
}

func TestJump(t *testing.T) {
	q := newSeeded(1)
	q.Set(tracks(5), 0)
	q.SetShuffle(true)
	tr, ok := q.Jump(3)
	mustPath(t, tr, ok, "/m/3.mp3")
	if s := q.Snapshot(); s.Current != 3 {
		t.Fatalf("current %d", s.Current)
	}
}
