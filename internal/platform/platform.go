// Package platform holds the few things that differ between operating
// systems: where data lives and how to open a browser.
package platform

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// AppName is the folder name used for the app's data.
const AppName = "Voice Pack Manager"

// DataDirName is the library folder's name in the home folder.
const DataDirName = ".voicepacks"

// DefaultDataDir returns the default library folder, ~/.voicepacks.
func DefaultDataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, DataDirName), nil
}

// OldDataDirs returns where older versions kept the library by default.
func OldDataDirs() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	dirs := []string{filepath.Join(home, "Documents", AppName), filepath.Join(home, AppName)}
	if runtime.GOOS == "linux" {
		if x := os.Getenv("XDG_DATA_HOME"); x != "" {
			dirs = append(dirs, filepath.Join(x, "voice-pack-manager"))
		}
		dirs = append(dirs, filepath.Join(home, ".local", "share", "voice-pack-manager"))
	}
	return dirs
}

// MoveOldDataDir moves a library from an old default place to dir, if dir
// doesn't exist yet. It returns the folder it moved, if any. When moving
// fails (say, the old folder is on another drive), the error says so and
// the library stays where it was.
func MoveOldDataDir(dir string) (string, error) {
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		return "", nil // there already, or can't tell: leave everything alone
	}
	for _, old := range OldDataDirs() {
		if info, err := os.Stat(old); err != nil || !info.IsDir() {
			continue
		}
		if err := os.Rename(old, dir); err != nil {
			return old, err
		}
		return old, nil
	}
	return "", nil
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
