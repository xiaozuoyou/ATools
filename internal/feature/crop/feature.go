package cropfeature

import (
	"bytes"
	"image"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const FeatureID = "crop"

type Options struct {
	PickFiles func(func([]string, error))
	CopyImage func([]byte) error
	SaveFile  func(string, []byte, func(string, error))
}

type Feature struct{ opts Options }

func New(opts Options) *Feature { return &Feature{opts: opts} }

func (*Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "图片剪裁",
		Description: "按坐标或比例剪裁 PNG / JPEG 图片",
		Version:     version.Current,
		Keywords:    []string{"剪裁", "裁剪", "切割", "crop", "裁切", "图片", "图片裁剪"},
		IconPNG:     icons.PNG("crop"),
		Placeholder: "拖入或粘贴图片",
	}
}

func (*Feature) Match(string) []feature.Result { return nil }

func (*Feature) MatchScoped(string) []feature.Result { return nil }

func (plugin *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	images := input.Attachments()
	if len(images) != 1 {
		return nil
	}
	_, format, err := image.DecodeConfig(bytes.NewReader(images[0].Data))
	if err != nil || format != "jpeg" && format != "png" {
		return nil
	}
	meta := plugin.Meta()
	return []feature.Result{{
		ID:        FeatureID + ":ctx:crop",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     meta.Name,
		Subtitle:  images[0].Name,
		Meta:      "按坐标或比例剪裁",
		IconPNG:   meta.IconPNG,
		Score:     150,
		Payload:   &input,
	}}
}
