//go:build !linux && !windows

package services

import "errors"

func revealFile(string) error { return errors.New("show in folder is not supported on this OS") }
