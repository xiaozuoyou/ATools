package translatefeature

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"atools/internal/feature"
	"atools/internal/version"
)

const (
	FeatureID   = "translate"
	accentColor = "#0EA5E9"
)

var translateIconSVG = []byte(
	`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>`,
)

// Feature provides Google Translate (EN <-> ZH) as a built-in toggleable ATools plugin.
type Feature struct {
	copyText      func(string) error
	client        *Client
	debounceDelay time.Duration
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in translate plugin using the default Google Translate public endpoint.
func New(copyText func(string) error) *Feature {
	return NewWithClient(copyText, NewClient("", nil))
}

// NewWithClient creates the translate plugin with a custom Client (useful for tests).
func NewWithClient(copyText func(string) error, client *Client) *Feature {
	if client == nil {
		client = NewClient("", nil)
	}
	return &Feature{
		copyText:      copyText,
		client:        client,
		debounceDelay: 450 * time.Millisecond,
	}
}

// NewWithEndpoint creates the translate plugin targeting a custom endpoint and HTTP client.
func NewWithEndpoint(copyText func(string) error, endpoint string, httpClient *http.Client) *Feature {
	return NewWithClient(copyText, NewClient(endpoint, httpClient))
}

// Meta describes the translate plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "翻译",
		Description: "中英互译与自动语言检测（Google 翻译）",
		Version:     version.Current,
		Keywords:    []string{"翻译", "英译中", "中译英", "translate", "translation", "trans", "fy", "fanyi", "google"},
		Placeholder: "输入或粘贴待翻译文本",
		IconSVG:     translateIconSVG,
		Color:       accentColor,
	}
}

// Match returns nil; Registry handles keyword matching and MatchInput handles contextual suggestions.
func (f *Feature) Match(string) []feature.Result {
	return nil
}

// MatchScoped returns nil because this plugin renders its dedicated CustomViewFeature panel.
func (f *Feature) MatchScoped(string) []feature.Result {
	return nil
}

// Translate performs a translation request through the feature's client.
func (f *Feature) Translate(ctx context.Context, text string, mode DirectionMode) (Response, error) {
	return f.client.Translate(ctx, text, mode)
}

// MatchInput recognizes English or Chinese text entered/pasted on the home launcher
// and proposes entering the translate panel with the content prefilled.
func (f *Feature) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind != feature.InputText {
		return nil
	}
	trimmed := strings.TrimSpace(input.Text)
	if !shouldSuggestTranslate(trimmed, f.Meta()) {
		return nil
	}

	preview := truncatePreview(trimmed, 28)
	dir := DirectionLabel(ModeAuto, trimmed)
	score := suggestionScore(trimmed)

	return []feature.Result{{
		ID:        FeatureID + ":ctx:translate",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "翻译：" + preview,
		Subtitle:  dir + " · Google 翻译",
		Meta:      "翻译",
		IconSVG:   translateIconSVG,
		IconColor: accentColor,
		Score:     score,
		Payload: &feature.InputPayload{
			Kind:   feature.InputText,
			Text:   trimmed,
			Action: "translate",
		},
	}}
}

func shouldSuggestTranslate(trimmed string, meta feature.Metadata) bool {
	if trimmed == "" || utf8.RuneCountInString(trimmed) < 2 {
		return false
	}
	lower := strings.ToLower(trimmed)
	// Skip URLs and percent-encoded strings (handled by URL tool).
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return false
	}
	if strings.Contains(trimmed, "%") && !strings.ContainsAny(trimmed, " \t\n") {
		return false
	}
	// Avoid duplicating the plain feature entry when the user explicitly typed a translate keyword.
	if score, ok := feature.MatchKeywords(meta, trimmed); ok && score >= 100 {
		return false
	}
	han, latin := countScriptRunes(trimmed)
	if han == 0 && latin < 2 {
		return false
	}
	return true
}

func suggestionScore(trimmed string) int {
	han, latin := countScriptRunes(trimmed)
	hasSpace := strings.ContainsAny(trimmed, " \t\n")
	// Multi-word English sentences/paragraphs rank near the top as primary contextual suggestions.
	if latin >= 3 && hasSpace {
		return 148
	}
	// Longer Chinese phrases/sentences rank strongly without crowding out exact tool names.
	if han >= 4 {
		return 140
	}
	if latin >= 3 {
		return 125
	}
	return 115
}

func truncatePreview(s string, maxRunes int) string {
	single := strings.Join(strings.Fields(s), " ")
	runes := []rune(single)
	if len(runes) <= maxRunes {
		return single
	}
	return string(runes[:maxRunes]) + "…"
}
