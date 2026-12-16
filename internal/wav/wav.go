// Package wav reads the format of and writes uncompressed PCM WAV files, the
// only kind voice packs contain.
package wav

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Format describes a PCM WAV file.
type Format struct {
	SampleRate    int
	Channels      int
	BitsPerSample int
	// DataSize is the size in bytes of the audio data.
	DataSize int
}

// Duration returns the length of the audio in seconds.
func (f Format) Duration() float64 {
	frame := f.Channels * f.BitsPerSample / 8
	if frame == 0 || f.SampleRate == 0 {
		return 0
	}
	return float64(f.DataSize/frame) / float64(f.SampleRate)
}

func (f Format) String() string {
	return fmt.Sprintf("%d Hz, %d bit, %d ch", f.SampleRate, f.BitsPerSample, f.Channels)
}

// ReadFormat parses the header of a PCM WAV file held in memory. If the file
// is cut short, DataSize is what is actually there.
func ReadFormat(data []byte) (Format, error) {
	f, offset, err := parse(bytes.NewReader(data))
	if err != nil {
		return Format{}, err
	}
	if rest := len(data) - int(offset); f.DataSize > rest {
		f.DataSize = rest
	}
	return f, nil
}

// Parse reads the header of a PCM WAV file from r, up to the start of the
// audio data, which it does not read. DataSize is the size the file declares.
func Parse(r io.Reader) (Format, error) {
	f, _, err := parse(r)
	return f, err
}

// parse returns the format and the offset at which the audio data starts.
func parse(r io.Reader) (Format, int64, error) {
	var hdr [12]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil || string(hdr[:4]) != "RIFF" || string(hdr[8:12]) != "WAVE" {
		return Format{}, 0, errors.New("wav: not a RIFF/WAVE file")
	}
	offset := int64(12)
	var f Format
	haveFmt := false
	for {
		var ch [8]byte
		if _, err := io.ReadFull(r, ch[:]); err != nil {
			return Format{}, 0, errors.New("wav: no data chunk")
		}
		offset += 8
		id, size := string(ch[:4]), int64(binary.LittleEndian.Uint32(ch[4:8]))
		switch id {
		case "data":
			if !haveFmt {
				return Format{}, 0, errors.New("wav: data chunk before fmt chunk")
			}
			f.DataSize = int(size)
			return f, offset, nil
		case "fmt ":
			if size < 16 || size > 1024 {
				return Format{}, 0, fmt.Errorf("wav: fmt chunk has odd size %d", size)
			}
			p := make([]byte, size)
			if _, err := io.ReadFull(r, p); err != nil {
				return Format{}, 0, errors.New("wav: fmt chunk is truncated")
			}
			tag := binary.LittleEndian.Uint16(p[0:2])
			// 1 is PCM; 0xFFFE (extensible) is accepted as PCM as well.
			if tag != 1 && tag != 0xFFFE {
				return Format{}, 0, fmt.Errorf("wav: unsupported encoding %#x, want PCM", tag)
			}
			f.Channels = int(binary.LittleEndian.Uint16(p[2:4]))
			f.SampleRate = int(binary.LittleEndian.Uint32(p[4:8]))
			f.BitsPerSample = int(binary.LittleEndian.Uint16(p[14:16]))
			haveFmt = true
			offset += size
			if size&1 != 0 { // chunks are padded to an even size
				if _, err := io.CopyN(io.Discard, r, 1); err != nil {
					return Format{}, 0, errors.New("wav: no data chunk")
				}
				offset++
			}
		default:
			skip := size + size&1
			if _, err := io.CopyN(io.Discard, r, skip); err != nil {
				return Format{}, 0, fmt.Errorf("wav: chunk %q is truncated", id)
			}
			offset += skip
		}
	}
}

// EncodeMono16 returns a 16-bit mono PCM WAV file holding samples.
func EncodeMono16(samples []int16, sampleRate int) []byte {
	dataSize := 2 * len(samples)
	b := make([]byte, 44+dataSize)
	le := binary.LittleEndian
	copy(b[0:], "RIFF")
	le.PutUint32(b[4:], uint32(36+dataSize))
	copy(b[8:], "WAVEfmt ")
	le.PutUint32(b[16:], 16)                   // fmt chunk size
	le.PutUint16(b[20:], 1)                    // PCM
	le.PutUint16(b[22:], 1)                    // channels
	le.PutUint32(b[24:], uint32(sampleRate))   // sample rate
	le.PutUint32(b[28:], uint32(2*sampleRate)) // byte rate
	le.PutUint16(b[32:], 2)                    // block align
	le.PutUint16(b[34:], 16)                   // bits per sample
	copy(b[36:], "data")
	le.PutUint32(b[40:], uint32(dataSize))
	for i, s := range samples {
		le.PutUint16(b[44+2*i:], uint16(s))
	}
	return b
}
