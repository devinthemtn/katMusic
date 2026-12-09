package library

// Positions in a book are (file, seconds into that file). These helpers
// convert to and from an offset from the start of the whole book, and find
// chapters, so skipping and progress work across file boundaries.

// BookOffset returns the time from the start of the book to pos seconds into
// file filePos, given each file's duration.
func BookOffset(durations []float64, filePos int, pos float64) float64 {
	off := 0.0
	for i := 0; i < filePos && i < len(durations); i++ {
		off += durations[i]
	}
	return off + max(pos, 0)
}

// BookLocate is the inverse of BookOffset: the file and the time within it
// for an offset into the book, clamped to the book's start and end.
func BookLocate(durations []float64, offset float64) (filePos int, pos float64) {
	if len(durations) == 0 || offset <= 0 {
		return 0, 0
	}
	for i, d := range durations {
		if offset < d || i == len(durations)-1 {
			return i, min(offset, d)
		}
		offset -= d
	}
	return 0, 0 // unreachable
}

// chapterSlack: a position this close before a chapter's start counts as in
// it (seeks can land a little early).
const chapterSlack = 0.25

// ChapterAt returns the index of the chapter playing at pos seconds into file
// filePos: the last chapter of that file starting at or before pos. It
// returns -1 when chapters is empty.
func ChapterAt(chapters []Chapter, filePos int, pos float64) int {
	at := -1
	for i, c := range chapters {
		if c.FilePos < filePos || (c.FilePos == filePos && c.Start <= pos+chapterSlack) {
			at = i
		} else {
			break
		}
	}
	if at < 0 && len(chapters) > 0 {
		at = 0
	}
	return at
}
