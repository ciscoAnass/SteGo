package stego

import (
	"encoding/binary"

	"golang.org/x/crypto/chacha20"
)

// chachaPRNG is a tiny deterministic PRNG built on ChaCha20 keystream.
type chachaPRNG struct {
	c   *chacha20.Cipher
	buf []byte
	pos int
}

func newPRNG(key [32]byte) (*chachaPRNG, error) {
	nonce := make([]byte, chacha20.NonceSize) // 12 bytes, all zero
	c, err := chacha20.NewUnauthenticatedCipher(key[:], nonce)
	if err != nil {
		return nil, err
	}
	// Pre-fill.
	p := &chachaPRNG{c: c, buf: make([]byte, 4096), pos: 4096}
	return p, nil
}

func (p *chachaPRNG) refill() {
	zero := make([]byte, len(p.buf))
	p.c.XORKeyStream(p.buf, zero)
	p.pos = 0
}

func (p *chachaPRNG) Uint32() uint32 {
	if p.pos+4 > len(p.buf) {
		p.refill()
	}
	v := binary.LittleEndian.Uint32(p.buf[p.pos : p.pos+4])
	p.pos += 4
	return v
}

func (p *chachaPRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(p.Uint32() % uint32(n))
}

// shuffledPixels returns a Fisher-Yates shuffled list of pixel indices from startPixel..(w*h-1).
func shuffledPixels(w, h int, startPixel int, key [32]byte) []uint32 {
	total := w * h
	if startPixel < 0 {
		startPixel = 0
	}
	if startPixel >= total {
		return []uint32{}
	}
	n := total - startPixel
	pixels := make([]uint32, n)
	for i := 0; i < n; i++ {
		pixels[i] = uint32(startPixel + i)
	}

	prng, err := newPRNG(key)
	if err != nil {
		return pixels
	}

	// Fisher-Yates
	for i := n - 1; i > 0; i-- {
		j := prng.Intn(i + 1)
		pixels[i], pixels[j] = pixels[j], pixels[i]
	}
	return pixels
}
