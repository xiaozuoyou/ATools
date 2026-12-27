package imgconvertfeature

import (
	"bytes"
	"context"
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

	"github.com/HugoSmits86/nativewebp"

	"atools/internal/async"
	"atools/internal/feature"
	compressor "atools/internal/feature/imgcompress"
)

type result struct {
	feature.ImageAttachment
	format, name string
	output       []byte
	err          error
}

func convertBatch(ctx context.Context, inputs []feature.ImageAttachment, target string) []result {
	return convertBatchWithPool(async.DefaultPool(), ctx, inputs, target)
}

func convertBatchWithPool(pool *async.Pool, ctx context.Context, inputs []feature.ImageAttachment, target string) []result {
	if pool == nil {
		pool = async.DefaultPool()
	}
	items, err := async.Map(pool, ctx, inputs, func(ctx context.Context, _ int, input feature.ImageAttachment) result {
		item := result{ImageAttachment: input}
		item.err = item.convert(ctx, target)
		return item
	})
	if err != nil {
		return nil
	}
	return items
}

func (item *result) convert(ctx context.Context, target string) error {
	if item.Name == "" {
		item.Name = "剪贴板图片"
	}
	if item.Data == nil && item.SourcePath != "" {
		info, err := os.Stat(item.SourcePath)
		if err != nil || !info.Mode().IsRegular() {
			return errors.New("无法读取图片文件")
		}
		switch strings.ToLower(filepath.Ext(item.SourcePath)) {
		case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".heic", ".heif":
		default:
			return errors.New("不支持的文件类型")
		}
		data, err := os.ReadFile(item.SourcePath)
		if err != nil {
			return errors.New("无法读取文件")
		}
		item.Data = data
	}
	raw := item.Data
	ext := strings.ToLower(filepath.Ext(item.Name))
	if ext == ".heic" || ext == ".heif" {
		data, err := decodeHEIC(ctx, raw)
		if err != nil {
			return err
		}
		raw = data
		item.format = strings.TrimPrefix(ext, ".")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		return errors.New("图片损坏或格式不支持")
	}
	if item.format == "" {
		item.format = format
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 50_000_000 {
		return errors.New("图片尺寸超限")
	}
	if target == "webp" && max(cfg.Width, cfg.Height) > 16384 {
		return errors.New("WebP 单边不能超过 16384 像素")
	}
	src, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return errors.New("图片解码失败")
	}
	if format == "jpeg" {
		src = compressor.NormalizeJPEGOrientation(src, raw)
	}
	bounds := src.Bounds()
	item.Width = bounds.Dx()
	item.Height = bounds.Dy()
	var buf bytes.Buffer
	suffix := "." + target
	switch target {
	case "png":
		err = png.Encode(&buf, src)
	case "jpeg":
		suffix = ".jpg"
		if ext == ".jpeg" {
			suffix = ext
		}
		flat := image.NewRGBA(bounds)
		draw.Draw(flat, bounds, image.White, image.Point{}, draw.Src)
		draw.Draw(flat, bounds, src, bounds.Min, draw.Over)
		err = jpeg.Encode(&buf, flat, &jpeg.Options{Quality: 90})
	case "webp":
		err = nativewebp.Encode(&buf, src, &nativewebp.Options{CompressionLevel: nativewebp.BestSpeed})
	default:
		return errors.New("不支持的目标格式")
	}
	if err != nil {
		return fmt.Errorf("编码失败：%w", err)
	}
	base := filepath.Base(item.Name)
	item.name = strings.TrimSuffix(base, filepath.Ext(base)) + suffix
	item.output = buf.Bytes()
	return nil
}

var (
	sipsPath    = "/usr/bin/sips"
	execCommand = exec.CommandContext
)

func decodeHEIC(ctx context.Context, raw []byte) ([]byte, error) {
	if _, err := os.Stat(sipsPath); err != nil {
		return nil, errors.New("当前系统不支持 HEIC")
	}
	dir, err := os.MkdirTemp("", "atools-heic-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	src, dst := filepath.Join(dir, "input.heic"), filepath.Join(dir, "output.png")
	if err := os.WriteFile(src, raw, 0600); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := execCommand(ctx, sipsPath, "-s", "format", "png", src, "--out", dst).Run(); err != nil {
		return nil, errors.New("HEIC 解码失败，请检查文件或系统支持")
	}
	return os.ReadFile(dst)
}

func saveBatch(items []result, dir string, overwrite bool) (int, error) {
	count := 0
	var lastErr error
	seen := make(map[string]bool)
	for _, item := range items {
		if item.err != nil {
			continue
		}
		dest := dir
		if dest == "" {
			if item.SourcePath == "" {
				continue
			}
			dest = filepath.Dir(item.SourcePath)
		}
		path := filepath.Join(dest, item.name)
		var err error
		if overwrite {
			key := strings.ToLower(path)
			if seen[key] {
				err = errors.New("同名目标重复")
			} else if info, statErr := os.Lstat(path); statErr != nil || !info.Mode().IsRegular() {
				err = errors.New("目标不是已有普通文件")
			} else {
				err = compressor.OverwriteFileAtomic(path, item.output)
				seen[key] = true
			}
		} else {
			err = saveCopy(path, item.output)
		}
		if err != nil {
			lastErr = err
			continue
		}
		count++
	}
	return count, lastErr
}

func saveCopy(path string, data []byte) error {
	ext := filepath.Ext(path)
	for index := 1; ; index++ {
		candidate := path
		if index > 1 {
			candidate = fmt.Sprintf("%s-%d%s", strings.TrimSuffix(path, ext), index, ext)
		}
		file, err := os.OpenFile(candidate, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		closeErr := file.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(candidate)
		}
		return err
	}
}
