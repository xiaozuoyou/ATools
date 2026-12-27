package cropfeature

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"

	"atools/internal/feature"
	imgcompress "atools/internal/feature/imgcompress"
)

type source struct {
	image.Image
	name, path, format string
}

func decode(att feature.ImageAttachment) (*source, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(att.Data))
	if err != nil || (format != "jpeg" && format != "png") {
		return nil, errors.New("请选择 PNG 或 JPEG 图片")
	}
	if int64(cfg.Width)*int64(cfg.Height) > 50_000_000 {
		return nil, errors.New("图片超过 5000 万像素")
	}
	img, _, err := image.Decode(bytes.NewReader(att.Data))
	if err != nil {
		return nil, errors.New("图片解码失败")
	}
	if format == "jpeg" {
		img = imgcompress.OrientJPEG(img, att.Data)
	}
	name := strings.TrimSuffix(att.Name, filepath.Ext(att.Name))
	if name == "" {
		name = "剪贴板图片"
	}
	return &source{Image: img, name: name + "-剪裁.png", path: att.SourcePath, format: format}, nil
}

func centered(bounds image.Rectangle, width, height int) image.Rectangle {
	factor := min(bounds.Dx()/width, bounds.Dy()/height)
	size := image.Pt(width, height).Mul(factor)
	start := bounds.Min.Add(bounds.Size().Sub(size).Div(2))
	return image.Rectangle{Min: start, Max: start.Add(size)}
}

func (src *source) preview(area image.Rectangle) image.Image {
	const maxSide = 960
	longest := max(area.Dx(), area.Dy(), maxSide)
	size := area.Size().Mul(maxSide).Div(longest)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, size.X), max(1, size.Y)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src.Image, area, draw.Src, nil)
	return dst
}

func (src *source) encode(area image.Rectangle, format string) ([]byte, error) {
	area = area.Intersect(src.Bounds())
	if area.Empty() {
		return nil, errors.New("剪裁区域无效")
	}
	sub, ok := src.Image.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return nil, errors.New("不支持的图片类型")
	}
	pixels := sub.SubImage(area)
	var buf bytes.Buffer
	var err error
	if format == "jpeg" {
		err = jpeg.Encode(&buf, pixels, &jpeg.Options{Quality: 95})
	} else {
		err = png.Encode(&buf, pixels)
	}
	return buf.Bytes(), err
}

func (src *source) overwrite(area image.Rectangle) error {
	info, err := os.Lstat(src.path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("不能覆盖非普通文件")
	}
	data, err := src.encode(area, src.format)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(src.path), ".crop-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), src.path)
}
