#!/usr/bin/env bash
# Builds the release files for Windows and Linux, and the macOS binaries
# that scripts/macos-release.sh turns into a signed app on a Mac.
#
#   scripts/release.sh            (or: just release)
#
# The version is the latest "v1.2.3" git tag, or $VERSION (see
# release-common.sh). Output in dist/release/<YYYY-MM-DD>-<version>/, the
# files to upload:
#   Voice-Pack-Manager-<version>-windows-x64.zip     Voice Pack Manager.exe
#   Voice-Pack-Manager-<version>-windows-arm64.zip
#   voice-pack-manager-<version>-linux-x64.tar.gz    voice-pack-manager
#   voice-pack-manager-<version>-linux-arm64.tar.gz
#   SHA256SUMS
# and in dist/build/<version>/macos/ the macOS binaries for macos-release.sh.
set -euo pipefail
export COPYFILE_DISABLE=1 # no ._ files in archives made on a Mac
cd "$(dirname "$0")/.."

. scripts/release-common.sh
version="$(release_version)"
out="$(release_dir "$version")"
macos="$(build_dir "$version")/macos"
ldflags="-s -w -X $version_var=$version"

echo "==> Building the UI"
(cd web && { [ -d node_modules/.bin ] || npm ci; } && npm run build)
go run ./tools/notices -check

# Rebuilding a version replaces its files but keeps a .dmg made earlier.
mkdir -p "$out" "$macos"
rm -f "$out"/*.zip "$out"/*.tar.gz "$out/SHA256SUMS" "$macos"/voice-pack-manager-*
stage="$(mktemp -d)"
# The Windows icon, as resources the Go linker puts into the .exe.
syso="cmd/voice-pack-manager/rsrc_windows_amd64.syso cmd/voice-pack-manager/rsrc_windows_arm64.syso"
trap 'rm -rf "$stage"; rm -f $syso' EXIT
go run ./tools/mkicon -syso cmd/voice-pack-manager -arch amd64,arm64

readme() {
	# A short read-me for the archives; the full one is online.
	cat <<TXT
Voice Pack Manager for Valetudo $version

Create, change and install voice packs for robot vacuums running Valetudo.
Start the program; it opens in your web browser. To quit, use "Quit app" in
the app, or close its browser tabs: it quits by itself a minute later.

Your packs are saved in the folder .voicepacks in your home folder.

This is an independent project and is not affiliated with or endorsed by
the Valetudo project, Roborock or Xiaomi. MIT License, see LICENSE.txt.
The licenses of the third-party software in it are in
THIRD_PARTY_NOTICES.txt, and in the app under "Licenses".
TXT
}

# Windows line endings (BSD sed has no \r).
crlf() { awk '{ printf "%s\r\n", $0 }'; }

build() { # goos goarch output [extra ldflags]
	echo "==> $1/$2"
	CGO_ENABLED=0 GOOS="$1" GOARCH="$2" go build -trimpath -ldflags "$ldflags ${4:-}" -o "$3" ./cmd/voice-pack-manager
}

for arch in amd64 arm64; do
	name="x64"; [ "$arch" = arm64 ] && name="arm64"

	# Windows: a GUI program, so double-clicking it opens no console window.
	dir="$stage/windows-$arch"
	mkdir -p "$dir"
	build windows "$arch" "$dir/Voice Pack Manager.exe" "-H=windowsgui"
	readme | crlf >"$dir/README.txt"
	crlf <LICENSE >"$dir/LICENSE.txt"
	crlf <THIRD_PARTY_NOTICES.txt >"$dir/THIRD_PARTY_NOTICES.txt"
	(cd "$dir" && zip -q -X "$OLDPWD/$out/Voice-Pack-Manager-$version-windows-$name.zip" ./*)

	# Linux
	dir="$stage/linux-$arch/voice-pack-manager-$version"
	mkdir -p "$dir"
	build linux "$arch" "$dir/voice-pack-manager"
	readme >"$dir/README.txt"
	cp LICENSE "$dir/LICENSE.txt"
	cp THIRD_PARTY_NOTICES.txt "$dir/"
	tar -C "$(dirname "$dir")" -czf "$out/voice-pack-manager-$version-linux-$name.tar.gz" "$(basename "$dir")"

	# macOS: signed and packed on a Mac by scripts/macos-release.sh.
	build darwin "$arch" "$macos/voice-pack-manager-$arch"
done

sha256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
(cd "$out" && shopt -s nullglob && sha256 ./*.zip ./*.tar.gz ./*.dmg | sed 's| \./| |' >SHA256SUMS)

echo
echo "Release files for $version in $out:"
ls -l "$out"
echo
echo "Next, on a Mac: just release-macos $macos"
