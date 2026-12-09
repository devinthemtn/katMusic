package services

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneArtCache(t *testing.T) {
	dir := t.TempDir()
	old, fresh := filepath.Join(dir, "old.jpg"), filepath.Join(dir, "fresh.jpg")
	for _, f := range []string{old, fresh} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-90 * 24 * time.Hour)
	os.Chtimes(old, past, past)
	pruneArtCache(dir, artCacheMaxAge)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("old cover kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Error("fresh cover removed")
	}
	pruneArtCache(filepath.Join(dir, "missing"), artCacheMaxAge) // no cache yet: no panic
}
