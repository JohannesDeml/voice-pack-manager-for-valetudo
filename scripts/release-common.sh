# Shared by release.sh and macos-release.sh (sourced, not run).
#
# The version comes from the latest tag "v1.2.3" -> "1.2.3" (or "1.2.3-4-gabc1234"
# for commits after it), or from $VERSION. Release files go into
# dist/release/<YYYY-MM-DD>-<version>/, dated the day that folder was first
# made; build leftovers (the macOS binaries) into dist/build/<version>/.

release_version() {
	local v="${VERSION:-}"
	[ -n "$v" ] || v="$(git describe --tags --match 'v[0-9]*' --dirty 2>/dev/null || true)"
	if [ -z "$v" ]; then
		v="0.0.0-$(git describe --always --dirty 2>/dev/null || echo dev)"
		echo "warning: no version tag (like v0.8.0) found, using $v" >&2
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
