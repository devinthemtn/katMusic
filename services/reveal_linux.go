package services

import (
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"
)

// revealFile asks the file manager to show path selected (the
// org.freedesktop.FileManager1 interface: Nautilus, Dolphin, Nemo, Thunar…),
// then falls back to opening its folder with xdg-open, and under WSL to
// Windows Explorer.
func revealFile(path string) error {
	if conn, err := dbus.SessionBus(); err == nil {
		uri := (&url.URL{Scheme: "file", Path: path}).String()
		call := conn.Object("org.freedesktop.FileManager1", "/org/freedesktop/FileManager1").
			Call("org.freedesktop.FileManager1.ShowItems", 0, []string{uri}, "")
		if call.Err == nil {
			return nil
		}
	}
	if _, err := exec.LookPath("xdg-open"); err == nil {
		return startDetached("xdg-open", filepath.Dir(path))
	}
	if _, err := exec.LookPath("explorer.exe"); err == nil { // WSL interop
		out, err := exec.Command("wslpath", "-w", path).Output()
		if err == nil {
			// `/select,` and the path as separate arguments survive the
			// interop's quoting of paths with spaces
			return startDetached("explorer.exe", "/select,", strings.TrimSpace(string(out)))
		}
	}
	return startDetached("xdg-open", filepath.Dir(path)) // reports "not found"
}

func startDetached(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap; explorer.exe exits 1 even on success
	return nil
}
