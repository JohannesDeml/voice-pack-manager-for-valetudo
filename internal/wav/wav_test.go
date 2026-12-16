package wav

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestEncodeAndReadFormat(t *testing.T) {
	data := EncodeMono16(make([]int16, 16000), 16000)
	f, err := ReadFormat(data)
	if err != nil {
		t.Fatal(err)
	}
	want := Format{SampleRate: 16000, Channels: 1, BitsPerSample: 16, DataSize: 32000}
	if f != want {
		t.Fatalf("got %+v, want %+v", f, want)
	}
	if d := f.Duration(); d != 1 {
		t.Errorf("duration %v, want 1", d)
	}
}

// Real files often have extra chunks (LIST, odd-sized ones) before the data.
func TestSkipsOtherChunks(t *testing.T) {
	base := EncodeMono16([]int16{1, 2, 3}, 44100)
	extra := []byte("LIST\x03\x00\x00\x00abc\x00") // odd size, padded
	data := append(append(append([]byte{}, base[:36]...), extra...), base[36:]...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	f, err := ReadFormat(data)
	if err != nil {
		t.Fatal(err)
	}
	if f.SampleRate != 44100 || f.DataSize != 6 {
		t.Fatalf("got %+v", f)
	}
}

func TestRejectsNonWAV(t *testing.T) {
	for _, data := range [][]byte{nil, []byte("RIFF\x00\x00\x00\x00WAVX"), []byte("not a wav file at all")} {
		if _, err := ReadFormat(data); err == nil {
			t.Errorf("%q accepted", data)
		}
	}
}

// Parse reads only the header: it must work on a stream that ends right
// after it, and report the declared data size.
func TestParseHeaderOnly(t *testing.T) {
	data := EncodeMono16(make([]int16, 1000), 16000)
	f, err := Parse(bytes.NewReader(data[:44]))
	if err != nil {
		t.Fatal(err)
	}
	if f.DataSize != 2000 || f.SampleRate != 16000 {
		t.Fatalf("got %+v", f)
	}
	// ReadFormat on the same cut-off bytes reports what is there.
	if f, _ := ReadFormat(data[:44]); f.DataSize != 0 {
		t.Fatalf("ReadFormat of header only: DataSize %d, want 0", f.DataSize)
	}
}
