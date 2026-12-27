package qrcodefeature

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateAndDecodeRoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		content string
		level   RecoveryLevel
		size    int
	}{
		{name: "plain_text", content: "Hello ATools QR", level: LevelLow, size: 256},
		{name: "url", content: "https://github.com/makecindy/cindy?tab=readme", level: LevelMedium, size: 512},
		{name: "utf8_chinese", content: "你好，ATools 二维码插件！", level: LevelHigh, size: 512},
		{name: "contact_vcard", content: "BEGIN:VCARD\nVERSION:3.0\nFN:Alice\nTEL:13800138000\nEMAIL:alice@example.com\nEND:VCARD", level: LevelHighest, size: 1024},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pngBytes, err := GeneratePNG(tc.content, tc.level, tc.size)
			if err != nil {
				t.Fatalf("GeneratePNG(%q) error: %v", tc.content, err)
			}
			cfg, format, err := image.DecodeConfig(bytes.NewReader(pngBytes))
			if err != nil {
				t.Fatalf("DecodeConfig error: %v", err)
			}
			if format != "png" {
				t.Fatalf("format = %q, want png", format)
			}
			if cfg.Width != tc.size || cfg.Height != tc.size {
				t.Fatalf("dimensions = %dx%d, want %dx%d", cfg.Width, cfg.Height, tc.size, tc.size)
			}

			got, err := DecodeBytes(pngBytes)
			if err != nil {
				t.Fatalf("DecodeBytes error: %v", err)
			}
			if got != tc.content {
				t.Fatalf("decoded = %q, want %q", got, tc.content)
			}
		})
	}
}

func TestDecodeTransparentBackgroundQR(t *testing.T) {
	const want = "https://example.com/transparent"
	pngBytes, err := GeneratePNG(want, LevelMedium, 256)
	if err != nil {
		t.Fatalf("GeneratePNG error: %v", err)
	}
	src, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		t.Fatalf("png.Decode error: %v", err)
	}
	b := src.Bounds()
	trans := image.NewNRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := src.At(x, y).RGBA()
			if r > 0x8000 && g > 0x8000 && bl > 0x8000 {
				trans.SetNRGBA(x, y, color.NRGBA{A: 0})
			} else {
				trans.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, trans); err != nil {
		t.Fatalf("png.Encode error: %v", err)
	}
	got, err := DecodeBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("DecodeBytes transparent QR error: %v", err)
	}
	if got != want {
		t.Fatalf("decoded = %q, want %q", got, want)
	}
}

func TestGenerateErrors(t *testing.T) {
	if _, err := GeneratePNG("   ", LevelMedium, 256); !errors.Is(err, ErrEmptyContent) {
		t.Fatalf("empty content err = %v, want ErrEmptyContent", err)
	}
	if _, err := GeneratePNG(strings.Repeat("a", maxContentBytes+1), LevelMedium, 256); !errors.Is(err, ErrContentTooLong) {
		t.Fatalf("too long content err = %v, want ErrContentTooLong", err)
	}
}

func TestDecodeErrors(t *testing.T) {
	if _, err := DecodeBytes(nil); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("nil bytes err = %v, want ErrInvalidImage", err)
	}
	if _, err := DecodeBytes([]byte("not an image")); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("corrupt bytes err = %v, want ErrInvalidImage", err)
	}

	// Valid solid-white PNG with no QR code inside.
	blank := image.NewRGBA(image.Rect(0, 0, 128, 128))
	for y := 0; y < 128; y++ {
		for x := 0; x < 128; x++ {
			blank.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, blank); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeBytes(buf.Bytes()); !errors.Is(err, ErrNoQRCode) {
		t.Fatalf("blank image err = %v, want ErrNoQRCode", err)
	}

	if _, _, err := DecodeFile(filepath.Join(t.TempDir(), "missing.png")); err == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestDecodeFileRoundTrip(t *testing.T) {
	const want = "ATools file decode"
	pngBytes, err := GeneratePNG(want, LevelMedium, 256)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "qr.png")
	if err := os.WriteFile(path, pngBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	got, raw, err := DecodeFile(path)
	if err != nil {
		t.Fatalf("DecodeFile error: %v", err)
	}
	if got != want || !bytes.Equal(raw, pngBytes) {
		t.Fatalf("DecodeFile got %q (len=%d), want %q", got, len(raw), want)
	}
}

