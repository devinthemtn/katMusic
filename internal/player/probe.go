package player

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gen2brain/go-mpv"
)

// Chapter is a chapter marker inside a file.
type Chapter struct {
	Title string  `json:"title"`
	Start float64 `json:"start"` // seconds from the start of the file
}

// ProbeInfo is what Probe learns about a file.
type ProbeInfo struct {
	Duration float64
	Chapters []Chapter
}

// Prober reads durations and embedded chapter markers (m4b chapter tracks,
// MP3 ID3 CHAP frames, Matroska/Ogg chapters) with a silent libmpv
// instance: no audio output, nothing played. It is safe for concurrent use;
// probes run one at a time.
type Prober struct {
	mu sync.Mutex
	m  *mpv.Mpv
}

// probeTimeout bounds how long one file may take to open.
const probeTimeout = 5 * time.Second

// NewProber starts the silent mpv instance.
func NewProber() (*Prober, error) {
	m := mpv.New()
	for _, o := range [][2]string{
		{"config", "no"},
		{"terminal", "no"},
		{"vid", "no"},
		{"ao", "null"},
		{"audio-display", "no"},
		{"cover-art-auto", "no"},
		{"idle", "yes"},
		{"pause", "yes"},
		{"load-scripts", "no"},
		{"ytdl", "no"},
		{"input-default-bindings", "no"},
	} {
		if err := m.SetOptionString(o[0], o[1]); err != nil {
			m.TerminateDestroy()
			return nil, fmt.Errorf("mpv option %s=%s: %w", o[0], o[1], err)
		}
	}
	if err := m.Initialize(); err != nil {
		m.TerminateDestroy()
		return nil, fmt.Errorf("mpv initialize: %w", err)
	}
	return &Prober{m: m}, nil
}

// Probe opens path and returns its duration and chapters (nil if it has none).
func (p *Prober) Probe(path string) (ProbeInfo, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m == nil {
		return ProbeInfo{}, errors.New("prober closed")
	}
	// drop events left from an earlier probe (a late "file loaded" after a
	// timeout would otherwise be taken for this file's)
	for p.m.WaitEvent(0).EventID != mpv.EventNone {
	}
	if err := p.m.Command([]string{"loadfile", path, "replace"}); err != nil {
		return ProbeInfo{}, fmt.Errorf("load %s: %w", path, err)
	}
	defer p.m.Command([]string{"stop"})

	deadline := time.Now().Add(probeTimeout)
	for loaded := false; !loaded; {
		left := time.Until(deadline)
		if left <= 0 {
			return ProbeInfo{}, fmt.Errorf("probe %s: timed out", path)
		}
		e := p.m.WaitEvent(left.Seconds())
		switch e.EventID {
		case mpv.EventFileLoaded:
			loaded = true
		case mpv.EventEnd:
			// a stale end of the previous probe's file has reason "stop"
			if ef := e.EndFile(); ef.Reason == mpv.EndFileError {
				return ProbeInfo{}, fmt.Errorf("probe %s: %v", path, ef.Error)
			}
		case mpv.EventShutdown:
			return ProbeInfo{}, errors.New("prober shut down")
		}
	}

	var info ProbeInfo
	if v, err := p.m.GetProperty("duration", mpv.FormatDouble); err == nil {
		info.Duration, _ = v.(float64)
	}
	n := int64(0)
	if v, err := p.m.GetProperty("chapter-list/count", mpv.FormatInt64); err == nil {
		n, _ = v.(int64)
	}
	for i := range n {
		var c Chapter
		if v, err := p.m.GetProperty(fmt.Sprintf("chapter-list/%d/time", i), mpv.FormatDouble); err == nil {
			// on mpv's playback timeline (an MP3's encoder delay can put the
			// first chapter a few ms below zero)
			f, _ := v.(float64)
			c.Start = max(f, 0)
		}
		if v, err := p.m.GetProperty(fmt.Sprintf("chapter-list/%d/title", i), mpv.FormatString); err == nil {
			c.Title, _ = v.(string)
		}
		info.Chapters = append(info.Chapters, c)
	}
	return info, nil
}

// Close shuts the prober down.
func (p *Prober) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.m != nil {
		p.m.TerminateDestroy()
		p.m = nil
	}
}
