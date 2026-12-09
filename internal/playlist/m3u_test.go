package playlist

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReadVariants(t *testing.T) {
	base := filepath.FromSlash("/music/lists")
	in := "\xef\xbb\xbf#EXTM3U\r\n" +
		"#EXTINF:215,Artist A - Song One\r\n" +
		"../A/01 one.mp3\r\n" +
		"\r\n" +
		"# a comment\r\n" +
		"/abs/two.flac\r\n" +
		`#EXTINF:-1 tvg-id="x",Just A Title` + "\r\n" +
		`sub\three.ogg` + "\r\n" +
		"file:///music/four%20four.mp3\r\n" +
		"https://radio.example/stream\r\n"
	got, err := Read(strings.NewReader(in), base)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{
		{Path: filepath.FromSlash("/music/A/01 one.mp3"), Title: "Song One", Artist: "Artist A", Duration: 215},
		{Path: filepath.FromSlash("/abs/two.flac")},
		{Path: filepath.FromSlash("/music/lists/sub/three.ogg"), Title: "Just A Title"},
		{Path: filepath.FromSlash("/music/four four.mp3")},
		{Path: "https://radio.example/stream", Remote: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%+v\nwant\n%+v", got, want)
	}
}

func TestReadWindows1252(t *testing.T) {
	// "Café.mp3" in Windows-1252 (é = 0xE9), not valid UTF-8
	got, err := Read(bytes.NewReader([]byte("Caf\xe9.mp3\n")), "/m")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Path != filepath.FromSlash("/m/Café.mp3") {
		t.Fatalf("got %+v", got)
	}
}

func TestWriteRoundTrip(t *testing.T) {
	base := filepath.FromSlash("/music")
	entries := []Entry{
		{Path: filepath.FromSlash("/music/A/1.mp3"), Title: "One", Artist: "A", Duration: 61.6},
		{Path: filepath.FromSlash("/elsewhere/2.mp3"), Title: "Two"},
		{Path: "https://x.example/s", Title: "Radio", Remote: true},
	}
	var buf bytes.Buffer
	if err := Write(&buf, entries, base); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "#EXTINF:62,A - One\n"+filepath.FromSlash("A/1.mp3")+"\n") {
		t.Fatalf("relative path / extinf not written:\n%s", text)
	}
	if !strings.Contains(text, "#EXTINF:-1,Two\n"+filepath.FromSlash("/elsewhere/2.mp3")) {
		t.Fatalf("outside path should stay absolute:\n%s", text)
	}
	back, err := Read(&buf, base)
	if err != nil {
		t.Fatal(err)
	}
	for i := range entries {
		if back[i].Path != entries[i].Path || back[i].Title != entries[i].Title || back[i].Artist != entries[i].Artist {
			t.Fatalf("entry %d: got %+v want %+v", i, back[i], entries[i])
		}
	}
}
