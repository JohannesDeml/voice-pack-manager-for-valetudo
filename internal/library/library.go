// Package library keeps voice packs on disk, as plain folders of WAV files.
//
// Layout of the library folder:
//
//	official/<language>/pack.json     official packs, kept as downloaded
//	official/<language>/sounds/*.wav
//	remixes/<slug>/pack.json          the user's own packs
//	remixes/<slug>/sounds/*.wav
//	.tmp/                             work area; anything left here is junk
//
// Every pack folder is complete on its own, so it can be backed up, copied
// or fixed by hand. New packs are built in .tmp and moved into place in one
// rename, and pack.json is replaced the same way, so a crash never leaves a
// half-written pack behind.
package library

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/voicepack"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/wav"
)

// Kind says whether a pack is an official one or the user's own.
type Kind string

const (
	Official Kind = "official"
	Remix    Kind = "remix"
)

func (k Kind) dir() string {
	switch k {
	case Official:
		return "official"
	case Remix:
		return "remixes"
	}
	return ""
}

// Ref names a pack: its kind and the name of its folder.
type Ref struct {
	Kind Kind   `json:"kind"`
	Slug string `json:"slug"`
}

func (r Ref) String() string { return string(r.Kind) + "/" + r.Slug }

var slugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Valid reports whether r names a pack folder safely: a known kind and a slug
// that cannot point outside the library.
func (r Ref) Valid() bool { return r.Kind.dir() != "" && slugRe.MatchString(r.Slug) }

// SoundStatus says where a pack's sound came from.
type SoundStatus string

const (
	Original SoundStatus = "original" // as in the pack it was made from
	Replaced SoundStatus = "replaced" // replaced by a file
	Recorded SoundStatus = "recorded" // recorded in the app
)

// SoundMeta is what pack.json keeps about a changed sound.
type SoundMeta struct {
	Status  SoundStatus `json:"status"`
	Updated time.Time   `json:"updated"`
}

// Meta is the content of pack.json.
type Meta struct {
	FormatVersion int    `json:"formatVersion"`
	Name          string `json:"name"`
	// Language is the language code of an official pack, like "de".
	Language string `json:"language,omitempty"`
	// Base is the pack a remix was made from, if any.
	Base *Ref `json:"base,omitempty"`
	// Source says where the pack came from: a URL or a file name.
	Source  string    `json:"source,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
	// Sounds lists the sounds that are not original, by file name.
	Sounds map[string]SoundMeta `json:"sounds,omitempty"`
}

const formatVersion = 1

// Pack is a pack in the library.
type Pack struct {
	Ref
	Meta
}

// Sound is one sound file of a pack.
type Sound struct {
	Name    string
	Status  SoundStatus
	Size    int64
	ModTime time.Time
	// Format is the WAV format; FormatErr is set instead if the file is not
	// a PCM WAV.
	Format    wav.Format
	FormatErr string
}

var (
	ErrNotFound = errors.New("library: no such pack or sound")
	ErrExists   = errors.New("library: pack already exists")
	// ErrInvalid wraps errors caused by the input (a broken pack file, a bad
	// name), as opposed to errors of the disk.
	ErrInvalid = errors.New("invalid input")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

// Library is a library folder. Its methods are safe for concurrent use.
type Library struct {
	root string
	mu   sync.Mutex // serializes changes
}

// Open opens the library at root, creating the folder if needed.
func Open(root string) (*Library, error) {
	for _, d := range []string{root, filepath.Join(root, "official"), filepath.Join(root, "remixes")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, err
		}
	}
	// Whatever is in .tmp was left by a crash.
	tmp := filepath.Join(root, ".tmp")
	if err := os.RemoveAll(tmp); err != nil {
		return nil, err
	}
	if err := os.Mkdir(tmp, 0o755); err != nil {
		return nil, err
	}
	return &Library{root: root}, nil
}

// Root returns the library folder.
func (l *Library) Root() string { return l.root }

func (l *Library) packDir(r Ref) string {
	return filepath.Join(l.root, r.Kind.dir(), r.Slug)
}

// PackDir returns the folder of an existing pack.
func (l *Library) PackDir(r Ref) (string, error) {
	if _, err := l.Get(r); err != nil {
		return "", err
	}
	return l.packDir(r), nil
}

// List returns all packs: official ones by name, then remixes, most
// recently changed first. Folders without a readable pack.json are skipped.
func (l *Library) List() ([]*Pack, error) {
	var packs []*Pack
	for _, kind := range []Kind{Official, Remix} {
		entries, err := os.ReadDir(filepath.Join(l.root, kind.dir()))
		if err != nil {
			return nil, err
		}
		var group []*Pack
		for _, e := range entries {
			ref := Ref{Kind: kind, Slug: e.Name()}
			if !e.IsDir() || !ref.Valid() {
				continue
			}
			p, err := l.Get(ref)
			if err != nil {
				continue
			}
			group = append(group, p)
		}
		if kind == Official {
			sort.Slice(group, func(i, j int) bool { return group[i].Name < group[j].Name })
		} else {
			sort.Slice(group, func(i, j int) bool { return group[i].Updated.After(group[j].Updated) })
		}
		packs = append(packs, group...)
	}
	return packs, nil
}

// Get reads a pack's pack.json.
func (l *Library) Get(r Ref) (*Pack, error) {
	if !r.Valid() {
		return nil, ErrNotFound
	}
	data, err := os.ReadFile(filepath.Join(l.packDir(r), "pack.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	p := &Pack{Ref: r}
	if err := json.Unmarshal(data, &p.Meta); err != nil {
		return nil, fmt.Errorf("library: %s/pack.json: %w", r, err)
	}
	return p, nil
}

// Sounds lists a pack's WAV files, sorted by name.
func (l *Library) Sounds(p *Pack) ([]Sound, error) {
	dir := filepath.Join(l.packDir(p.Ref), "sounds")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []Sound
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.EqualFold(filepath.Ext(e.Name()), ".wav") {
			continue
		}
		s := Sound{Name: e.Name(), Status: Original}
		if m, ok := p.Sounds[e.Name()]; ok {
			s.Status = m.Status
		}
		f, err := os.Open(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		if info, err := f.Stat(); err == nil {
			s.Size, s.ModTime = info.Size(), info.ModTime()
		}
		s.Format, err = wav.Parse(bufio.NewReader(f))
		f.Close()
		if err != nil {
			s.FormatErr = err.Error()
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// SoundPath returns the path of a pack's sound file, after checking that the
// name is a plain file name of that pack.
func (l *Library) SoundPath(r Ref, name string) (string, error) {
	if !r.Valid() || !validSoundName(name) {
		return "", ErrNotFound
	}
	path := filepath.Join(l.packDir(r), "sounds", name)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", ErrNotFound
	}
	return path, nil
}

func validSoundName(name string) bool {
	return name != "" && filepath.Base(name) == name && !strings.ContainsAny(name, `/\`) &&
		!strings.HasPrefix(name, ".") && strings.EqualFold(filepath.Ext(name), ".wav")
}

// ImportOptions describes a pack to import.
type ImportOptions struct {
	// Kind is Official (Language required) or Remix (Name required).
	Kind     Kind
	Name     string
	Language string
	// Source is shown to the user: where the pack came from.
	Source string
}

var langRe = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,8})?$`)

// Import reads a voice pack (.pkg) from r and adds it to the library. An
// official pack goes to official/<language>; a second import of the same
// language returns ErrExists. A remix gets a folder named after Name, made
// unique if needed.
func (l *Library) Import(r io.Reader, opts ImportOptions) (*Pack, error) {
	vp, err := voicepack.Read(r)
	if err != nil {
		return nil, invalid("%w", err)
	}
	var sounds []voicepack.File
	for _, f := range vp.Files {
		if validSoundName(f.Name) {
			sounds = append(sounds, f)
		}
	}
	if len(sounds) == 0 {
		return nil, invalid("the pack contains no WAV files")
	}

	now := time.Now().UTC().Truncate(time.Second)
	meta := Meta{FormatVersion: formatVersion, Source: opts.Source, Created: now, Updated: now}
	switch opts.Kind {
	case Official:
		if !langRe.MatchString(opts.Language) {
			return nil, invalid("language code %q", opts.Language)
		}
		meta.Language = opts.Language
		meta.Name = opts.Name
		if meta.Name == "" {
			meta.Name = strings.ToUpper(opts.Language)
		}
	case Remix:
		meta.Name = strings.TrimSpace(opts.Name)
		if meta.Name == "" {
			return nil, invalid("a pack needs a name")
		}
	default:
		return nil, invalid("pack kind %q", opts.Kind)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	var ref Ref
	if opts.Kind == Official {
		ref = Ref{Kind: Official, Slug: opts.Language}
		if _, err := os.Stat(l.packDir(ref)); err == nil {
			return nil, ErrExists
		}
	} else {
		ref = l.freeSlug(Remix, meta.Name)
	}

	tmp, err := os.MkdirTemp(filepath.Join(l.root, ".tmp"), "import-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp) // no-op once renamed into place
	if err := os.Mkdir(filepath.Join(tmp, "sounds"), 0o755); err != nil {
		return nil, err
	}
	for _, f := range sounds {
		if err := os.WriteFile(filepath.Join(tmp, "sounds", f.Name), f.Data, 0o644); err != nil {
			return nil, err
		}
	}
	if err := writeJSON(filepath.Join(tmp, "pack.json"), &meta); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, l.packDir(ref)); err != nil {
		return nil, err
	}
	return &Pack{Ref: ref, Meta: meta}, nil
}

// freeSlug returns a ref of the given kind whose folder does not exist yet,
// named after name. The caller must hold l.mu.
func (l *Library) freeSlug(kind Kind, name string) Ref {
	base := slugify(name)
	for i := 1; ; i++ {
		slug := base
		if i > 1 {
			slug = fmt.Sprintf("%s-%d", base, i)
		}
		ref := Ref{Kind: kind, Slug: slug}
		if _, err := os.Stat(l.packDir(ref)); errors.Is(err, os.ErrNotExist) {
			return ref
		}
	}
}

// accents turns common accented letters into plain ones for folder names.
var accents = strings.NewReplacer(
	"ä", "ae", "ö", "oe", "ü", "ue", "ß", "ss", "æ", "ae", "ø", "o", "å", "a",
	"à", "a", "á", "a", "â", "a", "ç", "c", "è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ñ", "n", "ò", "o", "ó", "o", "ô", "o",
	"ù", "u", "ú", "u", "û", "u", "ý", "y",
)

// slugify makes a folder name from a pack name: "Family Edition!" becomes
// "family-edition", "Ärger" becomes "aerger".
func slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range accents.Replace(strings.ToLower(name)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case b.Len() > 0 && !dash:
			b.WriteByte('-')
			dash = true
		}
		if b.Len() >= 48 {
			break
		}
	}
	s := strings.TrimRight(b.String(), "-")
	if s == "" {
		return "pack"
	}
	return s
}

// writeJSON writes v to path through a temporary file and a rename, so the
// file is either the old or the new version, never half of one.
func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pack-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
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
