package library

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/voicepack"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/wav"
)

var (
	// ErrReadOnly is returned for changes to an official pack.
	ErrReadOnly = errors.New("library: official packs can't be changed; remix them instead")
	// ErrNoBase is returned when a sound can't be reverted because the pack
	// it was made from is gone.
	ErrNoBase = errors.New("library: the pack this one was made from is no longer in the library")
)

// MaxSoundSize is the largest sound file accepted. Real sounds are well below
// 1 MB.
const MaxSoundSize = 20 << 20

func now() time.Time { return time.Now().UTC().Truncate(time.Millisecond) }

// Remix makes an editable copy of a pack under a new name. For an official
// pack the copy is a remix of it; for a remix it is a duplicate, which keeps
// the base and the status of every sound.
func (l *Library) Remix(src Ref, name string) (*Pack, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalid("a pack needs a name")
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	p, err := l.Get(src)
	if err != nil {
		return nil, err
	}
	t := now()
	meta := Meta{FormatVersion: formatVersion, Name: name, Created: t, Updated: t}
	if p.Kind == Official {
		meta.Base = &Ref{Kind: p.Kind, Slug: p.Slug}
	} else {
		meta.Base, meta.Source = p.Base, p.Source
		meta.Sounds = make(map[string]SoundMeta, len(p.Sounds))
		for k, v := range p.Sounds {
			meta.Sounds[k] = v
		}
	}

	tmp, err := os.MkdirTemp(filepath.Join(l.root, ".tmp"), "remix-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	if err := copyDir(filepath.Join(l.packDir(src), "sounds"), filepath.Join(tmp, "sounds")); err != nil {
		return nil, err
	}
	if err := writeJSON(filepath.Join(tmp, "pack.json"), &meta); err != nil {
		return nil, err
	}
	ref := l.freeSlug(Remix, name)
	if err := os.Rename(tmp, l.packDir(ref)); err != nil {
		return nil, err
	}
	return &Pack{Ref: ref, Meta: meta}, nil
}

// Rename changes a remix's display name. Its folder keeps its name, so
// links to it stay valid.
func (l *Library) Rename(r Ref, name string) (*Pack, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, invalid("a pack needs a name")
	}
	return l.update(r, func(p *Pack) error {
		p.Name = name
		return nil
	})
}

// Delete removes a pack from the library.
func (l *Library) Delete(r Ref) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, err := l.Get(r); err != nil {
		return err
	}
	// Move it out of the way in one step, then delete at leisure: the pack
	// disappears completely or not at all.
	trash, err := os.MkdirTemp(filepath.Join(l.root, ".tmp"), "delete-")
	if err != nil {
		return err
	}
	if err := os.Rename(l.packDir(r), filepath.Join(trash, "pack")); err != nil {
		return err
	}
	return os.RemoveAll(trash)
}

// ReplaceSound replaces a sound of a remix with a WAV file. The file must be
// 16-bit mono PCM at the sample rate of the sound it replaces, which is what
// the robot plays; the UI converts audio to that before sending it. status
// says where the new sound came from: Replaced or Recorded.
func (l *Library) ReplaceSound(r Ref, name string, data []byte, status SoundStatus) (Sound, error) {
	if status != Replaced && status != Recorded {
		return Sound{}, invalid("sound status %q", status)
	}
	if len(data) > MaxSoundSize {
		return Sound{}, invalid("the sound is larger than %d MB", MaxSoundSize>>20)
	}
	f, err := wav.ReadFormat(data)
	if err != nil {
		return Sound{}, invalid("%w", err)
	}
	if f.Channels != 1 || f.BitsPerSample != 16 {
		return Sound{}, invalid("the sound must be 16-bit mono, not %s", f)
	}
	if f.DataSize == 0 {
		return Sound{}, invalid("the sound is empty")
	}

	var out Sound
	_, err = l.update(r, func(p *Pack) error {
		path, err := l.SoundPath(r, name)
		if err != nil {
			return err
		}
		if old, err := readFormat(path); err == nil && old.SampleRate != f.SampleRate {
			return invalid("the sound must have a sample rate of %d Hz like the original, not %d Hz", old.SampleRate, f.SampleRate)
		}
		if err := writeFileAtomic(path, data); err != nil {
			return err
		}
		if p.Sounds == nil {
			p.Sounds = map[string]SoundMeta{}
		}
		p.Sounds[name] = SoundMeta{Status: status, Updated: now()}
		out = Sound{Name: name, Status: status, Size: int64(len(data)), Format: f}
		return nil
	})
	return out, err
}

// RevertSound puts back the sound of the pack a remix was made from.
func (l *Library) RevertSound(r Ref, name string) (Sound, error) {
	var out Sound
	_, err := l.update(r, func(p *Pack) error {
		path, err := l.SoundPath(r, name)
		if err != nil {
			return err
		}
		if p.Base == nil {
			return ErrNoBase
		}
		basePath, err := l.SoundPath(*p.Base, name)
		if err != nil {
			return ErrNoBase
		}
		data, err := os.ReadFile(basePath)
		if err != nil {
			return err
		}
		if err := writeFileAtomic(path, data); err != nil {
			return err
		}
		delete(p.Sounds, name)
		f, ferr := wav.ReadFormat(data)
		out = Sound{Name: name, Status: Original, Size: int64(len(data)), Format: f}
		if ferr != nil {
			out.FormatErr = ferr.Error()
		}
		return nil
	})
	return out, err
}

// Export writes a pack as a voice pack file (.pkg) to w.
func (l *Library) Export(r Ref, w io.Writer) error {
	p, err := l.Get(r)
	if err != nil {
		return err
	}
	list, err := l.Sounds(p)
	if err != nil {
		return err
	}
	vp := &voicepack.Pack{}
	for _, s := range list {
		data, err := os.ReadFile(filepath.Join(l.packDir(r), "sounds", s.Name))
		if err != nil {
			return err
		}
		vp.Files = append(vp.Files, voicepack.File{Name: s.Name, Data: data})
	}
	return vp.Write(w)
}

// update applies change to a remix's metadata under the lock and saves it.
func (l *Library) update(r Ref, change func(p *Pack) error) (*Pack, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, err := l.Get(r)
	if err != nil {
		return nil, err
	}
	if p.Kind != Remix {
		return nil, ErrReadOnly
	}
	if err := change(p); err != nil {
		return nil, err
	}
	p.Updated = now()
	if err := writeJSON(filepath.Join(l.packDir(r), "pack.json"), &p.Meta); err != nil {
		return nil, err
	}
	return p, nil
}

func readFormat(path string) (wav.Format, error) {
	f, err := os.Open(path)
	if err != nil {
		return wav.Format{}, err
	}
	defer f.Close()
	return wav.Parse(f)
}

// writeFileAtomic replaces path with data through a temporary file in the
// same folder and a rename.
func writeFileAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// copyDir copies the regular files of src into a new folder dst.
func copyDir(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return err
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		return err
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if err := copyFile(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
			return fmt.Errorf("copying %s: %w", e.Name(), err)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
