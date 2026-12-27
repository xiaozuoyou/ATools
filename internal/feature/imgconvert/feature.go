package imgconvertfeature

import (
	"fmt"

	"atools/internal/async"
	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const FeatureID = "imgconvert"

type Options struct {
	CopyImage     func([]byte) error
	PickFiles     func(func([]string, error))
	SaveFile      func(string, []byte, func(string, error))
	PickDirectory func(func(string, error))
}

type Feature struct {
	opts Options
	pool *async.Pool
}

func New(opts Options) *Feature { return &Feature{opts: opts, pool: async.DefaultPool()} }

func (*Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "图片格式转换",
		Description: "批量转换为 PNG、JPEG 或 WebP",
		Version:     version.Current,
		Keywords:    []string{"图片格式转换", "转换格式", "格式转换", "图片", "convert", "heic", "webp", "png", "jpg", "jpeg", "gif"},
		Placeholder: "粘贴或拖入图片",
		IconPNG:     icons.PNG("imgconvert"),
	}
}

func (*Feature) Match(string) []feature.Result       { return nil }
func (*Feature) MatchScoped(string) []feature.Result { return nil }

func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	count := len(input.Attachments())
	if count == 0 {
		return nil
	}
	meta := f.Meta()
	return []feature.Result{{
		ID:        FeatureID + ":ctx:convert",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     meta.Name,
		Subtitle:  fmt.Sprintf("%d 张图片 · PNG / JPEG / WebP", count),
		IconPNG:   meta.IconPNG,
		Score:     159,
		Payload:   &input,
	}}
}
