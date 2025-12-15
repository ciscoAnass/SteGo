package stego

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"io"
	"strings"

	"stego/internal/crypto"
	"stego/internal/format"
	"stego/internal/utils"
)

type Summary struct {
	Method        string `json:"method"`
	Version       int    `json:"version"`
	Flags         uint8  `json:"flags"`
	Shuffled      bool   `json:"shuffled"`
	ImageTypeIn   string `json:"image_type_in"`
	ImageTypeOut  string `json:"image_type_out"`
	Width         int    `json:"width"`
	Height        int    `json:"height"`
	CapacityBytes int    `json:"capacity_bytes"`
	PayloadBytes  int    `json:"payload_bytes"`
	UsedPercent   int    `json:"used_percent"`
	MaxSecret     int    `json:"max_secret_bytes"`
}

var (
	ErrTooLarge = errors.New("secret too large for this image")
	ErrEmpty    = errors.New("secret is empty")
)

func toRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	dst := image.NewRGBA(b)
	draw.Draw(dst, b, img, b.Min, draw.Src)
	return dst
}

func DecodeImage(r io.Reader) (image.Image, string, error) {
	img, formatName, err := image.Decode(r)
	if err == nil {
		return img, formatName, nil
	}

	_, _ = jpeg.Decode(bytes.NewReader([]byte{}))
	return nil, "", err
}

func Embed(img image.Image, imgType string, secret []byte, password string, shuffled bool) ([]byte, Summary, error) {
	if len(secret) == 0 {
		return nil, Summary{}, ErrEmpty
	}

	rgba := toRGBA(img)
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()

	capB := format.CapacityBytes(w, h)
	maxSecret := format.MaxSecretBytes(w, h)
	if maxSecret < 0 {
		return nil, Summary{}, ErrTooLarge
	}
	if len(secret) > maxSecret {
		return nil, Summary{}, ErrTooLarge
	}

	kdf := crypto.DefaultKDFParams()
	salt, nonce, ciphertext, err := crypto.EncryptSecret(secret, password, kdf)
	if err != nil {
		return nil, Summary{}, err
	}

	flags := uint8(0)
	if shuffled {
		flags |= format.FlagShuffled
	}

	payload, err := format.Encode(flags, kdf, salt, nonce, ciphertext)
	if err != nil {
		return nil, Summary{}, err
	}

	if len(payload) > capB {
		return nil, Summary{}, ErrTooLarge
	}

	if shuffled {
		// Clear header sequential.
		if err := embedSequential(rgba, 0, payload[:format.ClearHeaderLen]); err != nil {
			return nil, Summary{}, err
		}
		key := crypto.DeriveKey(password, salt, kdf)
		sKey := crypto.ShuffleKey(key)
		pixels := shuffledPixels(rgba.Bounds().Dx(), rgba.Bounds().Dy(), format.ClearHeaderPixels, sKey)
		if err := embedOnPixels(rgba, pixels, payload[format.ClearHeaderLen:]); err != nil {
			return nil, Summary{}, err
		}
	} else {
		if err := embedSequential(rgba, 0, payload); err != nil {
			return nil, Summary{}, err
		}
	}

	var out bytes.Buffer
	if err := png.Encode(&out, rgba); err != nil {
		return nil, Summary{}, err
	}

	usedPct := int((float64(len(payload)) / float64(capB)) * 100.0)
	if usedPct < 0 {
		usedPct = 0
	}
	if usedPct > 100 {
		usedPct = 100
	}

	s := Summary{
		Method:        "LSB-RGB",
		Version:       1,
		Flags:         flags,
		Shuffled:      shuffled,
		ImageTypeIn:   strings.ToLower(imgType),
		ImageTypeOut:  "png",
		Width:         w,
		Height:        h,
		CapacityBytes: capB,
		PayloadBytes:  len(payload),
		UsedPercent:   usedPct,
		MaxSecret:     maxSecret,
	}
	return out.Bytes(), s, nil
}

func Extract(img image.Image, imgType string, password string) ([]byte, Summary, error) {
	rgba := toRGBA(img)
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()

	// Always read the clear header first.
	header, err := extractSequential(rgba, 0, format.ClearHeaderLen)
	if err != nil {
		return nil, Summary{}, err
	}

	totalLen := int(binary.BigEndian.Uint32(header[0:4]))
	if totalLen <= 0 {
		return nil, Summary{}, utils.ErrNoPayload
	}

	magicBytes := header[4:12]
	magic := string(magicBytes)
	if magic != format.MagicString && !bytes.Equal(magicBytes, format.LegacyMagic[:]) {
		return nil, Summary{}, utils.ErrNoPayload
	}

	version := header[12]
	if version != format.Version1 {
		return nil, Summary{}, utils.ErrNoPayload
	}

	flags := header[13]
	shuffled := (flags & format.FlagShuffled) != 0

	memKiB := binary.BigEndian.Uint32(header[14:18])
	timeP := binary.BigEndian.Uint32(header[18:22])
	threads := header[22]
	saltLen := int(header[23])
	nonceLen := int(header[24])
	if saltLen <= 0 || nonceLen <= 0 || saltLen > 64 || nonceLen > 64 {
		return nil, Summary{}, utils.ErrAuthFailed
	}
	if 25+saltLen+nonceLen+4 > len(header) {
		return nil, Summary{}, utils.ErrAuthFailed
	}
	salt := header[25 : 25+saltLen]

	totalPayloadBytes := 4 + totalLen
	if totalPayloadBytes < format.ClearHeaderLen {
		return nil, Summary{}, utils.ErrAuthFailed
	}
	remaining := totalPayloadBytes - format.ClearHeaderLen
	if remaining < 0 || remaining > (format.CapacityBytes(w, h)-format.ClearHeaderLen) {
		return nil, Summary{}, utils.ErrAuthFailed
	}

	tryFull := func(tail []byte) ([]byte, *format.Payload, error) {
		full := append(header, tail...)
		pl, derr := format.Decode(full)
		if derr != nil {
			return nil, nil, derr
		}
		plain, perr := crypto.DecryptSecret(pl.Ciphertext, password, pl.Salt, pl.Nonce, pl.KDF)
		if perr != nil {
			return nil, nil, perr
		}
		return plain, pl, nil
	}

	var plain []byte
	var pl *format.Payload

	if remaining <= 0 {
		plain, pl, err = tryFull(nil)
		if err != nil {
			return nil, Summary{}, utils.ErrAuthFailed
		}
	} else if !shuffled {
		rest, err := extractSequential(rgba, format.ClearHeaderPixels, remaining)
		if err != nil {
			return nil, Summary{}, utils.ErrAuthFailed
		}
		plain, pl, err = tryFull(rest)
		if err != nil {
			return nil, Summary{}, utils.ErrAuthFailed
		}
	} else {
		kdf := crypto.KDFParams{MemKiB: memKiB, Time: timeP, Threads: threads}
		kdfKey := crypto.DeriveKey(password, salt, kdf)

		// Attempt 1: current shuffle domain.
		sKey := crypto.ShuffleKeyCurrent(kdfKey)
		pixels := shuffledPixels(w, h, format.ClearHeaderPixels, sKey)
		rest, err := extractOnPixels(rgba, pixels, remaining)
		if err == nil {
			plain, pl, err = tryFull(rest)
		}
		if err != nil {
			// Attempt 2: legacy shuffle domain.
			legacy := crypto.ShuffleKeyLegacyFlooky(kdfKey)
			pixels2 := shuffledPixels(w, h, format.ClearHeaderPixels, legacy)
			rest2, e2 := extractOnPixels(rgba, pixels2, remaining)
			if e2 != nil {
				return nil, Summary{}, utils.ErrAuthFailed
			}
			plain, pl, err = tryFull(rest2)
			if err != nil {
				return nil, Summary{}, utils.ErrAuthFailed
			}
		}
	}

	payloadBytes := totalPayloadBytes
	usedPct := int((float64(payloadBytes) / float64(format.CapacityBytes(w, h))) * 100.0)
	if usedPct < 0 {
		usedPct = 0
	}
	if usedPct > 100 {
		usedPct = 100
	}

	s := Summary{
		Method:        "LSB-RGB",
		Version:       int(pl.Version),
		Flags:         pl.Flags,
		Shuffled:      shuffled,
		ImageTypeIn:   strings.ToLower(imgType),
		ImageTypeOut:  strings.ToLower(imgType),
		Width:         w,
		Height:        h,
		CapacityBytes: format.CapacityBytes(w, h),
		PayloadBytes:  payloadBytes,
		UsedPercent:   usedPct,
		MaxSecret:     format.MaxSecretBytes(w, h),
	}
	return plain, s, nil
}
