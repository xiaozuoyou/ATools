package removebg

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

type Options struct {
	PickFile  func(func([]string, error))
	SaveFile  func(string, []byte, func(string, error))
	CopyImage func([]byte) error
}

type Feature struct {
	options Options
	process func([]byte) ([]byte, []byte, error)
}

func New(options Options) *Feature { return &Feature{options: options, process: cutout} }

func (*Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          "removebg",
		Name:        "去除背景",
		Description: "用 macOS 14+ 的 Vision 离线抠图，导出透明 PNG",
		Version:     version.Current,
		Keywords:    []string{"去除背景", "抠图", "removebg", "bg", "图片"},
		Placeholder: "拖入或粘贴一张图片",
		IconPNG:     icons.PNG("removebg"),
	}
}

func (*Feature) Match(string) []feature.Result       { return nil }
func (*Feature) MatchScoped(string) []feature.Result { return nil }

func (tool *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	photos := input.Attachments()
	if len(photos) != 1 {
		return nil
	}
	if len(photos[0].Data) > 0 {
		if err := checkInput(photos[0].Data); err != nil {
			return nil
		}
	}
	meta := tool.Meta()
	return []feature.Result{{
		ID: meta.ID + ":ctx", FeatureID: meta.ID, Kind: feature.ResultEnter,
		Title: meta.Name, Subtitle: photos[0].Name, Meta: "透明 PNG",
		IconPNG: meta.IconPNG,
		Score: 155, Payload: &input,
	}}
}

func checkInput(raw []byte) error {
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return errors.New("请选择 PNG 或 JPEG 图片")
	}
	if config.Width <= 0 || config.Height <= 0 || config.Width > 32000000/config.Height {
		return errors.New("请选择不超过 3200 万像素的图片")
	}
	return nil
}

type preview struct {
	before, after *ui.Bitmap
	png           []byte
	name, dir     string
}

func (tool *Feature) prepare(photo feature.ImageAttachment) (*preview, error) {
	raw := photo.Data
	if len(raw) == 0 && photo.SourcePath != "" {
		data, err := os.ReadFile(photo.SourcePath)
		if err != nil {
			return nil, errors.New("读取图片失败")
		}
		raw = data
	}
	if err := checkInput(raw); err != nil {
		return nil, err
	}
	original, output, err := tool.process(raw)
	if err != nil {
		return nil, err
	}
	before, err := ui.DecodeBitmapScaled(original, 768)
	if err != nil {
		return nil, errors.New("原图预览失败")
	}
	after, err := ui.DecodeBitmapScaled(output, 768)
	if err != nil {
		return nil, errors.New("结果预览失败")
	}
	dir, name := filepath.Split(photo.SourcePath)
	if name == "" {
		name = filepath.Base(photo.Name)
	}
	if name == "." || name == "" {
		name = "image"
	}
	return &preview{before: before, after: after, png: output, dir: dir, name: strings.TrimSuffix(name, filepath.Ext(name)) + "-cutout.png"}, nil
}

func saveCopy(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}
