package ccrypt

import (
	"bytes"
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"testing"
	"testing/iotest"
)

const testKey = "r0ckrobo#23456"

func randomBytes(seed uint64, n int) []byte {
	rng := rand.New(rand.NewPCG(seed, seed))
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(rng.Uint32())
	}
	return b
}

func TestRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 31, 32, 33, 64, 1000, 200_000} {
		plain := randomBytes(uint64(n), n)
		enc, err := Encrypt(plain, testKey)
		if err != nil {
			t.Fatal(err)
		}
		if len(enc) != HeaderSize+n {
			t.Errorf("n=%d: encrypted length %d, want %d", n, len(enc), HeaderSize+n)
		}
		if n >= 32 && bytes.Equal(enc[HeaderSize:], plain) {
			t.Errorf("n=%d: data not encrypted", n)
		}
		dec, err := Decrypt(enc, testKey)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}
		if !bytes.Equal(dec, plain) {
			t.Errorf("n=%d: round trip mismatch", n)
		}
	}
}

// Streaming in odd-sized pieces must give the same bytes as all at once.
func TestStreaming(t *testing.T) {
	plain := randomBytes(7, 10_000)
	var nonce [28]byte
	var whole, pieces bytes.Buffer
	w1, _ := newWriter(&whole, testKey, nonce)
	w1.Write(plain)
	w2, _ := newWriter(&pieces, testKey, nonce)
	for p := plain; len(p) > 0; {
		n := min(len(p), 1+len(p)%37)
		w2.Write(p[:n])
		p = p[n:]
	}
	if !bytes.Equal(whole.Bytes(), pieces.Bytes()) {
		t.Fatal("piecewise encryption differs")
	}
	r, err := NewReader(iotest.OneByteReader(bytes.NewReader(whole.Bytes())), testKey)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatal("byte-wise decryption differs")
	}
}

func TestNonceIsRandom(t *testing.T) {
	a, _ := Encrypt([]byte("same"), testKey)
	b, _ := Encrypt([]byte("same"), testKey)
	if bytes.Equal(a, b) {
		t.Fatal("two encryptions are identical")
	}
}

func TestWrongKey(t *testing.T) {
	enc, _ := Encrypt([]byte("hello"), testKey)
	if _, err := Decrypt(enc, "wrong"); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("wrong key: err = %v, want ErrKeyMismatch", err)
	}
	if _, err := Decrypt(enc[:10], testKey); !errors.Is(err, ErrKeyMismatch) {
		t.Fatalf("short file: err = %v, want ErrKeyMismatch", err)
	}
	if _, err := Decrypt(enc, ""); err == nil {
		t.Fatal("empty key accepted")
	}
}

// Keys longer than one block take ccrypt's multi-chunk hashing path.
func TestLongKey(t *testing.T) {
	long := "a key that is much longer than thirty-two bytes, to hash in chunks"
	enc, _ := Encrypt([]byte("hello"), long)
	if _, err := Decrypt(enc, long[:40]); !errors.Is(err, ErrKeyMismatch) {
		t.Fatal("prefix of a long key accepted")
	}
	dec, err := Decrypt(enc, long)
	if err != nil || string(dec) != "hello" {
		t.Fatalf("long key: %q, %v", dec, err)
	}
}

// Checks against a real voice pack made by ccrypt. The packs are third-party
// content and not in the repository, so this runs only when given:
//
//	VPM_REAL_PKG=/path/de.pkg      a Roborock voice pack
//	VPM_REAL_TARGZ=/path/de.tar.gz the same, decrypted with the real ccrypt (optional)
func TestRealPack(t *testing.T) {
	pkgPath := os.Getenv("VPM_REAL_PKG")
	if pkgPath == "" {
		t.Skip("set VPM_REAL_PKG to a real voice pack to run")
	}
	pkg, err := os.ReadFile(pkgPath)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := Decrypt(pkg, testKey)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(dec, []byte{0x1f, 0x8b}) {
		t.Fatalf("decrypted data is not gzip: starts with % x", dec[:min(8, len(dec))])
	}
	if p := os.Getenv("VPM_REAL_TARGZ"); p != "" {
		want, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(dec, want) {
			t.Fatal("decryption differs from the real ccrypt's output")
		}
	}

	// Encrypting again with the pack's own nonce must reproduce the file
	// byte for byte: that checks our encryption against real ccrypt too.
	c, _ := hashKey(testKey)
	var hdr [HeaderSize]byte
	c.Decrypt(hdr[:], pkg[:HeaderSize])
	var nonce [HeaderSize - len(Magic)]byte
	copy(nonce[:], hdr[len(Magic):])
	var buf bytes.Buffer
	w, err := newWriter(&buf, testKey, nonce)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(dec)
	if !bytes.Equal(buf.Bytes(), pkg) {
		t.Fatal("re-encryption does not reproduce the original pack")
	}
}
