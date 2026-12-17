package library

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestFavorites(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	a := filepath.Join(music, "a.mp3")
	b := filepath.Join(music, "b.mp3")
	writeMP3(t, a, song("Song A", "X", "Alb", "1"))
	writeMP3(t, b, song("Song B", "X", "Alb", "2"))

	l := newLib(t)
	l.AddFolder(music)
	if err := l.Scan(ctx, nil); err != nil {
		t.Fatal(err)
	}

	titles := func() []string {
		tr, err := l.FavoriteTracks(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, x := range tr {
			out = append(out, x.Title)
		}
		return out
	}

	l.SetFavorites([]string{a}, true)
	l.SetFavorites([]string{b, b}, true) // twice is fine
	l.SetFavorites([]string{filepath.Join(music, "gone.mp3")}, true)
	if got := titles(); len(got) != 2 || got[0] != "Song B" || got[1] != "Song A" {
		t.Fatalf("favorites, newest first: %v", got)
	}
	if p, _ := l.FavoritePaths(); len(p) != 3 {
		t.Fatalf("paths: %v", p)
	}

	// a changed file is re-read; the star stays
	later := time.Now().Add(2 * time.Second)
	writeMP3(t, a, song("Song A2", "X", "Alb", "1"))
	os.Chtimes(a, later, later)
	l.Scan(ctx, nil)
	if got := titles(); len(got) != 2 || got[1] != "Song A2" {
		t.Fatalf("after rescan: %v", got)
	}

	l.SetFavorites([]string{b}, false)
	if got := titles(); len(got) != 1 || got[0] != "Song A2" {
		t.Fatalf("after unstar: %v", got)
	}
}
