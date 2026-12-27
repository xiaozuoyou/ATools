package imgcompressfeature

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

// ItemStatus reports the lossless optimization outcome for one image.
type ItemStatus string

const (
	StatusCompressed ItemStatus = "compressed"
	StatusUnchanged  ItemStatus = "unchanged"
	StatusFailed     ItemStatus = "failed"
)

// LosslessResult holds the lossless optimization output for a single image.
type LosslessResult struct {
	Data      []byte
	OrigBytes int
	OutBytes  int
	Width     int
	Height    int
	Format    string // "png", "jpeg", "gif", ...
	Ext       string // ".png", ".jpg", ".gif", ...
	Status    ItemStatus
}

// SavedBytes returns bytes saved (>= 0).
func (r LosslessResult) SavedBytes() int {
	if r.OutBytes < r.OrigBytes {
		return r.OrigBytes - r.OutBytes
	}
	return 0
}

// OptimizeLossless automatically optimizes raw image bytes without losing pixel fidelity.
// If the optimized output is not strictly smaller than raw, raw is preserved untouched with StatusUnchanged.
func OptimizeLossless(raw []byte) (LosslessResult, error) {
	if len(raw) == 0 {
		return LosslessResult{Status: StatusFailed}, errors.New("图片内容为空")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return LosslessResult{OrigBytes: len(raw), Status: StatusFailed}, fmt.Errorf("无法识别图片格式: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return LosslessResult{OrigBytes: len(raw), Status: StatusFailed}, errors.New("图片尺寸无效")
	}

	ext := extForFormat(format)
	base := LosslessResult{
		Data:      bytes.Clone(raw),
		OrigBytes: len(raw),
		OutBytes:  len(raw),
		Width:     cfg.Width,
		Height:    cfg.Height,
		Format:    format,
		Ext:       ext,
		Status:    StatusUnchanged,
	}

	var best []byte
	switch format {
	case "png":
		best = optimizePNG(raw)
	case "jpeg":
		best = optimizeJPEG(raw)
	default:
		// Other formats (e.g. GIF animations) are preserved untouched to avoid quality/frame loss.
		return base, nil
	}

	if len(best) > 0 && len(best) < len(raw) {
		base.Data = best
		base.OutBytes = len(best)
		base.Status = StatusCompressed
	}
	return base, nil
}

var pngSignature = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

// optimizePNG compares lossless chunk-stripping against png.BestCompression re-encoding
// and returns whichever produces the smallest valid PNG (or nil if neither shrinks raw).
func optimizePNG(raw []byte) []byte {
	best := raw

	if stripped, ok := stripPNGMetadataChunks(raw); ok && len(stripped) < len(best) {
		if _, err := png.DecodeConfig(bytes.NewReader(stripped)); err == nil {
			best = stripped
		}
	}

	if img, err := png.Decode(bytes.NewReader(raw)); err == nil {
		var buf bytes.Buffer
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		if err := enc.Encode(&buf, img); err == nil && buf.Len() < len(best) {
			best = buf.Bytes()
		}
	}

	if len(best) < len(raw) {
		return bytes.Clone(best)
	}
	return nil
}

// stripPNGMetadataChunks removes non-essential PNG ancillary chunks (tEXt, iTXt, zTXt, eXIf,
// pHYs, tIME, iCCP, etc.) while preserving all critical chunks and tRNS transparency.
func stripPNGMetadataChunks(raw []byte) ([]byte, bool) {
	if len(raw) < len(pngSignature) || !bytes.Equal(raw[:8], pngSignature) {
		return nil, false
	}
	var out bytes.Buffer
	out.Grow(len(raw))
	out.Write(pngSignature)

	pos := 8
	sawIHDR := false
	sawIDAT := false
	sawIEND := false

	for pos+12 <= len(raw) {
		length := int(binary.BigEndian.Uint32(raw[pos : pos+4]))
		if length < 0 || pos+12+length > len(raw) {
			return nil, false
		}
		chunkType := string(raw[pos+4 : pos+8])
		chunkEnd := pos + 12 + length

		switch chunkType {
		case "IHDR":
			sawIHDR = true
			out.Write(raw[pos:chunkEnd])
		case "PLTE", "tRNS":
			out.Write(raw[pos:chunkEnd])
		case "IDAT":
			sawIDAT = true
			out.Write(raw[pos:chunkEnd])
		case "IEND":
			sawIEND = true
			out.Write(raw[pos:chunkEnd])
			pos = chunkEnd
			goto done
		default:
			// Drop ancillary metadata chunks (lowercase first letter); keep any unknown critical chunk.
			if len(chunkType) == 4 && chunkType[0] >= 'A' && chunkType[0] <= 'Z' {
				out.Write(raw[pos:chunkEnd])
			}
		}
		pos = chunkEnd
	}

done:
	if !sawIHDR || !sawIDAT || !sawIEND {
		return nil, false
	}
	return out.Bytes(), true
}

// optimizeJPEG strips EXIF/XMP/ICC/thumbnail/comment metadata segments (APP1..APP15, COM,
// and oversized APP0 thumbnails) without re-encoding DCT coefficients, guaranteeing zero quality loss.
func optimizeJPEG(raw []byte) []byte {
	stripped, ok := stripJPEGMetadata(raw)
	if !ok || len(stripped) >= len(raw) {
		return nil
	}
	// Safety validation: ensure the stripped stream still decodes cleanly as JPEG.
	if _, err := jpeg.Decode(bytes.NewReader(stripped)); err != nil {
		return nil
	}
	return stripped
}

func stripJPEGMetadata(raw []byte) ([]byte, bool) {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return nil, false
	}
	var out bytes.Buffer
	out.Grow(len(raw))
	out.Write([]byte{0xFF, 0xD8})

	pos := 2
	sawSOS := false
	sawEOI := false

	for pos < len(raw) {
		if raw[pos] != 0xFF {
			return nil, false
		}
		for pos < len(raw) && raw[pos] == 0xFF {
			pos++
		}
		if pos >= len(raw) {
			return nil, false
		}
		marker := raw[pos]
		pos++

		// EOI ends the JPEG stream (trailing garbage bytes after EOI are naturally stripped).
		if marker == 0xD9 {
			out.Write([]byte{0xFF, 0xD9})
			sawEOI = true
			break
		}
		// Standalone markers without length payload.
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) || marker == 0xD8 {
			out.Write([]byte{0xFF, marker})
			continue
		}

		if pos+2 > len(raw) {
			return nil, false
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(raw) {
			return nil, false
		}
		segEnd := pos + segLen

		switch {
		case marker == 0xDA: // SOS (Start of Scan) + entropy-coded scan data
			sawSOS = true
			out.Write([]byte{0xFF, marker})
			out.Write(raw[pos:segEnd])
			pos = segEnd

			// Copy entropy-coded data verbatim until the next real marker (not 0xFF00 or RST0..7).
			scanStart := pos
			for pos < len(raw) {
				if raw[pos] != 0xFF {
					pos++
					continue
				}
				// Find the marker byte after one or more 0xFF bytes.
				mPos := pos + 1
				for mPos < len(raw) && raw[mPos] == 0xFF {
					mPos++
				}
				if mPos >= len(raw) {
					pos = mPos
					break
				}
				next := raw[mPos]
				if next == 0x00 || (next >= 0xD0 && next <= 0xD7) {
					pos = mPos + 1
					continue
				}
				// Real marker reached at `pos`.
				break
			}
			out.Write(raw[scanStart:pos])

		case marker == 0xFE: // COM (Comment) -> strip
			pos = segEnd

		case marker >= 0xE1 && marker <= 0xEF: // APP1..APP15 (EXIF, XMP, ICC, Photoshop, etc.) -> strip
			pos = segEnd

		case marker == 0xE0: // APP0 (JFIF): strip if it carries an embedded thumbnail (> 16 bytes)
			if segLen <= 16 {
				out.Write([]byte{0xFF, marker})
				out.Write(raw[pos:segEnd])
			}
			pos = segEnd

		default: // Keep SOF, DHT, DQT, DRI, etc. verbatim
			out.Write([]byte{0xFF, marker})
			out.Write(raw[pos:segEnd])
			pos = segEnd
		}
	}

	if !sawSOS || !sawEOI {
		return nil, false
	}
	return out.Bytes(), true
}

func extForFormat(format string) string {
	switch strings.ToLower(format) {
	case "jpeg", "jpg":
		return ".jpg"
	case "png":
		return ".png"
	case "gif":
		return ".gif"
	default:
		return ".img"
	}
}

// OverwriteFileAtomic atomically replaces path with data while preserving file permissions.
func OverwriteFileAtomic(path string, data []byte) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("目标文件路径为空")
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	perm := info.Mode().Perm()
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".atools-img-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if tmpName != "" {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	tmpName = ""
	return nil
}

// UniqueOutputPath resolves a non-colliding file path inside dir for saving a copy.
func UniqueOutputPath(dir, origName, fallbackExt string) string {
	baseName := strings.TrimSpace(filepath.Base(origName))
	if baseName == "" || baseName == "." || baseName == string(filepath.Separator) {
		baseName = "image" + fallbackExt
	}
	ext := filepath.Ext(baseName)
	stem := strings.TrimSuffix(baseName, ext)
	if ext == "" {
		ext = fallbackExt
	}
	if stem == "" {
		stem = "image"
	}

	candidate := filepath.Join(dir, stem+ext)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	candidate = filepath.Join(dir, stem+"-compressed"+ext)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	for i := 2; i < 10000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s-compressed-%d%s", stem, i, ext))
		if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
			return candidate
		}
	}
	return filepath.Join(dir, stem+"-compressed"+ext)
}

// SaveItemsToDir writes all non-failed items into dir without overwriting existing files.
func SaveItemsToDir(dir string, items []BatchItem) (int, error) {
	if strings.TrimSpace(dir) == "" {
		return 0, errors.New("保存目录为空")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	saved := 0
	for _, it := range items {
		if it.Status == StatusFailed || len(it.OutputData) == 0 {
			continue
		}
		target := UniqueOutputPath(dir, it.Name, it.Ext)
		if err := os.WriteFile(target, it.OutputData, 0o644); err != nil {
			return saved, err
		}
		saved++
	}
	return saved, nil
}
