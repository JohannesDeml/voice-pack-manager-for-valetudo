# Voice Pack Manager for Valetudo

An easy way to create, modify and install voice packs for your friendly vacuum robot!

This is an independent project and is not affiliated with or endorsed by the Valetudo project.

## Features

What the app will do once finished:

- **One download, nothing to install.** A single program for Windows, macOS
  and Linux. No ffmpeg, ccrypt or Python needed: encryption, packing and
  audio conversion are built in.
- **Library of voice packs.** Download official Roborock packs, import `.pkg`
  files from others, and keep everything on disk in a plain folder
  (`~/Documents/Voice Pack Manager` by default), so nothing gets lost when
  the app is closed.
- **Remixes.** Official packs stay untouched; remix one to get your own
  editable copy with its own name. Rename, duplicate, export or delete it.
- **Listen to every sound** with readable titles and categories
  ("Cleaning finished" instead of `clean_finish.wav`).
- **Replace sounds** by dragging in audio files (WAV, MP3, M4A, …). Files
  named like a sound replace it directly.
- **Record with the microphone**: start, stop, cut the start and end, done.
- **Automatic conversion** to exactly the format of the original sound
  (sample rate, mono, 16 bit), with loudness matched to the original.
- **Install with one click.** The app serves the pack in your home network
  and tells the robot to install it through the Valetudo API, showing the
  progress.

## Tech stack

| Part | Choice | Why |
|---|---|---|
| Backend | Go, standard library only | One small, dependency-free binary per platform that also serves the pack to the robot |
| Frontend | Svelte 5 + TypeScript, built with Vite | Small bundle, readable components; built into the binary with `go:embed` |
| UI delivery | Local web server, opened in the default browser | Browsers bring audio decoding and microphone access on every platform, with no extra runtime |
| Audio | Web Audio API in the browser | Decodes common formats, resamples and records; the converted WAV is sent to the backend, which checks its format |
| Voice packs | Own implementation of ccrypt (Rijndael-256, CFB) + gzip + tar | No external tools; verified byte for byte against packs made by the real ccrypt |
| Storage | Plain folders of WAV files plus a small `pack.json` per pack | Easy to back up, inspect and fix by hand; no database |
| Robot | Valetudo REST API (`VoicePackManagementCapability`) | Starts the install and reports its progress |

## Status

Early development. Working so far:

- Import `.pkg` files into the library, as official or custom packs
- Browse a pack's sounds with titles, categories, length and format, and
  play them
- Remix official packs; rename, duplicate, delete and export your packs as
  `.pkg`, and show them in the file manager
- Replace sounds with audio files (pick one, or drag and drop onto a sound,
  or drop several files named like the sounds); revert to the original
- Record a sound with the microphone and trim it before saving
- Replacements are converted to the original's format and matched in
  loudness
- Unpack and pack voice packs on the command line

Next: downloading official packs, installing on the robot, and app
packaging.

### Running it

Start `voice-pack-manager` (for example by double-clicking it). It runs a
small server on your computer and opens the app in your browser. The
library lives in `~/Documents/Voice Pack Manager` unless you pass
`--data <folder>`; see `voice-pack-manager serve -h`.

Command-line tools:

```bash
voice-pack-manager unpack de.pkg de/      # decrypt and extract
voice-pack-manager pack de/ my-pack.pkg   # pack all .wav files
```

## Development

Requires Go (see `go.mod`), Node.js and [just](https://github.com/casey/just).

```bash
just setup   # install the frontend's dependencies
just dev     # app with hot reload at http://localhost:5173
just test    # Go tests, Svelte type check, frontend tests
just build   # dist/voice-pack-manager with the UI built in
```

`just dev` runs the Go server on port 8737 with a separate library in
`.dev-library/`, and the Vite dev server, which passes `/api` calls on to Go.

| Path | Purpose |
|---|---|
| `cmd/voice-pack-manager` | The program: `serve` (default) and command-line tools |
| `internal/api` | HTTP API for the UI; localhost only, same-origin checks |
| `internal/library` | Packs on disk: `official/<lang>/`, `remixes/<slug>/`, each with `sounds/` and `pack.json` |
| `internal/sounds` | Titles and categories for the known sound files |
| `internal/platform` | OS specifics: data folder, opening the browser |
| `internal/voicepack` | Voice pack = ccrypt(gzip(tar of WAV files)) |
| `internal/ccrypt` | Reads and writes the ccrypt file format used by voice packs |
| `internal/rijndael` | Rijndael block cipher with a 256-bit block (AES only has 128) |
| `internal/wav` | WAV header parsing and writing |
| `web/` | Svelte UI; `web/dist` is built into the binary with `go:embed` |

### Test data

Voice packs from Roborock are third-party content and are never committed
(`.gitignore` blocks `*.pkg`, `*.wav`, ...). Tests use
`internal/voicepack/testdata/dummy.pkg` instead, a pack with a few synthetic
beeps under real file names. To regenerate it:

```bash
go test ./internal/voicepack -run TestDummyFixture -update
```

After regenerating, check it with the real ccrypt, so the fixture stays an
independent reference (`brew install ccrypt` / `apt install ccrypt`):

```bash
ccrypt -d -K "r0ckrobo#23456" < internal/voicepack/testdata/dummy.pkg | tar tvzf -
```

Tests against a real pack run when you point them at one:

```bash
VPM_REAL_PKG=/path/de.pkg VPM_REAL_TARGZ=/path/de.tar.gz go test ./...
```

`VPM_REAL_TARGZ` (optional) is the same pack decrypted with the real ccrypt;
the tests then check that our decryption matches it byte for byte, and that
re-encrypting reproduces the original pack exactly.
