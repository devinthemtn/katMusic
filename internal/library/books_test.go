package library

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeProber: every file is 100 s long; .m4b files are 600 s with three chapters.
type fakeProber struct{ calls map[string]int }

func (f *fakeProber) probe(path string) (float64, []ChapterMark, error) {
	f.calls[path]++
	if strings.HasSuffix(path, ".m4b") {
		return 600, []ChapterMark{{"Prologue", 0}, {"", 200}, {"Epilogue", 450}}, nil
	}
	return 100, nil, nil
}

func touch(t *testing.T, path string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte("not really audio"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bookByTitle(t *testing.T, l *Library, title string) BookDetail {
	t.Helper()
	all, err := l.Books(BooksAll, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range all {
		if b.Title == title {
			d, err := l.BookByID(b.ID)
			if err != nil {
				t.Fatal(err)
			}
			return d
		}
	}
	var titles []string
	for _, b := range all {
		titles = append(titles, b.Title)
	}
	t.Fatalf("no book %q in %q", title, titles)
	return BookDetail{}
}

func TestScanBooksLayouts(t *testing.T) {
	l := newLib(t)
	root := t.TempDir()
	// Author/Title/ with untagged files out of lexical order
	for _, n := range []string{"Chapter 10.mp3", "Chapter 2.mp3", "Chapter 1.mp3"} {
		touch(t, filepath.Join(root, "Ann Author", "Long Walk", n))
	}
	// tagged book split across disc folders
	writeMP3(t, filepath.Join(root, "Sea Story", "CD2", "01.mp3"), map[string]string{"TIT2": "Part Three", "TALB": "The Sea", "TPE1": "Bo Writer"})
	writeMP3(t, filepath.Join(root, "Sea Story", "CD1", "02.mp3"), map[string]string{"TIT2": "Part Two", "TALB": "The Sea", "TPE1": "Bo Writer"})
	writeMP3(t, filepath.Join(root, "Sea Story", "CD1", "01.mp3"), map[string]string{"TIT2": "Part One", "TALB": "The Sea", "TPE1": "Bo Writer"})
	// a single chaptered file in the folder root, plus junk
	touch(t, filepath.Join(root, "Night Tale.m4b"))
	touch(t, filepath.Join(root, "Long Walk notes.txt"))
	touch(t, filepath.Join(root, ".hidden", "x.mp3"))

	if err := l.AddBookFolder(root); err != nil {
		t.Fatal(err)
	}
	fp := &fakeProber{calls: map[string]int{}}
	if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
		t.Fatal(err)
	}
	all, _ := l.Books(BooksAll, "")
	if len(all) != 3 {
		t.Fatalf("books: %+v", all)
	}

	walk := bookByTitle(t, l, "Long Walk")
	if walk.Author != "Ann Author" || walk.Duration != 300 || len(walk.ChapterList) != 3 {
		t.Errorf("Long Walk: %+v", walk.Book)
	}
	for i, want := range []string{"Chapter 1", "Chapter 2", "Chapter 10"} {
		if c := walk.ChapterList[i]; c.Title != want || c.FilePos != i || c.Offset != float64(i*100) {
			t.Errorf("Long Walk chapter %d: %+v, want %s", i, c, want)
		}
	}

	sea := bookByTitle(t, l, "The Sea")
	if sea.Author != "Bo Writer" || len(sea.FileList) != 3 {
		t.Errorf("The Sea: %+v", sea.Book)
	}
	for i, want := range []string{"Part One", "Part Two", "Part Three"} {
		if sea.ChapterList[i].Title != want {
			t.Errorf("The Sea chapter %d: %q, want %q", i, sea.ChapterList[i].Title, want)
		}
	}

	night := bookByTitle(t, l, "Night Tale")
	if night.Author != "" || night.Duration != 600 || len(night.ChapterList) != 3 {
		t.Fatalf("Night Tale: %+v %+v", night.Book, night.ChapterList)
	}
	if c := night.ChapterList[1]; c.Title != "Chapter 2" || c.Start != 200 || c.Length != 250 {
		t.Errorf("unnamed chapter: %+v", c)
	}
	if c := night.ChapterList[2]; c.Title != "Epilogue" || c.Length != 150 {
		t.Errorf("last chapter: %+v", c)
	}

	// rescanning unchanged files reads nothing
	before := len(fp.calls)
	total := 0
	for _, n := range fp.calls {
		total += n
	}
	if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
		t.Fatal(err)
	}
	after := 0
	for _, n := range fp.calls {
		after += n
	}
	if after != total || len(fp.calls) != before {
		t.Errorf("unchanged rescan probed again: %d → %d", total, after)
	}

	// progress survives a rescan of a changed book; removed books disappear
	if err := l.SaveBookProgress(walk.ID, 1, 42, 1.5); err != nil {
		t.Fatal(err)
	}
	touch(t, filepath.Join(root, "Ann Author", "Long Walk", "Chapter 11.mp3"))
	os.Remove(filepath.Join(root, "Night Tale.m4b"))
	if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
		t.Fatal(err)
	}
	walk2 := bookByTitle(t, l, "Long Walk")
	if walk2.ID != walk.ID || len(walk2.ChapterList) != 4 {
		t.Errorf("rescanned Long Walk: %+v", walk2.Book)
	}
	if p := walk2.Progress; p.FilePos != 1 || p.Position != 42 || p.Offset != 142 || p.Speed != 1.5 || !p.Started {
		t.Errorf("progress after rescan: %+v", p)
	}
	if all, _ := l.Books(BooksAll, ""); len(all) != 2 {
		t.Errorf("after removing the m4b: %d books", len(all))
	}
	if id, ok := l.BookForFile(filepath.Join(root, "Sea Story", "CD1", "02.mp3")); !ok || id != sea.ID {
		t.Errorf("BookForFile: %d %v", id, ok)
	}

	// removing the folder forgets everything
	if err := l.RemoveBookFolder(root); err != nil {
		t.Fatal(err)
	}
	if all, _ := l.Books(BooksAll, ""); len(all) != 0 {
		t.Errorf("after removing the folder: %+v", all)
	}
}

func TestBookProgressFilters(t *testing.T) {
	l := newLib(t)
	root := t.TempDir()
	for _, n := range []string{"Alpha", "Beta", "Gamma"} {
		touch(t, filepath.Join(root, n, "1.mp3"))
		touch(t, filepath.Join(root, n, "2.mp3"))
	}
	l.AddBookFolder(root)
	fp := &fakeProber{calls: map[string]int{}}
	if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int64{}
	for _, n := range []string{"Alpha", "Beta", "Gamma"} {
		ids[n] = bookByTitle(t, l, n).ID
	}

	l.SaveBookProgress(ids["Alpha"], 0, 30, 1)
	l.SaveBookProgress(ids["Beta"], 1, 5, 1.25)
	// Beta played more recently (set directly: updated_at has one-second resolution)
	l.db.Exec("UPDATE book_progress SET updated_at = updated_at - 60 WHERE book_id = ?", ids["Alpha"])
	l.SetBookFinished(ids["Gamma"], true)

	titles := func(bs []Book, err error) string {
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, b := range bs {
			s = append(s, b.Title)
		}
		return strings.Join(s, ",")
	}
	if got := titles(l.Books(BooksInProgress, "")); got != "Alpha,Beta" {
		t.Errorf("in progress: %s", got)
	}
	if got := titles(l.Books(BooksFinished, "")); got != "Gamma" {
		t.Errorf("finished: %s", got)
	}
	if got := titles(l.Books(BooksNotStarted, "")); got != "" {
		t.Errorf("not started: %s", got)
	}
	if got := titles(l.Books(BooksAll, "et")); got != "Beta" {
		t.Errorf("search: %s", got)
	}
	if got := titles(l.ContinueListening(10)); got != "Beta,Alpha" {
		t.Errorf("continue listening: %s", got)
	}

	// speed alone doesn't start a book; un-finishing keeps it rewound
	l.SetBookSpeed(ids["Gamma"], 2)
	l.SetBookFinished(ids["Gamma"], false)
	g := bookByTitle(t, l, "Gamma")
	if g.Progress.Speed != 2 || g.Progress.Started || g.Progress.Finished {
		t.Errorf("Gamma: %+v", g.Progress)
	}
	if got := titles(l.Books(BooksNotStarted, "")); got != "Gamma" {
		t.Errorf("not started after unfinish: %s", got)
	}
}

func TestNaturalLess(t *testing.T) {
	in := []string{"Chapter 10", "chapter 2", "Chapter 1", "CD2/01", "cd1/10", "cd1/02", "a", "Chapter 002b"}
	for i := range in {
		for j := range in {
			if naturalLess(in[i], in[j]) && naturalLess(in[j], in[i]) {
				t.Errorf("not antisymmetric: %q %q", in[i], in[j])
			}
		}
	}
	ordered := []string{"a", "cd1/02", "cd1/10", "CD2/01", "Chapter 1", "chapter 2", "Chapter 002b", "Chapter 10"}
	for i := 0; i+1 < len(ordered); i++ {
		if !naturalLess(ordered[i], ordered[i+1]) {
			t.Errorf("want %q < %q", ordered[i], ordered[i+1])
		}
	}
}

func TestBookMath(t *testing.T) {
	d := []float64{100, 50, 200}
	for _, c := range []struct {
		file int
		pos  float64
		off  float64
	}{{0, 0, 0}, {0, 99.5, 99.5}, {1, 0, 100}, {1, 25, 125}, {2, 200, 350}} {
		if got := BookOffset(d, c.file, c.pos); got != c.off {
			t.Errorf("BookOffset(%d, %v) = %v, want %v", c.file, c.pos, got, c.off)
		}
	}
	for _, c := range []struct {
		off  float64
		file int
		pos  float64
	}{{-5, 0, 0}, {0, 0, 0}, {99.5, 0, 99.5}, {100, 1, 0}, {149, 1, 49}, {150, 2, 0}, {349, 2, 199}, {999, 2, 200}} {
		f, p := BookLocate(d, c.off)
		if f != c.file || math.Abs(p-c.pos) > 1e-9 {
			t.Errorf("BookLocate(%v) = %d,%v want %d,%v", c.off, f, p, c.file, c.pos)
		}
	}
	if f, p := BookLocate(nil, 10); f != 0 || p != 0 {
		t.Errorf("empty book: %d %v", f, p)
	}

	ch := []Chapter{{FilePos: 0, Start: 0}, {FilePos: 0, Start: 60}, {FilePos: 1, Start: 0}, {FilePos: 2, Start: 0}, {FilePos: 2, Start: 120}}
	for _, c := range []struct {
		file int
		pos  float64
		want int
	}{{0, 0, 0}, {0, 59.7, 0}, {0, 59.9, 1}, {0, 60, 1}, {0, 99, 1}, {1, 10, 2}, {2, 119.7, 3}, {2, 120, 4}, {2, 500, 4}} {
		if got := ChapterAt(ch, c.file, c.pos); got != c.want {
			t.Errorf("ChapterAt(%d, %v) = %d, want %d", c.file, c.pos, got, c.want)
		}
	}
	if ChapterAt(nil, 0, 0) != -1 {
		t.Error("no chapters should give -1")
	}
}

func TestBookWatcher(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	root := t.TempDir()
	l := newLib(t)
	l.AddBookFolder(root)
	fp := &fakeProber{calls: map[string]int{}}
	changed := make(chan struct{}, 10)
	w, err := l.WatchBooks(ctx, fp.probe, func() { changed <- struct{}{} })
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
		if all, _ := l.Books(BooksAll, ""); len(all) != want {
			t.Fatalf("%d books, want %d", len(all), want)
		}
	}

	// a book folder moved in whole, then a single-file book, then removal
	tmp := t.TempDir()
	touch(t, filepath.Join(tmp, "Moved", "1.mp3"))
	touch(t, filepath.Join(tmp, "Moved", "2.mp3"))
	if err := os.Rename(filepath.Join(tmp, "Moved"), filepath.Join(root, "Moved")); err != nil {
		t.Fatal(err)
	}
	wait(1)
	if d := bookByTitle(t, l, "Moved"); len(d.FileList) != 2 {
		t.Errorf("moved book has %d files", len(d.FileList))
	}
	touch(t, filepath.Join(root, "Single.m4b"))
	wait(2)
	os.RemoveAll(filepath.Join(root, "Moved"))
	wait(1)
}

func TestBookFolderInsideMusicFolder(t *testing.T) {
	l := newLib(t)
	music := t.TempDir()
	writeMP3(t, filepath.Join(music, "Album", "1.mp3"), song("Song", "A", "Album", "1"))
	writeMP3(t, filepath.Join(music, "Books", "Tale", "1.mp3"), song("Ch 1", "W", "Tale", "1"))
	l.AddFolder(music)
	if err := l.Scan(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := l.Count(); n != 2 {
		t.Fatalf("before: %d tracks", n)
	}
	// making Books an audiobook folder takes its files out of music, and
	// later music scans and watcher updates leave them alone
	books := filepath.Join(music, "Books")
	if err := l.AddBookFolder(books); err != nil {
		t.Fatal(err)
	}
	if n, _ := l.Count(); n != 1 {
		t.Errorf("after adding the book folder: %d tracks", n)
	}
	writeMP3(t, filepath.Join(books, "Tale", "2.mp3"), song("Ch 2", "W", "Tale", "2"))
	l.UpdateFiles(context.Background(), []string{filepath.Join(books, "Tale", "2.mp3")})
	if err := l.Scan(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if n, _ := l.Count(); n != 1 {
		t.Errorf("after rescans: %d tracks", n)
	}
	fp := &fakeProber{calls: map[string]int{}}
	l.ScanBooks(context.Background(), fp.probe, nil)
	if d := bookByTitle(t, l, "Tale"); len(d.FileList) != 2 {
		t.Errorf("book files: %d", len(d.FileList))
	}
}

// Empty "audio" files, like the placeholders HP Sure Click leaves in its
// ~BROMIUM folders, aren't books; on Windows its Hidden+System folders are
// skipped outright (hidden_windows_test.go).
func TestEmptyFilesAreNotBooks(t *testing.T) {
	l := newLib(t)
	root := t.TempDir()
	touch(t, filepath.Join(root, "Real Book", "01.mp3"))
	for _, n := range []string{"01.mp3", "02.mp3"} {
		p := filepath.Join(root, "Real Book", "~BROMIUM", n)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.AddBookFolder(root); err != nil {
		t.Fatal(err)
	}
	fp := &fakeProber{calls: map[string]int{}}
	if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
		t.Fatal(err)
	}
	all, _ := l.Books(BooksAll, "")
	if len(all) != 1 || all[0].Title != "Real Book" {
		t.Fatalf("books: %+v", all)
	}
}
