// Package voicepackmanager holds the program's license texts, so the app can
// show them. The program itself is in cmd/voice-pack-manager.
package voicepackmanager

import _ "embed"

//go:embed LICENSE
var license string

//go:embed THIRD_PARTY_NOTICES.txt
var notices string

// Licenses returns the program's own license followed by the licenses of the
// third-party software built into it (THIRD_PARTY_NOTICES.txt, made by
// tools/notices).
func Licenses() string {
	return "Voice Pack Manager for Valetudo\n" +
		"===============================\n\n" +
		license + "\n\n" + notices
}
