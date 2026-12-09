// Package meta reads tags from audio files and decides which files are audio.
package meta

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/dhowden/tag"

	"katmusic/internal/queue"
)

// Extensions lists the audio file extensions katMusic picks up (lower case, with dot).
var Extensions = []string{
	".mp3", ".flac", ".ogg", ".oga", ".opus", ".m4a", ".m4b", ".mp4", ".aac",
	".wav", ".wma", ".aiff", ".aif", ".ape", ".wv", ".mka",
}

var extSet = func() map[string]bool {
	m := make(map[string]bool, len(Extensions))
	for _, e := range Extensions {
		m[e] = true
	}
	return m
}()

// IsAudio reports whether path has a supported audio extension.
func IsAudio(path string) bool {
	return extSet[strings.ToLower(filepath.Ext(path))]
}

// DialogPattern returns the extensions as a "*.mp3;*.flac;..." filter pattern.
func DialogPattern() string {
	parts := make([]string, len(Extensions))
	for i, e := range Extensions {
		parts[i] = "*" + e
	}
	return strings.Join(parts, ";")
}

// Tags holds what we read from a file. Picture is only filled by ReadWithArt.
type Tags struct {
	Title, Artist, Album, AlbumArtist, Genre string
	Year, TrackNo, DiscNo                    int
	Duration                                 float64 // seconds, 0 if unknown; set by Read
	Picture                                  *tag.Picture
}

// Read returns the tags of path. A file without readable tags still gets a
// title (its file name) so it can be shown and played.
func Read(path string) Tags {
	t := readTags(path)
	t.Picture = nil
	t.Duration = Duration(path)
	return t
}

// ReadWithArt is Read plus the embedded picture, if any.
func ReadWithArt(path string) Tags { return readTags(path) }

func readTags(path string) Tags {
	var t Tags
	if f, err := os.Open(path); err == nil {
		if m, err := tag.ReadFrom(f); err == nil {
			t.Title = strings.TrimSpace(m.Title())
			t.Artist = strings.TrimSpace(m.Artist())
			t.Album = strings.TrimSpace(m.Album())
			t.AlbumArtist = strings.TrimSpace(m.AlbumArtist())
			t.Genre = strings.TrimSpace(m.Genre())
			t.Year = m.Year()
			t.TrackNo, _ = m.Track()
			t.DiscNo, _ = m.Disc()
			t.Picture = m.Picture()
		}
		f.Close()
	}
	if t.Title == "" {
		base := filepath.Base(path)
		t.Title = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return t
}

// Track builds a queue entry for path.
func Track(path string) queue.Track {
	t := Read(path)
	return queue.Track{Path: path, Title: t.Title, Artist: t.Artist, Album: t.Album, Duration: t.Duration}
}

// Expand turns a mix of files and directories into a sorted list of audio
// files: directories are walked recursively, non-audio files are dropped.
func Expand(paths []string) []string {
	var out []string
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			if IsAudio(p) {
				out = append(out, p)
			}
			continue
		}
		var found []string
		filepath.WalkDir(p, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && IsAudio(path) {
				found = append(found, path)
			}
			return nil
		})
		// WalkDir visits in lexical order, which keeps albums together
		out = append(out, found...)
	}
	return out
}
