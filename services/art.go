package services

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"katmusic/internal/meta"
)

// ArtMiddleware serves cover art at /art?path=<audio file>: the embedded
// picture, else cover/folder.jpg|png next to the file. Only audio files are
// accepted, so it can't be used to read arbitrary files.
func ArtMiddleware() application.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/art" {
				next.ServeHTTP(w, r)
				return
			}
			serveArt(w, r, r.URL.Query().Get("path"))
		})
	}
}

// serveArt writes the cover art for the audio file at path: the embedded
// picture, else a cover image in its folder, else 404.
func serveArt(w http.ResponseWriter, r *http.Request, path string) {
	if path == "" || !filepath.IsAbs(path) || !meta.IsAudio(path) {
		http.NotFound(w, r)
		return
	}
	if t := meta.ReadWithArt(path); t.Picture != nil && len(t.Picture.Data) > 0 {
		mime := t.Picture.MIMEType
		if mime == "" || !strings.HasPrefix(mime, "image/") {
			mime = http.DetectContentType(t.Picture.Data)
		}
		w.Header().Set("Content-Type", mime)
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(t.Picture.Data)
		return
	}
	if p := coverFile(filepath.Dir(path)); p != "" {
		w.Header().Set("Cache-Control", "max-age=3600")
		http.ServeFile(w, r, p)
		return
	}
	http.NotFound(w, r)
}

// coverFile returns a cover image in dir (cover.jpg, folder.png, ...), or "".
func coverFile(dir string) string {
	for _, name := range []string{"cover.jpg", "cover.png", "folder.jpg", "folder.png", "Cover.jpg", "Folder.jpg", "front.jpg"} {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
