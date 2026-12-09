package services

import (
	"os/exec"
	"syscall"
)

// revealFile opens Explorer with path selected. Explorer parses its own
// command line, and /select,"path" must reach it verbatim, which Go's
// argument quoting would break, so the command line is set directly.
func revealFile(path string) error {
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + path + `"`}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // explorer exits with 1 even on success; just reap it
	return nil
}
