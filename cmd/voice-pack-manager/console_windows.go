package main

import (
	"os"
	"syscall"
)

// hasConsole says whether output reaches a terminal. Release builds for
// Windows are GUI programs (-H=windowsgui), so double-clicking them opens no
// console window; started from a terminal they attach to its console, so
// the command-line tools can still print.
var hasConsole = attachConsole()

func attachConsole() bool {
	// A console build already has one.
	if _, err := os.Stdout.Stat(); err == nil {
		return true
	}
	const attachParentProcess = ^uintptr(0) // (DWORD)-1
	r, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("AttachConsole").Call(attachParentProcess)
	if r == 0 {
		return false
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = f
	}
	return true
}
