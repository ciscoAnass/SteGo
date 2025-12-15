package stego

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func genImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// deterministic pattern (not random) so tests are stable
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*y + 17) % 255),
				G: uint8((x*3 + y*7) % 255),
				B: uint8((x + y + 93) % 255),
				A: 255,
			})
		}
	}
	return img
}

func decodePNG(b []byte) image.Image {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		panic(err)
	}
	return img
}

func TestEmbedExtractRoundTrip(t *testing.T) {
	img := genImage(256, 256)
	secret := []byte("hello from stego seal")
	pass := "correct horse battery staple"

	out, _, err := Embed(img, "png", secret, pass, true)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	got, _, err := Extract(decodePNG(out), "png", pass)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if string(got) != string(secret) {
		t.Fatalf("mismatch: got %q", string(got))
	}
}

func TestWrongPasswordFails(t *testing.T) {
	img := genImage(256, 256)
	secret := []byte("secret")
	out, _, err := Embed(img, "png", secret, "pass1", true)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	_, _, err = Extract(decodePNG(out), "png", "pass2")
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestCorruptedFailsGracefully(t *testing.T) {
	img := genImage(256, 256)
	secret := []byte("secret")
	pass := "pass1"

	out, _, err := Embed(img, "png", secret, pass, true)
	if err != nil {
		t.Fatalf("embed: %v", err)
	}

	decoded := decodePNG(out)
	rgba := toRGBA(decoded)

	p := 5000
	off := p * 4
	rgba.Pix[off+0] ^= 1

	_, _, err = Extract(rgba, "png", pass)
	if err == nil {
		t.Fatalf("expected error on corrupted payload")
	}
}
