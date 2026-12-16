// Package wav reads the format of and writes uncompressed PCM WAV files, the
// only kind voice packs contain.
package wav

import (
	"encoding/binary"
	"errors"
	"fmt"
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

// ReadFormat parses the header of a PCM WAV file.
func ReadFormat(data []byte) (Format, error) {
	if len(data) < 12 || string(data[:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return Format{}, errors.New("wav: not a RIFF/WAVE file")
	}
	var f Format
	haveFmt := false
	for p := data[12:]; len(p) >= 8; {
		id, size := string(p[:4]), int(binary.LittleEndian.Uint32(p[4:8]))
		p = p[8:]
		if size > len(p) {
			if id == "data" { // truncated data: report what is there
				size = len(p)
			} else {
				return Format{}, fmt.Errorf("wav: chunk %q is truncated", id)
			}
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return Format{}, errors.New("wav: fmt chunk too short")
			}
			tag := binary.LittleEndian.Uint16(p[0:2])
			// 1 is PCM; 0xFFFE (extensible) is accepted as PCM as well.
			if tag != 1 && tag != 0xFFFE {
				return Format{}, fmt.Errorf("wav: unsupported encoding %#x, want PCM", tag)
			}
			f.Channels = int(binary.LittleEndian.Uint16(p[2:4]))
			f.SampleRate = int(binary.LittleEndian.Uint32(p[4:8]))
			f.BitsPerSample = int(binary.LittleEndian.Uint16(p[14:16]))
			haveFmt = true
		case "data":
			if !haveFmt {
				return Format{}, errors.New("wav: data chunk before fmt chunk")
			}
			f.DataSize = size
			return f, nil
		}
		size += size & 1 // chunks are padded to an even size
		if size > len(p) {
			break
		}
		p = p[size:]
	}
	return Format{}, errors.New("wav: no data chunk")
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
