package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"runtime"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/chacha20poly1305"
)

type KDFParams struct {
	MemKiB  uint32
	Time    uint32
	Threads uint8
}

const (
	DefaultMemKiB = 64 * 1024
	DefaultTime   = 3
)

func DefaultThreads() uint8 {
	n := runtime.NumCPU()
	if n > 4 {
		n = 4
	}
	if n < 1 {
		n = 1
	}
	return uint8(n)
}

func DefaultKDFParams() KDFParams {
	return KDFParams{
		MemKiB:  DefaultMemKiB,
		Time:    DefaultTime,
		Threads: DefaultThreads(),
	}
}

var (
	ErrDecrypt = errors.New("decrypt failed")
)

func RandBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	_, err := rand.Read(b)
	return b, err
}

func DeriveKey(password string, salt []byte, p KDFParams) []byte {
	// Argon2 expects memory in KiB.
	return argon2.IDKey([]byte(password), salt, p.Time, p.MemKiB, p.Threads, 32)
}

func EncryptSecret(secret []byte, password string, p KDFParams) (salt, nonce, ciphertext []byte, err error) {
	salt, err = RandBytes(16)
	if err != nil {
		return nil, nil, nil, err
	}
	key := DeriveKey(password, salt, p)

	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, nil, nil, err
	}
	nonce, err = RandBytes(chacha20poly1305.NonceSizeX)
	if err != nil {
		return nil, nil, nil, err
	}

	// No AAD: the payload header contains all required info.
	ciphertext = aead.Seal(nil, nonce, secret, nil)
	return salt, nonce, ciphertext, nil
}

func DecryptSecret(ciphertext []byte, password string, salt, nonce []byte, p KDFParams) ([]byte, error) {
	key := DeriveKey(password, salt, p)
	aead, err := chacha20poly1305.NewX(key)
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, ErrDecrypt
	}
	return plain, nil
}

func ShuffleKeyCurrent(kdfKey []byte) [32]byte {
	sum := sha256.Sum256(append(append([]byte("STEGO-POSITION-SHUFFLE:v1:"), kdfKey...), 0))
	return sum
}


func ShuffleKeyLegacyFlooky(kdfKey []byte) [32]byte {
	legacyDomain := []byte{0x46, 0x4c, 0x4f, 0x4f, 0x4b, 0x59, 0x2d, 0x53, 0x45, 0x41, 0x4c, 0x2d, 0x53, 0x48, 0x55, 0x46, 0x46, 0x4c, 0x45, 0x3a}
	sum := sha256.Sum256(append(append(legacyDomain, kdfKey...), 0))
	return sum
}

func ShuffleKey(kdfKey []byte) [32]byte {
	return ShuffleKeyCurrent(kdfKey)
}
