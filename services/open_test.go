package services

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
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

func TestOpenBatcher(t *testing.T) {
	got := make(chan []string, 4)
	b := NewOpenBatcher(30*time.Millisecond, func(p []string) { got <- p })

	// three launches close together become one sorted batch, without duplicates
	b.Add([]string{"c.mp3"})
	b.Add([]string{"a.mp3", "c.mp3"})
	time.Sleep(10 * time.Millisecond)
	b.Add([]string{"b.mp3"})

	select {
	case p := <-got:
		if want := []string{"a.mp3", "b.mp3", "c.mp3"}; !reflect.DeepEqual(p, want) {
			t.Fatalf("batch = %v, want %v", p, want)
		}
	case <-time.After(time.Second):
		t.Fatal("no batch")
	}

	// a later open is a batch of its own
	b.Add([]string{"d.mp3"})
	select {
	case p := <-got:
		if want := []string{"d.mp3"}; !reflect.DeepEqual(p, want) {
			t.Fatalf("second batch = %v, want %v", p, want)
		}
	case <-time.After(time.Second):
		t.Fatal("no second batch")
	}
	select {
	case p := <-got:
		t.Fatalf("unexpected extra batch %v", p)
	case <-time.After(60 * time.Millisecond):
	}
}

func TestPlaylistTracks(t *testing.T) {
	dir := t.TempDir()
	m3u := filepath.Join(dir, "road.m3u8")
	body := "#EXTM3U\n#EXTINF:10,A - One\nsub/one.mp3\nhttp://radio.example/stream\n" + filepath.Join(dir, "two.flac") + "\n"
	if err := os.WriteFile(m3u, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := playlistTracks(m3u)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "sub", "one.mp3"), filepath.Join(dir, "two.flac")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
