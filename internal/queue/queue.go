// Package queue implements the play queue: an ordered list of tracks, a
// cursor, shuffle and repeat. It knows nothing about playback; the caller asks
// it which track comes next.
package queue

import (
	"math/rand/v2"
	"sync"
)

// Track is one entry in the queue.
type Track struct {
	Path     string  `json:"path"`
	Title    string  `json:"title"`
	Artist   string  `json:"artist"`
	Album    string  `json:"album"`
	Duration float64 `json:"duration"`
}

// Repeat mode.
type Repeat string

const (
	RepeatOff Repeat = "off"
	RepeatAll Repeat = "all"
	RepeatOne Repeat = "one"
)

// Snapshot is a copy of the queue state, safe to hand to the UI.
type Snapshot struct {
	Tracks  []Track `json:"tracks"`
	Current int     `json:"current"` // index into Tracks, -1 if none
	// HasNext is true when another track follows in play order (which,
	// shuffled, isn't Tracks order), not counting a wrap with repeat.
	HasNext bool   `json:"hasNext"`
	Shuffle bool   `json:"shuffle"`
	Repeat  Repeat `json:"repeat"`
}

// Queue is safe for concurrent use.
type Queue struct {
	mu      sync.Mutex
	tracks  []Track
	order   []int // play order: indexes into tracks
	pos     int   // position in order, -1 if nothing selected
	shuffle bool
	repeat  Repeat
	rng     *rand.Rand
}

// New returns an empty queue.
func New() *Queue {
	return &Queue{pos: -1, repeat: RepeatOff, rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))}
}

// newSeeded is used by tests for a deterministic shuffle.
func newSeeded(seed uint64) *Queue {
	q := New()
	q.rng = rand.New(rand.NewPCG(seed, seed))
	return q
}

// Set replaces the queue and selects tracks[start] (or nothing if start is out of range).
func (q *Queue) Set(tracks []Track, start int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks = append([]Track(nil), tracks...)
	q.pos = -1
	q.rebuildOrder(start)
}

// Append adds tracks to the end of the queue. It returns true if the queue was
// empty before, so the caller can start playback.
func (q *Queue) Append(tracks ...Track) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	wasEmpty := len(q.tracks) == 0
	base := len(q.tracks)
	q.tracks = append(q.tracks, tracks...)
	for i := range tracks {
		idx := base + i
		if q.shuffle && q.pos >= 0 {
			// insert at a random spot after the current position
			at := q.pos + 1 + q.rng.IntN(len(q.order)-q.pos)
			q.order = append(q.order, 0)
			copy(q.order[at+1:], q.order[at:])
			q.order[at] = idx
		} else {
			q.order = append(q.order, idx)
		}
	}
	if wasEmpty && len(q.tracks) > 0 {
		q.pos = 0
	}
	return wasEmpty
}

// InsertNext puts tracks right after the current one, both in the list and
// in the play order (also when shuffled), so they play next in the given
// order. With nothing selected they go first. It returns true if the queue
// was empty before, like Append.
func (q *Queue) InsertNext(tracks ...Track) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(tracks) == 0 {
		return false
	}
	wasEmpty := len(q.tracks) == 0
	cur := -1
	if q.pos >= 0 {
		cur = q.order[q.pos]
	}
	at, k := cur+1, len(tracks)

	q.tracks = append(q.tracks[:at], append(append([]Track(nil), tracks...), q.tracks[at:]...)...)
	for p, idx := range q.order {
		if idx >= at {
			q.order[p] = idx + k
		}
	}
	added := make([]int, k)
	for i := range added {
		added[i] = at + i
	}
	op := q.pos + 1 // -1 → 0: first in play order
	q.order = append(q.order[:op], append(added, q.order[op:]...)...)
	if wasEmpty {
		q.pos = 0
	}
	return wasEmpty
}

// Current returns the selected track.
func (q *Queue) Current() (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.currentLocked()
}

// CurrentIndex returns the index into the tracks of the current track, -1 if
// none. Cheaper than Snapshot().Current, which copies the tracks.
func (q *Queue) CurrentIndex() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pos < 0 || q.pos >= len(q.order) {
		return -1
	}
	return q.order[q.pos]
}

// Len returns the number of tracks.
func (q *Queue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.tracks)
}

func (q *Queue) currentLocked() (Track, bool) {
	if q.pos < 0 || q.pos >= len(q.order) {
		return Track{}, false
	}
	return q.tracks[q.order[q.pos]], true
}

// Next advances the cursor. auto is true when called because a track ended
// (RepeatOne then replays the same track); a user pressing "next" passes false.
// It returns false when playback should stop.
func (q *Queue) Next(auto bool) (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.order) == 0 {
		return Track{}, false
	}
	if auto && q.repeat == RepeatOne {
		return q.currentLocked()
	}
	if q.pos+1 < len(q.order) {
		q.pos++
		return q.currentLocked()
	}
	if q.repeat == RepeatOff {
		// past the end: the cursor stays on the last track
		return Track{}, false
	}
	// RepeatAll (or RepeatOne with a manual next): wrap around
	if q.shuffle {
		cur := q.order[q.pos]
		q.shuffleOrder()
		// avoid playing the same track twice in a row when possible
		if len(q.order) > 1 && q.order[0] == cur {
			q.order[0], q.order[1] = q.order[1], q.order[0]
		}
	}
	q.pos = 0
	return q.currentLocked()
}

// Prev moves the cursor back one track. At the start it stays on the first
// track (or wraps with RepeatAll).
func (q *Queue) Prev() (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.order) == 0 {
		return Track{}, false
	}
	if q.pos > 0 {
		q.pos--
	} else if q.repeat == RepeatAll {
		q.pos = len(q.order) - 1
	} else {
		q.pos = 0
	}
	return q.currentLocked()
}

// Jump selects tracks[i].
func (q *Queue) Jump(i int) (Track, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for p, idx := range q.order {
		if idx == i {
			q.pos = p
			return q.currentLocked()
		}
	}
	return Track{}, false
}

// Remove deletes tracks[i]. It returns true if the removed track was the
// current one (the cursor then points at the track that followed it).
func (q *Queue) Remove(i int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if i < 0 || i >= len(q.tracks) {
		return false
	}
	wasCurrent := q.pos >= 0 && q.order[q.pos] == i
	q.tracks = append(q.tracks[:i], q.tracks[i+1:]...)
	newOrder := q.order[:0]
	for p, idx := range q.order {
		switch {
		case idx == i:
			if p < q.pos {
				q.pos--
			}
			continue
		case idx > i:
			idx--
		}
		newOrder = append(newOrder, idx)
	}
	q.order = newOrder
	if len(q.order) == 0 {
		q.pos = -1
	} else if q.pos >= len(q.order) {
		q.pos = len(q.order) - 1
		if wasCurrent {
			// removed the last track while it was playing: nothing follows it
			q.pos = -1
		}
	}
	return wasCurrent
}

// Clear empties the queue.
func (q *Queue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.tracks, q.order, q.pos = nil, nil, -1
}

// SetShuffle turns shuffle on or off. The current track stays current.
func (q *Queue) SetShuffle(on bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.shuffle == on {
		return
	}
	q.shuffle = on
	cur := -1
	if q.pos >= 0 {
		cur = q.order[q.pos]
	}
	q.rebuildOrder(cur)
}

// SetRepeat sets the repeat mode. Unknown values mean off.
func (q *Queue) SetRepeat(r Repeat) {
	q.mu.Lock()
	defer q.mu.Unlock()
	switch r {
	case RepeatAll, RepeatOne:
		q.repeat = r
	default:
		q.repeat = RepeatOff
	}
}

// UpdateDuration records a track's duration once the player knows it.
func (q *Queue) UpdateDuration(path string, d float64) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.tracks {
		if q.tracks[i].Path == path {
			q.tracks[i].Duration = d
		}
	}
}

// Retag updates the title, artist and album of every entry for t.Path (after
// its tags were edited). It reports whether any entry matched.
func (q *Queue) Retag(t Track) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	found := false
	for i := range q.tracks {
		if q.tracks[i].Path == t.Path {
			q.tracks[i].Title, q.tracks[i].Artist, q.tracks[i].Album = t.Title, t.Artist, t.Album
			found = true
		}
	}
	return found
}

// Snapshot returns a copy of the queue state.
func (q *Queue) Snapshot() Snapshot {
	q.mu.Lock()
	defer q.mu.Unlock()
	cur := -1
	if q.pos >= 0 && q.pos < len(q.order) {
		cur = q.order[q.pos]
	}
	return Snapshot{
		Tracks:  append([]Track{}, q.tracks...),
		Current: cur,
		HasNext: q.pos >= 0 && q.pos+1 < len(q.order),
		Shuffle: q.shuffle,
		Repeat:  q.repeat,
	}
}

// rebuildOrder recomputes the play order, putting tracks[current] at the
// cursor. With shuffle on, current goes first and the rest is shuffled.
func (q *Queue) rebuildOrder(current int) {
	n := len(q.tracks)
	q.order = make([]int, n)
	for i := range q.order {
		q.order[i] = i
	}
	if current < 0 || current >= n {
		q.pos = -1
		if q.shuffle {
			q.shuffleOrder()
		}
		return
	}
	if q.shuffle {
		q.shuffleOrder()
		for p, idx := range q.order {
			if idx == current {
				q.order[0], q.order[p] = q.order[p], q.order[0]
				break
			}
		}
		q.pos = 0
	} else {
		q.pos = current
	}
}

func (q *Queue) shuffleOrder() {
	q.rng.Shuffle(len(q.order), func(i, j int) { q.order[i], q.order[j] = q.order[j], q.order[i] })
}
