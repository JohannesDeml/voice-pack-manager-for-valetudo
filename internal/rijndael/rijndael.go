// Package rijndael implements the Rijndael block cipher with every block and
// key size of the original design (128, 192 or 256 bits each).
//
// AES is Rijndael restricted to a 128-bit block; use crypto/aes for that.
// This package exists because ccrypt uses a 256-bit block, which AES does not
// offer. It is a straightforward byte-oriented implementation of the Rijndael
// specification, not hardened against timing side channels. That is fine for
// voice packs, whose key is public anyway.
package rijndael

import "fmt"

// Cipher is a Rijndael instance with an expanded key. It is safe for
// concurrent use.
type Cipher struct {
	bs     int    // block size in bytes: 16, 24 or 32
	rounds int    // number of rounds
	shift  [4]int // ShiftRows offset per row
	rk     []byte // round keys, bs bytes per round, rounds+1 of them
}

// New expands key (16, 24 or 32 bytes) for a cipher with the given block size
// in bytes (16, 24 or 32).
func New(key []byte, blockSize int) (*Cipher, error) {
	nk := len(key) / 4
	if len(key)%4 != 0 || nk < 4 || nk > 8 || nk == 5 || nk == 7 {
		return nil, fmt.Errorf("rijndael: invalid key size %d", len(key))
	}
	var shift [4]int
	switch blockSize {
	case 16, 24:
		shift = [4]int{0, 1, 2, 3}
	case 32:
		shift = [4]int{0, 1, 3, 4}
	default:
		return nil, fmt.Errorf("rijndael: invalid block size %d", blockSize)
	}
	nb := blockSize / 4
	rounds := max(nb, nk) + 6
	c := &Cipher{bs: blockSize, rounds: rounds, shift: shift}

	// Key expansion, in 4-byte words. The round key for round r is the words
	// r*nb .. r*nb+nb-1, which is exactly the flat byte slice used below.
	words := nb * (rounds + 1)
	w := make([]byte, 4*words)
	copy(w, key)
	rcon := byte(1)
	for i := nk; i < words; i++ {
		var t [4]byte
		copy(t[:], w[4*(i-1):4*i])
		switch {
		case i%nk == 0:
			t = [4]byte{sbox[t[1]] ^ rcon, sbox[t[2]], sbox[t[3]], sbox[t[0]]}
			rcon = xtime(rcon)
		case nk > 6 && i%nk == 4:
			t = [4]byte{sbox[t[0]], sbox[t[1]], sbox[t[2]], sbox[t[3]]}
		}
		for j := range 4 {
			w[4*i+j] = w[4*(i-nk)+j] ^ t[j]
		}
	}
	c.rk = w
	return c, nil
}

// BlockSize returns the cipher's block size in bytes.
func (c *Cipher) BlockSize() int { return c.bs }

// Encrypt encrypts the first block of src into dst. dst and src may overlap
// entirely.
func (c *Cipher) Encrypt(dst, src []byte) {
	var s, tmp [32]byte
	st := s[:c.bs]
	copy(st, src[:c.bs])
	c.addRoundKey(st, 0)
	for r := 1; r < c.rounds; r++ {
		subBytes(st, &sbox)
		c.shiftRows(st, tmp[:c.bs], false)
		mixColumns(st)
		c.addRoundKey(st, r)
	}
	subBytes(st, &sbox)
	c.shiftRows(st, tmp[:c.bs], false)
	c.addRoundKey(st, c.rounds)
	copy(dst[:c.bs], st)
}

// Decrypt decrypts the first block of src into dst. dst and src may overlap
// entirely.
func (c *Cipher) Decrypt(dst, src []byte) {
	var s, tmp [32]byte
	st := s[:c.bs]
	copy(st, src[:c.bs])
	c.addRoundKey(st, c.rounds)
	for r := c.rounds - 1; r > 0; r-- {
		c.shiftRows(st, tmp[:c.bs], true)
		subBytes(st, &invSbox)
		c.addRoundKey(st, r)
		invMixColumns(st)
	}
	c.shiftRows(st, tmp[:c.bs], true)
	subBytes(st, &invSbox)
	c.addRoundKey(st, 0)
	copy(dst[:c.bs], st)
}

// The state is column-major, as in the specification: byte i of a block is
// row i%4 of column i/4.

func (c *Cipher) addRoundKey(st []byte, round int) {
	k := c.rk[round*c.bs : (round+1)*c.bs]
	for i := range st {
		st[i] ^= k[i]
	}
}

func subBytes(st []byte, box *[256]byte) {
	for i, b := range st {
		st[i] = box[b]
	}
}

// shiftRows rotates row r left by c.shift[r] columns (right when inverse).
func (c *Cipher) shiftRows(st, tmp []byte, inverse bool) {
	nb := c.bs / 4
	copy(tmp, st)
	for r := 1; r < 4; r++ {
		for col := range nb {
			from := (col + c.shift[r]) % nb
			if inverse {
				st[r+4*from] = tmp[r+4*col]
			} else {
				st[r+4*col] = tmp[r+4*from]
			}
		}
	}
}

func mixColumns(st []byte) {
	for i := 0; i < len(st); i += 4 {
		a0, a1, a2, a3 := st[i], st[i+1], st[i+2], st[i+3]
		st[i] = xtime(a0) ^ xtime(a1) ^ a1 ^ a2 ^ a3
		st[i+1] = a0 ^ xtime(a1) ^ xtime(a2) ^ a2 ^ a3
		st[i+2] = a0 ^ a1 ^ xtime(a2) ^ xtime(a3) ^ a3
		st[i+3] = xtime(a0) ^ a0 ^ a1 ^ a2 ^ xtime(a3)
	}
}

func invMixColumns(st []byte) {
	for i := 0; i < len(st); i += 4 {
		a0, a1, a2, a3 := st[i], st[i+1], st[i+2], st[i+3]
		st[i] = mul(a0, 14) ^ mul(a1, 11) ^ mul(a2, 13) ^ mul(a3, 9)
		st[i+1] = mul(a0, 9) ^ mul(a1, 14) ^ mul(a2, 11) ^ mul(a3, 13)
		st[i+2] = mul(a0, 13) ^ mul(a1, 9) ^ mul(a2, 14) ^ mul(a3, 11)
		st[i+3] = mul(a0, 11) ^ mul(a1, 13) ^ mul(a2, 9) ^ mul(a3, 14)
	}
}

// xtime multiplies by x (that is, 2) in GF(2^8).
func xtime(b byte) byte {
	return b<<1 ^ (b>>7)*0x1b
}

// mul multiplies a and b in GF(2^8).
func mul(a, b byte) byte {
	var p byte
	for b != 0 {
		if b&1 != 0 {
			p ^= a
		}
		a = xtime(a)
		b >>= 1
	}
	return p
}

var sbox, invSbox [256]byte

// The S-box is the multiplicative inverse in GF(2^8) followed by an affine
// transform. p walks all non-zero elements as powers of 3 while q walks
// their inverses, so q is always 1/p.
func init() {
	rotl := func(x byte, n uint) byte { return x<<n | x>>(8-n) }
	p, q := byte(1), byte(1)
	for {
		p = p ^ xtime(p)
		q ^= q << 1
		q ^= q << 2
		q ^= q << 4
		if q&0x80 != 0 {
			q ^= 0x09
		}
		sbox[p] = q ^ rotl(q, 1) ^ rotl(q, 2) ^ rotl(q, 3) ^ rotl(q, 4) ^ 0x63
		if p == 1 {
			break
		}
	}
	sbox[0] = 0x63
	for i, v := range sbox {
		invSbox[v] = byte(i)
	}
}
