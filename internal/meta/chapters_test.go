package meta

import (
	"path/filepath"
	"testing"
)

func TestHasID3Chapters(t *testing.T) {
	if !HasID3Chapters(filepath.Join("..", "player", "testdata", "chapters.mp3")) {
		t.Error("chapters.mp3: no chapters found")
	}
	for _, f := range []string{"cbr.mp3", "vbr.mp3", "clip.flac", "missing.mp3"} {
		if HasID3Chapters(filepath.Join("testdata", f)) {
			t.Errorf("%s: chapters reported", f)
		}
	}
}
