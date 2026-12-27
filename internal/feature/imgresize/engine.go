package imgresizefeature

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	compress "atools/internal/feature/imgcompress"
)

// resizeTarget applies optional no-upscale protection on top of sizing.target.
func resizeTarget(spec sizing, src image.Point, noUpscale bool) image.Point {
	dst := spec.target(src)
	if dst == (image.Point{}) || !noUpscale {
		return dst
	}
	if dst.X > src.X || dst.Y > src.Y {
		return src
	}
	return dst
}

type sizing struct{ width, height, percent int }

func valid(size image.Point) bool {
	return size.X > 0 && size.Y > 0 && size.X <= 32768 && size.Y <= 32768 && size.X*size.Y <= 50000000
}

func (spec sizing) target(src image.Point) image.Point {
	scale := func(value, num, den int) int {
		return max(1, int(math.Round(float64(value)*float64(num)/float64(den))))
	}
	dst := image.Pt(spec.width, spec.height)
	switch {
	case spec.percent > 0:
		dst = image.Pt(scale(src.X, spec.percent, 100), scale(src.Y, spec.percent, 100))
	case dst.X > 0 && dst.Y == 0:
		dst.Y = scale(src.Y, dst.X, src.X)
	case dst.Y > 0 && dst.X == 0:
		dst.X = scale(src.X, dst.Y, src.Y)
	}
	if !valid(dst) || dst.X*src.Y > 50000000 {
		return image.Point{}
	}
	return dst
}

type picture struct {
	feature.ImageAttachment
	size       image.Point
	format     string
	firstFrame bool
	thumb      *ui.Bitmap
}

// thumbPixelSide is twice the DIP thumbnail frame size so 2x Retina screens stay sharp.
const thumbPixelSide = 112

func decodeThumb(data []byte) (*ui.Bitmap, error) {
	img, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	return ui.NewBitmap(imaging.Fit(img, thumbPixelSide, thumbPixelSide, imaging.Lanczos)), nil
}

func inspect(att feature.ImageAttachment) (picture, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(att.Data))
	size := image.Pt(cfg.Width, cfg.Height)
	if err != nil || !valid(size) || (format != "png" && format != "jpeg" && format != "gif") {
		return picture{}, errors.New("不支持的格式或图片过大")
	}
	if format == "jpeg" && bytes.Contains(att.Data, []byte("Exif\x00\x00")) {
		oriented, err := imaging.Decode(bytes.NewReader(att.Data), imaging.AutoOrientation(true))
		if err != nil {
			return picture{}, err
		}
		size = oriented.Bounds().Size()
	}
	if att.Name == "" {
		att.Name = "剪贴板图片.png"
	}
	thumb, err := decodeThumb(att.Data)
	if err != nil {
		return picture{}, err
	}
	return picture{ImageAttachment: att, size: size, format: format, firstFrame: format == "gif" || format == "png" && bytes.Contains(att.Data, []byte("acTL")), thumb: thumb}, nil
}

func (pic picture) render(dst image.Point, clipboard bool) ([]byte, error) {
	if !valid(dst) || dst.X*pic.size.Y > 50000000 {
		return nil, errors.New("尺寸无效或过大")
	}
	if pic.size == dst && !pic.firstFrame && (!clipboard || pic.format == "png") {
		return pic.Data, nil
	}
	src, err := imaging.Decode(bytes.NewReader(pic.Data), imaging.AutoOrientation(true))
	if err != nil {
		return nil, err
	}
	if src.Bounds().Size() != dst {
		src = imaging.Resize(src, dst.X, dst.Y, imaging.Lanczos)
	}
	var buf bytes.Buffer
	if pic.format == "jpeg" && !clipboard {
		err = jpeg.Encode(&buf, src, &jpeg.Options{Quality: 95})
	} else {
		err = png.Encode(&buf, src)
	}
	return buf.Bytes(), err
}

func (pic picture) canReplace() bool { return pic.SourcePath != "" && !pic.firstFrame }

func (pic picture) save(dir string, data []byte) error {
	if dir == "" {
		if !pic.canReplace() {
			return errors.New("不能覆盖原图")
		}
		current, err := os.ReadFile(pic.SourcePath)
		if err != nil {
			return err
		}
		if !bytes.Equal(current, pic.Data) {
			return errors.New("原文件已变更，请重新添加")
		}
		if bytes.Equal(current, data) {
			return nil
		}
		return compress.OverwriteFileAtomic(pic.SourcePath, data)
	}
	ext := ".png"
	if pic.format == "jpeg" {
		ext = ".jpg"
	}
	name := filepath.Base(pic.Name)
	base := strings.TrimSuffix(name, filepath.Ext(name)) + "-resized"
	for index := 1; ; index++ {
		name = base + ext
		if index > 1 {
			name = fmt.Sprintf("%s-%d%s", base, index, ext)
		}
		path := filepath.Join(dir, name)
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		err = errors.Join(err, file.Close())
		if err != nil {
			os.Remove(path)
		}
		return err
	}
}
