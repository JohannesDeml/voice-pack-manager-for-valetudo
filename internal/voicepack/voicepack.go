// Package voicepack reads and writes Roborock voice packs: a gzipped tar of
// WAV files, encrypted with ccrypt.
package voicepack

import (
	"archive/tar"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/ccrypt"
)

// Key is the ccrypt password of Roborock voice packs. It is public knowledge.
const Key = "r0ckrobo#23456"

// Limits that keep a malicious or broken pack from filling memory.
const (
	maxFiles     = 1000
	maxTotalSize = 512 << 20
)

// File is one sound in a pack.
type File struct {
	// Name is the file name, like "start.wav". Packs are flat: no folders.
	Name string
	Data []byte
}

// Pack is the content of a voice pack.
type Pack struct {
	Files []File
}

// Read decrypts and unpacks a voice pack. Files are returned sorted by name;
// entries other than regular files (such as the "./" folder some tools add)
// are skipped.
func Read(r io.Reader) (*Pack, error) {
	cr, err := ccrypt.NewReader(r, Key)
	if err != nil {
		return nil, err
	}
	gz, err := gzip.NewReader(cr)
	if err != nil {
		return nil, fmt.Errorf("voicepack: not a gzip archive inside: %w", err)
	}
	defer gz.Close()

	p := &Pack{}
	seen := map[string]bool{}
	total := int64(0)
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("voicepack: reading archive: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		name, err := cleanName(h.Name)
		if err != nil {
			return nil, err
		}
		if seen[name] {
			return nil, fmt.Errorf("voicepack: %q appears twice", name)
		}
		seen[name] = true
		if len(p.Files) >= maxFiles {
			return nil, fmt.Errorf("voicepack: more than %d files", maxFiles)
		}
		total += h.Size
		if h.Size < 0 || total > maxTotalSize {
			return nil, fmt.Errorf("voicepack: content larger than %d MiB", maxTotalSize>>20)
		}
		data := make([]byte, h.Size)
		if _, err := io.ReadFull(tr, data); err != nil {
			return nil, fmt.Errorf("voicepack: reading %q: %w", name, err)
		}
		p.Files = append(p.Files, File{Name: name, Data: data})
	}
	sort.Slice(p.Files, func(i, j int) bool { return p.Files[i].Name < p.Files[j].Name })
	return p, nil
}

// cleanName strips a leading "./" and rejects anything that is not a plain
// file name, so a pack can never point outside the folder it is unpacked to.
func cleanName(name string) (string, error) {
	n := strings.TrimPrefix(name, "./")
	if n == "" || n == "." || n == ".." || strings.ContainsAny(n, `/\`) || path.Clean(n) != n {
		return "", fmt.Errorf("voicepack: unsupported file name %q", name)
	}
	return n, nil
}

// Write packs, compresses and encrypts the pack to w, the same way Roborock's
// own packs are made: plain file names in a GNU tar, gzipped.
func (p *Pack) Write(w io.Writer) error {
	if len(p.Files) == 0 {
		return errors.New("voicepack: no files to pack")
	}
	seen := map[string]bool{}
	for _, f := range p.Files {
		if n, err := cleanName(f.Name); err != nil || n != f.Name {
			return fmt.Errorf("voicepack: unsupported file name %q", f.Name)
		}
		if seen[f.Name] {
			return fmt.Errorf("voicepack: %q appears twice", f.Name)
		}
		seen[f.Name] = true
	}

	cw, err := ccrypt.NewWriter(w, Key)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(cw)
	tw := tar.NewWriter(gz)
	now := time.Now().Truncate(time.Second)
	for _, f := range p.Files {
		h := &tar.Header{
			Typeflag: tar.TypeReg,
			Name:     f.Name,
			Mode:     0o644,
			Size:     int64(len(f.Data)),
			ModTime:  now,
			Format:   tar.FormatGNU,
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if _, err := tw.Write(f.Data); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
