package library

import "testing"

func TestGain(t *testing.T) {
	l := newLib(t)
	a, b, c := "/music/a.mp3", "/music/b.mp3", "/music/c.mp3"

	if g, err := l.Gain(a); err != nil || g != 0 {
		t.Fatalf("unset gain: %v %v", g, err)
	}
	if err := l.SetGain([]string{a, b}, -6); err != nil {
		t.Fatal(err)
	}
	l.SetGain([]string{b}, 3)  // update
	l.SetGain([]string{c}, 40) // clamped
	if g, _ := l.Gain(b); g != 3 {
		t.Fatalf("b = %v", g)
	}
	if g, _ := l.Gain(c); g != MaxGain {
		t.Fatalf("c = %v, want clamped to %v", g, MaxGain)
	}

	l.SetGain([]string{c}, 0) // back to normal
	m, err := l.Gains()
	if err != nil {
		t.Fatal(err)
	}
	if len(m) != 2 || m[a] != -6 || m[b] != 3 {
		t.Fatalf("gains: %v", m)
	}
}
