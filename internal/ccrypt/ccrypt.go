// Package ccrypt reads and writes files in the format of the ccrypt tool
// (https://ccrypt.sourceforge.net), version 1.x, which Roborock uses for its
// voice packs.
//
// The format:
//   - The key is a password, hashed to a 256-bit Rijndael key (see hashKey).
//   - The first 32 bytes are a header: the magic "c051" followed by a 28-byte
//     nonce, encrypted as one Rijndael block (256-bit block and key). A wrong
//     key shows up as a header that does not decrypt to the magic.
//   - The rest is the data in CFB mode with a 32-byte shift register, which
//     starts as the header. Output is as long as the input; no padding.
package ccrypt

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/johannesdeml/voice-pack-manager-for-valetudo/internal/rijndael"
)

const (
	// HeaderSize is the number of bytes ccrypt puts in front of the data.
	HeaderSize = blockSize
	// Magic starts every decrypted header of the ccrypt 1.x format.
	Magic = "c051"

	blockSize = 32
)

// ErrKeyMismatch means the header did not decrypt to the ccrypt magic: the
// key is wrong, or the data is not a ccrypt 1.x file.
var ErrKeyMismatch = errors.New("ccrypt: key does not match, or not a ccrypt file")

// hashKey turns a password into a Rijndael key, as ccrypt's hashstring does:
// the password is XORed into a 32-byte key 32 bytes at a time, and after each
// chunk the running hash (starting at zero) is encrypted with that key.
func hashKey(password string) (*rijndael.Cipher, error) {
	if password == "" {
		return nil, errors.New("ccrypt: empty key")
	}
	if strings.IndexByte(password, 0) >= 0 {
		return nil, errors.New("ccrypt: key contains a NUL byte")
	}
	var key, hash [blockSize]byte
	rest := []byte(password)
	for {
		n := min(len(rest), blockSize)
		for i := range n {
			key[i] ^= rest[i]
		}
		rest = rest[n:]
		c, err := rijndael.New(key[:], blockSize)
		if err != nil {
			return nil, err
		}
		c.Encrypt(hash[:], hash[:])
		if len(rest) == 0 {
			break
		}
	}
	return rijndael.New(hash[:], blockSize)
}

// stream is the CFB state shared by Reader and Writer.
type stream struct {
	c   *rijndael.Cipher
	reg [blockSize]byte // shift register: last ciphertext block
	idx int             // next byte of reg to use; blockSize means refill
}

func (s *stream) next() {
	if s.idx == blockSize {
		s.c.Encrypt(s.reg[:], s.reg[:])
		s.idx = 0
	}
}

func (s *stream) decrypt(p []byte) {
	for i, ct := range p {
		s.next()
		p[i] = ct ^ s.reg[s.idx]
		s.reg[s.idx] = ct
		s.idx++
	}
}

func (s *stream) encrypt(dst, src []byte) {
	for i, pt := range src {
		s.next()
		ct := pt ^ s.reg[s.idx]
		s.reg[s.idx] = ct
		dst[i] = ct
		s.idx++
	}
}

// Reader decrypts a ccrypt stream.
type Reader struct {
	r io.Reader
	s stream
}

// NewReader reads and checks the header from r and returns a Reader for the
// decrypted data. It returns ErrKeyMismatch if the key is wrong.
func NewReader(r io.Reader, key string) (*Reader, error) {
	c, err := hashKey(key)
	if err != nil {
		return nil, err
	}
	rd := &Reader{r: r, s: stream{c: c, idx: blockSize}}
	if _, err := io.ReadFull(r, rd.s.reg[:]); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("ccrypt: file too short for a header: %w", ErrKeyMismatch)
		}
		return nil, err
	}
	var hdr [blockSize]byte
	c.Decrypt(hdr[:], rd.s.reg[:])
	if string(hdr[:len(Magic)]) != Magic {
		return nil, ErrKeyMismatch
	}
	return rd, nil
}

func (r *Reader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.s.decrypt(p[:n])
	return n, err
}

// Writer encrypts to a ccrypt stream. Every Write is passed on right away, so
// there is nothing to flush or close.
type Writer struct {
	w   io.Writer
	s   stream
	buf []byte
}

// NewWriter writes a header with a random nonce to w and returns a Writer
// that encrypts to w.
func NewWriter(w io.Writer, key string) (*Writer, error) {
	var nonce [blockSize - len(Magic)]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	return newWriter(w, key, nonce)
}

func newWriter(w io.Writer, key string, nonce [blockSize - len(Magic)]byte) (*Writer, error) {
	c, err := hashKey(key)
	if err != nil {
		return nil, err
	}
	wr := &Writer{w: w, s: stream{c: c, idx: blockSize}}
	copy(wr.s.reg[:], Magic)
	copy(wr.s.reg[len(Magic):], nonce[:])
	c.Encrypt(wr.s.reg[:], wr.s.reg[:])
	if _, err := w.Write(wr.s.reg[:]); err != nil {
		return nil, err
	}
	return wr, nil
}

func (w *Writer) Write(p []byte) (int, error) {
	const chunk = 64 << 10
	written := 0
	for len(p) > 0 {
		n := min(len(p), chunk)
		if cap(w.buf) < n {
			w.buf = make([]byte, chunk)
		}
		buf := w.buf[:n]
		w.s.encrypt(buf, p[:n])
		m, err := w.w.Write(buf)
		written += m
		if err != nil {
			return written, err
		}
		p = p[n:]
	}
	return written, nil
}

// Decrypt decrypts a whole ccrypt file held in memory.
func Decrypt(data []byte, key string) ([]byte, error) {
	if len(data) < HeaderSize {
		return nil, fmt.Errorf("ccrypt: file too short for a header: %w", ErrKeyMismatch)
	}
	r, err := NewReader(bytes.NewReader(data[:HeaderSize]), key)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(data)-HeaderSize)
	copy(out, data[HeaderSize:])
	r.s.decrypt(out)
	return out, nil
}

// Encrypt encrypts data into a whole ccrypt file with a random nonce.
func Encrypt(data []byte, key string) ([]byte, error) {
	b := bytes.NewBuffer(make([]byte, 0, HeaderSize+len(data)))
	w, err := NewWriter(b, key)
	if err != nil {
		return nil, err
	}
	if _, err := w.Write(data); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
