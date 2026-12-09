package meta

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Duration returns the length of the audio file at path in seconds, read from
// the container's headers without decoding: MP3 (Xing/Info/VBRI header, else
// estimated from the bitrate), FLAC, Ogg Vorbis/Opus, MP4/M4A, WAV and WMA. It
// returns 0 when the format isn't supported or the file can't be parsed;
// playback still learns the duration then.
func Duration(path string) float64 {
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0
	}
	size := info.Size()
	var d float64
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".mp2", ".mpga":
		d = mp3Duration(f, size)
	case ".flac":
		d = flacDuration(f)
	case ".ogg", ".oga", ".opus":
		d = oggDuration(f, size)
	case ".m4a", ".m4b", ".mp4", ".aac", ".alac":
		d = mp4Duration(f, size)
	case ".wav", ".wave":
		d = wavDuration(f, size)
	case ".wma", ".asf":
		d = asfDuration(f)
	}
	if d < 0 || d > 100*3600 { // nonsense from a damaged header
		return 0
	}
	return d
}

// CanProbeDuration reports whether Duration understands path's format.
func CanProbeDuration(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp3", ".mp2", ".mpga", ".flac", ".ogg", ".oga", ".opus",
		".m4a", ".m4b", ".mp4", ".aac", ".alac", ".wav", ".wave", ".wma", ".asf":
		return true
	}
	return false
}

// id3v2Size returns the size of an ID3v2 tag at the start of r, or 0.
func id3v2Size(r io.ReaderAt) int64 {
	var h [10]byte
	if _, err := r.ReadAt(h[:], 0); err != nil || string(h[:3]) != "ID3" {
		return 0
	}
	n := int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f)
	n += 10
	if h[5]&0x10 != 0 { // footer present
		n += 10
	}
	return n
}

// ---- MP3 ----

var (
	mp3Bitrates = [2][3][16]int{ // [mpeg1?0:1][layer I,II,III] kbps
		{
			{0, 32, 64, 96, 128, 160, 192, 224, 256, 288, 320, 352, 384, 416, 448, 0},
			{0, 32, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 384, 0},
			{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0},
		},
		{
			{0, 32, 48, 56, 64, 80, 96, 112, 128, 144, 160, 176, 192, 224, 256, 0},
			{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
			{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0},
		},
	}
	mp3Rates = [4][3]int{ // [version bits] sample rates
		{11025, 12000, 8000},  // MPEG 2.5
		{},                    // reserved
		{22050, 24000, 16000}, // MPEG 2
		{44100, 48000, 32000}, // MPEG 1
	}
)

type mp3Frame struct {
	mpeg1   bool
	layer   int // 1, 2 or 3
	bitrate int // kbps
	rate    int // Hz
	mono    bool
	length  int // bytes, including the header
	samples int // per frame
}

func parseMP3Header(h []byte) (mp3Frame, bool) {
	if len(h) < 4 || h[0] != 0xff || h[1]&0xe0 != 0xe0 {
		return mp3Frame{}, false
	}
	version := int(h[1]>>3) & 3
	layerBits := int(h[1]>>1) & 3
	brIdx := int(h[2] >> 4)
	srIdx := int(h[2]>>2) & 3
	if version == 1 || layerBits == 0 || brIdx == 0 || brIdx == 15 || srIdx == 3 {
		return mp3Frame{}, false
	}
	fr := mp3Frame{mpeg1: version == 3, layer: 4 - layerBits, mono: h[3]>>6 == 3}
	v := 1
	if fr.mpeg1 {
		v = 0
	}
	fr.bitrate = mp3Bitrates[v][fr.layer-1][brIdx]
	fr.rate = mp3Rates[version][srIdx]
	pad := int(h[2]>>1) & 1
	switch {
	case fr.layer == 1:
		fr.samples = 384
		fr.length = (12*fr.bitrate*1000/fr.rate + pad) * 4
	case fr.layer == 3 && !fr.mpeg1:
		fr.samples = 576
		fr.length = 72*fr.bitrate*1000/fr.rate + pad
	default:
		fr.samples = 1152
		fr.length = 144*fr.bitrate*1000/fr.rate + pad
	}
	return fr, fr.length > 4
}

func mp3Duration(f io.ReaderAt, size int64) float64 {
	start := id3v2Size(f)
	buf := make([]byte, 64*1024)
	n, _ := f.ReadAt(buf, start)
	buf = buf[:n]

	// first frame header that is followed by another valid header
	pos, fr := -1, mp3Frame{}
	for i := 0; i+4 <= len(buf); i++ {
		h, ok := parseMP3Header(buf[i:])
		if !ok {
			continue
		}
		next := i + h.length
		if next+4 <= len(buf) {
			if _, ok := parseMP3Header(buf[next:]); !ok {
				continue
			}
		}
		pos, fr = i, h
		break
	}
	if pos < 0 {
		return 0
	}
	frame := buf[pos:]

	// Xing / Info header (VBR, and LAME's CBR "Info")
	side := 32
	switch {
	case fr.mpeg1 && fr.mono:
		side = 17
	case !fr.mpeg1 && !fr.mono:
		side = 17
	case !fr.mpeg1 && fr.mono:
		side = 9
	}
	if x := 4 + side; x+12 <= len(frame) {
		if id := string(frame[x : x+4]); id == "Xing" || id == "Info" {
			flags := binary.BigEndian.Uint32(frame[x+4:])
			if flags&1 != 0 {
				if frames := binary.BigEndian.Uint32(frame[x+8:]); frames > 0 {
					return float64(frames) * float64(fr.samples) / float64(fr.rate)
				}
			}
		}
	}
	// VBRI (Fraunhofer), always 32 bytes after the header
	if x := 4 + 32; x+18 <= len(frame) && string(frame[x:x+4]) == "VBRI" {
		if frames := binary.BigEndian.Uint32(frame[x+14:]); frames > 0 {
			return float64(frames) * float64(fr.samples) / float64(fr.rate)
		}
	}

	// constant bitrate: audio bytes / byte rate
	audio := size - start - int64(pos)
	var tag [3]byte
	if size >= 128 {
		if _, err := f.ReadAt(tag[:], size-128); err == nil && string(tag[:]) == "TAG" {
			audio -= 128
		}
	}
	if audio <= 0 {
		return 0
	}
	return float64(audio) * 8 / float64(fr.bitrate*1000)
}

// ---- FLAC ----

func flacDuration(f io.ReaderAt) float64 {
	start := id3v2Size(f) // some taggers put ID3 in front of FLAC
	var b [4 + 4 + 34]byte
	if _, err := f.ReadAt(b[:], start); err != nil || string(b[:4]) != "fLaC" {
		return 0
	}
	if b[4]&0x7f != 0 { // first block must be STREAMINFO
		return 0
	}
	si := b[8:]
	rate := int(si[10])<<12 | int(si[11])<<4 | int(si[12])>>4
	total := uint64(si[13]&0x0f)<<32 | uint64(binary.BigEndian.Uint32(si[14:]))
	if rate == 0 {
		return 0
	}
	return float64(total) / float64(rate)
}

// ---- Ogg (Vorbis, Opus) ----

func oggDuration(f io.ReaderAt, size int64) float64 {
	var first [27 + 255 + 64]byte
	n, _ := f.ReadAt(first[:], 0)
	if n < 28 || string(first[:4]) != "OggS" {
		return 0
	}
	serial := binary.LittleEndian.Uint32(first[14:])
	segs := int(first[26])
	data := first[27+segs : n]

	var rate, preSkip float64
	switch {
	case len(data) >= 16 && string(data[:7]) == "\x01vorbis":
		rate = float64(binary.LittleEndian.Uint32(data[12:]))
	case len(data) >= 12 && string(data[:8]) == "OpusHead":
		rate = 48000 // Opus granules always count 48 kHz samples
		preSkip = float64(binary.LittleEndian.Uint16(data[10:]))
	default:
		return 0
	}
	if rate == 0 {
		return 0
	}

	// last page of this stream: search backwards from the end
	const chunk = 64 * 1024
	for end := size; end > 0; end -= chunk - 27 {
		off := max(end-chunk, 0)
		buf := make([]byte, end-off)
		if _, err := f.ReadAt(buf, off); err != nil && err != io.EOF {
			return 0
		}
		for i := bytes.LastIndex(buf, []byte("OggS")); i >= 0; i = bytes.LastIndex(buf[:i], []byte("OggS")) {
			if i+27 > len(buf) {
				continue
			}
			granule := int64(binary.LittleEndian.Uint64(buf[i+6:]))
			if binary.LittleEndian.Uint32(buf[i+14:]) == serial && granule > 0 {
				return (float64(granule) - preSkip) / rate
			}
		}
		if off == 0 {
			break
		}
	}
	return 0
}

// ---- MP4 / M4A ----

func mp4Duration(f io.ReaderAt, size int64) float64 {
	moov, moovSize, ok := mp4Find(f, 0, size, "moov")
	if !ok {
		return 0
	}
	mvhd, mvhdSize, ok := mp4Find(f, moov, moov+moovSize, "mvhd")
	if !ok || mvhdSize < 32 {
		return 0
	}
	var b [32]byte
	if _, err := f.ReadAt(b[:], mvhd); err != nil {
		return 0
	}
	var scale uint32
	var dur uint64
	if b[0] == 1 { // version 1: 64-bit times
		scale = binary.BigEndian.Uint32(b[20:])
		dur = binary.BigEndian.Uint64(b[24:])
	} else {
		scale = binary.BigEndian.Uint32(b[12:])
		dur = uint64(binary.BigEndian.Uint32(b[16:]))
	}
	if scale == 0 {
		return 0
	}
	return float64(dur) / float64(scale)
}

// mp4Find looks for a box called name among the boxes in [start, end) and
// returns the offset and size of its contents.
func mp4Find(f io.ReaderAt, start, end int64, name string) (int64, int64, bool) {
	var h [16]byte
	for pos := start; pos+8 <= end; {
		if _, err := f.ReadAt(h[:8], pos); err != nil {
			return 0, 0, false
		}
		boxSize := int64(binary.BigEndian.Uint32(h[:]))
		header := int64(8)
		switch boxSize {
		case 0: // to the end
			boxSize = end - pos
		case 1: // 64-bit size follows
			if _, err := f.ReadAt(h[8:16], pos+8); err != nil {
				return 0, 0, false
			}
			boxSize = int64(binary.BigEndian.Uint64(h[8:]))
			header = 16
		}
		if boxSize < header || pos+boxSize > end {
			return 0, 0, false
		}
		if string(h[4:8]) == name {
			return pos + header, boxSize - header, true
		}
		pos += boxSize
	}
	return 0, 0, false
}

// ---- WAV ----

func wavDuration(f io.ReaderAt, size int64) float64 {
	var h [12]byte
	if _, err := f.ReadAt(h[:], 0); err != nil || string(h[:4]) != "RIFF" || string(h[8:12]) != "WAVE" {
		return 0
	}
	var byteRate uint32
	var c [16]byte
	for pos := int64(12); pos+8 <= size; {
		if _, err := f.ReadAt(c[:8], pos); err != nil {
			return 0
		}
		n := int64(binary.LittleEndian.Uint32(c[4:]))
		switch string(c[:4]) {
		case "fmt ":
			if _, err := f.ReadAt(c[:12], pos+8); err != nil {
				return 0
			}
			byteRate = binary.LittleEndian.Uint32(c[8:])
		case "data":
			if byteRate == 0 {
				return 0
			}
			if n == 0xffffffff || pos+8+n > size { // streamed or truncated
				n = size - pos - 8
			}
			return float64(n) / float64(byteRate)
		}
		pos += 8 + n + n&1 // chunks are padded to even sizes
	}
	return 0
}

// ---- WMA / ASF ----

var (
	asfHeaderGUID    = []byte{0x30, 0x26, 0xb2, 0x75, 0x8e, 0x66, 0xcf, 0x11, 0xa6, 0xd9, 0x00, 0xaa, 0x00, 0x62, 0xce, 0x6c}
	asfFilePropsGUID = []byte{0xa1, 0xdc, 0xab, 0x8c, 0x47, 0xa9, 0xcf, 0x11, 0x8e, 0xe4, 0x00, 0xc0, 0x0c, 0x20, 0x53, 0x65}
)

func asfDuration(f io.ReaderAt) float64 {
	var h [30]byte
	if _, err := f.ReadAt(h[:], 0); err != nil || !bytes.Equal(h[:16], asfHeaderGUID) {
		return 0
	}
	headerEnd := int64(binary.LittleEndian.Uint64(h[16:]))
	count := binary.LittleEndian.Uint32(h[24:])
	var o [104]byte
	pos := int64(30)
	for i := uint32(0); i < count && pos+24 <= headerEnd; i++ {
		if _, err := f.ReadAt(o[:24], pos); err != nil {
			return 0
		}
		objSize := int64(binary.LittleEndian.Uint64(o[16:]))
		if objSize < 24 {
			return 0
		}
		if bytes.Equal(o[:16], asfFilePropsGUID) {
			if _, err := f.ReadAt(o[:], pos); err != nil {
				return 0
			}
			play := binary.LittleEndian.Uint64(o[64:])    // 100 ns units
			preroll := binary.LittleEndian.Uint64(o[80:]) // ms
			return float64(play)/1e7 - float64(preroll)/1000
		}
		pos += objSize
	}
	return 0
}
