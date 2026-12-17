package version

import (
	"os"
	"regexp"
	"testing"
)

// `just set-version` and scripts/release-common.sh find the version with
// this pattern, so the line must keep its form.
func TestVersionLine(t *testing.T) {
	src, err := os.ReadFile("version.go")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^var Version = "([^"]*)"$`).FindSubmatch(src)
	if m == nil {
		t.Fatal(`version.go has no line 'var Version = "x.y.z"'`)
	}
	if !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`).Match(m[1]) {
		t.Errorf("version %q is not x.y.z", m[1])
	}
}
