package services

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/library"
	"katmusic/internal/meta"
	"katmusic/internal/playlist"
	"katmusic/internal/queue"
)

// EventPlaylists is sent when any playlist changes; data is the playlist id
// (0 when several or the list itself changed).
const EventPlaylists = "playlists:changed"

// PlaylistService manages playlists. It shares the library's database, so it
// must be registered after LibraryService (services start in order).
type PlaylistService struct {
	libSvc    *LibraryService
	playerSvc *PlayerService
}

// NewPlaylistService creates the service.
func NewPlaylistService(lib *LibraryService, player *PlayerService) *PlaylistService {
	return &PlaylistService{libSvc: lib, playerSvc: player}
}

func (s *PlaylistService) lib() *library.Library { return s.libSvc.lib }

// List returns all playlists.
func (s *PlaylistService) List() ([]library.Playlist, error) {
	return s.lib().Playlists(s.libSvc.ctx)
}

// Create makes an empty playlist and returns its id.
func (s *PlaylistService) Create(name string) (int64, error) {
	id, err := s.lib().CreatePlaylist(name)
	if err == nil {
		emit(EventPlaylists, id)
	}
	return id, err
}

// CreateWith makes a playlist holding tracks and returns its id.
func (s *PlaylistService) CreateWith(name string, tracks []queue.Track) (int64, error) {
	id, err := s.lib().CreatePlaylist(name)
	if err != nil {
		return 0, err
	}
	if err := s.lib().SetPlaylistItems(id, toItems(tracks)); err != nil {
		return 0, err
	}
	emit(EventPlaylists, id)
	return id, nil
}

// SaveQueue saves the current queue as a new playlist.
func (s *PlaylistService) SaveQueue(name string) (int64, error) {
	snap := s.playerSvc.GetQueue()
	if len(snap.Tracks) == 0 {
		return 0, errors.New("the queue is empty")
	}
	return s.CreateWith(name, snap.Tracks)
}

// Rename renames a playlist.
func (s *PlaylistService) Rename(id int64, name string) error {
	return s.changed(id, s.lib().RenamePlaylist(id, name))
}

// Delete removes a playlist (the music files are untouched).
func (s *PlaylistService) Delete(id int64) error {
	return s.changed(0, s.lib().DeletePlaylist(id))
}

// Items returns a playlist's tracks in order.
func (s *PlaylistService) Items(id int64) ([]library.Item, error) {
	return s.lib().PlaylistItems(s.libSvc.ctx, id)
}

// Add appends tracks to a playlist.
func (s *PlaylistService) Add(id int64, tracks []queue.Track) error {
	return s.changed(id, s.lib().AddToPlaylist(id, toItems(tracks)))
}

// Remove deletes the entries at the given positions.
func (s *PlaylistService) Remove(id int64, positions []int) error {
	return s.changed(id, s.lib().RemoveFromPlaylist(id, positions))
}

// Move moves the entry at from to index to.
func (s *PlaylistService) Move(id int64, from, to int) error {
	return s.changed(id, s.lib().MovePlaylistItem(id, from, to))
}

// Play replaces the queue with the playlist and starts at index start.
func (s *PlaylistService) Play(id int64, start int) error {
	items, err := s.Items(id)
	if err != nil {
		return err
	}
	return s.playerSvc.PlayTracks(toTracks(items), start)
}

// Enqueue appends the playlist to the queue.
func (s *PlaylistService) Enqueue(id int64) error {
	items, err := s.Items(id)
	if err != nil {
		return err
	}
	return s.playerSvc.EnqueueTracks(toTracks(items))
}

// Import asks for .m3u/.m3u8 files and imports each as a playlist.
// It returns the id of the last one imported (0 if cancelled).
func (s *PlaylistService) Import() (int64, error) {
	files, err := application.Get().Dialog.OpenFile().
		SetTitle("Import playlist").
		CanChooseFiles(true).
		AddFilter("Playlists", "*.m3u;*.m3u8").
		PromptForMultipleSelection()
	if err != nil || len(files) == 0 {
		return 0, err
	}
	var last int64
	for _, f := range files {
		if last, err = s.ImportFile(f); err != nil {
			return last, err
		}
	}
	return last, nil
}

// ImportFile imports one playlist file, named after the file.
func (s *PlaylistService) ImportFile(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	entries, err := playlist.Read(f, filepath.Dir(path))
	f.Close()
	if err != nil {
		return 0, fmt.Errorf("reading %s: %w", filepath.Base(path), err)
	}
	items := make([]library.Item, 0, len(entries))
	for _, e := range entries {
		it := library.Item{Path: e.Path, Title: e.Title, Artist: e.Artist, Duration: e.Duration}
		if !e.Remote {
			if _, err := os.Stat(e.Path); err == nil {
				// the file's own tags beat the playlist's #EXTINF text
				t := meta.Read(e.Path)
				it.Title, it.Album = t.Title, t.Album
				if t.Artist != "" {
					it.Artist = t.Artist
				}
			}
		}
		if it.Title == "" {
			base := filepath.Base(e.Path)
			it.Title = strings.TrimSuffix(base, filepath.Ext(base))
		}
		items = append(items, it)
	}
	name := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	id, err := s.lib().CreatePlaylist(name)
	if err != nil {
		return 0, err
	}
	if err := s.lib().SetPlaylistItems(id, items); err != nil {
		return 0, err
	}
	emit(EventPlaylists, id)
	return id, nil
}

// Export asks where to save the playlist and writes it as M3U8.
// Returns the saved path ("" if cancelled).
func (s *PlaylistService) Export(id int64) (string, error) {
	name, err := s.lib().PlaylistName(id)
	if err != nil {
		return "", err
	}
	path, err := application.Get().Dialog.SaveFile().
		SetFilename(safeFilename(name)+".m3u8").
		AddFilter("M3U8 playlist", "*.m3u8").
		AddFilter("M3U playlist", "*.m3u").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	if ext := strings.ToLower(filepath.Ext(path)); ext != ".m3u" && ext != ".m3u8" {
		path += ".m3u8"
	}
	return path, s.ExportFile(id, path)
}

// ExportFile writes a playlist to path.
func (s *PlaylistService) ExportFile(id int64, path string) error {
	items, err := s.Items(id)
	if err != nil {
		return err
	}
	entries := make([]playlist.Entry, len(items))
	for i, it := range items {
		entries[i] = playlist.Entry{Path: it.Path, Title: it.Title, Artist: it.Artist,
			Duration: it.Duration, Remote: strings.Contains(it.Path, "://")}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := playlist.Write(f, entries, filepath.Dir(path)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func (s *PlaylistService) changed(id int64, err error) error {
	if err == nil {
		emit(EventPlaylists, id)
	}
	return err
}

// IsPlaylistFile reports whether path looks like an M3U playlist.
func IsPlaylistFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".m3u" || ext == ".m3u8"
}

func toItems(tracks []queue.Track) []library.Item {
	items := make([]library.Item, len(tracks))
	for i, t := range tracks {
		items[i] = library.Item{Path: t.Path, Title: t.Title, Artist: t.Artist, Album: t.Album, Duration: t.Duration}
	}
	return items
}

func toTracks(items []library.Item) []queue.Track {
	tracks := make([]queue.Track, len(items))
	for i, it := range items {
		tracks[i] = queue.Track{Path: it.Path, Title: it.Title, Artist: it.Artist, Album: it.Album, Duration: it.Duration}
	}
	return tracks
}

func safeFilename(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"/\|?*`, r) || r < 32 {
			return '_'
		}
		return r
	}, name)
}

func init() {
	application.RegisterEvent[int64](EventPlaylists)
}
