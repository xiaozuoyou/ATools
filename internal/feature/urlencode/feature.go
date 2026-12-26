package urlencodefeature

import (
	"net/url"
	"strings"

	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "urlencode"
	accentColor = "#10B981"
)

var linkIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/></svg>`,
)

// Feature provides URL percent-decoding and encoding.
type Feature struct {
	copyText func(string) error
}

// New creates the URL encode/decode feature.
func New(copyText func(string) error) *Feature {
	return &Feature{copyText: copyText}
}

// Meta describes the URL encode/decode tool.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "URL 编解码",
		Description: "快速进行 URL Query / Path 编码与百分号解码",
		Version:     version.Current,
		Keywords:    []string{"url", "url解码", "url编码", "编解码", "解码", "编码", "encode", "decode", "urlencode", "urldecode", "jm"},
		Placeholder: "输入或粘贴 URL / 文本",
		IconSVG:     linkIconSVG,
		Color:       accentColor,
	}
}

// Match offers instant URL decoding in root search when the input contains valid %XX escapes.
func (f *Feature) Match(query string) []feature.Result {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" || !strings.Contains(trimmed, "%") {
		return nil
	}
	decoded, err := url.QueryUnescape(trimmed)
	if err != nil || decoded == trimmed {
		return nil
	}
	return []feature.Result{
		f.copyResult("root:decode", decoded, "URL 解码", "复制", 92),
	}
}

var _ feature.ContextMatcher = (*Feature)(nil)

// MatchInput recognizes percent-encoded text and HTTP(S) URLs on the home launcher
// and proposes entering the URL encode/decode tool with the content prefilled.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputText {
		return nil
	}
	trimmed := strings.TrimSpace(input.Text)
	if trimmed == "" {
		return nil
	}

	var out []feature.Result
	if strings.Contains(trimmed, "%") {
		decoded, err := url.QueryUnescape(trimmed)
		if err != nil || decoded == trimmed {
			decoded, err = url.PathUnescape(trimmed)
		}
		if err == nil && decoded != trimmed {
			out = append(out, feature.Result{
				ID:        FeatureID + ":ctx:decode",
				FeatureID: FeatureID,
				Kind:      feature.ResultEnter,
				Title:     "URL 解码",
				Subtitle:  decoded,
				Meta:      "URL 编解码",
				IconSVG:   linkIconSVG,
				IconColor: accentColor,
				Score:     145,
				Payload: &feature.InputPayload{
					Kind:   feature.InputText,
					Text:   trimmed,
					Action: "decode",
				},
			})
		}
	}

	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		out = append(out, feature.Result{
			ID:        FeatureID + ":ctx:encode",
			FeatureID: FeatureID,
			Kind:      feature.ResultEnter,
			Title:     "URL 编码",
			Subtitle:  url.QueryEscape(trimmed),
			Meta:      "URL 编解码",
			IconSVG:   linkIconSVG,
			IconColor: accentColor,
			Score:     135,
			Payload: &feature.InputPayload{
				Kind:   feature.InputText,
				Text:   trimmed,
				Action: "encode",
			},
		})
	}

	return out
}

// MatchScoped computes decoded and encoded variants of query.
func (f *Feature) MatchScoped(query string) []feature.Result {
	if query == "" {
		return nil
	}

	var out []feature.Result
	if decoded, err := url.QueryUnescape(query); err == nil && decoded != query {
		out = append(out, f.copyResult("decode-query", decoded, "URL 解码", "复制", 100))
	} else if decoded, err := url.PathUnescape(query); err == nil && decoded != query {
		out = append(out, f.copyResult("decode-path", decoded, "URL 解码（Path）", "复制", 100))
	}

	qEnc := url.QueryEscape(query)
	out = append(out, f.copyResult("encode-query", qEnc, "URL 编码（Query）", "复制", 85))

	pEnc := url.PathEscape(query)
	if pEnc != qEnc {
		out = append(out, f.copyResult("encode-path", pEnc, "URL 编码（Path / %20）", "复制", 80))
	}
	return out
}

func (f *Feature) copyResult(id, value, subtitle, meta string, score int) feature.Result {
	return feature.Result{
		ID:        FeatureID + ":" + id,
		FeatureID: FeatureID,
		Kind:      feature.ResultAction,
		Title:     value,
		Subtitle:  subtitle,
		Meta:      meta,
		IconSVG:   linkIconSVG,
		IconColor: accentColor,
		Score:     score,
		Execute: func() error {
			if f.copyText == nil {
				return nil
			}
			return f.copyText(value)
		},
	}
}
