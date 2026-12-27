package imgresizefeature

import (
	"fmt"

	"atools/internal/async"
	"atools/internal/feature"
	compress "atools/internal/feature/imgcompress"
	"atools/internal/icons"
	"atools/internal/version"
)

const FeatureID = "imgresize"

type Feature struct {
	options compress.Options
	pool    *async.Pool
}

func New(opts compress.Options) *Feature { return &Feature{options: opts, pool: async.DefaultPool()} }

func (*Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID: FeatureID, Name: "图片调整尺寸",
		Description: "按像素或百分比批量缩放图片", Version: version.Current,
		Keywords:    []string{"图片调整尺寸", "调整尺寸", "改大小", "resize", "尺寸", "缩放", "图片", "像素", "分辨率"},
		Placeholder: "拖入或粘贴图片", IconPNG: icons.PNG(FeatureID),
	}
}

func (*Feature) Match(string) []feature.Result { return nil }

func (*Feature) MatchScoped(string) []feature.Result { return nil }

func (tool *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	images := input.Attachments()
	if len(images) == 0 {
		return nil
	}
	meta := tool.Meta()
	input.Action = "resize"
	return []feature.Result{{
		ID: FeatureID + ":ctx:resize", FeatureID: FeatureID, Kind: feature.ResultEnter,
		Title: meta.Name, Subtitle: fmt.Sprintf("共 %d 张图片", len(images)),
		Meta: "按像素或百分比缩放", IconPNG: meta.IconPNG, Score: 155, Payload: &input,
	}}
}
