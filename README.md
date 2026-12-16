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

Early development. The core works: voice packs can be unpacked and packed
again, with the encryption built in (no `ccrypt` needed). The web UI for
listening to, replacing and recording sounds, and installing them on the
robot, comes next.

```bash
go run ./cmd/voice-pack-manager unpack de.pkg de/      # decrypt and extract
go run ./cmd/voice-pack-manager pack de/ my-pack.pkg   # pack all .wav files
```

## Development

Requires Go (see `go.mod`). Layout:

| Path | Purpose |
|---|---|
| `cmd/voice-pack-manager` | The program |
| `internal/rijndael` | Rijndael block cipher with a 256-bit block (AES only has 128) |
| `internal/ccrypt` | Reads and writes the ccrypt file format used by voice packs |
| `internal/voicepack` | Voice pack = ccrypt(gzip(tar of WAV files)) |
| `internal/wav` | WAV header parsing and writing |

```bash
go test ./...
```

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
