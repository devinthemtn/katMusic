package meta

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"go.senan.xyz/taglib"
)

// Details is everything the track details panel shows about one file: the
// tags that can be edited (as text) and read-only facts about the file.
type Details struct {
	Path     string `json:"path"`
	Format   string `json:"format"`   // e.g. "FLAC", "MP4 (AAC)"
	Size     int64  `json:"size"`     // bytes
	Modified int64  `json:"modified"` // unix seconds
	Writable bool   `json:"writable"` // false for a read-only file
	// Editable is false for formats whose tags the library can't read back
	// (see editableExts): saving would seem to do nothing.
	Editable bool `json:"editable"`

	Duration   float64 `json:"duration"`   // seconds
	Bitrate    uint    `json:"bitrate"`    // kbit/s
	SampleRate uint    `json:"sampleRate"` // Hz
	BitDepth   uint    `json:"bitDepth"`   // 0 for lossy formats
	Channels   uint    `json:"channels"`
	HasArt     bool    `json:"hasArt"` // an embedded picture

	// Tags holds the editable fields, keyed by the names in EditableFields.
	Tags map[string]string `json:"tags"`
}

// EditableFields maps the details panel's field names to TagLib's keys.
var EditableFields = map[string]string{
	"title":       taglib.Title,
	"artist":      taglib.Artist,
	"album":       taglib.Album,
	"albumArtist": taglib.AlbumArtist,
	"genre":       taglib.Genre,
	"year":        taglib.Date,
	"track":       taglib.TrackNumber,
	"disc":        taglib.DiscNumber,
	"composer":    taglib.Composer,
	"comment":     taglib.Comment,
	"lyrics":      taglib.Lyrics,
}

// editableExts are the formats whose tags the scanner (meta.Read) reads, so
// an edit shows up in the library and queue. TagLib can write more (WAV,
// WMA, APE, …), but katMusic would keep showing the old tags.
var editableExts = map[string]bool{
	".mp3": true, ".flac": true, ".ogg": true, ".oga": true, ".opus": true,
	".m4a": true, ".m4b": true, ".mp4": true,
}

// CanEdit reports whether katMusic edits the tags of files like path.
func CanEdit(path string) bool { return editableExts[strings.ToLower(filepath.Ext(path))] }

// checkEditable rejects anything but an absolute path to an audio file, so
// the panel can't be used to touch other files.
func checkEditable(path string) error {
	if path == "" || !filepath.IsAbs(path) || !IsAudio(path) {
		return errors.New("not an audio file")
	}
	return nil
}

// ReadDetails reads the tags and properties of the audio file at path.
func ReadDetails(path string) (Details, error) {
	if err := checkEditable(path); err != nil {
		return Details{}, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return Details{}, err
	}
	d := Details{
		Path:     path,
		Size:     info.Size(),
		Modified: info.ModTime().Unix(),
		Writable: info.Mode().Perm()&0o200 != 0,
		Editable: CanEdit(path),
		Tags:     map[string]string{},
	}
	tags, err := taglib.ReadTags(path)
	if err != nil {
		return Details{}, fmt.Errorf("read tags: %w", err)
	}
	for field, key := range EditableFields {
		d.Tags[field] = strings.Join(tags[key], "; ")
	}
	// Vorbis comments keep the total apart: show it as "3/12"
	for field, total := range vorbisTotals {
		if n := d.Tags[field]; n != "" && !strings.Contains(n, "/") && len(tags[total]) > 0 && tags[total][0] != "" {
			d.Tags[field] = n + "/" + tags[total][0]
		}
	}
	if p, err := taglib.ReadProperties(path); err == nil {
		d.Format = strings.ToUpper(p.Format)
		if p.InnerCodec != "" && !strings.EqualFold(p.InnerCodec, p.Format) {
			d.Format += " (" + strings.ToUpper(p.InnerCodec) + ")"
		}
		d.Duration = p.Length.Seconds()
		d.Bitrate = p.BitRate
		d.SampleRate = p.SampleRate
		d.BitDepth = p.BitDepth
		d.Channels = p.Channels
		d.HasArt = len(p.Images) > 0
	}
	if d.Format == "" {
		d.Format = strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), "."))
	}
	return d, nil
}

// vorbisTotals are the Vorbis comment keys for "of N" totals. Those formats
// want TRACKNUMBER=3 and TRACKTOTAL=12 rather than TRACKNUMBER=3/12, which
// readers (including the library scanner) don't parse.
var vorbisTotals = map[string]string{"track": "TRACKTOTAL", "disc": "DISCTOTAL"}

func isVorbis(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".flac", ".ogg", ".oga", ".opus":
		return true
	}
	return false
}

var (
	yearRe   = regexp.MustCompile(`^\d{4}(-\d{2}(-\d{2})?)?$`)
	numberRe = regexp.MustCompile(`^\d{1,4}(/\d{1,4})?$`)
)

// WriteTags writes the changed fields (keys from EditableFields) to the file
// at path. An empty value removes that tag. Other tags, and cover art, are
// left as they were.
func WriteTags(path string, changed map[string]string) error {
	if err := checkEditable(path); err != nil {
		return err
	}
	if len(changed) == 0 {
		return nil
	}
	if !CanEdit(path) {
		return fmt.Errorf("katMusic can't edit the tags of %s files yet", strings.ToUpper(strings.TrimPrefix(filepath.Ext(path), ".")))
	}
	out := make(map[string][]string, len(changed))
	for field, v := range changed {
		key, ok := EditableFields[field]
		if !ok {
			return fmt.Errorf("unknown field %q", field)
		}
		if field != "lyrics" && field != "comment" {
			v = strings.TrimSpace(v)
		}
		switch field {
		case "year":
			if v != "" && !yearRe.MatchString(v) {
				return errors.New("Year should look like 1999 or 1999-04-30")
			}
		case "track", "disc":
			v = strings.ReplaceAll(v, " ", "")
			if v != "" && !numberRe.MatchString(v) {
				return fmt.Errorf("%s number should look like 3 or 3/12", map[string]string{"track": "Track", "disc": "Disc"}[field])
			}
		}
		v = strings.ReplaceAll(v, "\v", "") // TagLib's value separator
		if total, ok := vorbisTotals[field]; ok && isVorbis(path) {
			n, of, _ := strings.Cut(v, "/")
			v = n
			out[total] = nil
			if of != "" {
				out[total] = []string{of}
			}
		}
		if v == "" {
			out[key] = nil
		} else {
			out[key] = []string{v}
		}
	}
	if err := taglib.WriteTags(path, out, 0); err != nil {
		if errors.Is(err, taglib.ErrSavingFile) {
			return errors.New("couldn't save the file: it may be read-only or in use")
		}
		return err
	}
	return nil
}
