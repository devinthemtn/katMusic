package meta

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// Formats the scanner can't read back are shown, but not edited.
func TestWriteTagsRefusesUnreadableFormats(t *testing.T) {
	for _, name := range []string{"clip.wav", "clip.wma"} {
		p := filepath.Join(t.TempDir(), "x"+filepath.Ext(name))
		copyFile(t, filepath.Join("testdata", name), p)
		d, err := ReadDetails(p)
		if err != nil {
			t.Fatal(err)
		}
		if d.Editable {
			t.Errorf("%s: editable", name)
		}
		if err := WriteTags(p, map[string]string{"title": "X"}); err == nil {
			t.Errorf("%s: WriteTags succeeded", name)
		}
	}
}

func TestWriteTagsRoundTrip(t *testing.T) {
	// the formats dhowden/tag (the scanner) can read back: the only ones editable
	for _, name := range []string{"cbr.mp3", "clip.flac", "clip.m4a", "clip.ogg", "clip.opus"} {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "x"+filepath.Ext(name))
			copyFile(t, filepath.Join("testdata", name), p)
			before, err := ReadDetails(p)
			if err != nil {
				t.Fatal(err)
			}
			if !before.Writable || !before.Editable || before.Format == "" {
				t.Errorf("details: %+v", before)
			}
			err = WriteTags(p, map[string]string{
				"title":  "Nové jméno",
				"artist": "Someone",
				"genre":  "Jazz",
				"track":  "3 / 12",
				"lyrics": "line one\nline two",
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := WriteTags(p, map[string]string{"genre": ""}); err != nil {
				t.Fatal(err)
			}
			d, err := ReadDetails(p)
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"title": "Nové jméno", "artist": "Someone", "genre": "", "track": "3/12", "lyrics": "line one\nline two"}
			for k, v := range want {
				if d.Tags[k] != v {
					t.Errorf("%s = %q, want %q", k, d.Tags[k], v)
				}
			}
			if math.Abs(d.Duration-before.Duration) > 0.05 {
				t.Errorf("duration changed: %v -> %v", before.Duration, d.Duration)
			}
			if m := Read(p); m.Title != "Nové jméno" || m.Artist != "Someone" || m.TrackNo != 3 {
				t.Errorf("scanner reads %+v", m)
			}
		})
	}
}

func TestWriteTagsRejects(t *testing.T) {
	p := filepath.Join(t.TempDir(), "x.flac")
	copyFile(t, "testdata/clip.flac", p)
	for _, c := range []map[string]string{
		{"year": "99ish"},
		{"track": "three"},
		{"disc": "1/2/3"},
		{"bogus": "x"},
	} {
		if err := WriteTags(p, c); err == nil {
			t.Errorf("WriteTags(%v) succeeded", c)
		}
	}
	if err := WriteTags("relative.flac", map[string]string{"title": "x"}); err == nil {
		t.Error("relative path accepted")
	}
	txt := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(txt, []byte("hi"), 0o644)
	if _, err := ReadDetails(txt); err == nil {
		t.Error("non-audio file accepted")
	}
}
