package utils

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	// ErrNoPayload is returned when the magic marker is not detected.
	ErrNoPayload = errors.New("no embedded payload detected")
	// ErrAuthFailed covers wrong password or tampered/corrupted payload.
	ErrAuthFailed = errors.New("incorrect password or no payload found")
)

// RandID returns a URL-safe random idddd
func RandID(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

var fileNameSafe = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func SanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	name = filepath.Base(name)
	if name == "" {
		return "sealed.png"
	}
	name = fileNameSafe.ReplaceAllString(name, "_")
	if !strings.HasSuffix(strings.ToLower(name), ".png") {
		name += ".png"
	}
	return name
}
