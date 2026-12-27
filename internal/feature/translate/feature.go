package translatefeature

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"atools/internal/async"
	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/version"
)

const (
	FeatureID = "translate"
)

type Options struct {
	CopyText         func(string) error
	GetProxySettings func() ProxySettings
	PlayAudio        func(context.Context, []byte) error
	TTSEndpoint      string
}

type Feature struct {
	copyText      func(string) error
	client        *Client
	playAudio     func(context.Context, []byte) error
	debounceDelay time.Duration

	speechMu     sync.Mutex
	speechRunner *async.Runner
	speechReset  func()
}

var (
	_ feature.ContextMatcher    = (*Feature)(nil)
	_ feature.CustomViewFeature = (*Feature)(nil)
)

// New creates the built-in translate plugin.
func New(copyText func(string) error) *Feature {
	return NewWithOptions(Options{CopyText: copyText})
}

func NewWithOptions(opts Options) *Feature {
	f := NewWithEndpoint(opts.CopyText, "", newHTTPClientWithProxy(opts.GetProxySettings))
	if opts.PlayAudio != nil {
		f.playAudio = opts.PlayAudio
	}
	if strings.TrimSpace(opts.TTSEndpoint) != "" {
		f.client.SetTTSEndpoint(opts.TTSEndpoint)
	}
	return f
}

func NewWithEndpoint(copyText func(string) error, endpoint string, httpClient *http.Client) *Feature {
	return &Feature{
		copyText:      copyText,
		client:        NewClient(endpoint, httpClient),
		playAudio:     playMP3Audio,
		debounceDelay: 450 * time.Millisecond,
	}
}

// StopSpeech cancels any active TTS request or audio playback immediately.
func (f *Feature) StopSpeech() {
	if f == nil {
		return
	}
	f.speechMu.Lock()
	runner := f.speechRunner
	reset := f.speechReset
	f.speechMu.Unlock()

	if runner != nil {
		runner.Cancel()
	}
	if reset != nil {
		reset()
	}
}

func (f *Feature) setSpeechController(runner *async.Runner, reset func()) {
	f.speechMu.Lock()
	prevRunner := f.speechRunner
	prevReset := f.speechReset
	f.speechRunner = runner
	f.speechReset = reset
	f.speechMu.Unlock()

	if prevRunner != nil && prevRunner != runner {
		prevRunner.Cancel()
	}
	if prevReset != nil {
		prevReset()
	}
}

func (f *Feature) clearSpeechController(runner *async.Runner) {
	f.speechMu.Lock()
	if f.speechRunner == runner {
		f.speechRunner = nil
		f.speechReset = nil
	}
	f.speechMu.Unlock()
}

func (f *Feature) speakText(ctx context.Context, text, lang string, onPlaying func()) error {
	play := f.playAudio
	if play == nil {
		play = playMP3Audio
	}
	return speakChunks(ctx, f.client.FetchTTS, play, text, lang, onPlaying)
}

// Meta describes the translate plugin for the home grid and Plugin Market.
func (f *Feature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          FeatureID,
		Name:        "翻译",
		Description: "中英互译与自动语言检测（Google）",
		Version:     version.Current,
		Keywords:    []string{"翻译", "英译中", "中译英", "谷歌翻译", "translate", "translation", "trans", "fy", "fanyi", "google"},
		Placeholder: "输入或粘贴待翻译文本",
		IconPNG:     icons.PNG("translate"),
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

	const googleLabel = "Google翻译"

	return []feature.Result{{
		ID:        FeatureID + ":ctx:translate",
		FeatureID: FeatureID,
		Kind:      feature.ResultEnter,
		Title:     "翻译：" + preview,
		Subtitle:  dir + " · " + googleLabel,
		Meta:      googleLabel,
		IconPNG:   icons.PNG("translate"),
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
