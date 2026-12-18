# Tasks for developing Voice Pack Manager. Run `just` to list them.

# Library used during development, so your real packs stay untouched.
dev_library := env_var_or_default("VPM_DATA", ".dev-library")

default:
    @just --list

# Install the frontend's dependencies
setup:
    cd web && npm ci

# Run the app with hot reload: open http://localhost:5173
dev: _node_modules
    #!/usr/bin/env bash
    set -euo pipefail
    trap 'kill 0' EXIT
    go run ./cmd/voice-pack-manager serve --no-browser --port 8737 --data "{{dev_library}}" --config "{{dev_library}}/.config" &
    cd web && npm run dev

# Pretend to be a robot running Valetudo; use 127.0.0.1:8090 as robot address
fake-robot *args:
    go run ./cmd/voice-pack-manager fake-robot {{args}}

# Run all tests and checks
test: _node_modules
    go vet ./...
    go test ./...
    go run ./tools/notices -check
    cd web && npm run check && npm test

# Build the UI and a binary with it built in, into dist/
build: _node_modules
    #!/usr/bin/env bash
    set -euo pipefail
    . scripts/release-common.sh
    version="$(release_version)"
    (cd web && npm run build)
    go build -trimpath -ldflags "-s -w -X $version_var=$version" -o dist/ ./cmd/voice-pack-manager
    echo "Built dist/voice-pack-manager ($version)"

# Installs the frontend's dependencies when they are missing. Checks .bin, not
# the folder: in the dev container node_modules is a volume that exists empty.
_node_modules:
    @[ -d web/node_modules/.bin ] || (cd web && npm ci)

# Set the app's version (e.g. 0.9.0): commits it and tags the commit v0.9.0
set-version new:
    #!/usr/bin/env bash
    set -euo pipefail
    . scripts/release-common.sh
    set_version "{{new}}"

# Show the version a build would get now
version:
    @bash -c '. scripts/release-common.sh; release_version'

# Build the release files for Windows and Linux into dist/release/<date>-<version>/
release:
    scripts/release.sh

# On a Mac: build, sign and notarize the macOS app as a .dmg (see the script for setup)
release-macos *folder:
    scripts/macos-release.sh {{folder}}

# Rewrite THIRD_PARTY_NOTICES.txt after changing dependencies (or Go)
notices: _node_modules
    go run ./tools/notices

# Remake the app's icons after changing docs/icon.svg (and exporting docs/icon.png)
icon:
    go run ./tools/mkicon -web web/src/assets/icon.svg -macos packaging/icon-macos.png
