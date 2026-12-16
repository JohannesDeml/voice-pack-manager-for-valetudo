// Package web holds the browser UI (a Svelte app in this folder) and embeds
// its build output, web/dist, into the Go binary.
package web

import (
	"embed"
	"io/fs"
)

// dist holds the output of `npm run build`. Without a build it holds only
// .gitkeep, which keeps the folder (and this embed) valid.
//
//go:embed all:dist
var dist embed.FS

// Assets returns the built UI, and false if the UI has not been built.
func Assets() (fs.FS, bool) {
	sub, err := fs.Sub(dist, "dist")
	if err != nil {
		return nil, false
	}
	if _, err := fs.Stat(sub, "index.html"); err != nil {
		return nil, false
	}
	return sub, true
}
