#!/usr/bin/env bash
# Makes the signed and notarized macOS app on a Mac, from the binaries that
# scripts/release.sh built (or builds them itself if no folder is given).
#
#   scripts/macos-release.sh [dist/build/<version>/macos]
#   (or: just release-macos)
#
# Needs Xcode's command-line tools and, for signing, a "Developer ID
# Application" certificate in the keychain. For notarizing, store an
# app-specific password once:
#
#   xcrun notarytool store-credentials vpm-notary \
#       --apple-id you@example.com --team-id TEAMID
#
# Environment:
#   SIGN_IDENTITY   certificate to sign with (default: the first
#                   "Developer ID Application" one in the keychain)
#   NOTARY_PROFILE  notarytool keychain profile (default: vpm-notary)
#   SKIP_NOTARIZE=1 sign only (for a quick local test)
#   SKIP_SIGN=1     neither sign nor notarize (ad-hoc signature)
#
# Output in dist/release/<YYYY-MM-DD>-<version>/ (the folder release.sh made
# for that version, if there is one):
#   Voice-Pack-Manager-<version>-macos.dmg   the app, for arm64 and x86_64
# The version is the latest "v1.2.3" git tag, or $VERSION.
set -euo pipefail
cd "$(dirname "$0")/.."

[ "$(uname)" = Darwin ] || { echo "error: run this on a Mac" >&2; exit 1; }
. scripts/release-common.sh

# Check the notarization credentials first, not after a few minutes of work.
if [ "${SKIP_SIGN:-}" != 1 ] && [ "${SKIP_NOTARIZE:-}" != 1 ]; then
	profile="${NOTARY_PROFILE:-vpm-notary}"
	if ! xcrun notarytool history --keychain-profile "$profile" >/dev/null 2>&1; then
		cat >&2 <<-EOF
		error: the notarytool profile "$profile" is missing or its credentials don't work.
		Save it once (it asks for an app-specific password from account.apple.com):

		  xcrun notarytool store-credentials $profile --apple-id <apple id> --team-id <team id>

		Or run with SKIP_NOTARIZE=1 to sign only.
		EOF
		exit 1
	fi
fi

in="${1:-}"
if [ -z "$in" ]; then
	version="$(release_version)"
	in="$(build_dir "$version")/macos"
	echo "==> Building the UI and the macOS binaries"
	(cd web && { [ -d node_modules/.bin ] || npm ci; } && npm run build)
	go run ./tools/notices -check
	mkdir -p "$in"
	for arch in arm64 amd64; do
		CGO_ENABLED=0 GOOS=darwin GOARCH=$arch go build -trimpath \
			-ldflags "-s -w -X $version_var=$version" -o "$in/voice-pack-manager-$arch" ./cmd/voice-pack-manager
	done
fi
in="$(cd "$in" && pwd)"
version="$("$in/voice-pack-manager-arm64" version 2>/dev/null || "$in/voice-pack-manager-amd64" version)"
out="$(release_dir "$version")"
mkdir -p "$out"
out="$(cd "$out" && pwd)"
# CFBundleShortVersionString wants numbers: "1.2.0" from "1.2.0-3-gabc".
short="$(echo "$version" | sed -E 's/^([0-9]+(\.[0-9]+)*).*/\1/')"
[[ "$short" =~ ^[0-9] ]] || short="0.0.0"
build="$(git rev-list --count HEAD 2>/dev/null || echo 1)"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
app="$work/Voice Pack Manager.app"

echo "==> Assembling the app ($version)"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create -output "$app/Contents/MacOS/voice-pack-manager" \
	"$in/voice-pack-manager-arm64" "$in/voice-pack-manager-amd64"
sed -e "s/{{VERSION}}/$short/" -e "s/{{BUILD}}/$build/" packaging/Info.plist >"$app/Contents/Info.plist"
plutil -lint "$app/Contents/Info.plist" >/dev/null

iconset="$work/AppIcon.iconset"
mkdir -p "$iconset"
for size in 16 32 128 256 512; do
	sips -z $size $size packaging/icon-macos.png --out "$iconset/icon_${size}x${size}.png" >/dev/null
	sips -z $((size * 2)) $((size * 2)) packaging/icon-macos.png --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/AppIcon.icns"
cp LICENSE "$app/Contents/Resources/LICENSE.txt"
cp THIRD_PARTY_NOTICES.txt "$app/Contents/Resources/"

if [ "${SKIP_SIGN:-}" = 1 ]; then
	echo "==> Ad-hoc signing (SKIP_SIGN=1)"
	codesign --force --sign - "$app"
else
	identity="${SIGN_IDENTITY:-$(security find-identity -v -p codesigning | sed -nE 's/.*"(Developer ID Application: [^"]+)".*/\1/p' | head -1)}"
	[ -n "$identity" ] || { echo "error: no Developer ID Application certificate found; set SIGN_IDENTITY" >&2; exit 1; }
	echo "==> Signing with $identity"
	# Hardened runtime and a secure timestamp are required for notarizing.
	codesign --force --options runtime --timestamp --sign "$identity" "$app"
	codesign --verify --strict --verbose=2 "$app"
fi

echo "==> Making the disk image"
dmg="$out/Voice-Pack-Manager-$version-macos.dmg"
rm -f "$dmg"
staging="$work/dmg"
mkdir -p "$staging"
cp -R "$app" "$staging/"
ln -s /Applications "$staging/Applications"
hdiutil create -quiet -volname "Voice Pack Manager" -srcfolder "$staging" -fs HFS+ -format UDZO "$dmg"

if [ "${SKIP_SIGN:-}" != 1 ]; then
	codesign --force --timestamp --sign "$identity" "$dmg"
	if [ "${SKIP_NOTARIZE:-}" = 1 ]; then
		echo "==> Not notarizing (SKIP_NOTARIZE=1)"
	else
		echo "==> Notarizing (this takes a few minutes)"
		xcrun notarytool submit "$dmg" --keychain-profile "${NOTARY_PROFILE:-vpm-notary}" --wait
		xcrun stapler staple "$dmg"
		xcrun stapler validate "$dmg"
		# Check what Gatekeeper will say about the app inside.
		mnt="$(mktemp -d)"
		hdiutil attach -quiet -nobrowse -readonly -mountpoint "$mnt" "$dmg"
		spctl --assess --type execute --verbose "$mnt/Voice Pack Manager.app" || true
		hdiutil detach -quiet "$mnt"
	fi
fi

if [ -f "$out/SHA256SUMS" ]; then
	(cd "$out" && grep -v -- '-macos.dmg' SHA256SUMS >SHA256SUMS.tmp || true
	 shasum -a 256 "$(basename "$dmg")" >>SHA256SUMS.tmp && mv SHA256SUMS.tmp SHA256SUMS)
fi
echo
echo "Done: $dmg"
