package config

import (
	"os"
	"path/filepath"
	"testing"

	"katmusic/internal/queue"
)

func TestRoundTripAndDefaults(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	if c := s.Get(); c.Volume != 80 || !c.MiniOnTop || !c.AnimateMini || c.Session.Current != -1 {
		t.Fatalf("defaults: %+v", c)
	}
	s.Update(func(c *Config) {
		c.Volume = 42
		c.MiniWindow = Rect{X: 10, Y: 20, W: 340, H: 32}
		c.Session.Queue = []queue.Track{{Path: "/a.mp3", Title: "A"}}
		c.Session.Current = 0
	})
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	c := Open(dir).Get()
	if c.Volume != 42 || c.MiniWindow.X != 10 || len(c.Session.Queue) != 1 || c.Session.Current != 0 {
		t.Fatalf("reloaded: %+v", c)
	}
}

func TestCorruptFileGivesDefaults(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "config.json"), []byte("{nope"), 0o644)
	if c := Open(dir).Get(); c.Volume != 80 {
		t.Fatalf("expected defaults, got %+v", c)
	}
}
