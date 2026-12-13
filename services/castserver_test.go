package services

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCastServer(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "my song.mp3")
	if err := os.WriteFile(song, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := startCastServer("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer srv.close()

	u, cover := srv.trackURL(song)
	if u2, _ := srv.trackURL(song); u2 != u {
		t.Errorf("a path's URL changed: %s, then %s", u, u2)
	}
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Range", "bytes=3-5")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "345" || resp.Header.Get("Content-Type") != "audio/mpeg" {
		t.Errorf("range: %d %q %s; want 206 \"345\" audio/mpeg", resp.StatusCode, body, resp.Header.Get("Content-Type"))
	}

	// an unknown token, or a path tried directly, gets nothing
	for _, bad := range []string{
		srv.base + "/t/0000/x.mp3",
		strings.Replace(u, "/t/", "/t/../", 1),
		srv.base + "/t/" + filepath.ToSlash(song),
	} {
		resp, err := http.Get(bad)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent {
			t.Errorf("%s served a file", bad)
		}
	}

	resp, err = http.Get(cover) // no art: 404, not a crash
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("cover without art: %d, want 404", resp.StatusCode)
	}
}

func TestCastContentType(t *testing.T) {
	for path, want := range map[string]string{
		"/a/b.MP3": "audio/mpeg", "/a/b.flac": "audio/flac", "/a/b.m4b": "audio/mp4", "/a/b.opus": "audio/ogg",
	} {
		if got, err := castContentType(path); err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", path, got, err, want)
		}
	}
	for _, path := range []string{"/a/b.wma", "/a/b.ape", "/a/b.wv"} {
		if _, err := castContentType(path); err == nil {
			t.Errorf("%s: want an error", path)
		}
	}
}
