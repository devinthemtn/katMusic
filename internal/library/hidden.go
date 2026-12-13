package library

import (
	"io/fs"
	"path/filepath"
)

// isHidden reports whether a file or folder name is hidden by convention
// (a leading dot).
func isHidden(name string) bool { return len(name) > 1 && name[0] == '.' }

// skipEntry reports whether a walked file or folder stays out of the
// library: hidden by name, or, on Windows, marked Hidden or System (what
// Explorer hides). Those include the shadow folders some security software
// leaves next to files, such as HP Sure Click's "~BROMIUM" full of empty
// copies, and $RECYCLE.BIN.
func skipEntry(path string, d fs.DirEntry) bool {
	return isHidden(d.Name()) || osHidden(path, d)
}

// skipPath is skipEntry for a path without a directory entry (a watcher
// event, a rescan of one file): the path itself or its folder.
func skipPath(path string) bool {
	return isHidden(filepath.Base(path)) || osHiddenPath(path) || osHiddenPath(filepath.Dir(path))
}
