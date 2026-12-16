package library

import (
	"bytes"
	"errors"
	"os"
	"testing"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/voicepack"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/wav"
)

func soundBytes(t *testing.T, l *Library, r Ref, name string) []byte {
	t.Helper()
	path, err := l.SoundPath(r, name)
	if err != nil {
		t.Fatal(err)
	}
	return mustRead(t, path)
}

func statusOf(t *testing.T, l *Library, r Ref, name string) SoundStatus {
	t.Helper()
	p, err := l.Get(r)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := l.Sounds(p)
	for _, s := range list {
		if s.Name == name {
			return s.Status
		}
	}
	t.Fatalf("%s not in %s", name, r)
	return ""
}

func TestRemixReplaceRevert(t *testing.T) {
	l := openTemp(t)
	de := importDummy(t, l, ImportOptions{Kind: Official, Language: "de"})

	mix, err := l.Remix(de.Ref, "Family edition")
	if err != nil {
		t.Fatal(err)
	}
	if mix.Ref != (Ref{Remix, "family-edition"}) || mix.Base == nil || *mix.Base != de.Ref {
		t.Fatalf("remix %+v", mix)
	}
	original := soundBytes(t, l, de.Ref, "start.wav")

	// Replace with a recording at the right rate.
	rec := wav.EncodeMono16(make([]int16, 800), 16000)
	s, err := l.ReplaceSound(mix.Ref, "start.wav", rec, Recorded)
	if err != nil {
		t.Fatal(err)
	}
	if s.Status != Recorded || s.Format.SampleRate != 16000 {
		t.Errorf("replaced sound %+v", s)
	}
	if !bytes.Equal(soundBytes(t, l, mix.Ref, "start.wav"), rec) {
		t.Error("file not replaced")
	}
	if !bytes.Equal(soundBytes(t, l, de.Ref, "start.wav"), original) {
		t.Error("the official pack changed too")
	}
	if got := statusOf(t, l, mix.Ref, "start.wav"); got != Recorded {
		t.Errorf("status %q", got)
	}

	// Duplicating keeps the base and the statuses.
	dup, err := l.Remix(mix.Ref, "Family edition")
	if err != nil {
		t.Fatal(err)
	}
	if dup.Slug != "family-edition-2" || *dup.Base != de.Ref || dup.Sounds["start.wav"].Status != Recorded {
		t.Errorf("duplicate %+v", dup)
	}

	// Revert brings back the official sound.
	if _, err := l.RevertSound(mix.Ref, "start.wav"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(soundBytes(t, l, mix.Ref, "start.wav"), original) {
		t.Error("revert did not restore the original")
	}
	if got := statusOf(t, l, mix.Ref, "start.wav"); got != Original {
		t.Errorf("status after revert %q", got)
	}
	// The duplicate is independent.
	if got := statusOf(t, l, dup.Ref, "start.wav"); got != Recorded {
		t.Errorf("duplicate status changed to %q", got)
	}
}

func TestReplaceChecksFormat(t *testing.T) {
	l := openTemp(t)
	de := importDummy(t, l, ImportOptions{Kind: Official, Language: "de"})
	mix, _ := l.Remix(de.Ref, "Mix")

	stereo := wav.EncodeMono16(make([]int16, 100), 16000)
	stereo[22] = 2 // channels
	cases := map[string][]byte{
		"wrong rate": wav.EncodeMono16(make([]int16, 100), 44100), // start.wav is 16 kHz
		"stereo":     stereo,
		"empty":      wav.EncodeMono16(nil, 16000),
		"not a wav":  []byte("hello"),
		"unknown":    nil,
	}
	for what, data := range cases {
		name := "start.wav"
		if what == "unknown" {
			name, data = "new_sound.wav", wav.EncodeMono16(make([]int16, 100), 16000)
		}
		_, err := l.ReplaceSound(mix.Ref, name, data, Replaced)
		if err == nil {
			t.Errorf("%s accepted", what)
		}
	}
	// 44.1 kHz is right for clean_finish.wav.
	if _, err := l.ReplaceSound(mix.Ref, "clean_finish.wav", wav.EncodeMono16(make([]int16, 100), 44100), Replaced); err != nil {
		t.Errorf("clean_finish at 44.1 kHz: %v", err)
	}
	if _, err := l.ReplaceSound(mix.Ref, "start.wav", wav.EncodeMono16(make([]int16, 100), 16000), "original"); !errors.Is(err, ErrInvalid) {
		t.Errorf("status original: %v", err)
	}
}

func TestOfficialIsReadOnly(t *testing.T) {
	l := openTemp(t)
	de := importDummy(t, l, ImportOptions{Kind: Official, Language: "de"})
	if _, err := l.ReplaceSound(de.Ref, "start.wav", wav.EncodeMono16(make([]int16, 10), 16000), Replaced); !errors.Is(err, ErrReadOnly) {
		t.Errorf("replace: %v", err)
	}
	if _, err := l.Rename(de.Ref, "x"); !errors.Is(err, ErrReadOnly) {
		t.Errorf("rename: %v", err)
	}
}

func TestRenameDeleteExport(t *testing.T) {
	l := openTemp(t)
	de := importDummy(t, l, ImportOptions{Kind: Official, Language: "de"})
	mix, _ := l.Remix(de.Ref, "Old name")

	p, err := l.Rename(mix.Ref, "  New name ")
	if err != nil || p.Name != "New name" || p.Slug != "old-name" {
		t.Fatalf("rename: %+v, %v", p, err)
	}

	var buf bytes.Buffer
	if err := l.Export(mix.Ref, &buf); err != nil {
		t.Fatal(err)
	}
	vp, err := voicepack.Read(&buf)
	if err != nil || len(vp.Files) != 5 {
		t.Fatalf("exported pack: %v, %d files", err, len(vp.Files))
	}

	if err := l.Delete(mix.Ref); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Get(mix.Ref); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted pack still there: %v", err)
	}
	if err := l.Delete(mix.Ref); !errors.Is(err, ErrNotFound) {
		t.Errorf("second delete: %v", err)
	}
	if left, _ := os.ReadDir(l.Root() + "/.tmp"); len(left) != 0 {
		t.Errorf(".tmp holds %v", left)
	}
}

// Reverting needs the base pack; without it the user gets a clear error.
func TestRevertWithoutBase(t *testing.T) {
	l := openTemp(t)
	de := importDummy(t, l, ImportOptions{Kind: Official, Language: "de"})
	mix, _ := l.Remix(de.Ref, "Mix")
	l.ReplaceSound(mix.Ref, "start.wav", wav.EncodeMono16(make([]int16, 10), 16000), Replaced)
	if err := l.Delete(de.Ref); err != nil {
		t.Fatal(err)
	}
	if _, err := l.RevertSound(mix.Ref, "start.wav"); !errors.Is(err, ErrNoBase) {
		t.Errorf("revert without base: %v", err)
	}
}
