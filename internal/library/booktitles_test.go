package library

import (
	"context"
	"path/filepath"
	"testing"
)

func TestFolderParts(t *testing.T) {
	for _, tc := range []struct {
		name, author, want string
	}{
		{"Ann Author - Saga Book 02 - The Second Door", "Ann Author", "Saga Book 02 - The Second Door"},
		{"Author Ann - The First Door - (Saga - Day 1) (Reader Name) - 2009 (128kb)", "Ann Author", "The First Door"},
		{"Ann Author-Saga Trilogy-#1-The Door", "Ann Author", "Saga Trilogy - #1 - The Door"},
		{"Saga 39 -The Door - Ann Author", "Ann Author", "Saga 39 - The Door"},
		{"2008 - The Door Book (Reader) 32k 12.58.21 {179mb}", "", "The Door Book"},
		{"2012- A Door - Collected", "", "A Door - Collected"},
		{"Spider-Man", "", "Spider - Man"},
	} {
		parts := folderParts(tc.name, tc.author)
		got := ""
		for i, p := range parts {
			if i > 0 {
				got += " - "
			}
			got += p
		}
		if got != tc.want {
			t.Errorf("folderParts(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestResolveNames(t *testing.T) {
	root := "/books"
	mk := func(path, title, author string) *bookNames {
		return &bookNames{path: filepath.Join(root, path), tagTitle: title, tagAuthor: author}
	}
	// a series whose tags are a mess: one wrong tag puts the whole series
	// on folder names, and the odd authors on the series' author
	saga := []*bookNames{
		mk("Saga/Ann Author - Saga Book 01 - First Door", "Book 1 - First Door", "Ann Author"),
		mk("Saga/Ann Author - Saga Book 02 - Second Door", "Saga 06", "Ann Author"),
		mk("Saga/Ann Author - Saga Book 03 - Third Door", "Third Door", "Saga"),
		mk("Saga/Ann Author - Saga Book 04 - Fourth Door", "Fourth Door", "Ann Author"),
	}
	// a series with good tags keeps them
	good := []*bookNames{
		mk("Bo Writer/Bo Writer-Trilogy-#1-Pattern", "Pattern", "Bo Writer"),
		mk("Bo Writer/Bo Writer-Trilogy-#2-Country", "Country", "Bo Writer"),
	}
	// books straight in the root are unrelated: one bad tag affects only it
	loose := []*bookNames{
		mk("Lone Tale", "", "Cy Teller"),
		mk("Other Tale", "Other Tale (Unabridged)", "Di Teller"),
	}
	edited := mk("Saga/Ann Author - Saga Book 05 - Fifth Door", "Fifth Door", "Ann Author")
	edited.userTitle, edited.userAuthor = "My Fifth", "Ann A."
	all := append(append(append(append([]*bookNames{}, saga...), good...), loose...), edited)
	resolveNames(root, all)

	want := map[*bookNames][2]string{
		saga[0]:  {"Saga Book 01 - First Door", "Ann Author"},
		saga[1]:  {"Saga Book 02 - Second Door", "Ann Author"},
		saga[2]:  {"Saga Book 03 - Third Door", "Ann Author"},
		saga[3]:  {"Saga Book 04 - Fourth Door", "Ann Author"},
		good[0]:  {"Pattern", "Bo Writer"},
		good[1]:  {"Country", "Bo Writer"},
		loose[0]: {"Lone Tale", "Cy Teller"},
		loose[1]: {"Other Tale (Unabridged)", "Di Teller"},
		edited:   {"My Fifth", "Ann A."},
	}
	for b, w := range want {
		if b.title != w[0] || b.author != w[1] {
			t.Errorf("%s: %q by %q, want %q by %q", filepath.Base(b.path), b.title, b.author, w[0], w[1])
		}
	}
}

// Edits are kept across rescans, and clearing them goes back to the
// automatic names.
func TestSetBookNames(t *testing.T) {
	l := newLib(t)
	root := t.TempDir()
	touch(t, filepath.Join(root, "Some Book", "01.mp3"))
	if err := l.AddBookFolder(root); err != nil {
		t.Fatal(err)
	}
	fp := &fakeProber{calls: map[string]int{}}
	scan := func() {
		if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
			t.Fatal(err)
		}
	}
	scan()
	id := bookByTitle(t, l, "Some Book").ID
	if err := l.SetBookNames(id, " Better Title ", "An Author"); err != nil {
		t.Fatal(err)
	}
	scan()
	d, _ := l.BookByID(id)
	if d.Title != "Better Title" || d.Author != "An Author" || !d.Edited {
		t.Fatalf("after edit and rescan: %q by %q (edited %v)", d.Title, d.Author, d.Edited)
	}
	if err := l.SetBookNames(id, "", ""); err != nil {
		t.Fatal(err)
	}
	d, _ = l.BookByID(id)
	if d.Title != "Some Book" || d.Edited {
		t.Fatalf("after clearing: %q (edited %v)", d.Title, d.Edited)
	}
}

func TestAuthorsTree(t *testing.T) {
	l := newLib(t)
	root := t.TempDir()
	tagged := func(path, album, artist string) {
		writeMP3(t, filepath.Join(root, path), map[string]string{"TALB": album, "TPE1": artist, "TIT2": "x"})
	}
	// a series folder named with the author, books out of natural order
	tagged("Ann Author-Saga[1-3]/Saga Book 10 - Last/01.mp3", "Last", "Ann Author")
	tagged("Ann Author-Saga[1-3]/Saga Book 2 - Middle/01.mp3", "Middle", "Ann Author")
	// the author's own folder: its books aren't a series
	tagged("Ann Author-Collection/Lone Tale/01.mp3", "Lone Tale", "Ann Author")
	tagged("Ann Author-Collection/Duet/01.mp3", "Duet", "Ann Author, Bo Writer")
	// a single book straight in the root
	tagged("Short One/01.mp3", "Short One", "")
	if err := l.AddBookFolder(root); err != nil {
		t.Fatal(err)
	}
	fp := &fakeProber{calls: map[string]int{}}
	if err := l.ScanBooks(context.Background(), fp.probe, nil); err != nil {
		t.Fatal(err)
	}
	shelves, err := l.Authors(BooksAll, "")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range shelves {
		s := ""
		for _, sr := range a.Series {
			s += "[" + sr.Name + ":"
			for _, b := range sr.Books {
				s += " " + b.Title
			}
			s += "]"
		}
		for _, b := range a.Other {
			s += " " + b.Title
		}
		got[a.Name] = s
	}
	want := map[string]string{
		"Ann Author": "[Saga: Middle Last] Duet Lone Tale",
		"Bo Writer":  " Duet",
		"":           " Short One",
	}
	if len(got) != len(want) {
		t.Fatalf("shelves %q, want %q", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%q: %q, want %q", k, got[k], v)
		}
	}
	if shelves[len(shelves)-1].Name != "" {
		t.Error("unknown author isn't last")
	}
	// filtering keeps the series' shape
	if s, _ := l.Authors(BooksAll, "middle"); len(s) != 1 || len(s[0].Series) != 1 || len(s[0].Series[0].Books) != 1 {
		t.Errorf("search: %+v", s)
	}
}
