package voicepackmanager

import (
	"strings"
	"testing"
)

func TestLicenses(t *testing.T) {
	got := Licenses()
	if license == "" || !strings.Contains(got, license) {
		t.Error("licenses lack the program's own license")
	}
	for _, want := range []string{"Go (BSD-3-Clause)", "Svelte (MIT)", "clsx (MIT)", "Vite (MIT)"} {
		if !strings.Contains(got, want) {
			t.Errorf("licenses lack %q", want)
		}
	}
}
