//go:build !darwin

package ocr

import (
	"errors"
	"testing"
)

func TestRecognizeUnsupportedPlatform(t *testing.T) {
	if _, err := Recognize([]byte("anything")); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("Recognize on non-darwin err = %v, want %v", err, ErrUnsupportedPlatform)
	}
}
