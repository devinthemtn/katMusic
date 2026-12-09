package services

import (
	"time"
)

// The sleep timer pauses playback after a while, or at the end of the
// current chapter (track, for music), fading out over the last seconds.
//
// "At the end" of a file (every music track; a chapter that is a whole file)
// is caught by the end-of-file event (see endOfFileSleep), so nothing is cut
// off; only a chapter ending inside a file (an .m4b) is timed by position.

// SleepStatus is sent as "player:sleep" about once a second while a timer
// runs, and once when it stops.
type SleepStatus struct {
	Active    bool    `json:"active"`
	AtEnd     bool    `json:"atEnd"`     // at the end of the chapter (or track)
	Remaining float64 `json:"remaining"` // seconds of listening left
}

type sleepState struct {
	stop     chan struct{} // closes the running timer, nil if none
	atEnd    bool
	left     time.Duration // minutes mode: listening time left
	fadeFrom float64       // volume before the fade began, 0 if not fading
	status   SleepStatus
}

const (
	sleepFade = 10.0 // seconds
	sleepTick = 250 * time.Millisecond
)

// SetSleepTimer pauses playback after minutes of listening (paused time
// doesn't count). 0 or less cancels.
func (s *PlayerService) SetSleepTimer(minutes float64) {
	if minutes <= 0 {
		s.CancelSleep()
		return
	}
	s.startSleep(false, time.Duration(minutes*float64(time.Minute)))
}

// SleepAtEnd pauses playback when the current chapter (or track) ends.
func (s *PlayerService) SleepAtEnd() { s.startSleep(true, 0) }

// CancelSleep stops the sleep timer and undoes any fade.
func (s *PlayerService) CancelSleep() {
	s.mu.Lock()
	s.endSleepLocked(false)
	s.mu.Unlock()
	emit(EventSleep, SleepStatus{})
}

// GetSleep returns the sleep timer's state.
func (s *PlayerService) GetSleep() SleepStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sleep.status
}

func (s *PlayerService) startSleep(atEnd bool, d time.Duration) {
	s.mu.Lock()
	s.endSleepLocked(false)
	stop := make(chan struct{})
	s.sleep = sleepState{stop: stop, atEnd: atEnd, left: d,
		status: SleepStatus{Active: true, AtEnd: atEnd, Remaining: d.Seconds()}}
	st := s.sleep.status
	s.mu.Unlock()
	emit(EventSleep, st)
	go s.sleepLoop(stop)
}

// cancelSleepAtEnd drops an end-of-chapter timer when what plays changes
// (a new book, or music); a timer in minutes keeps running.
func (s *PlayerService) cancelSleepAtEnd() {
	s.mu.Lock()
	atEnd := s.sleep.stop != nil && s.sleep.atEnd
	s.mu.Unlock()
	if atEnd {
		s.CancelSleep()
	}
}

// endSleepLocked stops the timer, pausing first if it fired, and restores a
// faded volume. mpv is only touched under s.mu, so a timer can't reach a
// closed player (ServiceShutdown ends it before closing mpv).
func (s *PlayerService) endSleepLocked(pause bool) {
	if s.sleep.stop != nil {
		close(s.sleep.stop)
		if pause {
			s.p.SetPaused(true)
		}
	}
	if s.sleep.fadeFrom > 0 {
		s.p.SetVolume(s.sleep.fadeFrom)
	}
	s.sleep = sleepState{}
}

// endOfFileSleep is called when a file played to its end. If the timer is
// waiting for the end of the chapter or track, it fires: the caller then
// moves on to the next file but leaves it paused.
func (s *PlayerService) endOfFileSleep() bool {
	s.mu.Lock()
	armed := s.sleep.stop != nil && s.sleep.atEnd
	if armed {
		s.endSleepLocked(false)
	}
	s.mu.Unlock()
	if armed {
		emit(EventSleep, SleepStatus{})
	}
	return armed
}

// endRemaining is the listening time left in the current chapter or track,
// and whether it ends where its file ends.
func (s *PlayerService) endRemaining(speed float64) (left float64, fileEnd, ok bool) {
	if b := s.bookCtl(); b != nil {
		l, atEOF, ok := b.ChapterRemaining()
		if !ok {
			return 0, false, false
		}
		left, fileEnd = l, atEOF
	} else {
		st := s.p.Status()
		if st.Idle || st.Duration <= 0 {
			return 0, false, false
		}
		left, fileEnd = st.Duration-s.p.Position(), true
	}
	return max(left, 0) / max(speed, 0.25), fileEnd, true
}

func (s *PlayerService) sleepLoop(stop chan struct{}) {
	t := time.NewTicker(sleepTick)
	defer t.Stop()
	last := time.Now()
	prevLeft := -1.0
	lastEmit := time.Time{}
	for {
		var now time.Time
		select {
		case <-stop:
			return
		case now = <-t.C:
		}
		elapsed := now.Sub(last)
		last = now
		st := s.p.Status()
		playing := !st.Idle && !st.Paused

		s.mu.Lock()
		if s.sleep.stop != stop { // replaced or cancelled meanwhile
			s.mu.Unlock()
			return
		}
		atEnd := s.sleep.atEnd
		if !atEnd && playing {
			s.sleep.left -= elapsed
		}
		left := s.sleep.left.Seconds()
		s.mu.Unlock()

		fire := false
		if atEnd {
			l, fileEnd, ok := s.endRemaining(st.Speed)
			nearEnd := prevLeft >= 0 && prevLeft < 1.5
			switch {
			case !ok:
				// stopped; if it was about to end, it ended between ticks
				if !nearEnd {
					continue
				}
				fire = true
			case nearEnd && l > prevLeft+1:
				// moved on to the next chapter between ticks
				fire = true
			case playing && !fileEnd && l < 1:
				// a chapter ending inside the file, too close for the next
				// tick: wait out the rest
				select {
				case <-stop:
					return
				case <-time.After(time.Duration(max(l-0.1, 0) * float64(time.Second))):
				}
				fire = true
			}
			if ok {
				prevLeft, left = l, l
			}
		} else {
			fire = left <= 0
		}

		s.mu.Lock()
		if s.sleep.stop != stop {
			s.mu.Unlock()
			return
		}
		if fire {
			s.endSleepLocked(true)
			s.mu.Unlock()
			emit(EventSleep, SleepStatus{})
			return
		}
		switch {
		case playing && left <= sleepFade:
			if s.sleep.fadeFrom == 0 {
				s.sleep.fadeFrom = max(st.Volume, 1)
			}
			s.p.SetVolume(s.sleep.fadeFrom * max(left, 0) / sleepFade)
		case left > sleepFade && s.sleep.fadeFrom > 0: // skipped back out of the fade
			s.p.SetVolume(s.sleep.fadeFrom)
			s.sleep.fadeFrom = 0
		}
		s.sleep.status = SleepStatus{Active: true, AtEnd: atEnd, Remaining: max(left, 0)}
		status := s.sleep.status
		s.mu.Unlock()
		if now.Sub(lastEmit) >= time.Second {
			lastEmit = now
			emit(EventSleep, status)
		}
	}
}
