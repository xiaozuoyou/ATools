// Package ocr provides offline image text recognition (OCR) using the host
// platform's native Vision capabilities (macOS) without cgo or third-party deps.
package ocr

import (
	"errors"
	"math"
	"strings"
)

var (
	// ErrUnsupportedPlatform is returned on platforms without built-in OCR support.
	ErrUnsupportedPlatform = errors.New("文字识别仅支持 macOS 系统")
	// ErrInvalidImage is returned when the provided bytes cannot be decoded as an image.
	ErrInvalidImage = errors.New("无法读取图片内容")
	// ErrNoText is returned when OCR completes cleanly but finds no readable text.
	ErrNoText = errors.New("未识别到文字")
	// ErrRecognitionFailed is returned when the underlying OCR engine fails.
	ErrRecognitionFailed = errors.New("文字识别失败")
)

// TextBlock represents one recognized text observation in Vision normalized coordinates
// (origin at bottom-left, X and Y in [0, 1], W and H in [0, 1]).
type TextBlock struct {
	Text string
	X, Y float64
	W, H float64
}

// Recognize extracts readable text from encoded image bytes (PNG, JPEG, WebP, HEIC, etc.).
func Recognize(raw []byte) (string, error) {
	return recognizeBytes(raw)
}

// FormatBlocks joins recognized text blocks into readable text while preserving
// visual line breaks and paragraph spacing.
func FormatBlocks(blocks []TextBlock) string {
	filtered := make([]TextBlock, 0, len(blocks))
	for _, b := range blocks {
		text := strings.TrimSpace(b.Text)
		if text == "" {
			continue
		}
		b.Text = text
		filtered = append(filtered, b)
	}
	if len(filtered) == 0 {
		return ""
	}

	var out strings.Builder
	out.WriteString(filtered[0].Text)
	prev := filtered[0]

	for _, cur := range filtered[1:] {
		sep := "\n"
		if prev.H > 0 && cur.H > 0 {
			minH := math.Min(prev.H, cur.H)
			maxH := math.Max(prev.H, cur.H)
			prevCenterY := prev.Y + prev.H/2
			curCenterY := cur.Y + cur.H/2
			verticalGap := prev.Y - (cur.Y + cur.H)

			switch {
			case math.Abs(prevCenterY-curCenterY) <= minH*0.45 && cur.X >= prev.X:
				sep = " "
			case verticalGap > maxH*0.9:
				sep = "\n\n"
			}
		}
		out.WriteString(sep)
		out.WriteString(cur.Text)
		prev = cur
	}

	return strings.TrimSpace(out.String())
}
