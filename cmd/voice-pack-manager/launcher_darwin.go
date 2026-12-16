package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// launchedFromApp handles a start from the macOS app bundle (Voice Pack
// Manager.app). macOS doesn't start an app a second time while it runs, so
// if the server ran in the app's own process, opening the app again would
// do nothing. Instead, the app's process starts the server as a separate
// background process and exits at once; opening the app again then starts
// a new launcher, which finds the running server and opens a browser tab.
//
// It returns true if it handled the start.
func launchedFromApp(args []string) bool {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-psn") || os.Getenv("VPM_CHILD") == "1" {
		return false
	}
	exe, err := os.Executable()
	if err != nil || !strings.Contains(exe, ".app/Contents/MacOS/") {
		return false
	}
	logFile := filepath.Join(os.Getenv("HOME"), "Library", "Logs", "Voice Pack Manager.log")
	cmd := exec.Command(exe, "serve", "-log-file", logFile)
	cmd.Env = append(os.Environ(), "VPM_CHILD=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return false
	}
	cmd.Process.Release()
	return true
}
