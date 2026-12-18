// Package version holds the app's version number.
package version

// Version is the app's version, shown in the app and by "voice-pack-manager
// version". Change it with `just set-version <x.y.z>`, which also commits and
// tags it. Release builds override it with the exact build, such as
// "0.8.0-2-gabc1234" for two commits after the tag, using
// -ldflags "-X github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/version.Version=...".
var Version = "0.9.1"
