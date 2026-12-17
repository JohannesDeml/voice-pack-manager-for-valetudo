# Shared by release.sh, macos-release.sh and the justfile (sourced, not run).
#
# The version is the one in internal/version/version.go (set with
# `just set-version`). Built exactly on its tag v<version> it stays as is;
# commits after the tag give "0.8.0-2-gabc1234", uncommitted changes add
# "-dirty". $VERSION overrides all of this.
# Release files go into dist/release/<YYYY-MM-DD>-<version>/, dated the day
# that folder was first made; build leftovers (the macOS binaries) into
# dist/build/<version>/.

version_file=internal/version/version.go
version_var=github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/version.Version

# The version written in version.go.
source_version() {
	sed -n 's/^var Version = "\(.*\)"$/\1/p' "$version_file"
}

release_version() {
	if [ -n "${VERSION:-}" ]; then
		echo "${VERSION#v}"
		return
	fi
	local n v
	n="$(source_version)"
	[ -n "$n" ] || { echo "error: no version found in $version_file" >&2; return 1; }
	v="$(git describe --tags --match "v$n" --dirty 2>/dev/null || true)"
	if [ -z "$v" ]; then
		v="$n-$(git describe --always --dirty 2>/dev/null || echo dev)"
		echo "warning: there is no tag v$n; set versions with 'just set-version'. Using $v" >&2
	fi
	v="${v#v}"
	if [[ "$v" == *dirty* ]]; then
		echo "warning: building from a working tree with uncommitted changes ($v)" >&2
	fi
	echo "$v"
}

# The release folder for a version: the existing one, if any, else today's.
release_dir() {
	local existing
	existing="$(ls -d dist/release/????-??-??-"$1" 2>/dev/null | tail -1 || true)"
	echo "${existing:-dist/release/$(date +%F)-$1}"
}

build_dir() { echo "dist/build/$1"; }

# Sets a new version: writes version.go, commits it and tags the commit.
set_version() {
	local new="${1#v}" tmp
	if ! [[ "$new" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
		echo "error: '$new' is not a version like 0.8.0 (or 0.9.0-beta.1)" >&2
		return 1
	fi
	if git rev-parse -q --verify "refs/tags/v$new" >/dev/null; then
		echo "error: the tag v$new exists already" >&2
		return 1
	fi
	if ! git diff --quiet || ! git diff --cached --quiet; then
		echo "error: commit or stash your changes first; the version commit should only change the version" >&2
		return 1
	fi
	tmp="$(mktemp)"
	sed "s/^var Version = \".*\"$/var Version = \"$new\"/" "$version_file" >"$tmp"
	cat "$tmp" >"$version_file"
	rm -f "$tmp"
	[ "$(source_version)" = "$new" ] || { echo "error: could not update $version_file" >&2; return 1; }
	git add "$version_file"
	if git diff --cached --quiet; then
		echo "Version is $new already; only tagging."
	else
		git commit -q -m "Version $new"
	fi
	git tag -a "v$new" -m "Version $new"
	echo "Version $new: committed and tagged v$new."
	echo "To publish: git push && git push origin v$new"
}
