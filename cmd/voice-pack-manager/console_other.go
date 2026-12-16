//go:build !windows

package main

// hasConsole says whether output reaches a terminal. The macOS app bundle
// passes -log-file instead.
const hasConsole = true
