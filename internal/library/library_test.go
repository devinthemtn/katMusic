package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeMP3 writes a file with a minimal ID3v2.3 tag followed by filler bytes.
func writeMP3(t *testing.T, path string, tags map[string]string) {
	t.Helper()
	var frames bytes.Buffer
	for id, val := range tags {
		body := append([]byte{0}, val...) // encoding 0 = ISO-8859-1
		frames.WriteString(id)
		binary.Write(&frames, binary.BigEndian, uint32(len(body)))
		frames.Write([]byte{0, 0})
		frames.Write(body)
	}
	n := frames.Len()
	// tag size is a 28-bit "syncsafe" integer
	size := []byte{byte(n >> 21 & 0x7f), byte(n >> 14 & 0x7f), byte(n >> 7 & 0x7f), byte(n & 0x7f)}
	var b bytes.Buffer
	b.WriteString("ID3")
	b.Write([]byte{3, 0, 0})
	b.Write(size)
	b.Write(frames.Bytes())
	b.Write(make([]byte, 128))
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func song(title, artist, album, track string) map[string]string {
	return map[string]string{"TIT2": title, "TPE1": artist, "TALB": album, "TRCK": track}
}

func newLib(t *testing.T) *Library {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	l := New(db)
	t.Cleanup(func() { l.Close() })
	return l
}

func TestScanIndexesTagsAndSkipsUnchanged(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	writeMP3(t, filepath.Join(music, "A/Alb/02.mp3"), song("Second", "Artist A", "Alb", "2"))
	writeMP3(t, filepath.Join(music, "A/Alb/01.mp3"), song("First", "Artist A", "Alb", "1"))
	writeMP3(t, filepath.Join(music, "B/x.mp3"), song("Other", "Band B", "Live", "1"))
	os.WriteFile(filepath.Join(music, "B/notes.txt"), []byte("hi"), 0o644)
	os.MkdirAll(filepath.Join(music, ".hidden"), 0o755)
	writeMP3(t, filepath.Join(music, ".hidden/h.mp3"), song("Hidden", "H", "H", "1"))

	l := newLib(t)
	if err := l.AddFolder(music); err != nil {
		t.Fatal(err)
	}
	var last Progress
	if err := l.Scan(ctx, func(p Progress) { last = p }); err != nil {
		t.Fatal(err)
	}
	if last.Running || last.Found != 3 || last.Total != 3 || last.Done != 3 {
		t.Fatalf("progress %+v", last)
	}

	tracks, _ := l.Tracks(ctx, "")
	if len(tracks) != 3 {
		t.Fatalf("got %d tracks", len(tracks))
	}
	// album order: Artist A/Alb track 1, track 2, then Band B
	if tracks[0].Title != "First" || tracks[1].Title != "Second" || tracks[2].Artist != "Band B" {
		t.Fatalf("order: %+v", tracks)
	}

	// second scan: nothing to re-read
	l.Scan(ctx, func(p Progress) { last = p })
	if last.Total != 0 {
		t.Fatalf("rescan re-read %d files", last.Total)
	}

	// change one file, delete another
	later := time.Now().Add(2 * time.Second)
	writeMP3(t, filepath.Join(music, "B/x.mp3"), song("Renamed", "Band B", "Live", "1"))
	os.Chtimes(filepath.Join(music, "B/x.mp3"), later, later)
	os.Remove(filepath.Join(music, "A/Alb/02.mp3"))
	l.Scan(ctx, func(p Progress) { last = p })
	if last.Total != 1 || last.Removed != 1 {
		t.Fatalf("progress after change %+v", last)
	}
	tracks, _ = l.Tracks(ctx, "renamed")
	if len(tracks) != 1 {
		t.Fatalf("search after change: %+v", tracks)
	}
}

func TestQueries(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	writeMP3(t, filepath.Join(music, "1.mp3"), song("Song One", "Alpha", "First Album", "1"))
	writeMP3(t, filepath.Join(music, "2.mp3"), song("Song Two", "Alpha", "First Album", "2"))
	writeMP3(t, filepath.Join(music, "3.mp3"), song("100% Pure", "Beta", "Second", "1"))
	l := newLib(t)
	l.AddFolder(music)
	l.Scan(ctx, nil)

	artists, _ := l.Artists(ctx)
	if len(artists) != 2 || artists[0].Name != "Alpha" || artists[0].Tracks != 2 || artists[0].Albums != 1 {
		t.Fatalf("artists %+v", artists)
	}
	albums, _ := l.Albums(ctx, "")
	if len(albums) != 2 || albums[0].Title != "First Album" || albums[0].Tracks != 2 || albums[0].ArtPath == "" {
		t.Fatalf("albums %+v", albums)
	}
	if a, _ := l.Albums(ctx, "beta"); len(a) != 1 || a[0].Title != "Second" {
		t.Fatalf("albums by artist %+v", a)
	}
	if tr, _ := l.AlbumTracks(ctx, "Alpha", "First Album"); len(tr) != 2 || tr[0].TrackNo != 1 {
		t.Fatalf("album tracks %+v", tr)
	}
	if tr, _ := l.ArtistTracks(ctx, "alpha"); len(tr) != 2 {
		t.Fatalf("artist tracks %+v", tr)
	}
	// every word must match somewhere; % is literal
	if tr, _ := l.Tracks(ctx, "alpha two"); len(tr) != 1 || tr[0].Title != "Song Two" {
		t.Fatalf("search %+v", tr)
	}
	if tr, _ := l.Tracks(ctx, "100%"); len(tr) != 1 {
		t.Fatalf("literal %% search %+v", tr)
	}
	if tr, _ := l.Tracks(ctx, "%"); len(tr) != 1 {
		t.Fatalf("%% alone should only match the literal: %+v", tr)
	}
	l.SetDuration(filepath.Join(music, "1.mp3"), 123.4)
	if tr, _ := l.Tracks(ctx, "one"); tr[0].Duration != 123.4 {
		t.Fatalf("duration %+v", tr)
	}
}

func TestNestedFoldersAndRemove(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	writeMP3(t, filepath.Join(sub, "a.mp3"), song("A", "X", "Y", "1"))
	writeMP3(t, filepath.Join(root, "b.mp3"), song("B", "X", "Y", "2"))
	// a sibling whose name shares the prefix must not be treated as inside root
	writeMP3(t, root+"2/c.mp3", song("C", "X", "Y", "3"))
	t.Cleanup(func() { os.RemoveAll(root + "2") })

	l := newLib(t)
	l.AddFolder(sub)
	l.Scan(ctx, nil)
	l.AddFolder(root) // absorbs sub
	l.AddFolder(sub)  // already covered: no-op
	l.AddFolder(root + "2")
	if f, _ := l.Folders(); len(f) != 2 {
		t.Fatalf("folders %v", f)
	}
	l.Scan(ctx, nil)
	if n, _ := l.Count(); n != 3 {
		t.Fatalf("count %d", n)
	}
	l.RemoveFolder(root)
	if n, _ := l.Count(); n != 1 {
		t.Fatalf("count after remove %d (prefix sibling must survive)", n)
	}
}

func TestWatcherPicksUpChanges(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	music := t.TempDir()
	l := newLib(t)
	l.AddFolder(music)
	changed := make(chan struct{}, 10)
	w, err := l.Watch(ctx, func() { changed <- struct{}{} })
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	wait := func(want int) {
		t.Helper()
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			t.Fatal("watcher did not report a change")
		}
		if n, _ := l.Count(); n != want {
			t.Fatalf("count %d, want %d", n, want)
		}
	}

	writeMP3(t, filepath.Join(music, "new.mp3"), song("New", "N", "N", "1"))
	wait(1)

	// a whole new folder with files
	tmp := t.TempDir()
	writeMP3(t, filepath.Join(tmp, "album/1.mp3"), song("One", "N", "M", "1"))
	writeMP3(t, filepath.Join(tmp, "album/2.mp3"), song("Two", "N", "M", "2"))
	if err := os.Rename(filepath.Join(tmp, "album"), filepath.Join(music, "album")); err != nil {
		t.Fatal(err)
	}
	wait(3)

	os.RemoveAll(filepath.Join(music, "album"))
	wait(1)
}

func TestScanReadsDurationsAndBackfillsOnce(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	// a real 1.3 s MP3, and a tag-only file whose length can't be read
	clip, err := os.ReadFile(filepath.Join("..", "meta", "testdata", "cbr.mp3"))
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(music, "real.mp3")
	if err := os.WriteFile(real, clip, 0o644); err != nil {
		t.Fatal(err)
	}
	writeMP3(t, filepath.Join(music, "tagonly.mp3"), song("T", "A", "B", "1"))

	l := newLib(t)
	if err := l.AddFolder(music); err != nil {
		t.Fatal(err)
	}
	scan := func() int {
		total := 0
		if err := l.Scan(ctx, func(p Progress) { total = p.Total }); err != nil {
			t.Fatal(err)
		}
		return total
	}
	duration := func(path string) float64 {
		var d float64
		if err := l.db.QueryRow("SELECT duration FROM tracks WHERE path = ?", path).Scan(&d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	scan()
	if d := duration(real); d < 1.3 || d > 1.4 {
		t.Fatalf("real.mp3 duration %v, want ~1.33", d)
	}

	// a duration learned from playback survives a re-read that finds none
	tagOnly := filepath.Join(music, "tagonly.mp3")
	if err := l.SetDuration(tagOnly, 42); err != nil {
		t.Fatal(err)
	}
	// simulate rows indexed before migration 3
	if _, err := l.db.Exec("UPDATE tracks SET probed = 0, duration = CASE WHEN path = ? THEN 0 ELSE duration END", real); err != nil {
		t.Fatal(err)
	}
	if n := scan(); n != 2 {
		t.Fatalf("backfill re-read %d files, want 2", n)
	}
	if d := duration(real); d < 1.3 {
		t.Fatalf("backfilled duration %v", d)
	}
	if d := duration(tagOnly); d != 42 {
		t.Fatalf("learned duration overwritten: %v", d)
	}
	if n := scan(); n != 0 {
		t.Fatalf("third scan re-read %d files, want 0", n)
	}
}

// A compilation (one folder, several artists, no album artist tag) is one
// album by "Various Artists"; same-named albums by one artist each, in
// other folders, stay separate; an album artist tag wins.
func TestCompilationsAreOneAlbum(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	comp := filepath.Join(music, "Classic Rock Hits")
	writeMP3(t, filepath.Join(comp, "CD1", "01.mp3"), song("Rock 1", "Boston", "Classic Rock Hits", "1"))
	writeMP3(t, filepath.Join(comp, "CD1", "02.mp3"), song("Rock 2", "Bon Jovi", "Classic Rock Hits", "2"))
	writeMP3(t, filepath.Join(comp, "CD2", "01.mp3"), song("Rock 3", "Bread", "Classic Rock Hits", "1"))
	writeMP3(t, filepath.Join(music, "Queen", "1.mp3"), song("Q1", "Queen", "Greatest Hits", "1"))
	writeMP3(t, filepath.Join(music, "Queen", "2.mp3"), song("Q2", "Queen", "Greatest Hits", "2"))
	writeMP3(t, filepath.Join(music, "ABBA", "1.mp3"), song("A1", "ABBA", "Greatest Hits", "1"))
	tagged := song("T1", "Guest", "Duets", "1")
	tagged["TPE2"] = "Star"
	writeMP3(t, filepath.Join(music, "Duets", "1.mp3"), tagged)
	tagged = song("T2", "Other Guest", "Duets", "2")
	tagged["TPE2"] = "Star"
	writeMP3(t, filepath.Join(music, "Duets", "2.mp3"), tagged)
	// a second compilation of the same name, in another folder, joins it:
	// two "Various Artists / Party Mix" cards would share a key
	writeMP3(t, filepath.Join(music, "Party Mix", "1.mp3"), song("P1", "Blondie", "Party Mix", "1"))
	writeMP3(t, filepath.Join(music, "Party Mix", "2.mp3"), song("P2", "Devo", "Party Mix", "2"))
	writeMP3(t, filepath.Join(music, "More", "Party Mix", "1.mp3"), song("P3", "Blur", "Party Mix", "1"))
	writeMP3(t, filepath.Join(music, "More", "Party Mix", "2.mp3"), song("P4", "Oasis", "Party Mix", "2"))
	l := newLib(t)
	l.AddFolder(music)
	l.Scan(ctx, nil)

	albums, err := l.Albums(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, a := range albums {
		got[a.Artist+" / "+a.Title] = a.Tracks
	}
	want := map[string]int{
		"ABBA / Greatest Hits":                  1,
		"Queen / Greatest Hits":                 2,
		"Star / Duets":                          2,
		VariousArtists + " / Classic Rock Hits": 3,
		VariousArtists + " / Party Mix":         4,
	}
	if len(albums) != len(want) {
		t.Fatalf("albums %v, want %v", got, want)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s: %d tracks, want %d (all: %v)", k, got[k], n, got)
		}
	}

	if tr, _ := l.AlbumTracks(ctx, VariousArtists, "classic rock hits"); len(tr) != 3 {
		t.Errorf("compilation tracks: %d, want 3", len(tr))
	}
	if tr, _ := l.AlbumTracks(ctx, "Queen", "Greatest Hits"); len(tr) != 2 {
		t.Errorf("Queen's Greatest Hits: %d tracks, want 2", len(tr))
	}
	// an artist's page lists the compilation they're on, whole
	if a, _ := l.Albums(ctx, "bread"); len(a) != 1 || a[0].Artist != VariousArtists || a[0].Tracks != 3 {
		t.Errorf("albums with Bread: %+v", a)
	}
	if a, _ := l.Albums(ctx, "star"); len(a) != 1 || a[0].Title != "Duets" {
		t.Errorf("albums by Star: %+v", a)
	}
}

// A folder is one album: songs ripped from many albums into one folder are
// one album named after the folder, listed by file name; a "feat." track
// doesn't make an artist's album Various Artists; songs loose in the
// library folder itself still group by tag.
func TestFoldersAreAlbums(t *testing.T) {
	ctx := context.Background()
	music := t.TempDir()
	mix := filepath.Join(music, "Winter Mix")
	writeMP3(t, filepath.Join(mix, "b.mp3"), song("Snow", "Singer A", "Album One", "1"))
	writeMP3(t, filepath.Join(mix, "a.mp3"), song("Ice", "Singer B", "Album Two", "1"))
	writeMP3(t, filepath.Join(mix, "c.mp3"), song("Sleet", "Singer C", "", "5"))
	solo := filepath.Join(music, "Solo (2026) [MP3]")
	writeMP3(t, filepath.Join(solo, "1.mp3"), song("S1", "Solo", "Solo Album", "1"))
	writeMP3(t, filepath.Join(solo, "2.mp3"), song("S2", "Solo", "Solo Album", "2"))
	writeMP3(t, filepath.Join(solo, "3.mp3"), song("S3", "Solo feat. Guest", "Solo Album", "3"))
	writeMP3(t, filepath.Join(music, "loose1.mp3"), song("L1", "Loner", "Loose Album", "1"))
	writeMP3(t, filepath.Join(music, "loose2.mp3"), song("L2", "Loner", "Loose Album", "2"))
	l := newLib(t)
	l.AddFolder(music)
	l.Scan(ctx, nil)

	albums, err := l.Albums(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, a := range albums {
		got[a.Artist+" / "+a.Title] = a.Tracks
	}
	want := map[string]int{
		VariousArtists + " / Winter Mix": 3,
		"Solo / Solo Album":              3,
		"Loner / Loose Album":            2,
	}
	if len(albums) != len(want) {
		t.Fatalf("albums %v, want %v", got, want)
	}
	for k, n := range want {
		if got[k] != n {
			t.Errorf("%s: %d tracks, want %d (all: %v)", k, got[k], n, got)
		}
	}

	tr, _ := l.AlbumTracks(ctx, VariousArtists, "winter mix")
	var titles []string
	for _, x := range tr {
		titles = append(titles, x.Title)
	}
	if strings.Join(titles, ",") != "Ice,Snow,Sleet" {
		t.Errorf("Winter Mix in order %v, want by file name", titles)
	}
	if a, _ := l.Albums(ctx, "Singer B"); len(a) != 1 || a[0].Title != "Winter Mix" {
		t.Errorf("Singer B's albums: %+v", a)
	}
}
