//go:build !darwin

package main

// launchedFromApp is only needed for the macOS app bundle.
func launchedFromApp(args []string) bool { return false }
