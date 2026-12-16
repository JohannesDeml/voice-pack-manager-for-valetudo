// Package robot installs voice packs on the user's robot: it keeps the
// robot's address, serves the pack in the home network and has Valetudo
// download and install it.
package robot

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/valetudo"
)

// Settings is how to reach the robot.
type Settings struct {
	// Address is the robot's Valetudo address, like http://192.168.1.50.
	Address string `json:"address"`
	// Username and Password are only needed if Valetudo's login is on.
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

// Configured reports whether an address is set.
func (s Settings) Configured() bool { return s.Address != "" }

// Client returns a Valetudo client for the settings.
func (s Settings) Client() (*valetudo.Client, error) {
	u, err := valetudo.ParseAddress(s.Address)
	if err != nil {
		return nil, err
	}
	return &valetudo.Client{Base: u, Username: s.Username, Password: s.Password}, nil
}

// Store keeps the settings in a JSON file. The file is only readable by the
// user, since it may hold Valetudo's password.
type Store struct {
	Path string
	mu   sync.Mutex
}

// Load returns the saved settings, or empty ones.
func (s *Store) Load() (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out Settings
	data, err := os.ReadFile(s.Path)
	if errors.Is(err, os.ErrNotExist) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(data, &out)
	return out, err
}

// Save replaces the saved settings. The address is normalized first.
func (s *Store) Save(set Settings) (Settings, error) {
	if set.Address != "" {
		u, err := valetudo.ParseAddress(set.Address)
		if err != nil {
			return set, err
		}
		set.Address = u.String()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := json.MarshalIndent(set, "", "  ")
	if err != nil {
		return set, err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o700); err != nil {
		return set, err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.Path), ".settings-*")
	if err != nil {
		return set, err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		// Windows ignores most of chmod; the folder in the user's profile
		// is private there anyway.
		tmp.Close()
		return set, err
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return set, err
	}
	if err := tmp.Close(); err != nil {
		return set, err
	}
	return set, os.Rename(tmp.Name(), s.Path)
}
