package services

import (
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
// manager, "Open with"): music replaces the queue and plays; playlist files
// are imported, and played when nothing else was opened.
func OpenPaths(paths []string, player *PlayerService, playlists *PlaylistService) {
	var music []string
	var imported []int64
	for _, p := range paths {
		if IsPlaylistFile(p) {
			id, err := playlists.ImportFile(p)
			if err != nil {
				slog.Warn("import opened playlist", "path", p, "err", err)
				continue
			}
			imported = append(imported, id)
		} else {
			music = append(music, p)
		}
	}
	var err error
	switch {
	case len(music) > 0:
		err = player.PlayPaths(music, 0)
	case len(imported) > 0:
		err = playlists.Play(imported[0], 0)
	}
	if err != nil {
		slog.Warn("open files", "err", err)
	}
}
