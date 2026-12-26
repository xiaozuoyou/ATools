package imgcompressfeature

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "imgcompress"
	accentColor = "#EC4899"
)

var imageCompressIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/></svg>`,
)

// OutputFormat selects the output image encoding format.
type OutputFormat string

const (
	FormatJPEG OutputFormat = "jpeg"
	FormatPNG  OutputFormat = "png"
)

// CompressOptions configures pure-Go image compression.
type CompressOptions struct {
	Format   OutputFormat
	Quality  int  // 10..100 for JPEG
	MaxWidth int  // 0 keeps original width
	BestPNG  bool // png.BestCompression vs png.DefaultCompression
}

// CompressResult holds compressed output bytes and size/dimension metrics.
type CompressResult struct {
	Data      []byte
	OrigBytes int
	OutBytes  int
	OrigW     int
	OrigH     int
	OutW      int
	OutH      int
	Format    OutputFormat
	Ext       string
}

// Feature provides pure-Go PNG/JPEG image compression and contextual image recognition.
type Feature struct {
	copyImage func(pngData []byte) error
	saveFile  func(defaultName string, data []byte, done func(savedPath string, err error))
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in image compressor plugin.
func New(
	copyImage func(pngData []byte) error,
	saveFile func(defaultName string, data []byte, done func(savedPath string, err error)),
) *Feature {
	return &Feature{
		copyImage: copyImage,
		saveFile:  saveFile,
	}
}

// Meta describes the image compression plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "图片压缩",
		Description: "压缩 PNG / JPEG 图片，调节质量与尺寸并保存或复制",
		Version:     version.Current,
		Keywords:    []string{"图片压缩", "图片", "压缩", "压图", "image", "img", "compress", "png", "jpg", "jpeg", "tpys"},
		Placeholder: "粘贴或拖入图片",
		IconSVG:     imageCompressIconSVG,
		Color:       accentColor,
	}
}

// Match returns nil; Registry matches by keywords and MatchInput handles pasted images.
func (f *Feature) Match(string) []feature.Result {
	return nil
}

// MatchScoped returns nil because this feature renders a dedicated CustomViewFeature panel.
func (f *Feature) MatchScoped(string) []feature.Result {
	return nil
}

// MatchInput recognizes pasted/dropped images on the home launcher and suggests compression.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputImage || len(input.ImageData) == 0 {
		return nil
	}
	sub := FormatByteSize(len(input.ImageData))
	if input.ImageW > 0 && input.ImageH > 0 {
		sub = fmt.Sprintf("%d×%d · %s", input.ImageW, input.ImageH, sub)
	}
	if input.ImageName != "" {
		sub = input.ImageName + " · " + sub
	}
	payloadCopy := input
	payloadCopy.Action = "compress"
	return []feature.Result{{
		ID:        FeatureID + ":ctx:compress",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "图片压缩",
		Subtitle:  sub,
		Meta:      "压缩 PNG / JPEG",
		IconSVG:   imageCompressIconSVG,
		IconColor: accentColor,
		Score:     160,
		Payload:   &payloadCopy,
	}}
}

// Compress decodes raw PNG/JPEG/GIF bytes and re-encodes them according to opts using only Go stdlib.
func Compress(raw []byte, opts CompressOptions) (CompressResult, error) {
	if len(raw) == 0 {
		return CompressResult{}, errors.New("imgcompress: empty image data")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return CompressResult{}, fmt.Errorf("imgcompress: decode image: %w", err)
	}
	origBounds := src.Bounds()
	origW, origH := origBounds.Dx(), origBounds.Dy()
	if origW <= 0 || origH <= 0 {
		return CompressResult{}, errors.New("imgcompress: invalid image dimensions")
	}

	target := src
	outW, outH := origW, origH
	if opts.MaxWidth > 0 && origW > opts.MaxWidth {
		outW = opts.MaxWidth
		outH = max(1, int(math.Round(float64(origH)*float64(outW)/float64(origW))))
		target = resizeBilinear(src, outW, outH)
	}

	var buf bytes.Buffer
	format := opts.Format
	if format != FormatPNG {
		format = FormatJPEG
	}
	ext := ".jpg"
	switch format {
	case FormatJPEG:
		q := opts.Quality
		if q == 0 {
			q = 75
		}
		q = max(10, min(q, 100))
		opaque := flattenWhite(target)
		if err := jpeg.Encode(&buf, opaque, &jpeg.Options{Quality: q}); err != nil {
			return CompressResult{}, fmt.Errorf("imgcompress: encode jpeg: %w", err)
		}
	case FormatPNG:
		ext = ".png"
		level := png.DefaultCompression
		if opts.BestPNG {
			level = png.BestCompression
		}
		enc := png.Encoder{CompressionLevel: level}
		if err := enc.Encode(&buf, target); err != nil {
			return CompressResult{}, fmt.Errorf("imgcompress: encode png: %w", err)
		}
	}

	out := buf.Bytes()
	return CompressResult{
		Data:      out,
		OrigBytes: len(raw),
		OutBytes:  len(out),
		OrigW:     origW,
		OrigH:     origH,
		OutW:      outW,
		OutH:      outH,
		Format:    format,
		Ext:       ext,
	}, nil
}

// ToClipboardPNG converts encoded image bytes into PNG bytes suitable for mygo.Clipboard.WriteImage.
func ToClipboardPNG(data []byte, format OutputFormat) ([]byte, error) {
	if format == FormatPNG {
		return data, nil
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// IsSupportedImagePath reports whether path has a supported image file extension.
func IsSupportedImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif":
		return true
	default:
		return false
	}
}

// LoadImageFile reads an image file from disk and validates its dimensions.
func LoadImageFile(path string) (data []byte, name string, w, h int, err error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, "", 0, 0, err
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return nil, "", 0, 0, err
	}
	return raw, filepath.Base(path), cfg.Width, cfg.Height, nil
}

// SuggestOutputName generates a clean default filename for saving the compressed image.
func SuggestOutputName(origName string, format OutputFormat) string {
	ext := ".jpg"
	if format == FormatPNG {
		ext = ".png"
	}
	base := strings.TrimSpace(origName)
	if base == "" {
		base = "image"
	} else {
		base = filepath.Base(base)
		base = strings.TrimSuffix(base, filepath.Ext(base))
		if base == "" {
			base = "image"
		}
	}
	return base + "-compressed" + ext
}

// FormatByteSize formats a byte count into a compact human-readable string.
func FormatByteSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024.0)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/(1024.0*1024.0))
	}
}

// FormatDelta formats the percentage size change from orig to out.
func FormatDelta(orig, out int) string {
	if orig <= 0 {
		return "0%"
	}
	pct := (float64(out) - float64(orig)) * 100.0 / float64(orig)
	if pct <= 0 {
		return fmt.Sprintf("%.1f%%", pct)
	}
	return fmt.Sprintf("+%.1f%%", pct)
}

func flattenWhite(src image.Image) *image.RGBA {
	b := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
	return dst
}

func resizeBilinear(src image.Image, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	// Convert once to NRGBA for fast direct pixel reads.
	srcNRGBA := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	draw.Draw(srcNRGBA, srcNRGBA.Bounds(), src, sb.Min, draw.Src)

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	xRatio := float64(sw) / float64(dstW)
	yRatio := float64(sh) / float64(dstH)

	for y := range dstH {
		sy := (float64(y)+0.5)*yRatio - 0.5
		if sy < 0 {
			sy = 0
		}
		y0 := int(sy)
		y1 := min(y0+1, sh-1)
		wy := sy - float64(y0)

		for x := range dstW {
			sx := (float64(x)+0.5)*xRatio - 0.5
			if sx < 0 {
				sx = 0
			}
			x0 := int(sx)
			x1 := min(x0+1, sw-1)
			wx := sx - float64(x0)

			i00 := y0*srcNRGBA.Stride + x0*4
			i10 := y0*srcNRGBA.Stride + x1*4
			i01 := y1*srcNRGBA.Stride + x0*4
			i11 := y1*srcNRGBA.Stride + x1*4
			di := y*dst.Stride + x*4

			for ch := range 4 {
				top := float64(srcNRGBA.Pix[i00+ch])*(1-wx) + float64(srcNRGBA.Pix[i10+ch])*wx
				bot := float64(srcNRGBA.Pix[i01+ch])*(1-wx) + float64(srcNRGBA.Pix[i11+ch])*wx
				val := top*(1-wy) + bot*wy
				dst.Pix[di+ch] = uint8(max(0, min(255, int(math.Round(val)))))
			}
		}
	}
	return dst
}
