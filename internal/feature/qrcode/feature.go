package qrcodefeature

import (
	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

// FeatureID is the registered plugin ID for the QR code tool.
const FeatureID = "qrcode"

const (
	actionGenerate = "generate"
	actionDecode   = "decode"
)

// Options configures host integrations injected by main.go (and test doubles).
type Options struct {
	CopyText  func(string) error
	CopyImage func([]byte) error
	PickFile  func(done func([]string, error))
	SaveFile  func(defaultName string, data []byte, done func(savedPath string, err error))
}

// Feature implements the standalone built-in QR code generator & decoder plugin.
type Feature struct {
	opts Options
}

var (
	_ feature.Feature           = (*Feature)(nil)
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates a new QR code plugin instance.
func New(opts Options) *Feature {
	return &Feature{opts: opts}
}

// Meta returns plugin metadata for the launcher and Plugin Market.
func (*Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:             FeatureID,
		Name:           "二维码",
		Description:    "生成与识别二维码，支持保存 PNG 与剪贴板图片",
		Version:        version.Current,
		Keywords:       []string{"二维码", "qrcode", "qr", "扫码", "识码", "生成二维码", "识别二维码", "ewm"},
		Placeholder:    "输入文本或网址生成二维码…",
		IconPNG:        icons.PNG("qrcode"),
		DefaultEnabled: true,
	}
}

// Match returns nil; keyword matching is handled uniformly by Registry.Search.
func (*Feature) Match(string) []feature.Result { return nil }

// MatchScoped returns nil because this plugin renders a custom interactive view.
func (*Feature) MatchScoped(string) []feature.Result { return nil }

// MatchInput proposes entering QR decode mode when a single image is attached on the home screen.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	photos := input.Attachments()
	if len(photos) != 1 {
		return nil
	}
	meta := f.Meta()
	payload := input
	payload.Action = actionDecode
	return []feature.Result{{
		ID:        FeatureID + ":ctx:decode",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "识别二维码",
		Subtitle:  photos[0].Name,
		Meta:      meta.Name,
		IconPNG:   meta.IconPNG,
		Score:     140,
		Payload:   &payload,
	}}
}
