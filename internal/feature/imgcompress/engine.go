package imgcompressfeature

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const toolExecTimeout = 20 * time.Second

var (
	resolveToolsFunc = resolveTools
	execCommand      = exec.CommandContext
)

// ItemStatus reports the compression outcome for one image.
type ItemStatus string

const (
	StatusLoading    ItemStatus = "loading"
	StatusCompressed ItemStatus = "compressed"
	StatusUnchanged  ItemStatus = "unchanged"
	StatusFailed     ItemStatus = "failed"
)

type toolPaths struct {
	pngquant string
	cjpeg    string
}

// ToolsAvailable reports whether bundled or system pngquant and cjpeg executables are available.
func ToolsAvailable() (hasPNGQuant, hasCJPEG bool) {
	tp, err := resolveToolsFunc()
	if err != nil {
		return false, false
	}
	return tp.pngquant != "", tp.cjpeg != ""
}

// OptimizeResult holds the visually-lossless optimization output for a single image.
type OptimizeResult struct {
	Data      []byte
	OrigBytes int
	OutBytes  int
	Width     int
	Height    int
	Format    string // "png", "jpeg", "gif", ...
	Ext       string // ".png", ".jpg", ".gif", ...
	Status    ItemStatus
	Engine    string // "pngquant", "mozjpeg", or ""
}

// SavedBytes returns bytes saved (>= 0).
func (r OptimizeResult) SavedBytes() int {
	if r.OutBytes < r.OrigBytes {
		return r.OrigBytes - r.OutBytes
	}
	return 0
}

// OptimizeImage compresses raw image bytes using industry-standard engines:
//   - PNG: pngquant (--quality=80-98 --speed 1 --strip, preserving alpha)
//   - JPEG: EXIF orientation normalization + Mozilla mozjpeg cjpeg (-quality 82 -optimize -progressive)
//   - Other formats (e.g. GIF): preserved untouched
//
// If the optimized output is not strictly smaller than raw, raw is preserved untouched with StatusUnchanged.
func OptimizeImage(raw []byte) (OptimizeResult, error) {
	return optimizeImage(context.Background(), raw)
}

func optimizeImage(parent context.Context, raw []byte) (OptimizeResult, error) {
	if len(raw) == 0 {
		return OptimizeResult{Status: StatusFailed}, errors.New("图片内容为空")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return OptimizeResult{OrigBytes: len(raw), Status: StatusFailed}, fmt.Errorf("无法识别图片格式: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return OptimizeResult{OrigBytes: len(raw), Status: StatusFailed}, errors.New("图片尺寸无效")
	}

	ext := extForFormat(format)
	base := OptimizeResult{
		Data:      bytes.Clone(raw),
		OrigBytes: len(raw),
		OutBytes:  len(raw),
		Width:     cfg.Width,
		Height:    cfg.Height,
		Format:    format,
		Ext:       ext,
		Status:    StatusUnchanged,
	}

	tp, err := resolveToolsFunc()
	if err != nil {
		return base, nil
	}

	ctx, cancel := context.WithTimeout(parent, toolExecTimeout)
	defer cancel()

	switch format {
	case "png":
		if tp.pngquant == "" {
			return base, nil
		}
		out, ok, runErr := runPNGQuant(ctx, tp.pngquant, raw)
		if runErr != nil {
			return OptimizeResult{OrigBytes: len(raw), Width: cfg.Width, Height: cfg.Height, Format: format, Ext: ext, Status: StatusFailed}, runErr
		}
		if ok && len(out) > 0 && len(out) < len(raw) {
			if outCfg, err := png.DecodeConfig(bytes.NewReader(out)); err == nil {
				base.Data = out
				base.OutBytes = len(out)
				base.Width = outCfg.Width
				base.Height = outCfg.Height
				base.Status = StatusCompressed
				base.Engine = "pngquant"
			}
		}
		return base, nil

	case "jpeg":
		if tp.cjpeg == "" {
			return base, nil
		}
		out, outW, outH, runErr := runMozJPEG(ctx, tp.cjpeg, raw)
		if runErr != nil {
			return OptimizeResult{OrigBytes: len(raw), Width: cfg.Width, Height: cfg.Height, Format: format, Ext: ext, Status: StatusFailed}, runErr
		}
		if len(out) > 0 && len(out) < len(raw) {
			base.Data = out
			base.OutBytes = len(out)
			base.Width = outW
			base.Height = outH
			base.Status = StatusCompressed
			base.Engine = "mozjpeg"
		}
		return base, nil

	default:
		// Formats not handled by pngquant/mozjpeg (e.g. animated GIF) remain untouched.
		return base, nil
	}
}

// runPNGQuant invokes pngquant in visually-lossless mode (target up to 95, floor 65, metadata stripped).
// Exit codes 98 (larger than input) and 99 (below min quality floor) are treated as graceful "no change".
func runPNGQuant(ctx context.Context, binPath string, raw []byte) ([]byte, bool, error) {
	cmd := execCommand(ctx, binPath, "--quality=65-95", "--speed", "3", "--strip", "--force", "-")
	env := cmd.Env
	if len(env) == 0 {
		env = os.Environ()
	}
	cmd.Env = append(env, "RAYON_NUM_THREADS=1", "OMP_NUM_THREADS=1")
	cmd.Stdin = bytes.NewReader(raw)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			code := exitErr.ExitCode()
			if code == 98 || code == 99 {
				return nil, false, nil
			}
		}
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, false, fmt.Errorf("pngquant 压缩失败: %s", msg)
	}
	return stdout.Bytes(), true, nil
}

// runMozJPEG invokes Mozilla mozjpeg's cjpeg (-quality 82 -optimize -progressive).
// Because cjpeg strips EXIF metadata, images with EXIF Orientation 2..8 are physically rotated
// into canonical orientation first so display orientation never breaks.
func runMozJPEG(ctx context.Context, binPath string, raw []byte) ([]byte, int, int, error) {
	inputBytes := raw
	orient := readJPEGExifOrientation(raw)
	if orient >= 2 && orient <= 8 {
		img, err := jpeg.Decode(bytes.NewReader(raw))
		if err == nil {
			rotated := applyExifOrientation(img, orient)
			var pngBuf bytes.Buffer
			// Uncompressed PNG into cjpeg is fast and avoids any double-JPEG loss before mozjpeg.
			enc := png.Encoder{CompressionLevel: png.NoCompression}
			if err := enc.Encode(&pngBuf, rotated); err == nil {
				inputBytes = pngBuf.Bytes()
			}
		}
	}

	cmd := execCommand(ctx, binPath, "-quality", "82", "-optimize", "-progressive")
	cmd.Stdin = bytes.NewReader(inputBytes)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, 0, 0, fmt.Errorf("mozjpeg 压缩失败: %s", msg)
	}

	out := stdout.Bytes()
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		return nil, 0, 0, fmt.Errorf("mozjpeg 输出校验失败: %w", err)
	}
	return out, cfg.Width, cfg.Height, nil
}

// readJPEGExifOrientation parses EXIF Orientation tag (0x0112) from a JPEG's APP1 segment.
// Returns 1 if absent, invalid, or normal orientation.
func readJPEGExifOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}
	pos := 2
	for pos+4 <= len(raw) {
		if raw[pos] != 0xFF {
			return 1
		}
		for pos < len(raw) && raw[pos] == 0xFF {
			pos++
		}
		if pos >= len(raw) {
			return 1
		}
		marker := raw[pos]
		pos++
		if marker == 0xDA || marker == 0xD9 {
			return 1
		}
		if pos+2 > len(raw) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(raw) {
			return 1
		}
		payload := raw[pos+2 : pos+segLen]
		pos += segLen

		if marker == 0xE1 && len(payload) >= 14 && bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
			if orient := parseTIFFOrientation(payload[6:]); orient >= 1 && orient <= 8 {
				return orient
			}
		}
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOff := int(order.Uint32(tiff[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(tiff) {
		return 1
	}
	count := int(order.Uint16(tiff[ifdOff : ifdOff+2]))
	entryOff := ifdOff + 2
	for range count {
		if entryOff+12 > len(tiff) {
			return 1
		}
		tag := order.Uint16(tiff[entryOff : entryOff+2])
		typ := order.Uint16(tiff[entryOff+2 : entryOff+4])
		if tag == 0x0112 && typ == 3 {
			return int(order.Uint16(tiff[entryOff+8 : entryOff+10]))
		}
		entryOff += 12
	}
	return 1
}

// applyExifOrientation transforms src pixels into canonical top-left orientation for EXIF 2..8.
func applyExifOrientation(src image.Image, orient int) *image.NRGBA {
	sb := src.Bounds()
	w, h := sb.Dx(), sb.Dy()
	nrgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(nrgba, nrgba.Bounds(), src, sb.Min, draw.Src)

	dw, dh := w, h
	if orient >= 5 && orient <= 8 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))

	for y := range h {
		for x := range w {
			var dx, dy int
			switch orient {
			case 2: // flip horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // flip vertical
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 270 CW (90 CCW)
				dx, dy = y, w-1-x
			default:
				dx, dy = x, y
			}
			si := y*nrgba.Stride + x*4
			di := dy*dst.Stride + dx*4
			copy(dst.Pix[di:di+4], nrgba.Pix[si:si+4])
		}
	}
	return dst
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

func OrientJPEG(src image.Image, raw []byte) image.Image {
	return NormalizeJPEGOrientation(src, raw)
}

func NormalizeJPEGOrientation(src image.Image, raw []byte) image.Image {
	orient := readJPEGExifOrientation(raw)
	if orient >= 2 && orient <= 8 {
		return applyExifOrientation(src, orient)
	}
	return src
}
