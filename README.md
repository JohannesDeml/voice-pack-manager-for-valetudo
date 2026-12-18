# Voice Pack Manager for Valetudo

![Preview of the UI](./docs/preview.png)

*An easy way to create, modify and install voice packs for your friendly vacuum robot!*

> [!NOTE]
> This project is vibe-coded: it was written almost entirely by an AI coding
> assistant (Claude Code), steered and tested by a human. It has automated
> tests and has been tried on a real robot, but expect rough edges and
> please report any issues you find.

## Compatibility

| Brand         | Compatible                                               |
| ------------- | -------------------------------------------------------- |
| Roborock      | ✅ (Built for the S5, but should work for others as well) |
| Dreame / MOVA | ❌ (Not yet, but maybe added in the future)               |
| All others    | ❌ Not planned                                            |

## Features

- **One download, nothing to install.** A single program for Windows, macOS
  and Linux, no external dependencies.
- **Official packs.** Download the voices of the Roborock app (German,
  French, Spanish, and many more), with a preview to listen to first. A
  newer version in the catalog shows up as an update.
- **Create your own packs.** Take any pack as a basis for your own.
  Everything stays on disk in a plain folder (`~/.voicepacks` by default),
  so nothing gets lost when the app is closed.
- **Listen to and replace sounds.** Quickly check what the original says,
  then record your own or drag and drop an audio file to replace it.
- **Automatic conversion** to exactly the format of the original sound
  (sample rate, mono, 16 bit), with loudness matched to the original.
- **Install with one click.** The app serves the pack in your home network
  and tells the robot to install it through the Valetudo API, showing the
  progress. Then let the robot say something to hear the new voice.

## Download and install

Get the file for your system from the releases page.

| System | File | How to start |
|---|---|---|
| macOS 12 or later (Apple Silicon and Intel) | `Voice-Pack-Manager-<version>-macos.dmg` | Open the disk image, drag **Voice Pack Manager** to Applications, start it from there |
| Windows 10/11 | `Voice-Pack-Manager-<version>-windows-x64.zip` (or `-arm64`) | Unzip, double-click **Voice Pack Manager.exe** |
| Linux | `voice-pack-manager-<version>-linux-x64.tar.gz` (or `-arm64`) | Unpack, run `./voice-pack-manager` |

The app opens in your web browser. It has no window of its own: the browser
tab is the app. To quit, click **Quit app** at the bottom left, or just close
its tabs: it quits by itself a minute later. Starting it again while it runs
opens a new tab.

On Windows, the first start may show "Windows protected your PC", because
the program is not signed: click **More info**, then **Run anyway**.

## Using it

1. **Get official packs** and download the pack in your robot's language.
2. Open it and click **Remix this pack**: you get your own copy to change.
3. Replace sounds with files (drop them on a sound), or **record** them with
   the microphone. Listen to each one; revert to the original any time.
4. Click **Install on robot**. The first time, enter the address you open
   Valetudo with (like `192.168.1.50`), and its login if you turned one on.
   The robot downloads the pack from your computer, which takes about a
   minute.

To go back to the original voice, install the official pack the same way.

The robot needs Valetudo with voice pack support, which most Roborock models
have; the app tells you when you connect it.

### When the install doesn't work

- **"Can't reach the robot"**: check the address; open it in your browser to
  see if Valetudo shows up. The robot must be switched on and in the same
  network as your computer.
- **"The robot did not download the pack"**: the robot downloads the pack
  from your computer, so your computer must accept a connection from it.
  Allow Voice Pack Manager in your firewall when asked (on macOS also allow
  access to the local network), and don't use a guest network. The pack is
  served on port 8738 (or a free port if that one is taken), only while
  an install runs, at an address that can't be guessed.
- **"Valetudo asks for a login"**: enter the username and password you set
  in Valetudo under the robot settings in the app (bottom left, **Robot**).

### Where things are kept

| What | Where |
|---|---|
| Your packs | `~/.voicepacks`, the hidden folder `.voicepacks` in your home folder (change with `--data <folder>`; libraries in the old place, `Documents/Voice Pack Manager`, are moved there on first start) |
| Robot address and login | the system's settings folder: `~/Library/Application Support/Voice Pack Manager` (macOS), `%AppData%\Voice Pack Manager` (Windows), `~/.config/voice-pack-manager` (Linux) |
| Log | macOS: `~/Library/Logs/Voice Pack Manager.log`; Windows: `log.txt` in the settings folder; Linux: the terminal |

### Command line

```bash
voice-pack-manager                         # run the app (same as `serve`)
voice-pack-manager serve -h                # options: library folder, port, ...
voice-pack-manager unpack de.pkg de/       # decrypt and extract a voice pack
voice-pack-manager pack de/ my-pack.pkg    # pack all .wav files of a folder
```

## Tech stack

| Part | Choice | Why |
|---|---|---|
| Backend | Go, standard library only | One small, dependency-free binary per platform that also serves the pack to the robot |
| Frontend | Svelte 5 + TypeScript, built with Vite | Small bundle, readable components; built into the binary with `go:embed` |
| UI delivery | Local web server, opened in the default browser | Browsers bring audio decoding and microphone access on every platform, with no extra runtime |
| Audio | Web Audio API in the browser | Decodes common formats, resamples and records; the converted WAV is sent to the backend, which checks its format |
| Voice packs | Own implementation of ccrypt (Rijndael-256, CFB) + gzip + tar | No external tools; verified byte for byte against packs made by the real ccrypt |
| Storage | Plain folders of WAV files plus a small `pack.json` per pack | Easy to back up, inspect and fix by hand; no database |
| Official packs | The catalog the Roborock app uses (JSON on Xiaomi's file server) | Lists every voice with its pack file and MD5 checksum; downloads are checked against it |
| Robot | Valetudo REST API (`VoicePackManagementCapability`) | Starts the install and reports its progress |
| App life cycle | Each open tab sends a heartbeat and says goodbye when it closes | The app knows when its last tab closed and quits by itself; no tray icon or native code needed |

## Development

Requires Go (see `go.mod`), Node.js and [just](https://github.com/casey/just).

```bash
just setup        # install the frontend's dependencies
just dev          # app with hot reload at http://localhost:5173
just fake-robot   # a pretend robot at 127.0.0.1:8090, to try installing
just test         # Go tests, Svelte type check, frontend tests
just build        # dist/voice-pack-manager with the UI built in
just notices      # rewrite THIRD_PARTY_NOTICES.txt after changing dependencies
```

`just dev` runs the Go server on port 8737 with a separate library and
settings in `.dev-library/`, and the Vite dev server, which passes `/api`
calls on to Go. In dev mode the server doesn't quit when tabs close.

`just fake-robot` pretends to be a robot running Valetudo: enter
`127.0.0.1:8090` as the robot's address and it downloads, checks and
"installs" packs like a robot would (`-user`/`-password` to require a
login, `-no-voice-packs` for a robot without voice pack support).

| Path | Purpose |
|---|---|
| `cmd/voice-pack-manager` | The program: `serve` (default), command-line tools, `fake-robot`, start from the macOS app bundle |
| `internal/api` | HTTP API for the UI; localhost only, same-origin checks; open tabs and quitting |
| `internal/library` | Packs on disk: `official/<slug>/`, `remixes/<slug>/`, each with `sounds/` and `pack.json` |
| `internal/catalog` | The catalog of official packs: list (cached for offline use), download, previews |
| `internal/robot` | Robot settings and installing: serves the pack in the network, follows the install |
| `internal/valetudo` | Client for Valetudo's REST API, and the fake robot |
| `internal/sounds` | Titles and categories for the known sound files |
| `internal/platform` | OS specifics: data and settings folders, opening the browser |
| `internal/voicepack` | Voice pack = ccrypt(gzip(tar of WAV files)) |
| `internal/ccrypt` | Reads and writes the ccrypt file format used by voice packs |
| `internal/rijndael` | Rijndael block cipher with a 256-bit block (AES only has 128) |
| `internal/wav` | WAV header parsing and writing |
| `web/` | Svelte UI; `web/dist` is built into the binary with `go:embed` |
| `docs/icon.svg`, `docs/icon.png` | The app icon: its design and the PNG all icon files are made from |
| `packaging/` | The macOS icon and `Info.plist` |
| `scripts/` | Release scripts |
| `tools/notices` | Writes `THIRD_PARTY_NOTICES.txt`, the licenses of the third-party code built into the program (Go, and in the UI Svelte, clsx and a Vite helper); `notices.go` builds it into the app, which shows it under **Licenses** |
| `tools/mkicon` | Makes the UI icon `web/src/assets/icon.svg` and the macOS icon `packaging/icon-macos.png` (`just icon`), and the Windows icon resources for releases, from `docs/icon.svg` and `docs/icon.png` |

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

Tests against a real pack and the real catalog run when you ask for them:

```bash
VPM_REAL_PKG=/path/de.pkg VPM_REAL_TARGZ=/path/de.tar.gz go test ./...
VPM_REAL_CATALOG=1 go test ./internal/catalog -run Real -v
```

`VPM_REAL_TARGZ` (optional) is the same pack decrypted with the real ccrypt;
the tests then check that our decryption matches it byte for byte, and that
re-encrypting reproduces the original pack exactly.

### Releasing

Releases are built locally; there is no CI.

1. Set the version: `just set-version 0.9.0`. It writes the version into
   [internal/version/version.go](internal/version/version.go) (shown in the
   app's sidebar and by `voice-pack-manager version`), commits that and tags
   the commit `v0.9.0`. Push both with `git push && git push origin v0.9.0`.
   Builds made after the tag are named like `0.9.0-2-gabc1234`, and ones
   with uncommitted changes get `-dirty`. `just version` shows what a build
   would be called now, and `VERSION=…` overrides it.
2. `just release` builds the UI once and the Windows and Linux archives into
   `dist/release/<YYYY-MM-DD>-<version>/` (e.g. `2026-12-17-0.8.0/`) with
   `SHA256SUMS`, and the macOS binaries into `dist/build/<version>/macos/`.
   It runs on Linux or macOS. Rebuilding a version reuses its folder. It
   stops if `THIRD_PARTY_NOTICES.txt` is out of date (run `just notices`).
3. On the Mac, `just release-macos` builds the macOS binaries itself (or give
   it `dist/build/<version>/macos`), makes the universal app (Apple Silicon
   and Intel), signs it with your Developer ID certificate (hardened
   runtime), packs it into a `.dmg`, notarizes and staples it, and puts it
   into the same release folder, adding it to `SHA256SUMS`. One-time setup
   for notarizing:

   ```bash
   xcrun notarytool store-credentials vpm-notary --apple-id <apple id> --team-id <team id>
   ```

   `SKIP_NOTARIZE=1` signs only, `SKIP_SIGN=1` makes an unsigned test build.
4. Upload everything in `dist/release/<YYYY-MM-DD>-<version>/`.

The Windows program is not signed, so Windows SmartScreen warns on first
start (see "Download and install").

## License

This is an independent project and is not affiliated with or endorsed by the
Valetudo project, Roborock or Xiaomi.

MIT, see [LICENSE](LICENSE). The program contains third-party software
under its own licenses, listed in
[THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt) and in the app under
**Licenses**.
