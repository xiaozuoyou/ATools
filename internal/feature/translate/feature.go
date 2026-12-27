package translatefeature

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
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

// Options configures the pluggable multi-provider translate feature.
type Options struct {
	CopyText          func(string) error
	Providers         []Provider
	DefaultProviderID string
	OnSelectProvider  func(providerID string)
	GetProxySettings  func() ProxySettings
	DebounceDelay     time.Duration
}

// Feature provides multi-provider translation (Google, Youdao, etc.) as a toggleable ATools plugin.
type Feature struct {
	copyText         func(string) error
	providers        []Provider
	onSelectProvider func(string)
	debounceDelay    time.Duration

	mu               sync.RWMutex
	activeProviderID string
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in translate plugin with default Google and Youdao providers.
func New(copyText func(string) error) *Feature {
	return NewWithOptions(Options{CopyText: copyText})
}

// NewWithOptions creates the translate plugin with custom providers and persistence hooks.
func NewWithOptions(opts Options) *Feature {
	providers := slices.Clone(opts.Providers)
	if len(providers) == 0 {
		sharedHTTP := newHTTPClientWithProxy(opts.GetProxySettings)
		providers = []Provider{
			NewClient("", sharedHTTP),
			NewYoudaoProvider("", sharedHTTP),
		}
	}

	activeID := strings.ToLower(strings.TrimSpace(opts.DefaultProviderID))
	if !slices.ContainsFunc(providers, func(p Provider) bool { return p.ID() == activeID }) {
		activeID = providers[0].ID()
	}

	delay := opts.DebounceDelay
	if delay == 0 {
		delay = 450 * time.Millisecond
	}

	return &Feature{
		copyText:         opts.CopyText,
		providers:        providers,
		onSelectProvider: opts.OnSelectProvider,
		debounceDelay:    delay,
		activeProviderID: activeID,
	}
}

// NewWithClient creates the translate plugin backed by a single custom Google Client (convenience for tests).
func NewWithClient(copyText func(string) error, client *Client) *Feature {
	if client == nil {
		client = NewClient("", nil)
	}
	return NewWithOptions(Options{
		CopyText:          copyText,
		Providers:         []Provider{client},
		DefaultProviderID: client.ID(),
	})
}

// NewWithEndpoint creates the translate plugin targeting a custom Google endpoint (convenience for tests).
func NewWithEndpoint(copyText func(string) error, endpoint string, httpClient *http.Client) *Feature {
	return NewWithClient(copyText, NewClient(endpoint, httpClient))
}

// Meta describes the translate plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "翻译",
		Description: "中英互译与自动语言检测（支持 Google / 有道）",
		Version:     version.Current,
		Keywords:    []string{"翻译", "英译中", "中译英", "有道", "谷歌翻译", "translate", "translation", "trans", "fy", "fanyi", "google", "youdao"},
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

// Providers returns all registered translation providers in display order.
func (f *Feature) Providers() []Provider {
	return slices.Clone(f.providers)
}

// ActiveProviderID returns the ID of the currently selected default translation provider.
func (f *Feature) ActiveProviderID() string {
	f.mu.RLock()
	defer f.mu.RUnlock()
	return f.activeProviderID
}

// ActiveProvider returns the currently selected translation provider.
func (f *Feature) ActiveProvider() Provider {
	id := f.ActiveProviderID()
	for _, p := range f.providers {
		if p.ID() == id {
			return p
		}
	}
	if len(f.providers) > 0 {
		return f.providers[0]
	}
	return nil
}

// SetProvider switches the active translation provider and notifies the persistence hook.
func (f *Feature) SetProvider(id string) bool {
	normalized := strings.ToLower(strings.TrimSpace(id))
	if !slices.ContainsFunc(f.providers, func(p Provider) bool { return p.ID() == normalized }) {
		return false
	}
	f.mu.Lock()
	changed := f.activeProviderID != normalized
	f.activeProviderID = normalized
	f.mu.Unlock()
	if changed && f.onSelectProvider != nil {
		f.onSelectProvider(normalized)
	}
	return true
}

// Translate performs a translation request through the currently active provider.
func (f *Feature) Translate(ctx context.Context, text string, mode DirectionMode) (Response, error) {
	p := f.ActiveProvider()
	if p == nil {
		return Response{}, errors.New("未配置可用翻译源")
	}
	return p.Translate(ctx, text, mode)
}

// TranslateWith performs a translation request through a specific provider ID.
func (f *Feature) TranslateWith(ctx context.Context, providerID, text string, mode DirectionMode) (Response, error) {
	for _, p := range f.providers {
		if p.ID() == providerID {
			return p.Translate(ctx, text, mode)
		}
	}
	return f.Translate(ctx, text, mode)
}

// MatchInput recognizes English or Chinese text entered/pasted on the home launcher
// and proposes entering the translate panel with the content prefilled using the active provider.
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

	providerLabel := "翻译"
	if p := f.ActiveProvider(); p != nil {
		providerLabel = p.Name() + "翻译"
	}

	return []feature.Result{{
		ID:        FeatureID + ":ctx:translate",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "翻译：" + preview,
		Subtitle:  dir + " · " + providerLabel,
		Meta:      providerLabel,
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
	// Skip URLs, local paths, hex colors, and percent-encoded strings handled by dedicated tools/actions.
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "file://") {
		return false
	}
	if !strings.ContainsAny(trimmed, " \t\n") {
		if strings.HasPrefix(trimmed, "~/") || strings.HasPrefix(trimmed, "/") {
			return false
		}
		if strings.HasPrefix(trimmed, "#") && (len(trimmed) == 4 || len(trimmed) == 7 || len(trimmed) == 9) {
			return false
		}
		if strings.Contains(trimmed, "%") {
			return false
		}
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
