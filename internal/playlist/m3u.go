// Package playlist reads and writes M3U / M3U8 playlist files.
package playlist

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Entry is one line of a playlist.
type Entry struct {
	Path     string  // absolute local path, or a URL for remote entries
	Title    string  // from #EXTINF, may be empty
	Artist   string  // from #EXTINF "Artist - Title", may be empty
	Duration float64 // from #EXTINF, 0 if unknown
	Remote   bool    // http(s) and other non-file URLs
}

// Read parses an M3U/M3U8 playlist. Relative paths are resolved against
// baseDir (the playlist's folder). Non-UTF-8 files (classic .m3u is often
// Windows-1252) are decoded as Windows-1252.
func Read(r io.Reader, baseDir string) ([]Entry, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // UTF-8 BOM
	if !utf8.Valid(data) {
		if dec, err := charmap.Windows1252.NewDecoder().Bytes(data); err == nil {
			data = dec
		}
	}

	var out []Entry
	var pending *Entry // info from the last #EXTINF
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "#EXTINF:"):
			e := parseExtinf(strings.TrimPrefix(line, "#EXTINF:"))
			pending = &e
			continue
		case strings.HasPrefix(line, "#"):
			continue // #EXTM3U and other directives
		}
		e := Entry{}
		if pending != nil {
			e = *pending
			pending = nil
		}
		e.Path, e.Remote = resolve(line, baseDir)
		if e.Path != "" {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// parseExtinf reads `123,Artist - Title` (attributes like tvg-id="" before
// the comma are ignored).
func parseExtinf(s string) Entry {
	var e Entry
	durPart, title, found := strings.Cut(s, ",")
	if !found {
		return e
	}
	if f := strings.Fields(durPart); len(f) > 0 {
		if d, err := strconv.ParseFloat(f[0], 64); err == nil && d > 0 {
			e.Duration = d
		}
	}
	title = strings.TrimSpace(title)
	if artist, t, ok := strings.Cut(title, " - "); ok {
		e.Artist, e.Title = strings.TrimSpace(artist), strings.TrimSpace(t)
	} else {
		e.Title = title
	}
	return e
}

// resolve turns a playlist line into an absolute path (or keeps a URL).
func resolve(line, baseDir string) (string, bool) {
	if u, err := url.Parse(line); err == nil && len(u.Scheme) > 1 {
		if u.Scheme != "file" {
			return line, true
		}
		p := u.Path
		if runtime.GOOS == "windows" {
			// file:///C:/Music/x.mp3 → C:\Music\x.mp3
			p = strings.TrimPrefix(p, "/")
		}
		return filepath.Clean(filepath.FromSlash(p)), false
	}
	p := line
	if runtime.GOOS != "windows" {
		// playlists made on Windows use backslashes
		p = strings.ReplaceAll(p, `\`, "/")
	}
	p = filepath.FromSlash(p)
	if !filepath.IsAbs(p) {
		p = filepath.Join(baseDir, p)
	}
	return filepath.Clean(p), false
}

// Write writes an extended M3U playlist (UTF-8, so save it as .m3u8 or .m3u).
// Paths inside baseDir are written relative to it, so the playlist keeps
// working when the folder moves together with the music.
func Write(w io.Writer, entries []Entry, baseDir string) error {
	bw := bufio.NewWriter(w)
	fmt.Fprintln(bw, "#EXTM3U")
	for _, e := range entries {
		dur := -1
		if e.Duration > 0 {
			dur = int(e.Duration + 0.5)
		}
		name := e.Title
		if e.Artist != "" {
			name = e.Artist + " - " + e.Title
		}
		name = strings.NewReplacer("\r", " ", "\n", " ").Replace(name)
		fmt.Fprintf(bw, "#EXTINF:%d,%s\n", dur, name)
		fmt.Fprintln(bw, relPath(e.Path, baseDir, e.Remote))
	}
	return bw.Flush()
}

func relPath(path, baseDir string, remote bool) string {
	if remote || baseDir == "" {
		return path
	}
	if rel, err := filepath.Rel(baseDir, path); err == nil && !strings.HasPrefix(rel, "..") {
		return rel
	}
	return path
}
