package format

import (
	"bytes"
	"testing"

	"stego/internal/crypto"
)

func TestPayloadEncodeDecodeRoundTrip(t *testing.T) {
	kdf := crypto.DefaultKDFParams()

	salt, _ := crypto.RandBytes(16)
	nonce, _ := crypto.RandBytes(24)
	cipher := []byte("ciphertext-bytes-here-1234567890")

	p, err := Encode(FlagShuffled, kdf, salt, nonce, cipher)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	pl, err := Decode(p)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if pl.Version != Version1 {
		t.Fatalf("version: got %d", pl.Version)
	}
	if pl.Flags != FlagShuffled {
		t.Fatalf("flags: got %d", pl.Flags)
	}
	if pl.KDF.MemKiB != kdf.MemKiB || pl.KDF.Time != kdf.Time || pl.KDF.Threads != kdf.Threads {
		t.Fatalf("kdf mismatch")
	}
	if !bytes.Equal(pl.Salt, salt) || !bytes.Equal(pl.Nonce, nonce) || !bytes.Equal(pl.Ciphertext, cipher) {
		t.Fatalf("payload fields mismatch")
	}
}
