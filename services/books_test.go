package services

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"katmusic/internal/library"
	"katmusic/internal/player"
	"katmusic/internal/queue"
)

// A book service on a silent player and a scratch library with two books:
// "Single.m4b" (6 s; Opening 0–2, Middle 2–4.5, Ending 4.5–6) and "Multi",
// two copies of the same as MP3s with ID3 chapters (12 s, 6 chapters).
func bookRig(t *testing.T) (*BookService, *PlayerService, map[string]int64) {
	t.Helper()
	td := filepath.Join("..", "internal", "player", "testdata")
	root := t.TempDir()
	cp := func(src, dst string) {
		b, err := os.ReadFile(filepath.Join(td, src))
		if err != nil {
			t.Fatal(err)
		}
		os.MkdirAll(filepath.Dir(dst), 0o755)
		if err := os.WriteFile(dst, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cp("chapters.m4b", filepath.Join(root, "Single.m4b"))
	cp("chapters.mp3", filepath.Join(root, "Multi", "a.mp3"))
	cp("chapters.mp3", filepath.Join(root, "Multi", "b.mp3"))

	db, err := library.Open(filepath.Join(t.TempDir(), "lib.db"))
	if err != nil {
		t.Fatal(err)
	}
	lib := library.New(db)
	t.Cleanup(func() { lib.Close() })

	ps := &PlayerService{q: queue.New()}
	p, err := player.NewSilent(player.Callbacks{OnEnded: func() { go ps.advance(true) }})
	if err != nil {
		t.Skipf("libmpv unavailable: %v", err)
	}
	ps.p = p
	b := &BookService{ps: ps, lib: lib, ctx: context.Background()}
	AttachBooks(ps, b)
	t.Cleanup(func() {
		ps.CancelSleep()
		p.Close()
		b.proberMu.Lock()
		if b.prober != nil {
			b.prober.Close()
		}
		b.proberMu.Unlock()
	})

	if err := lib.AddBookFolder(root); err != nil {
		t.Fatal(err)
	}
	if err := lib.ScanBooks(context.Background(), b.probe, nil); err != nil {
		t.Fatal(err)
	}
	all, _ := lib.Books(library.BooksAll, "")
	ids := map[string]int64{}
	for _, bk := range all {
		ids[bk.Title] = bk.ID
	}
	if len(ids) != 2 {
		t.Fatalf("books: %+v", all)
	}
	return b, ps, ids
}

// where returns (file, position) once the player has caught up.
func at(t *testing.T, b *BookService, file int, pos float64) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Second)
	var f int
	var p float64
	for time.Now().Before(deadline) {
		var ok bool
		_, f, p, ok = b.where()
		st := b.ps.p.Status()
		if ok && f == file && math.Abs(p-pos) < 0.6 && !st.Idle && math.Abs(b.ps.p.Position()-p) < 0.6 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("at file %d %.2f s, want file %d ~%.2f s", f, p, file, pos)
}

func TestBookNavigation(t *testing.T) {
	b, ps, ids := bookRig(t)
	multi := ids["Multi"]
	d, err := b.Book(multi)
	if err != nil || len(d.ChapterList) != 6 || len(d.FileList) != 2 {
		t.Fatalf("Multi: %+v %v", d, err)
	}

	if err := b.PlayChapter(multi, 2); err != nil { // file 0, "Ending" at 4.5
		t.Fatal(err)
	}
	if ps.context() != bookContext(multi) {
		t.Fatalf("context %q", ps.context())
	}
	at(t, b, 0, 4.6)
	ps.Pause()
	if err := ps.SeekBy(3); err != nil { // across the file boundary
		t.Fatal(err)
	}
	at(t, b, 1, 1.5)
	if err := ps.Next(); err != nil { // file 1 "Middle"
		t.Fatal(err)
	}
	at(t, b, 1, 2)
	if err := ps.Prev(); err != nil { // just started Middle: back to Opening
		t.Fatal(err)
	}
	at(t, b, 1, 0)
	if err := ps.SeekBy(-1); err != nil { // back into file 0
		t.Fatal(err)
	}
	at(t, b, 0, 5)
	if err := ps.Prev(); err != nil { // 0.5 s into Ending: previous chapter
		t.Fatal(err)
	}
	at(t, b, 0, 2)

	// speed is per book and saved with the position
	if err := b.SetSpeed(multi, 1.5); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "speed", func() bool { return ps.p.Status().Speed == 1.5 })
	b.save()
	d, _ = b.Book(multi)
	if p := d.Progress; p.FilePos != 0 || math.Abs(p.Position-2) > 0.6 || p.Speed != 1.5 {
		t.Errorf("saved progress %+v", p)
	}

	// music takes over: progress saved, speed back to normal, book forgotten
	music := filepath.Join("..", "internal", "meta", "testdata", "cbr.mp3")
	if err := ps.PlayTracks([]queue.Track{{Path: music, Title: "song"}}, 0); err != nil {
		t.Fatal(err)
	}
	if ps.context() != "" || b.Current() != 0 {
		t.Errorf("still in the book: ctx=%q current=%d", ps.context(), b.Current())
	}
	waitFor(t, "normal speed", func() bool { return ps.p.Status().Speed == 1 })
	if snap := ps.q.Snapshot(); len(snap.Tracks) != 1 || snap.Tracks[0].Path != music {
		t.Errorf("queue after music: %+v", snap.Tracks)
	}

	// and resuming the book picks up where it was, at its speed
	if err := b.Play(multi); err != nil {
		t.Fatal(err)
	}
	at(t, b, 0, 2)
	waitFor(t, "book speed", func() bool { return ps.p.Status().Speed == 1.5 })
}

// "End of chapter" for a chapter inside a file pauses at the chapter's end.
func TestSleepAtChapterEndInsideFile(t *testing.T) {
	b, ps, ids := bookRig(t)
	if err := b.PlayChapter(ids["Chapter Test"], 0); err != nil { // Opening, 0–2 s
		t.Fatal(err)
	}
	at(t, b, 0, 0.2)
	ps.SleepAtEnd()
	waitFor(t, "pause", func() bool { return ps.p.Status().Paused })
	if pos := ps.p.Position(); pos < 1.6 || pos > 2.4 {
		t.Errorf("paused at %.2f s, want at the chapter's end (2 s)", pos)
	}
}

// The last file ending marks the book finished.
func TestBookFinishes(t *testing.T) {
	b, ps, ids := bookRig(t)
	id := ids["Chapter Test"]
	if err := b.PlayChapter(id, 2); err != nil { // Ending, 4.5–6 s
		t.Fatal(err)
	}
	waitFor(t, "the end", func() bool {
		d, _ := b.Book(id)
		return d.Progress.Finished
	})
	if !ps.p.Status().Idle {
		t.Error("still playing after the end")
	}
}

// Play on a book that just finished starts it again from the beginning, not
// at its last file.
func TestPlayFinishedBookRestarts(t *testing.T) {
	b, _, ids := bookRig(t)
	id := ids["Multi"]
	if err := b.PlayChapter(id, 5); err != nil { // last chapter of the last file
		t.Fatal(err)
	}
	waitFor(t, "the end", func() bool {
		d, _ := b.Book(id)
		return d.Progress.Finished
	})
	if err := b.Play(id); err != nil {
		t.Fatal(err)
	}
	at(t, b, 0, 0)
}
