#!/usr/bin/env bash
# Builds the release files for Windows and Linux, and the macOS binaries
# that scripts/macos-release.sh turns into a signed app on a Mac.
#
#   scripts/release.sh            (or: just release)
#
# Output in dist/release/<version>/:
#   Voice-Pack-Manager-<version>-windows-x64.zip     Voice Pack Manager.exe
#   Voice-Pack-Manager-<version>-windows-arm64.zip
#   voice-pack-manager-<version>-linux-x64.tar.gz    voice-pack-manager
#   voice-pack-manager-<version>-linux-arm64.tar.gz
#   macos/voice-pack-manager-{arm64,amd64}           input for macos-release.sh
#   SHA256SUMS
set -euo pipefail
export COPYFILE_DISABLE=1 # no ._ files in archives made on a Mac
cd "$(dirname "$0")/.."

version="${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
version="${version#v}"
out="dist/release/$version"
ldflags="-s -w -X main.version=$version"

if [[ "$version" == *dirty* ]]; then
	echo "warning: building from a working tree with uncommitted changes ($version)" >&2
fi

echo "==> Building the UI"
(cd web && { [ -d node_modules/.bin ] || npm ci; } && npm run build)

rm -rf "$out"
mkdir -p "$out/macos"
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

Your packs are saved in Documents/Voice Pack Manager.

This is an independent project and is not affiliated with or endorsed by
the Valetudo project, Roborock or Xiaomi. MIT License, see LICENSE.txt.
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
	(cd "$dir" && zip -q -X "$OLDPWD/$out/Voice-Pack-Manager-$version-windows-$name.zip" ./*)

	# Linux
	dir="$stage/linux-$arch/voice-pack-manager-$version"
	mkdir -p "$dir"
	build linux "$arch" "$dir/voice-pack-manager"
	readme >"$dir/README.txt"
	cp LICENSE "$dir/LICENSE.txt"
	tar -C "$(dirname "$dir")" -czf "$out/voice-pack-manager-$version-linux-$name.tar.gz" "$(basename "$dir")"

	# macOS: signed and packed on a Mac by scripts/macos-release.sh.
	build darwin "$arch" "$out/macos/voice-pack-manager-$arch"
done

sha256() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }
(cd "$out" && sha256 ./*.zip ./*.tar.gz | sed 's| \./| |' >SHA256SUMS)

echo
echo "Release files for $version in $out:"
ls -l "$out"
echo
echo "Next, on a Mac: scripts/macos-release.sh $out/macos"
