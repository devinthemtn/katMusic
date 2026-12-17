package player

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The volume adjustment filter must be accepted by libmpv while a file
// plays, and keep it playing. Silent output: runs in CI.
func TestSetGain(t *testing.T) {
	errs := make(chan error, 4)
	p, err := newPlayer(Callbacks{OnError: func(_ string, err error) { errs <- err }}, "null")
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	defer p.Close()
	file, err := filepath.Abs(filepath.Join("testdata", "chapters.m4b"))
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Load(file, 0); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.Status().Idle && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	for _, db := range []float64{-6, 3, 3, 0, 6} {
		if err := p.SetGain(db); err != nil {
			t.Fatalf("SetGain(%v): %v", db, err)
		}
		want := ""
		if db != 0 {
			want = "lavfi"
		}
		if af := p.stringProperty("af"); (want == "") != (af == "") || (want != "" && !strings.Contains(af, want)) {
			t.Fatalf("SetGain(%v): af = %q", db, af)
		}
	}
	time.Sleep(300 * time.Millisecond)
	select {
	case err := <-errs:
		t.Fatalf("playback error: %v", err)
	default:
	}
	if p.Status().Idle {
		t.Fatal("playback stopped")
	}
}

// Load with a start offset must work on every libmpv (0.37's loadfile has no
// index argument). Silent output: runs in CI.
func TestLoadAtPosition(t *testing.T) {
	p, err := newPlayer(Callbacks{}, "null")
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	defer p.Close()
	file, err := filepath.Abs(filepath.Join("testdata", "chapters.m4b")) // the app passes absolute paths
	if err != nil {
		t.Fatal(err)
	}

	waitPos := func(want float64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if st := p.Status(); !st.Idle && math.Abs(p.Position()-want) < 0.3 {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("position %.2f (idle=%v), want ~%.2f", p.Position(), p.Status().Idle, want)
	}
	p.SetPaused(true)
	if err := p.Load(file, 3.5); err != nil {
		t.Fatal(err)
	}
	waitPos(3.5)
	if st := p.Status(); st.Path != file {
		t.Errorf("status path %q, want %q", st.Path, file)
	}
	// a later load without an offset starts at 0 again
	if err := p.Load(file, 0); err != nil {
		t.Fatal(err)
	}
	waitPos(0)
	if err := p.SetSpeed(1.5); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for p.Status().Speed != 1.5 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if s := p.Status().Speed; s != 1.5 {
		t.Errorf("speed %v", s)
	}
}
