package library

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
)

func titles(items []Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Title
	}
	return out
}

func TestPlaylistCRUD(t *testing.T) {
	ctx := context.Background()
	l := newLib(t)
	music := t.TempDir()
	indexed := filepath.Join(music, "in.mp3")
	writeMP3(t, indexed, song("Library Title", "Lib Artist", "Lib Album", "1"))
	l.AddFolder(music)
	l.Scan(ctx, nil)

	id, err := l.CreatePlaylist("  Road trip ")
	if err != nil {
		t.Fatal(err)
	}
	err = l.AddToPlaylist(id, []Item{
		{Path: indexed, Title: "stale title"},
		{Path: "/outside/a.mp3", Title: "A", Duration: 10},
		{Path: "/outside/b.mp3", Title: "B", Duration: 20},
		{Path: "/outside/c.mp3", Title: "C"},
	})
	if err != nil {
		t.Fatal(err)
	}
	items, _ := l.PlaylistItems(ctx, id)
	// library tags win over the stored copy
	if items[0].Title != "Library Title" || !items[0].InLibrary || items[1].InLibrary {
		t.Fatalf("items %+v", items)
	}

	l.MovePlaylistItem(id, 3, 0) // C to the top
	l.MovePlaylistItem(id, 1, 3) // Library Title to the end
	items, _ = l.PlaylistItems(ctx, id)
	if got := titles(items); !equal(got, []string{"C", "A", "B", "Library Title"}) {
		t.Fatalf("after moves %v", got)
	}
	l.RemoveFromPlaylist(id, []int{0, 2})
	items, _ = l.PlaylistItems(ctx, id)
	if got := titles(items); !equal(got, []string{"A", "Library Title"}) {
		t.Fatalf("after remove %v", got)
	}

	l.RenamePlaylist(id, "Trip")
	lists, _ := l.Playlists(ctx)
	if len(lists) != 1 || lists[0].Name != "Trip" || lists[0].Tracks != 2 || lists[0].Duration != 10 {
		t.Fatalf("playlists %+v", lists)
	}
	if err := l.RenamePlaylist(id, "  "); err == nil {
		t.Fatal("blank rename should fail")
	}

	l.SetPlaylistItems(id, []Item{{Path: "/x.mp3", Title: "X"}})
	items, _ = l.PlaylistItems(ctx, id)
	if got := titles(items); !equal(got, []string{"X"}) {
		t.Fatalf("after set %v", got)
	}

	if err := l.DeletePlaylist(id); err != nil {
		t.Fatal(err)
	}
	if _, err := l.PlaylistItems(ctx, id); !errors.Is(err, ErrNoPlaylist) {
		t.Fatalf("expected ErrNoPlaylist, got %v", err)
	}
	if err := l.AddToPlaylist(id, []Item{{Path: "/y.mp3"}}); !errors.Is(err, ErrNoPlaylist) {
		t.Fatalf("add to deleted playlist: %v", err)
	}
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
