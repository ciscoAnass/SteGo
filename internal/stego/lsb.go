package stego

import (
	"errors"
	"image"
)

var errOutOfPixels = errors.New("not enough pixels")

func setLSB(v uint8, bit uint8) uint8 {
	return (v & 0xFE) | (bit & 1)
}
func getLSB(v uint8) uint8 { return v & 1 }

// embedSequential embeds data starting at a pixel offset in natural order.
func embedSequential(rgba *image.RGBA, startPixel int, data []byte) error {
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()
	totalPixels := w * h

	bitTotal := len(data) * 8
	neededPixels := (bitTotal + 2) / 3 // ceil(bitTotal/3)
	if startPixel+neededPixels > totalPixels {
		return errOutOfPixels
	}

	bitIndex := 0
	for p := startPixel; bitIndex < bitTotal; p++ {
		off := p * 4
		for c := 0; c < 3 && bitIndex < bitTotal; c++ {
			byteIndex := bitIndex / 8
			bInByte := 7 - (bitIndex % 8) // MSB first
			bit := (data[byteIndex] >> uint(bInByte)) & 1
			rgba.Pix[off+c] = setLSB(rgba.Pix[off+c], bit)
			bitIndex++
		}
	}
	return nil
}

func extractSequential(rgba *image.RGBA, startPixel int, nBytes int) ([]byte, error) {
	if nBytes <= 0 {
		return []byte{}, nil
	}
	w := rgba.Bounds().Dx()
	h := rgba.Bounds().Dy()
	totalPixels := w * h

	bitTotal := nBytes * 8
	neededPixels := (bitTotal + 2) / 3
	if startPixel+neededPixels > totalPixels {
		return nil, errOutOfPixels
	}

	out := make([]byte, nBytes)
	bitIndex := 0
	for p := startPixel; bitIndex < bitTotal; p++ {
		off := p * 4
		for c := 0; c < 3 && bitIndex < bitTotal; c++ {
			byteIndex := bitIndex / 8
			bInByte := 7 - (bitIndex % 8)
			bit := getLSB(rgba.Pix[off+c])
			out[byteIndex] |= bit << uint(bInByte)
			bitIndex++
		}
	}
	return out, nil
}

// embedOnPixels embeds data on a provided pixel order (absolute pixel indices).
func embedOnPixels(rgba *image.RGBA, pixels []uint32, data []byte) error {
	bitTotal := len(data) * 8
	if len(pixels)*3 < bitTotal {
		return errOutOfPixels
	}
	bitIndex := 0
	for _, p := range pixels {
		off := int(p) * 4
		for c := 0; c < 3 && bitIndex < bitTotal; c++ {
			byteIndex := bitIndex / 8
			bInByte := 7 - (bitIndex % 8)
			bit := (data[byteIndex] >> uint(bInByte)) & 1
			rgba.Pix[off+c] = setLSB(rgba.Pix[off+c], bit)
			bitIndex++
		}
		if bitIndex >= bitTotal {
			break
		}
	}
	return nil
}

func extractOnPixels(rgba *image.RGBA, pixels []uint32, nBytes int) ([]byte, error) {
	if nBytes <= 0 {
		return []byte{}, nil
	}
	bitTotal := nBytes * 8
	if len(pixels)*3 < bitTotal {
		return nil, errOutOfPixels
	}
	out := make([]byte, nBytes)
	bitIndex := 0
	for _, p := range pixels {
		off := int(p) * 4
		for c := 0; c < 3 && bitIndex < bitTotal; c++ {
			byteIndex := bitIndex / 8
			bInByte := 7 - (bitIndex % 8)
			bit := getLSB(rgba.Pix[off+c])
			out[byteIndex] |= bit << uint(bInByte)
			bitIndex++
		}
		if bitIndex >= bitTotal {
			break
		}
	}
	return out, nil
}
