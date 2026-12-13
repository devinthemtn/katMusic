package services

import (
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"katmusic/internal/playlist"
)

// PathsFromArgs turns command-line arguments (without the program name) into
// absolute paths of files and folders that exist. It accepts plain paths,
// relative to wd, and file:// URIs, which desktop launchers pass for %U.
// Flags and anything that doesn't exist are skipped.
func PathsFromArgs(args []string, wd string) []string {
	var out []string
	for _, a := range args {
		if a == "" || strings.HasPrefix(a, "-") {
			continue
		}
		p := a
		if u, err := url.Parse(a); err == nil && u.Scheme == "file" {
			up := u.Path
			// file:///C:/Music/x.mp3 has the path "/C:/Music/x.mp3"
			if runtime.GOOS == "windows" && len(up) >= 3 && up[0] == '/' && up[2] == ':' {
				up = up[1:]
			}
			p = filepath.FromSlash(up)
			if len(p) > 2 && p[0] == '\\' && p[2] == ':' { // \C:\x on Windows
				p = p[1:]
			}
		}
		if !filepath.IsAbs(p) && wd != "" {
			p = filepath.Join(wd, p)
		}
		if _, err := os.Stat(p); err != nil {
			continue
		}
		out = append(out, filepath.Clean(p))
	}
	return out
}

// OpenPaths handles files opened from outside the app (command line, file
// manager, "Open with"): they replace the queue and play. A playlist file
// plays its tracks, in its order, without being imported, so opening the
// same .m3u again doesn't add another copy to the sidebar. (Dropping one on
// the window, or Import, adds it.)
func OpenPaths(paths []string, player *PlayerService) {
	var music []string
	for _, p := range paths {
		if !IsPlaylistFile(p) {
			music = append(music, p)
			continue
		}
		tracks, err := playlistTracks(p)
		if err != nil {
			slog.Warn("open playlist", "path", p, "err", err)
			continue
		}
		music = append(music, tracks...)
	}
	if len(music) == 0 {
		return
	}
	if err := player.PlayPaths(music, 0); err != nil {
		slog.Warn("open files", "err", err)
	}
}

// playlistTracks returns the local files a playlist lists, in order.
// Remote entries are left out: the player plays files.
func playlistTracks(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	entries, err := playlist.Read(f, filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.Remote {
			out = append(out, e.Path)
		}
	}
	return out, nil
}

// OpenBatcher gathers paths opened in quick succession and hands them on as
// one batch. Explorer starts katMusic once per selected file, so "Open with"
// on five files arrives as five separate launches; without this each would
// replace the queue and only the last file would be left.
type OpenBatcher struct {
	delay time.Duration
	open  func([]string)

	mu      sync.Mutex
	pending []string
	timer   *time.Timer
}

// NewOpenBatcher calls open with everything added, sorted by path, once
// delay has passed without another Add.
func NewOpenBatcher(delay time.Duration, open func([]string)) *OpenBatcher {
	return &OpenBatcher{delay: delay, open: open}
}

// Add queues paths for the next batch.
func (b *OpenBatcher) Add(paths []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pending = append(b.pending, paths...)
	if b.timer != nil {
		b.timer.Stop()
	}
	b.timer = time.AfterFunc(b.delay, b.flush)
}

func (b *OpenBatcher) flush() {
	b.mu.Lock()
	paths := b.pending
	b.pending, b.timer = nil, nil
	b.mu.Unlock()
	if len(paths) == 0 {
		return
	}
	sort.Strings(paths)
	// the same file can arrive twice (a double-click while starting up)
	out := paths[:1]
	for _, p := range paths[1:] {
		if p != out[len(out)-1] {
			out = append(out, p)
		}
	}
	b.open(out)
}
