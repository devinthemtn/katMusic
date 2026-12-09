package player

import (
	"math"
	"path/filepath"
	"testing"
)

// Needs libmpv at run time (installed locally and in CI).
func TestProbeChapters(t *testing.T) {
	p, err := NewProber()
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	defer p.Close()

	want := []Chapter{{"Opening", 0}, {"Middle", 2}, {"Ending", 4.5}}
	for _, name := range []string{"chapters.m4b", "chapters.mp3"} {
		info, err := p.Probe(filepath.Join("testdata", name))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if math.Abs(info.Duration-6) > 0.15 {
			t.Errorf("%s: duration %.2f, want ~6", name, info.Duration)
		}
		if len(info.Chapters) != len(want) {
			t.Fatalf("%s: chapters %+v, want %+v", name, info.Chapters, want)
		}
		for i, c := range info.Chapters {
			if c.Title != want[i].Title || math.Abs(c.Start-want[i].Start) > 0.06 { // MP3 encoder delay
				t.Errorf("%s chapter %d: %+v, want %+v", name, i, c, want[i])
			}
		}
	}

	// a file without chapters, then a missing one, then chapters again:
	// stale events from one probe must not leak into the next
	plain, err := p.Probe(filepath.Join("..", "meta", "testdata", "cbr.mp3"))
	if err != nil || len(plain.Chapters) != 0 || plain.Duration < 1.2 {
		t.Errorf("plain mp3: %+v %v", plain, err)
	}
	if _, err := p.Probe(filepath.Join("testdata", "missing.m4b")); err == nil {
		t.Error("missing file: no error")
	}
	if again, err := p.Probe(filepath.Join("testdata", "chapters.m4b")); err != nil || len(again.Chapters) != 3 {
		t.Errorf("after an error: %+v %v", again, err)
	}
}
