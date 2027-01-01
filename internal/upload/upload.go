package upload

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const MaxImageBytes = 5 << 20 // 5 MiB

var (
	ErrEmptyFile   = errors.New("image file is empty")
	ErrFileTooBig  = errors.New("image file exceeds 5 MiB limit")
	ErrInvalidType = errors.New("only image/jpeg, image/png, and image/webp are allowed")
)

var allowedMIME = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

// Service validates and persists uploaded dish images to local disk with unique keys.
type Service struct {
	baseDir string
}

// NewService creates an upload Service rooted at baseDir.
func NewService(baseDir string) (*Service, error) {
	if strings.TrimSpace(baseDir) == "" {
		baseDir = "uploads"
	}
	if err := os.MkdirAll(baseDir, 0o750); err != nil {
		return nil, err
	}
	return &Service{baseDir: baseDir}, nil
}

// SaveDishImage validates content type via magic bytes, enforces size limits,
// and writes the image under a unique generated key.
func (s *Service) SaveDishImage(dishID string, r io.Reader) (imageKey string, contentType string, err error) {
	limited := io.LimitReader(r, MaxImageBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return "", "", err
	}
	if len(data) == 0 {
		return "", "", ErrEmptyFile
	}
	if len(data) > MaxImageBytes {
		return "", "", ErrFileTooBig
	}

	detected := http.DetectContentType(data)
	ext, ok := allowedMIME[detected]
	if !ok {
		return "", "", ErrInvalidType
	}

	randBuf := make([]byte, 8)
	if _, err := rand.Read(randBuf); err != nil {
		return "", "", err
	}
	safeDish := sanitizeSegment(dishID)
	imageKey = fmt.Sprintf("%s-%s%s", safeDish, hex.EncodeToString(randBuf), ext)
	dstPath := filepath.Join(s.baseDir, imageKey)
	if err := os.WriteFile(dstPath, data, 0o640); err != nil {
		return "", "", err
	}
	return imageKey, detected, nil
}

func sanitizeSegment(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "dish"
	}
	return b.String()
}
