package library

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"
)

// A folder marked Hidden+System (HP Sure Click's ~BROMIUM) is skipped, even
// with real-looking files in it.
func TestHiddenSystemFolderSkipped(t *testing.T) {
	l := newLib(t)
	root := t.TempDir()
	touch(t, filepath.Join(root, "Real Book", "01.mp3"))
	shadow := filepath.Join(root, "Real Book", "~BROMIUM")
	touch(t, filepath.Join(shadow, "01.mp3"))
	p, _ := syscall.UTF16PtrFromString(shadow)
	if err := syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_HIDDEN|syscall.FILE_ATTRIBUTE_SYSTEM); err != nil {
		t.Fatal(err)
	}
	defer syscall.SetFileAttributes(p, syscall.FILE_ATTRIBUTE_NORMAL) // so TempDir can clean up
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
	if !skipPath(filepath.Join(shadow, "01.mp3")) {
		t.Error("skipPath: a file in the hidden folder isn't skipped")
	}
}
