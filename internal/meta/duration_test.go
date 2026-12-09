package meta

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %.3fs, want %.3fs (±%.3f)", name, got, want, tol)
	}
}

// MPEG-1 Layer III, 128 kbps, 44.1 kHz, stereo, no padding: 417-byte frames.
var mp3Hdr = []byte{0xff, 0xfb, 0x90, 0x00}

func mp3Frames(n int) []byte {
	frame := make([]byte, 417)
	copy(frame, mp3Hdr)
	return bytes.Repeat(frame, n)
}

func id3v2(size int) []byte {
	h := []byte{'I', 'D', '3', 3, 0, 0,
		byte(size >> 21 & 0x7f), byte(size >> 14 & 0x7f), byte(size >> 7 & 0x7f), byte(size & 0x7f)}
	return append(h, make([]byte, size)...)
}

func TestMP3CBR(t *testing.T) {
	// 1000 frames × 1152 samples / 44100 Hz ≈ 26.12 s, behind an ID3v2 tag
	// with junk that looks like a sync word, and an ID3v1 tag at the end.
	junk := id3v2(300)
	junk[50], junk[51] = 0xff, 0xfb
	data := append(junk, mp3Frames(1000)...)
	data = append(data, append([]byte("TAG"), make([]byte, 125)...)...)
	near(t, "cbr", Duration(writeFile(t, "a.mp3", data)), 1000*1152/44100.0, 0.1)
}

func TestMP3Xing(t *testing.T) {
	// a VBR file: the Xing header says 5000 frames even though few are present
	data := mp3Frames(10)
	x := 4 + 32
	copy(data[x:], "Xing")
	binary.BigEndian.PutUint32(data[x+4:], 1) // frames field present
	binary.BigEndian.PutUint32(data[x+8:], 5000)
	near(t, "xing", Duration(writeFile(t, "v.mp3", data)), 5000*1152/44100.0, 0.001)
}

func TestMP3VBRI(t *testing.T) {
	data := mp3Frames(10)
	x := 4 + 32
	copy(data[x:], "VBRI")
	binary.BigEndian.PutUint32(data[x+14:], 2000)
	near(t, "vbri", Duration(writeFile(t, "v.mp3", data)), 2000*1152/44100.0, 0.001)
}

func TestFLAC(t *testing.T) {
	si := make([]byte, 34)
	rate, total := uint32(44100), uint64(44100*3+22050) // 3.5 s
	si[10] = byte(rate >> 12)
	si[11] = byte(rate >> 4)
	si[12] = byte(rate<<4) | 0x02 // + channel bits
	si[13] = 0xf0 | byte(total>>32)
	binary.BigEndian.PutUint32(si[14:], uint32(total))
	data := append([]byte("fLaC\x80\x00\x00\x22"), si...)
	near(t, "flac", Duration(writeFile(t, "a.flac", data)), 3.5, 0.001)
	near(t, "flac+id3", Duration(writeFile(t, "b.flac", append(id3v2(64), data...))), 3.5, 0.001)
}

func oggPage(serial uint32, granule int64, payload []byte) []byte {
	h := make([]byte, 27, 28+len(payload))
	copy(h, "OggS")
	binary.LittleEndian.PutUint64(h[6:], uint64(granule))
	binary.LittleEndian.PutUint32(h[14:], serial)
	h[26] = 1
	h = append(h, byte(len(payload)))
	return append(h, payload...)
}

func TestOggVorbis(t *testing.T) {
	id := make([]byte, 30)
	copy(id, "\x01vorbis")
	binary.LittleEndian.PutUint32(id[12:], 44100)
	var data []byte
	data = append(data, oggPage(7, 0, id)...)
	data = append(data, oggPage(7, 44100*2, make([]byte, 200))...)
	data = append(data, make([]byte, 100_000)...)    // pages spanning chunks
	data = append(data, oggPage(9, 999_999, nil)...) // another stream: ignored
	data = append(data, oggPage(7, 44100*4, make([]byte, 50))...)
	data = append(data, oggPage(9, 999_999, nil)...)
	near(t, "vorbis", Duration(writeFile(t, "a.ogg", data)), 4, 0.001)
}

func TestOpus(t *testing.T) {
	head := make([]byte, 19)
	copy(head, "OpusHead")
	binary.LittleEndian.PutUint16(head[10:], 312)
	data := append(oggPage(1, 0, head), oggPage(1, 48000*5+312, []byte{1, 2, 3})...)
	near(t, "opus", Duration(writeFile(t, "a.opus", data)), 5, 0.001)
}

func box(name string, content ...[]byte) []byte {
	body := bytes.Join(content, nil)
	b := make([]byte, 8, 8+len(body))
	binary.BigEndian.PutUint32(b, uint32(8+len(body)))
	copy(b[4:], name)
	return append(b, body...)
}

func TestMP4(t *testing.T) {
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:], 1000)  // timescale
	binary.BigEndian.PutUint32(mvhd[16:], 12345) // duration
	data := append(box("ftyp", []byte("M4A \x00\x00\x00\x00")), box("mdat", make([]byte, 5000))...)
	data = append(data, box("moov", box("mvhd", mvhd), box("trak", make([]byte, 20)))...) // moov after mdat
	near(t, "mp4", Duration(writeFile(t, "a.m4a", data)), 12.345, 0.001)

	v1 := make([]byte, 112)
	v1[0] = 1
	binary.BigEndian.PutUint32(v1[20:], 44100)
	binary.BigEndian.PutUint64(v1[24:], 44100*7)
	near(t, "mp4 v1", Duration(writeFile(t, "b.m4a", box("moov", box("mvhd", v1)))), 7, 0.001)
}

func TestWAV(t *testing.T) {
	fmtChunk := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtChunk[0:], 1)
	binary.LittleEndian.PutUint16(fmtChunk[2:], 2)
	binary.LittleEndian.PutUint32(fmtChunk[4:], 44100)
	binary.LittleEndian.PutUint32(fmtChunk[8:], 176400) // byte rate
	chunk := func(id string, body []byte) []byte {
		h := make([]byte, 8)
		copy(h, id)
		binary.LittleEndian.PutUint32(h[4:], uint32(len(body)))
		return append(h, body...)
	}
	body := append([]byte("WAVE"), chunk("fmt ", fmtChunk)...)
	body = append(body, chunk("LIST", []byte("odd"))...)
	body = append(body, 0) // pad byte after the odd-sized chunk
	body = append(body, chunk("data", make([]byte, 176400*2))...)
	data := append([]byte("RIFF\x00\x00\x00\x00"), body...)
	near(t, "wav", Duration(writeFile(t, "a.wav", data)), 2, 0.001)
}

func TestDurationUnknown(t *testing.T) {
	for _, name := range []string{"a.mp3", "a.flac", "a.ogg", "a.m4a", "a.wav", "a.wma"} {
		if d := Duration(writeFile(t, name, []byte("not audio at all, just some text"))); d != 0 {
			t.Errorf("%s: got %v, want 0", name, d)
		}
	}
	if d := Duration(filepath.Join(t.TempDir(), "missing.mp3")); d != 0 {
		t.Errorf("missing: got %v", d)
	}
}

// Real encoder output (ffmpeg: LAME, libvorbis, libopus, native aac/flac/wma),
// regenerated by testdata/make.sh. Want values are ffprobe's.
func TestDurationRealFiles(t *testing.T) {
	for _, c := range []struct {
		file string
		want float64
	}{
		{"cbr.mp3", 1.332245},
		{"vbr.mp3", 1.332245},
		{"noxing.mp3", 1.332250},
		{"clip.flac", 1.3},
		{"clip.m4a", 1.3},
		{"clip.ogg", 1.3},
		{"clip.opus", 1.3065},
		{"clip.wav", 1.3},
		{"clip.wma", 1.299},
	} {
		near(t, c.file, Duration(filepath.Join("testdata", c.file)), c.want, 0.03)
	}
}
