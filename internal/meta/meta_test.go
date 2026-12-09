package meta

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIsAudio(t *testing.T) {
	for p, want := range map[string]bool{
		"a.mp3": true, "B.MP3": true, "c.flac": true, "d.Opus": true, "e.m4a": true,
		"f.txt": false, "g.jpg": false, "noext": false,
	} {
		if got := IsAudio(p); got != want {
			t.Errorf("IsAudio(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestExpandAndFallbackTitle(t *testing.T) {
	dir := t.TempDir()
	files := []string{"b/02 two.flac", "b/01 one.mp3", "cover.jpg", "a/x.ogg", "notes.txt"}
	for _, f := range files {
		p := filepath.Join(dir, f)
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("not really audio"), 0o644)
	}
	single := filepath.Join(dir, "b/01 one.mp3")
	got := Expand([]string{single, dir, filepath.Join(dir, "missing.mp3")})
	want := []string{
		single,
		filepath.Join(dir, "a/x.ogg"),
		filepath.Join(dir, "b/01 one.mp3"),
		filepath.Join(dir, "b/02 two.flac"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Expand:\n got %v\nwant %v", got, want)
	}
	// untagged file: title falls back to the file name
	if tr := Track(single); tr.Title != "01 one" || tr.Path != single {
		t.Fatalf("Track fallback = %+v", tr)
	}
}
