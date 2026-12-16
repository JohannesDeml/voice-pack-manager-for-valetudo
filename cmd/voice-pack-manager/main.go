// Command voice-pack-manager creates, edits and installs voice packs for
// robot vacuums running Valetudo.
//
// Started without arguments (for example by double-clicking it) it runs the
// app: a local web server with the UI, opened in the default browser. The
// other subcommands are tools for the command line.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/voicepack"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/wav"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	if launchedFromApp(os.Args[1:]) {
		return
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `Usage:
  voice-pack-manager [serve] [flags]              run the app (see serve -h)
  voice-pack-manager unpack <pack.pkg> <folder>   decrypt and extract a voice pack
  voice-pack-manager pack <folder> <pack.pkg>     pack all .wav files of a folder
  voice-pack-manager version

For development:
  voice-pack-manager fake-robot [-port 8090]      pretend to be a robot running Valetudo
`)
}

func run(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return serve(args)
	}
	switch args[0] {
	case "serve":
		return serve(args[1:])
	case "unpack":
		if len(args) != 3 {
			usage()
			return fmt.Errorf("unpack needs a pack and a folder")
		}
		return unpack(args[1], args[2])
	case "pack":
		if len(args) != 3 {
			usage()
			return fmt.Errorf("pack needs a folder and a pack")
		}
		return pack(args[1], args[2])
	case "version":
		fmt.Println(version)
		return nil
	case "fake-robot":
		return fakeRobot(args[1:])
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func unpack(pkgPath, dir string) error {
	f, err := os.Open(pkgPath)
	if err != nil {
		return err
	}
	defer f.Close()
	p, err := voicepack.Read(f)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, file := range p.Files {
		info := "not a PCM WAV"
		if fm, err := wav.ReadFormat(file.Data); err == nil {
			info = fmt.Sprintf("%s, %.1f s", fm, fm.Duration())
		}
		fmt.Printf("%-45s %s\n", file.Name, info)
		if err := os.WriteFile(filepath.Join(dir, file.Name), file.Data, 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("%d files extracted to %s\n", len(p.Files), dir)
	return nil
}

func pack(dir, pkgPath string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	p := &voicepack.Pack{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".wav") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		p.Files = append(p.Files, voicepack.File{Name: e.Name(), Data: data})
	}
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Name < p.Files[j].Name })
	out, err := os.Create(pkgPath)
	if err != nil {
		return err
	}
	if err := p.Write(out); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	fmt.Printf("%d files packed into %s\n", len(p.Files), pkgPath)
	return nil
}
