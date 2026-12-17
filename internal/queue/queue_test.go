package queue

import (
	"fmt"
	"strings"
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

func titles(q *Queue) (list, play []string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, t := range q.tracks {
		list = append(list, t.Title)
	}
	for _, idx := range q.order[max(q.pos, 0):] {
		play = append(play, q.tracks[idx].Title)
	}
	return
}

func named(names ...string) []Track {
	out := make([]Track, len(names))
	for i, n := range names {
		out[i] = Track{Path: "/" + n, Title: n}
	}
	return out
}

func TestInsertNext(t *testing.T) {
	q := New()
	q.Set(named("a", "b", "c"), 1) // playing b
	if q.InsertNext(named("x", "y")...) {
		t.Fatal("reported empty")
	}
	list, play := titles(q)
	if got := strings.Join(list, ""); got != "abxyc" {
		t.Errorf("list %q", got)
	}
	if got := strings.Join(play, ""); got != "bxyc" {
		t.Errorf("play order %q", got)
	}
	if cur, _ := q.Current(); cur.Title != "b" {
		t.Errorf("current %q", cur.Title)
	}
	if n, _ := q.Next(false); n.Title != "x" {
		t.Errorf("next %q", n.Title)
	}
}

func TestInsertNextShuffled(t *testing.T) {
	q := newSeeded(3)
	q.SetShuffle(true)
	q.Set(named("a", "b", "c", "d", "e"), 2) // playing c, rest shuffled
	q.Next(false)
	cur, _ := q.Current()
	_, before := titles(q)
	q.InsertNext(named("x", "y")...)
	_, play := titles(q)
	want := append([]string{cur.Title, "x", "y"}, before[1:]...)
	if strings.Join(play, ",") != strings.Join(want, ",") {
		t.Errorf("play order %v, want %v", play, want)
	}
	if c, _ := q.Current(); c.Title != cur.Title {
		t.Errorf("current changed to %q", c.Title)
	}
	if s := q.Snapshot(); s.Tracks[s.Current].Title != cur.Title {
		t.Errorf("snapshot current %q", s.Tracks[s.Current].Title)
	}
}

func TestInsertNextEmptyAndUnselected(t *testing.T) {
	q := New()
	if !q.InsertNext(named("a")...) {
		t.Fatal("empty queue not reported")
	}
	if c, ok := q.Current(); !ok || c.Title != "a" {
		t.Fatalf("current %v %v", c, ok)
	}
	q2 := New()
	q2.Set(named("a", "b"), -1)
	q2.InsertNext(named("x")...)
	list, _ := titles(q2)
	if strings.Join(list, "") != "xab" {
		t.Errorf("unselected: list %v", list)
	}
}

func TestCurrentIndexAndLen(t *testing.T) {
	q := newSeeded(7)
	if q.CurrentIndex() != -1 || q.Len() != 0 {
		t.Fatalf("empty: %d %d", q.CurrentIndex(), q.Len())
	}
	q.Set([]Track{{Path: "a"}, {Path: "b"}, {Path: "c"}, {Path: "d"}}, 2)
	q.SetShuffle(true)
	for range 6 {
		if got, want := q.CurrentIndex(), q.Snapshot().Current; got != want {
			t.Fatalf("CurrentIndex %d, Snapshot %d", got, want)
		}
		q.Next(false)
	}
	if q.Len() != 4 {
		t.Errorf("Len %d", q.Len())
	}
}

// HasNext follows play order: shuffled, the last track in the list can be
// early in the order, and the first can be last.
func TestHasNextShuffled(t *testing.T) {
	q := newSeeded(7)
	q.Set(tracks(5), 4) // the list's last track
	q.SetShuffle(true)  // ...goes first in play order
	if s := q.Snapshot(); s.Current != 4 || !s.HasNext {
		t.Fatalf("current %d, hasNext %v; want 4 and true", s.Current, s.HasNext)
	}
	for {
		if _, ok := q.Next(false); !ok {
			break
		}
	}
	if q.Snapshot().HasNext {
		t.Error("hasNext at the end of the play order")
	}
}

func TestRetag(t *testing.T) {
	q := New()
	ts := tracks(3)
	ts[2].Path = ts[0].Path // the same file twice
	ts[0].Duration = 42
	q.Set(ts, 0)
	if !q.Retag(Track{Path: ts[0].Path, Title: "New", Artist: "A", Album: "B"}) {
		t.Fatal("Retag found nothing")
	}
	snap := q.Snapshot()
	for _, i := range []int{0, 2} {
		if tr := snap.Tracks[i]; tr.Title != "New" || tr.Artist != "A" || tr.Album != "B" {
			t.Errorf("track %d = %+v", i, tr)
		}
	}
	if snap.Tracks[0].Duration != 42 {
		t.Error("Retag changed the duration")
	}
	if snap.Tracks[1].Title != "" {
		t.Error("Retag touched another track")
	}
	if q.Retag(Track{Path: "/elsewhere.mp3"}) {
		t.Error("Retag matched a missing path")
	}
}
