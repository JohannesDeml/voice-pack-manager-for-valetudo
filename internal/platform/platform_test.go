package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMoveOldDataDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)        // Unix
	t.Setenv("USERPROFILE", home) // Windows
	old := filepath.Join(home, "Documents", AppName)
	if err := os.MkdirAll(filepath.Join(old, "official"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := DefaultDataDir()
	if err != nil || dir != filepath.Join(home, ".voicepacks") {
		t.Fatalf("default %q, %v", dir, err)
	}
	if moved, err := MoveOldDataDir(dir); err != nil || moved != old {
		t.Fatalf("moved %q, %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "official")); err != nil {
		t.Fatal("library not moved")
	}
	// Once the new folder exists, nothing moves any more.
	os.MkdirAll(old, 0o755)
	if moved, err := MoveOldDataDir(dir); err != nil || moved != "" {
		t.Fatalf("moved again: %q, %v", moved, err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("old folder touched")
	}
}
