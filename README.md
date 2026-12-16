# Voice Pack Manager for Valetudo

An easy way to create, modify and install voice packs for your friendly vacuum robot!

This is an independent project and is not affiliated with or endorsed by the Valetudo project.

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
