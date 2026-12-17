package main

import (
	"os"
	"strings"
	"testing"
)

// The UI's copy of the icon must match the design; `just icon` remakes it.
func TestWebSVGUpToDate(t *testing.T) {
	src, err := os.ReadFile("../../docs/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../web/src/assets/icon.svg")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != webSVG(string(src)) {
		t.Fatal("web/src/assets/icon.svg is older than docs/icon.svg: run `just icon`")
	}
	for _, s := range []string{"inkscape", "sodipodi", "<?xml"} {
		if strings.Contains(string(got), s) {
			t.Errorf("the UI's icon still contains %q", s)
		}
	}
}
