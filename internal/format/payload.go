package format

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"

	"stego/internal/crypto"
)

const (
	// MagicString identifies the payload format.
	MagicString = "STEGOSG1" // 8 bytes
	Version1    = uint8(1)

	FlagShuffled = 1 << 0
	FlagAlpha    = 1 << 1
)

// LegacyMagic is accepted for backwards compatibility with early builds.
var LegacyMagic = [8]byte{0x46, 0x4c, 0x4f, 0x4f, 0x4b, 0x59, 0x53, 0x47}

var (
	ErrBadMagic   = errors.New("bad magic")
	ErrBadVersion = errors.New("unsupported version")
	ErrBadFormat  = errors.New("invalid payload format")
	ErrBadCRC     = errors.New("payload checksum mismatch")
)

// Layout (bytes):
//
//	TotalLen(4) + [Magic(8) Version(1) Flags(1) MemKiB(4) Time(4) Threads(1) SaltLen(1) NonceLen(1) Salt(16) Nonce(24) CipherLen(4)]
//
// Total = 4 + 65 = 69 bytes. It also aligns to full pixels when using 3 LSB channels (69*8=552 bits, 552/3=184 pixels).
const ClearHeaderLen = 69
const ClearHeaderPixels = (ClearHeaderLen * 8) / 3 // 184

type Payload struct {
	Magic      [8]byte
	Version    uint8
	Flags      uint8
	KDF        crypto.KDFParams
	Salt       []byte
	Nonce      []byte
	Ciphertext []byte
	CRC32      uint32
}

func Encode(flags uint8, kdf crypto.KDFParams, salt, nonce, ciphertext []byte) ([]byte, error) {
	if len(salt) != 16 {
		return nil, ErrBadFormat
	}
	if len(nonce) != 24 {
		return nil, ErrBadFormat
	}
	if len(ciphertext) > int(^uint32(0)) {
		return nil, ErrBadFormat
	}

	body := &bytes.Buffer{}
	body.WriteString(MagicString)
	body.WriteByte(Version1)
	body.WriteByte(flags)

	_ = binary.Write(body, binary.BigEndian, kdf.MemKiB)
	_ = binary.Write(body, binary.BigEndian, kdf.Time)
	body.WriteByte(kdf.Threads)

	body.WriteByte(uint8(len(salt)))
	body.WriteByte(uint8(len(nonce)))
	body.Write(salt)
	body.Write(nonce)

	_ = binary.Write(body, binary.BigEndian, uint32(len(ciphertext)))
	body.Write(ciphertext)

	// CRC over everything AFTER magic+version (i.e., starts at Flags).
	b := body.Bytes()
	crc := crc32.ChecksumIEEE(b[8+1:])
	_ = binary.Write(body, binary.BigEndian, crc)

	full := &bytes.Buffer{}
	_ = binary.Write(full, binary.BigEndian, uint32(body.Len()))
	full.Write(body.Bytes())

	return full.Bytes(), nil
}

func Decode(payload []byte) (*Payload, error) {
	if len(payload) < ClearHeaderLen+4 {
		return nil, ErrBadFormat
	}
	r := bytes.NewReader(payload)

	var totalLen uint32
	if err := binary.Read(r, binary.BigEndian, &totalLen); err != nil {
		return nil, ErrBadFormat
	}
	if int(totalLen) != len(payload)-4 {
		return nil, ErrBadFormat
	}

	var magic [8]byte
	if _, err := io.ReadFull(r, magic[:]); err != nil {
		return nil, ErrBadFormat
	}
	ms := string(magic[:])
	if ms != MagicString && !bytes.Equal(magic[:], LegacyMagic[:]) {
		return nil, ErrBadMagic
	}

	ver, err := r.ReadByte()
	if err != nil {
		return nil, ErrBadFormat
	}
	if ver != Version1 {
		return nil, ErrBadVersion
	}

	flags, err := r.ReadByte()
	if err != nil {
		return nil, ErrBadFormat
	}

	var memKiB uint32
	var timeP uint32
	if err := binary.Read(r, binary.BigEndian, &memKiB); err != nil {
		return nil, ErrBadFormat
	}
	if err := binary.Read(r, binary.BigEndian, &timeP); err != nil {
		return nil, ErrBadFormat
	}
	threads, err := r.ReadByte()
	if err != nil {
		return nil, ErrBadFormat
	}

	saltLenB, err := r.ReadByte()
	if err != nil {
		return nil, ErrBadFormat
	}
	nonceLenB, err := r.ReadByte()
	if err != nil {
		return nil, ErrBadFormat
	}
	saltLen := int(saltLenB)
	nonceLen := int(nonceLenB)
	if saltLen <= 0 || saltLen > 64 || nonceLen <= 0 || nonceLen > 64 {
		return nil, ErrBadFormat
	}

	salt := make([]byte, saltLen)
	nonce := make([]byte, nonceLen)
	if _, err := io.ReadFull(r, salt); err != nil {
		return nil, ErrBadFormat
	}
	if _, err := io.ReadFull(r, nonce); err != nil {
		return nil, ErrBadFormat
	}

	var cLen uint32
	if err := binary.Read(r, binary.BigEndian, &cLen); err != nil {
		return nil, ErrBadFormat
	}
	// ciphertext + crc32
	if int(cLen) < 0 || int(cLen)+4 > r.Len() {
		return nil, ErrBadFormat
	}
	ciphertext := make([]byte, cLen)
	if _, err := io.ReadFull(r, ciphertext); err != nil {
		return nil, ErrBadFormat
	}

	var crc uint32
	if err := binary.Read(r, binary.BigEndian, &crc); err != nil {
		return nil, ErrBadFormat
	}

	// Verify CRC.
	body := payload[4:]                                 // includes magic..crc
	want := crc32.ChecksumIEEE(body[8+1 : len(body)-4])
	if want != crc {
		return nil, ErrBadCRC
	}

	return &Payload{
		Magic:      magic,
		Version:    ver,
		Flags:      flags,
		KDF:        crypto.KDFParams{MemKiB: memKiB, Time: timeP, Threads: threads},
		Salt:       salt,
		Nonce:      nonce,
		Ciphertext: ciphertext,
		CRC32:      crc,
	}, nil
}

func CapacityBytes(width, height int) int {
	// 1 bit per RGB channel
	bits := width * height * 3
	return bits / 8
}

func MaxSecretBytes(width, height int) int {
	capB := CapacityBytes(width, height)
	return capB - 89
}
