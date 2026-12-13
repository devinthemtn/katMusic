//go:build !windows

package library

import "io/fs"

func osHidden(string, fs.DirEntry) bool { return false }

func osHiddenPath(string) bool { return false }
