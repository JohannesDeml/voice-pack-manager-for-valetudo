package rijndael

import (
	"bytes"
	"crypto/aes"
	"encoding/hex"
	"math/rand/v2"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSbox(t *testing.T) {
	for in, want := range map[byte]byte{0x00: 0x63, 0x01: 0x7c, 0x53: 0xed, 0xff: 0x16} {
		if got := sbox[in]; got != want {
			t.Errorf("sbox[%#02x] = %#02x, want %#02x", in, got, want)
		}
	}
}

// FIPS-197 appendix C: AES is Rijndael with a 128-bit block.
func TestFIPS197(t *testing.T) {
	plain := unhex(t, "00112233445566778899aabbccddeeff")
	for _, tc := range []struct{ key, cipher string }{
		{"000102030405060708090a0b0c0d0e0f", "69c4e0d86a7b0430d8cdb78070b4c55a"},
		{"000102030405060708090a0b0c0d0e0f1011121314151617", "dda97ca4864cdfe06eaf70a0ec0d7191"},
		{"000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f", "8ea2b7ca516745bfeafc49904b496089"},
	} {
		c, err := New(unhex(t, tc.key), 16)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]byte, 16)
		c.Encrypt(got, plain)
		if want := unhex(t, tc.cipher); !bytes.Equal(got, want) {
			t.Errorf("key %s: encrypt = %x, want %x", tc.key, got, want)
		}
		c.Decrypt(got, got)
		if !bytes.Equal(got, plain) {
			t.Errorf("key %s: decrypt = %x, want %x", tc.key, got, plain)
		}
	}
}

// With a 128-bit block the result must match crypto/aes for random inputs.
func TestMatchesAES(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, ks := range []int{16, 24, 32} {
		for range 200 {
			key, in := make([]byte, ks), make([]byte, 16)
			for i := range key {
				key[i] = byte(rng.Uint32())
			}
			for i := range in {
				in[i] = byte(rng.Uint32())
			}
			ref, _ := aes.NewCipher(key)
			c, err := New(key, 16)
			if err != nil {
				t.Fatal(err)
			}
			want, got := make([]byte, 16), make([]byte, 16)
			ref.Encrypt(want, in)
			c.Encrypt(got, in)
			if !bytes.Equal(got, want) {
				t.Fatalf("key %x in %x: got %x, want %x", key, in, got, want)
			}
		}
	}
}

// Every block/key size combination must decrypt what it encrypted. The
// 256-bit block itself is checked against real ccrypt output in package
// ccrypt.
func TestRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for _, bs := range []int{16, 24, 32} {
		for _, ks := range []int{16, 24, 32} {
			key, in := make([]byte, ks), make([]byte, bs)
			for i := range key {
				key[i] = byte(rng.Uint32())
			}
			for i := range in {
				in[i] = byte(rng.Uint32())
			}
			c, err := New(key, bs)
			if err != nil {
				t.Fatal(err)
			}
			out := make([]byte, bs)
			c.Encrypt(out, in)
			if bytes.Equal(out, in) {
				t.Errorf("bs %d ks %d: encryption changed nothing", bs, ks)
			}
			c.Decrypt(out, out)
			if !bytes.Equal(out, in) {
				t.Errorf("bs %d ks %d: round trip = %x, want %x", bs, ks, out, in)
			}
		}
	}
}

func TestInvalidSizes(t *testing.T) {
	if _, err := New(make([]byte, 20), 16); err == nil {
		t.Error("20-byte key accepted")
	}
	if _, err := New(make([]byte, 16), 20); err == nil {
		t.Error("20-byte block accepted")
	}
}
