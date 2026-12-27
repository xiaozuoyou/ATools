package jsonformatfeature

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const (
	// FeatureID is the registered plugin ID for the built-in JSON formatter.
	FeatureID = "jsonformat"

	// maxContextAnalyzeBytes bounds synchronous JSON validation during home typing/wake.
	maxContextAnalyzeBytes = 2 * 1024 * 1024
	// maxContextCountBytes bounds quick top-level entry counting for suggestion subtitles.
	maxContextCountBytes = 64 * 1024
)

// Feature implements the built-in JSON formatter & tree viewer plugin.
type Feature struct {
	copyText      func(string) error
	debounceDelay time.Duration
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in JSON formatter plugin.
func New(copyText func(string) error) *Feature {
	return &Feature{
		copyText:      copyText,
		debounceDelay: 120 * time.Millisecond,
	}
}

// Meta describes the JSON formatter plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "JSON 格式化",
		Description: "JSON 树形预览、折叠展开、路径查看与格式化压缩",
		Version:     version.Current,
		Keywords: []string{
			"json", "JSON", "JSON 格式化", "格式化", "json格式化",
			"jsonview", "format", "pretty", "minify", "压缩",
		},
		Placeholder: "粘贴或输入 JSON 文本",
		IconPNG:     icons.PNG("json"),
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

// MatchInput recognizes valid JSON objects/arrays or JSON-like text starting with
// '{' or '[' entered/pasted on the home launcher and suggests entering the JSON viewer.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputText {
		return nil
	}
	if len(input.Text) > maxContextAnalyzeBytes {
		return nil
	}
	trimmed := strings.TrimSpace(input.Text)
	if len(trimmed) < 2 {
		return nil
	}
	first := trimmed[0]
	if first != '{' && first != '[' {
		return nil
	}

	raw := []byte(trimmed)
	if json.Valid(raw) {
		return []feature.Result{{
			ID:        FeatureID + ":ctx:view",
			FeatureID: FeatureID,
			Kind:      feature.ResultEnter,
			Title:     "JSON 格式化",
			Subtitle:  validContextSubtitle(trimmed),
			Meta:      "树形查看",
			IconPNG:   icons.PNG("json"),
			Score:     162,
			Payload: &feature.InputPayload{
				Kind:   feature.InputText,
				Text:   trimmed,
				Action: "format",
			},
		}}
	}

	return []feature.Result{{
		ID:        FeatureID + ":ctx:check",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "JSON 格式化",
		Subtitle:  "疑似 JSON · 进入查看语法错误",
		Meta:      "查看",
		IconPNG:   icons.PNG("json"),
		Score:     130,
		Payload: &feature.InputPayload{
			Kind:   feature.InputText,
			Text:   trimmed,
			Action: "format",
		},
	}}
}

func validContextSubtitle(trimmed string) string {
	kindLabel := "对象"
	if trimmed[0] == '[' {
		kindLabel = "数组"
	}
	if len(trimmed) > maxContextCountBytes {
		return fmt.Sprintf("有效 JSON %s · 树形预览", kindLabel)
	}
	count, ok := countTopLevelEntries(trimmed)
	if !ok {
		return fmt.Sprintf("有效 JSON %s · 树形预览", kindLabel)
	}
	if trimmed[0] == '[' {
		return fmt.Sprintf("有效 JSON 数组 · %d 项", count)
	}
	return fmt.Sprintf("有效 JSON 对象 · %d 键", count)
}

func countTopLevelEntries(trimmed string) (int, bool) {
	dec := json.NewDecoder(strings.NewReader(trimmed))
	tok, err := dec.Token()
	if err != nil {
		return 0, false
	}
	delim, ok := tok.(json.Delim)
	if !ok || (delim != '{' && delim != '[') {
		return 0, false
	}
	count := 0
	for dec.More() {
		if delim == '{' {
			if _, err := dec.Token(); err != nil {
				return 0, false
			}
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return 0, false
		}
		count++
	}
	return count, true
}
