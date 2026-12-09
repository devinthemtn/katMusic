package services

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPathsFromArgs(t *testing.T) {
	dir := t.TempDir()
	song := filepath.Join(dir, "a song.mp3")
	if err := os.WriteFile(song, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "album")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	uriPath := filepath.ToSlash(song)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath // Windows: file:///C:/…
	}
	fileURI := (&url.URL{Scheme: "file", Path: uriPath}).String()

	got := PathsFromArgs([]string{
		"--some-flag",
		"a song.mp3",                      // relative to wd
		fileURI,                           // %U from a launcher, with %20
		sub,                               // folder
		filepath.Join(dir, "missing.mp3"), // doesn't exist
		"",
	}, dir)
	want := []string{song, song, sub}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q\nwant %q", got, want)
	}
}
