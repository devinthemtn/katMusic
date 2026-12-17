package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/library"
)

// Library events.
const (
	EventLibraryChanged = "library:changed"   // the index changed; re-query
	EventLibraryScan    = "library:scan"      // scan progress
	EventFavorites      = "favorites:changed" // a song was starred or unstarred
	EventGains          = "gains:changed"     // a song's volume adjustment changed
)

// LibraryService exposes the music library to the frontend.
type LibraryService struct {
	dir     string
	lib     *library.Library
	watcher *library.Watcher
	ctx     context.Context
	cancel  context.CancelFunc

	mu          sync.Mutex
	progress    library.Progress
	scans       int // scans running or queued
	lastChanged time.Time

	// OnGain, if set, is told which paths' volume adjustment changed; nil
	// once the database is open and adjustments can be read at all.
	OnGain func(paths []string)
}

// NewLibraryService stores its database in dir.
func NewLibraryService(dir string) *LibraryService { return &LibraryService{dir: dir} }

// ServiceStartup opens the database, starts watching folders and runs a
// background rescan to catch changes made while the app was closed.
func (s *LibraryService) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	db, err := library.Open(filepath.Join(s.dir, "library.db"))
	if err != nil {
		return fmt.Errorf("library database: %w", err)
	}
	s.lib = library.New(db)
	s.ctx, s.cancel = context.WithCancel(context.Background())
	if s.OnGain != nil {
		// the player started first and restored a song without its adjustment
		s.OnGain(nil)
	}
	w, err := s.lib.Watch(s.ctx, s.changed)
	if err != nil {
		slog.Warn("folder watching disabled", "err", err)
	} else {
		s.watcher = w
	}
	s.Rescan()
	return nil
}

// ServiceShutdown stops scanning and closes the database.
func (s *LibraryService) ServiceShutdown() error {
	if s.cancel != nil {
		s.cancel()
	}
	if s.watcher != nil {
		s.watcher.Close()
	}
	if s.lib != nil {
		return s.lib.Close()
	}
	return nil
}

// ---- methods exposed to the frontend ----

// Folders lists the library folders.
func (s *LibraryService) Folders() ([]string, error) { return s.lib.Folders() }

// ChooseFolder asks for a folder and adds it. Returns the folder, or "" if cancelled.
func (s *LibraryService) ChooseFolder() (string, error) {
	dir, err := application.Get().Dialog.OpenFile().
		SetTitle("Add music folder").
		CanChooseFiles(false).
		CanChooseDirectories(true).
		PromptForSingleSelection()
	if err != nil || dir == "" {
		return "", err
	}
	return dir, s.AddFolder(dir)
}

// AddFolder adds a folder to the library and scans it in the background.
func (s *LibraryService) AddFolder(dir string) error {
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if err := s.lib.AddFolder(dir); err != nil {
		return err
	}
	if s.watcher != nil {
		s.watcher.AddFolder(dir)
	}
	emit(EventLibraryChanged, nil)
	s.runScan(func(ctx context.Context, p func(library.Progress)) error {
		return s.lib.ScanFolder(ctx, dir, p)
	})
	return nil
}

// RemoveFolder drops a folder and its tracks from the library (files are untouched).
func (s *LibraryService) RemoveFolder(dir string) error {
	if s.watcher != nil {
		s.watcher.RemoveFolder(dir)
	}
	if err := s.lib.RemoveFolder(dir); err != nil {
		return err
	}
	emit(EventLibraryChanged, nil)
	return nil
}

// Rescan re-indexes every folder in the background.
func (s *LibraryService) Rescan() {
	s.runScan(s.lib.Scan)
}

// ScanStatus returns the current scan progress.
func (s *LibraryService) ScanStatus() library.Progress {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.progress
}

// Count returns the number of tracks in the library.
func (s *LibraryService) Count() (int, error) { return s.lib.Count() }

// Tracks returns tracks matching search (all words must match title, artist or album).
func (s *LibraryService) Tracks(search string) ([]library.Track, error) {
	return s.lib.Tracks(s.ctx, search)
}

// Artists lists the artists.
func (s *LibraryService) Artists() ([]library.Artist, error) { return s.lib.Artists(s.ctx) }

// Albums lists albums, all of them or one artist's.
func (s *LibraryService) Albums(artist string) ([]library.Album, error) {
	return s.lib.Albums(s.ctx, artist)
}

// ArtistTracks returns an artist's tracks.
func (s *LibraryService) ArtistTracks(artist string) ([]library.Track, error) {
	return s.lib.ArtistTracks(s.ctx, artist)
}

// AlbumTracks returns an album's tracks.
func (s *LibraryService) AlbumTracks(artist, album string) ([]library.Track, error) {
	return s.lib.AlbumTracks(s.ctx, artist, album)
}

// FavoritePaths lists the starred paths.
func (s *LibraryService) FavoritePaths() ([]string, error) { return s.lib.FavoritePaths() }

// SetFavorites stars (on) or unstars songs, in one go.
func (s *LibraryService) SetFavorites(paths []string, on bool) error {
	if err := s.lib.SetFavorites(paths, on); err != nil {
		return err
	}
	emit(EventFavorites, nil)
	return nil
}

// Favorites returns the starred songs in the library, newest star first.
func (s *LibraryService) Favorites() ([]library.Track, error) { return s.lib.FavoriteTracks(s.ctx) }

// Gains returns the songs' volume adjustments in dB, by path.
func (s *LibraryService) Gains() (map[string]float64, error) { return s.lib.Gains() }

// SetGain sets the volume adjustment of songs to db (0: normal). It applies
// at once if one of them is playing.
func (s *LibraryService) SetGain(paths []string, db float64) error {
	if err := s.lib.SetGain(paths, db); err != nil {
		return err
	}
	emit(EventGains, nil)
	if s.OnGain != nil {
		s.OnGain(paths)
	}
	return nil
}

// ---- internals ----

// TrackGain gives the player each file's volume adjustment. Not bound to
// the frontend: it is a function value handed to PlayerService.
func TrackGain(s *LibraryService) func(path string) float64 {
	return func(path string) float64 {
		if s.lib == nil {
			return 0 // not open yet; OnGain(nil) catches up
		}
		g, err := s.lib.Gain(path)
		if err != nil {
			slog.Warn("reading volume adjustment", "err", err)
		}
		return g
	}
}

// RecordDuration stores a duration learned during playback. Not bound to
// the frontend: it is a function value handed to PlayerService.
func RecordDuration(s *LibraryService) func(path string, d float64) {
	return func(path string, d float64) {
		if s.lib != nil && d > 0 {
			if err := s.lib.SetDuration(path, d); err != nil {
				slog.Warn("saving duration", "err", err)
			}
		}
	}
}

func (s *LibraryService) runScan(scan func(context.Context, func(library.Progress)) error) {
	s.mu.Lock()
	s.scans++
	s.mu.Unlock()
	go func() {
		err := scan(s.ctx, s.onProgress)
		s.mu.Lock()
		s.scans--
		if s.scans == 0 {
			s.progress.Running = false
		}
		p := s.progress
		s.mu.Unlock()
		if err != nil && s.ctx.Err() == nil {
			slog.Warn("library scan", "err", err)
			emit(EventError, "Library scan failed: "+err.Error())
		}
		emit(EventLibraryScan, p)
		emit(EventLibraryChanged, nil)
	}()
}

func (s *LibraryService) onProgress(p library.Progress) {
	s.mu.Lock()
	// keep "running" true while queued scans remain
	p.Running = p.Running || s.scans > 0
	s.progress = p
	// let the views fill in during long scans
	refresh := p.Done > 0 && time.Since(s.lastChanged) > 3*time.Second
	if refresh {
		s.lastChanged = time.Now()
	}
	s.mu.Unlock()
	emit(EventLibraryScan, p)
	if refresh {
		emit(EventLibraryChanged, nil)
	}
}

// changed is called by the watcher after it indexed something.
func (s *LibraryService) changed() { emit(EventLibraryChanged, nil) }

func init() {
	application.RegisterEvent[library.Progress](EventLibraryScan)
	application.RegisterEvent[application.Void](EventLibraryChanged)
	application.RegisterEvent[application.Void](EventFavorites)
	application.RegisterEvent[application.Void](EventGains)
}
