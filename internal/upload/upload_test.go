package upload

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveDishImage(t *testing.T) {
	dir := t.TempDir()
	svc, err := NewService(dir)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	// Minimal valid PNG signature + header bytes detected by http.DetectContentType.
	pngHeader := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52}
	key, ct, err := svc.SaveDishImage("dish-001", bytes.NewReader(pngHeader))
	if err != nil {
		t.Fatalf("SaveDishImage failed: %v", err)
	}
	if ct != "image/png" {
		t.Fatalf("content type = %q, want image/png", ct)
	}
	if _, err := os.Stat(filepath.Join(dir, key)); err != nil {
		t.Fatalf("expected saved file at %s: %v", key, err)
	}

	// Reject plain text masquerading as an image.
	if _, _, err := svc.SaveDishImage("dish-001", bytes.NewReader([]byte("not an image"))); err != ErrInvalidType {
		t.Fatalf("expected ErrInvalidType, got %v", err)
	}

	// Reject empty upload.
	if _, _, err := svc.SaveDishImage("dish-001", bytes.NewReader(nil)); err != ErrEmptyFile {
		t.Fatalf("expected ErrEmptyFile, got %v", err)
	}
}
