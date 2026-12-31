package base64feature

import (
	"strings"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const (
	// FeatureID is the registered plugin ID for the built-in Base64 codec tool.
	FeatureID = "base64"

	// maxContextAnalyzeBytes bounds synchronous Base64 detection on home input/wake.
	maxContextAnalyzeBytes = 64 * 1024
)

// Feature provides Base64 decoding and encoding with a dedicated native view
// and contextual home-launcher decoding suggestions.
type Feature struct {
	copyText func(string) error
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in Base64 encode/decode plugin.
func New(copyText func(string) error) *Feature {
	return &Feature{copyText: copyText}
}

// Meta describes the Base64 plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "Base64 编解码",
		Description: "Base64 解码与编码，自动兼容标准、URL-safe 与无填充格式",
		Version:     version.Current,
		Keywords: []string{
			"base64", "b64", "Base64 编解码", "base64解码", "base64编码",
			"编解码", "解码", "编码", "解密", "加密", "decode", "encode", "jm",
		},
		Placeholder: "输入或粘贴 Base64 编码或原文",
		IconPNG:     icons.PNG("base64"),
	}
}

// Match returns nil; Registry handles keyword matching and MatchInput handles contextual suggestions.
func (f *Feature) Match(string) []feature.Result {
	return nil
}

// MatchScoped returns nil because this plugin renders a CustomViewFeature panel.
func (f *Feature) MatchScoped(string) []feature.Result {
	return nil
}

// MatchInput recognizes Base64-encoded readable UTF-8 text on the home launcher
// and proposes entering the Base64 tool with decoded preview text.
// Encoding is intentionally never suggested automatically.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputText {
		return nil
	}
	trimmed := strings.TrimSpace(input.Text)
	decoded, ok := DetectContextDecode(trimmed)
	if !ok {
		return nil
	}

	return []feature.Result{{
		ID:        FeatureID + ":ctx:decode",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "Base64 解码",
		Subtitle:  truncateSingleLine(decoded, 72),
		Meta:      "Base64 编解码",
		IconPNG:   icons.PNG("base64"),
		Score:     146,
		Payload: &feature.InputPayload{
			Kind:   feature.InputText,
			Text:   trimmed,
			Action: "decode",
		},
	}}
}

func truncateSingleLine(s string, maxRunes int) string {
	single := strings.Join(strings.Fields(s), " ")
	runes := []rune(single)
	if len(runes) <= maxRunes {
		return single
	}
	return string(runes[:maxRunes]) + "…"
}
