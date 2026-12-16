// Package platform holds the few things that differ between operating
// systems: where data lives and how to open a browser.
package platform

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// AppName is the folder name used for the app's data.
const AppName = "Voice Pack Manager"

// DefaultDataDir returns the default library folder: "Voice Pack Manager" in
// the user's Documents folder, so recordings are easy to find and back up.
// Without a Documents folder (some Linux setups) it falls back to the
// platform's data directory.
func DefaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if info, err := os.Stat(filepath.Join(home, "Documents")); err == nil && info.IsDir() {
		return filepath.Join(home, "Documents", AppName), nil
	}
	if runtime.GOOS == "linux" {
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			return filepath.Join(x, "voice-pack-manager"), nil
		}
		return filepath.Join(home, ".local", "share", "voice-pack-manager"), nil
	}
	return filepath.Join(home, AppName), nil
}

// DefaultConfigDir returns the folder for settings, like the robot's
// address: the platform's config folder, not the library, which may be
// synced to the cloud.
func DefaultConfigDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "linux" {
		return filepath.Join(dir, "voice-pack-manager"), nil
	}
	return filepath.Join(dir, AppName), nil
}

// OpenBrowser opens url in the user's default browser.
func OpenBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "linux", "freebsd", "openbsd", "netbsd":
		cmd = exec.Command("xdg-open", url)
	default:
		return errors.New("platform: don't know how to open a browser on " + runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // reap the process
	return nil
}

// OpenFolder shows a folder in the system's file manager.
func OpenFolder(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", path)
	case "windows":
		cmd = exec.Command("explorer", path)
	case "linux", "freebsd", "openbsd", "netbsd":
		cmd = exec.Command("xdg-open", path)
	default:
		return errors.New("platform: don't know how to open a folder on " + runtime.GOOS)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}
