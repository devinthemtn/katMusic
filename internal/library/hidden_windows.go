package library

import (
	"io/fs"
	"syscall"
)

const hiddenAttrs = syscall.FILE_ATTRIBUTE_HIDDEN | syscall.FILE_ATTRIBUTE_SYSTEM

func osHidden(path string, d fs.DirEntry) bool {
	if info, err := d.Info(); err == nil {
		if a, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
			return a.FileAttributes&hiddenAttrs != 0
		}
	}
	return osHiddenPath(path)
}

func osHiddenPath(path string) bool {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	a, err := syscall.GetFileAttributes(p)
	return err == nil && a&hiddenAttrs != 0
}
