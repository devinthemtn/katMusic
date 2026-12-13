// Package config loads and saves user settings as JSON in the user config dir.
package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"

	"katmusic/internal/queue"
)

// Rect is a window's position and size. Zero W/H means "not saved yet".
type Rect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// Valid reports whether the rect was saved.
func (r Rect) Valid() bool { return r.W > 0 && r.H > 0 }

// Session is what's restored on the next start.
type Session struct {
	Queue    []queue.Track `json:"queue"`
	Current  int           `json:"current"`
	Position float64       `json:"position"`
	Shuffle  bool          `json:"shuffle"`
	Repeat   queue.Repeat  `json:"repeat"`
	// Context is "" for music, or "book:<id>" when an audiobook was playing.
	Context string  `json:"context,omitempty"`
	Speed   float64 `json:"speed,omitempty"`
	// the music queue's shuffle/repeat, put back after the book
	MusicShuffle bool         `json:"musicShuffle,omitempty"`
	MusicRepeat  queue.Repeat `json:"musicRepeat,omitempty"`
}

// Config is the whole settings file.
type Config struct {
	Volume      float64 `json:"volume"`
	MainWindow  Rect    `json:"mainWindow"`
	MiniWindow  Rect    `json:"miniWindow"`
	MiniOnTop   bool    `json:"miniOnTop"`
	StartInMini bool    `json:"startInMini"`
	AnimateMini bool    `json:"animateMini"`
	Theme       string  `json:"theme"`
	Session     Session `json:"session"`
	// CheckUpdates looks for a newer release on GitHub, at most once a day.
	CheckUpdates    bool      `json:"checkUpdates"`
	LastUpdateCheck time.Time `json:"lastUpdateCheck,omitzero"`
}

// Default returns the settings for a first run.
func Default() Config {
	return Config{Volume: 80, MiniOnTop: true, AnimateMini: true, CheckUpdates: true, Theme: "dark", Session: Session{Current: -1, Repeat: queue.RepeatOff}}
}

// Store guards a Config and its file.
type Store struct {
	mu   sync.Mutex
	path string
	cfg  Config
}

// Dir returns katMusic's config directory, creating it if needed.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "katMusic")
	return dir, os.MkdirAll(dir, 0o755)
}

// Open loads config.json from dir. A missing or unreadable file gives defaults.
func Open(dir string) *Store {
	s := &Store{path: filepath.Join(dir, "config.json"), cfg: Default()}
	if b, err := os.ReadFile(s.path); err == nil {
		cfg := Default()
		if json.Unmarshal(b, &cfg) == nil {
			s.cfg = cfg
		}
	}
	return s
}

// Get returns a copy of the config.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Update changes the config in memory. Call Save to write it.
func (s *Store) Update(f func(*Config)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f(&s.cfg)
}

// Save writes the config atomically.
func (s *Store) Save() error {
	s.mu.Lock()
	b, err := json.MarshalIndent(s.cfg, "", "  ")
	s.mu.Unlock()
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		return errors.Join(err, os.Remove(tmp))
	}
	return nil
}
