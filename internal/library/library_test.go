package library

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const dummyPkg = "../voicepack/testdata/dummy.pkg"

func openTemp(t *testing.T) *Library {
	t.Helper()
	l, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func importDummy(t *testing.T, l *Library, opts ImportOptions) *Pack {
	t.Helper()
	data, err := os.ReadFile(dummyPkg)
	if err != nil {
		t.Fatal(err)
	}
	p, err := l.Import(bytes.NewReader(data), opts)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportOfficialAndList(t *testing.T) {
	l := openTemp(t)
	p := importDummy(t, l, ImportOptions{Kind: Official, Language: "de", Name: "German", Source: "dummy.pkg"})
	if p.Ref != (Ref{Official, "de"}) || p.Name != "German" || p.Language != "de" {
		t.Fatalf("imported %+v", p)
	}

	packs, err := l.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != 1 || packs[0].Ref != p.Ref || packs[0].Source != "dummy.pkg" {
		t.Fatalf("List = %+v", packs)
	}

	sounds, err := l.Sounds(packs[0])
	if err != nil {
		t.Fatal(err)
	}
	if len(sounds) != 5 {
		t.Fatalf("%d sounds, want 5", len(sounds))
	}
	cf := sounds[1]
	if cf.Name != "clean_finish.wav" || cf.Status != Original || cf.Format.SampleRate != 44100 || cf.FormatErr != "" {
		t.Errorf("clean_finish.wav: %+v", cf)
	}
	if d := cf.Format.Duration(); d < 0.19 || d > 0.21 {
		t.Errorf("duration %v, want 0.2", d)
	}

	if _, err := l.Import(bytes.NewReader(mustRead(t, dummyPkg)), ImportOptions{Kind: Official, Language: "de"}); !errors.Is(err, ErrExists) {
		t.Errorf("second import of de: err = %v, want ErrExists", err)
	}
}

func TestImportRemixGetsUniqueSlugs(t *testing.T) {
	l := openTemp(t)
	a := importDummy(t, l, ImportOptions{Kind: Remix, Name: "Family Edition!"})
	b := importDummy(t, l, ImportOptions{Kind: Remix, Name: "Family edition"})
	if a.Slug != "family-edition" || b.Slug != "family-edition-2" {
		t.Fatalf("slugs %q, %q", a.Slug, b.Slug)
	}
	if b.Name != "Family edition" {
		t.Errorf("name %q", b.Name)
	}
}

func TestImportRejectsBadOptions(t *testing.T) {
	l := openTemp(t)
	for _, opts := range []ImportOptions{
		{Kind: Official, Language: "../x"},
		{Kind: Official, Language: ""},
		{Kind: Remix, Name: "  "},
		{Kind: "other", Name: "x"},
	} {
		if _, err := l.Import(bytes.NewReader(mustRead(t, dummyPkg)), opts); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err = %v, want ErrInvalid", opts, err)
		}
	}
	if _, err := l.Import(bytes.NewReader([]byte("not a pack")), ImportOptions{Kind: Remix, Name: "x"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("garbage: err = %v, want ErrInvalid", err)
	}
	// Failed imports leave nothing behind.
	if packs, _ := l.List(); len(packs) != 0 {
		t.Errorf("packs after failed imports: %+v", packs)
	}
	if left, _ := os.ReadDir(filepath.Join(l.Root(), ".tmp")); len(left) != 0 {
		t.Errorf(".tmp not cleaned up: %v", left)
	}
}

func TestSoundPath(t *testing.T) {
	l := openTemp(t)
	p := importDummy(t, l, ImportOptions{Kind: Official, Language: "de"})
	path, err := l.SoundPath(p.Ref, "start.wav")
	if err != nil || filepath.Base(path) != "start.wav" {
		t.Fatalf("start.wav: %q, %v", path, err)
	}
	for _, name := range []string{"../pack.json", "missing.wav", "pack.json", "", "..", `..\x.wav`, ".hidden.wav"} {
		if _, err := l.SoundPath(p.Ref, name); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q: err = %v, want ErrNotFound", name, err)
		}
	}
	if _, err := l.SoundPath(Ref{Official, "../official/de"}, "start.wav"); !errors.Is(err, ErrNotFound) {
		t.Errorf("bad ref accepted")
	}
}

// A folder without a readable pack.json is skipped, not fatal.
func TestListSkipsBrokenPacks(t *testing.T) {
	l := openTemp(t)
	importDummy(t, l, ImportOptions{Kind: Remix, Name: "Good"})
	broken := filepath.Join(l.Root(), "remixes", "broken")
	os.MkdirAll(broken, 0o755)
	os.WriteFile(filepath.Join(broken, "pack.json"), []byte("{not json"), 0o644)
	os.MkdirAll(filepath.Join(l.Root(), "remixes", "empty"), 0o755)

	packs, err := l.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != 1 || packs[0].Slug != "good" {
		t.Fatalf("List = %+v", packs)
	}
}

// Leftovers of a crash in .tmp are removed when the library is opened.
func TestOpenCleansTmp(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, ".tmp", "import-123", "sounds"), 0o755)
	if _, err := Open(root); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(root, ".tmp")); len(left) != 0 {
		t.Errorf(".tmp still holds %v", left)
	}
}

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{
		"Family Edition!": "family-edition",
		"  Pirate  mode ": "pirate-mode",
		"Ärger & Spaß 2":  "aerger-spass-2",
		"!!!":             "pack",
		"a-very-long-name-that-goes-on-and-on-and-on-forever-and-ever": "a-very-long-name-that-goes-on-and-on-and-on-fore",
	} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
		if got := slugify(in); !slugRe.MatchString(got) {
			t.Errorf("slugify(%q) = %q is not a valid slug", in, got)
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestImportOfficialWithSlugAndReplace(t *testing.T) {
	l := openTemp(t)
	// A pack without a language, named after its file.
	p := importDummy(t, l, ImportOptions{Kind: Official, Slug: "feichuan", Name: "Spaceship"})
	if p.Ref != (Ref{Official, "feichuan"}) || p.Language != "" {
		t.Fatalf("imported %+v", p)
	}

	cat := &CatalogInfo{ID: 103, Version: 4, MD5: "abc"}
	first := importDummy(t, l, ImportOptions{Kind: Official, Language: "de", Name: "German", Catalog: cat})
	remix, err := l.Remix(first.Ref, "Mine")
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(dummyPkg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Import(bytes.NewReader(data), ImportOptions{Kind: Official, Language: "de"}); !errors.Is(err, ErrExists) {
		t.Fatalf("second import: %v, want ErrExists", err)
	}
	updated, err := l.Import(bytes.NewReader(data), ImportOptions{
		Kind: Official, Language: "de", Name: "German", Catalog: &CatalogInfo{ID: 103, Version: 5}, Replace: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := l.Get(Ref{Official, "de"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Catalog == nil || got.Catalog.Version != 5 || !got.Created.Equal(first.Created) || updated.Slug != "de" {
		t.Fatalf("after update %+v (catalog %+v)", got, got.Catalog)
	}
	// The remix still finds its base.
	if _, err := l.RevertSound(remix.Ref, "clean_finish.wav"); err != nil {
		t.Fatalf("revert after update: %v", err)
	}

	if _, err := l.Import(bytes.NewReader(data), ImportOptions{Kind: Official, Slug: "../x"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad slug: %v", err)
	}
}
