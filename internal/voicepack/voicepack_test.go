package voicepack

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"flag"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/ccrypt"
	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/wav"
)

var update = flag.Bool("update", false, "regenerate testdata/dummy.pkg")

const dummyPath = "testdata/dummy.pkg"

// tone returns a short sine beep as a 16-bit mono WAV. Deterministic, so the
// fixture's content can be compared byte for byte.
func tone(freq float64, sampleRate int, seconds float64) []byte {
	n := int(float64(sampleRate) * seconds)
	s := make([]int16, n)
	for i := range s {
		s[i] = int16(8000 * math.Sin(2*math.Pi*freq*float64(i)/float64(sampleRate)))
	}
	return wav.EncodeMono16(s, sampleRate)
}

// dummyPack mirrors the shape of a real pack with our own synthetic sounds:
// real file names, mostly 16 kHz, and one 44.1 kHz file, as in Roborock's
// German pack.
func dummyPack() *Pack {
	return &Pack{Files: []File{
		{Name: "charging.wav", Data: tone(523.25, 16000, 0.2)},
		{Name: "clean_finish.wav", Data: tone(659.25, 44100, 0.2)},
		{Name: "error1.wav", Data: tone(220, 16000, 0.3)},
		{Name: "finish.wav", Data: tone(783.99, 16000, 0.2)},
		{Name: "start.wav", Data: tone(440, 16000, 0.2)},
	}}
}

// The committed fixture is a pack with dummy sounds, made by this package.
// Regenerate it with:
//
//	go test ./internal/voicepack -run TestDummyFixture -update
//
// and check it with the real ccrypt (see README), so the fixture stays an
// independent reference and not just our own output.
func TestDummyFixture(t *testing.T) {
	want := dummyPack()
	if *update {
		var buf bytes.Buffer
		if err := want.Write(&buf); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dummyPath, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("wrote %s (%d bytes)", dummyPath, buf.Len())
	}
	f, err := os.Open(dummyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	got, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != len(want.Files) {
		t.Fatalf("got %d files, want %d", len(got.Files), len(want.Files))
	}
	for i, wf := range want.Files {
		gf := got.Files[i]
		if gf.Name != wf.Name || !bytes.Equal(gf.Data, wf.Data) {
			t.Errorf("file %d: got %q (%d bytes), want %q (%d bytes)", i, gf.Name, len(gf.Data), wf.Name, len(wf.Data))
		}
	}
	fmt44, err := wav.ReadFormat(got.Files[1].Data)
	if err != nil || fmt44.SampleRate != 44100 {
		t.Errorf("clean_finish.wav: %v, %v", fmt44, err)
	}
}

// What we write must have the same layout as Roborock's packs: plain names
// in a GNU tar, no folders.
func TestWriteLayout(t *testing.T) {
	var buf bytes.Buffer
	if err := dummyPack().Write(&buf); err != nil {
		t.Fatal(err)
	}
	plain, err := ccrypt.Decrypt(buf.Bytes(), Key)
	if err != nil {
		t.Fatal(err)
	}
	gz, err := gzip.NewReader(bytes.NewReader(plain))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		if h.Typeflag != tar.TypeReg || filepath.Base(h.Name) != h.Name || h.Format != tar.FormatGNU {
			t.Errorf("entry %q: type %c, format %v", h.Name, h.Typeflag, h.Format)
		}
	}
}

func TestRejectsBadNames(t *testing.T) {
	for _, name := range []string{"../evil.wav", "/abs.wav", "sub/dir.wav", `win\path.wav`, "", ".", ".."} {
		p := &Pack{Files: []File{{Name: name, Data: []byte("x")}}}
		if err := p.Write(&bytes.Buffer{}); err == nil {
			t.Errorf("name %q accepted", name)
		}
	}
	dup := &Pack{Files: []File{{Name: "a.wav"}, {Name: "a.wav"}}}
	if err := dup.Write(&bytes.Buffer{}); err == nil {
		t.Error("duplicate name accepted")
	}
}

// A real pack must read, and survive a write/read round trip unchanged.
// Runs only with VPM_REAL_PKG set (packs are not in the repository).
func TestRealPack(t *testing.T) {
	path := os.Getenv("VPM_REAL_PKG")
	if path == "" {
		t.Skip("set VPM_REAL_PKG to a real voice pack to run")
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	p, err := Read(f)
	if err != nil {
		t.Fatal(err)
	}
	formats := map[string]int{}
	for _, file := range p.Files {
		fm, err := wav.ReadFormat(file.Data)
		if err != nil {
			t.Errorf("%s: %v", file.Name, err)
			continue
		}
		formats[fm.String()]++
	}
	t.Logf("%d files, formats: %v", len(p.Files), formats)

	var buf bytes.Buffer
	if err := p.Write(&buf); err != nil {
		t.Fatal(err)
	}
	again, err := Read(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.Files) != len(p.Files) {
		t.Fatalf("round trip: %d files, want %d", len(again.Files), len(p.Files))
	}
	for i := range p.Files {
		if again.Files[i].Name != p.Files[i].Name || !bytes.Equal(again.Files[i].Data, p.Files[i].Data) {
			t.Errorf("round trip changed %s", p.Files[i].Name)
		}
	}
}
