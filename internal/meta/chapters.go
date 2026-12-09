package meta

import (
	"bytes"
	"io"
	"os"
)

// HasID3Chapters reports whether an MP3's ID3v2 tag has chapter frames
// (CHAP), cheaply: it reads only the tag. Used to decide which MP3s are
// worth opening with libmpv to read their chapters.
func HasID3Chapters(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var h [10]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[:3]) != "ID3" || h[3] < 3 {
		return false
	}
	// tag size: a 28-bit "syncsafe" integer
	size := int64(h[6]&0x7f)<<21 | int64(h[7]&0x7f)<<14 | int64(h[8]&0x7f)<<7 | int64(h[9]&0x7f)
	if size <= 0 || size > 64<<20 {
		return false
	}
	tag := make([]byte, size)
	n, _ := io.ReadFull(f, tag)
	return bytes.Contains(tag[:n], []byte("CHAP"))
}
