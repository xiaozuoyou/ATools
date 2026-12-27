package qrcodefeature

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"os"
	"strings"

	"github.com/makiuchi-d/gozxing"
	zxingqr "github.com/makiuchi-d/gozxing/qrcode"
	"github.com/makiuchi-d/gozxing/qrcode/decoder"
	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// RecoveryLevel represents the QR code error correction level.
type RecoveryLevel int

const (
	LevelLow RecoveryLevel = iota
	LevelMedium
	LevelHigh
	LevelHighest
)

// SizeOptions lists the supported PNG export pixel sizes.
var SizeOptions = []int{256, 512, 1024}

const (
	DefaultLevel     = LevelMedium
	DefaultSizeIndex = 1 // 512px
	maxContentBytes  = 2953
	maxImagePixels   = 32_000_000
)

var (
	ErrEmptyContent   = errors.New("请输入要生成二维码的内容")
	ErrContentTooLong = errors.New("内容过长，超出二维码容量限制")
	ErrInvalidImage   = errors.New("无法读取该图片，请选择 PNG、JPEG、GIF、WebP 或 BMP 图片")
	ErrImageTooLarge  = errors.New("图片分辨率过大，请选择不超过 3200 万像素的图片")
	ErrNoQRCode       = errors.New("未在图片中识别到二维码")
)

func (l RecoveryLevel) toECLevel() decoder.ErrorCorrectionLevel {
	switch l {
	case LevelLow:
		return decoder.ErrorCorrectionLevel_L
	case LevelHigh:
		return decoder.ErrorCorrectionLevel_Q
	case LevelHighest:
		return decoder.ErrorCorrectionLevel_H
	default:
		return decoder.ErrorCorrectionLevel_M
	}
}

// Label returns the short standard QR error correction code.
func (l RecoveryLevel) Label() string {
	switch l {
	case LevelLow:
		return "L"
	case LevelHigh:
		return "Q"
	case LevelHighest:
		return "H"
	default:
		return "M"
	}
}

// SizeForIndex returns a valid export size in pixels for the given option index.
func SizeForIndex(idx int) int {
	if idx < 0 || idx >= len(SizeOptions) {
		return SizeOptions[DefaultSizeIndex]
	}
	return SizeOptions[idx]
}

// GeneratePNG encodes content into a PNG QR code image.
func GeneratePNG(content string, level RecoveryLevel, size int) ([]byte, error) {
	if strings.TrimSpace(content) == "" {
		return nil, ErrEmptyContent
	}
	if len(content) > maxContentBytes {
		return nil, ErrContentTooLong
	}
	if size <= 0 {
		size = SizeOptions[DefaultSizeIndex]
	}
	hints := map[gozxing.EncodeHintType]any{
		gozxing.EncodeHintType_ERROR_CORRECTION: level.toECLevel(),
		gozxing.EncodeHintType_CHARACTER_SET:    "UTF-8",
		gozxing.EncodeHintType_MARGIN:           2,
	}
	matrix, err := zxingqr.NewQRCodeWriter().Encode(content, gozxing.BarcodeFormat_QR_CODE, size, size, hints)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "too big") || strings.Contains(msg, "too long") || strings.Contains(msg, "capacity") {
			return nil, ErrContentTooLong
		}
		return nil, errors.New("生成二维码失败，请缩短内容或降低纠错级别后重试")
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, matrix); err != nil {
		return nil, errors.New("编码二维码 PNG 失败")
	}
	return buf.Bytes(), nil
}

// DecodeFile reads an image file from disk and decodes any QR code it contains.
func DecodeFile(path string) (string, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", nil, errors.New("读取图片文件失败")
	}
	text, err := DecodeBytes(raw)
	if err != nil {
		return "", raw, err
	}
	return text, raw, nil
}

// DecodeBytes decodes a QR code from encoded image bytes (PNG/JPEG/GIF/WebP/BMP).
func DecodeBytes(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", ErrInvalidImage
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return "", ErrInvalidImage
	}
	if cfg.Width > maxImagePixels/cfg.Height {
		return "", ErrImageTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", ErrInvalidImage
	}
	return DecodeImage(img)
}

// DecodeImage decodes a QR code from an in-memory image.
func DecodeImage(img image.Image) (string, error) {
	if img == nil {
		return "", ErrInvalidImage
	}
	flat := flattenOnWhite(img)
	hints := map[gozxing.DecodeHintType]any{
		gozxing.DecodeHintType_TRY_HARDER:    true,
		gozxing.DecodeHintType_CHARACTER_SET: "UTF-8",
	}
	reader := zxingqr.NewQRCodeReader()

	if bmp, err := gozxing.NewBinaryBitmapFromImage(flat); err == nil {
		if res, decErr := reader.Decode(bmp, hints); decErr == nil && res != nil {
			return res.GetText(), nil
		}
	}

	// Fallback to GlobalHistogramBinarizer for low-contrast or uneven captures.
	src := gozxing.NewLuminanceSourceFromImage(flat)
	if bmp, err := gozxing.NewBinaryBitmap(gozxing.NewGlobalHistgramBinarizer(src)); err == nil {
		if res, decErr := reader.Decode(bmp, hints); decErr == nil && res != nil {
			return res.GetText(), nil
		}
	}

	return "", ErrNoQRCode
}

// flattenOnWhite composites images onto a solid white background so transparent
// QR codes do not turn black during luminance conversion.
func flattenOnWhite(src image.Image) image.Image {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: color.White}, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	return dst
}
