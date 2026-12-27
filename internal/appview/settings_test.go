package appview

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	settingsfeature "atools/internal/feature/settings"
)

type settingsStubFeature struct {
	meta feature.Metadata
}

func (s *settingsStubFeature) Meta() feature.Metadata                 { return s.meta }
func (s *settingsStubFeature) Match(string) []feature.Result          { return nil }
func (s *settingsStubFeature) MatchScoped(string) []feature.Result    { return nil }

func TestSettingsHomeTileMarketExclusionAndNavigation(t *testing.T) {
	reg := feature.NewRegistry()
	reg.Register(&settingsStubFeature{
		meta: feature.Metadata{ID: "clipboard", Name: "剪贴板", Keywords: []string{"clip"}},
	})
	reg.Register(&settingsStubFeature{
		meta: feature.Metadata{ID: "translate", Name: "翻译", Keywords: []string{"fy"}},
	})

	state := settingsfeature.State{
		TriggerMode: config.TriggerDoubleCtrl,
		ProxyMode:   config.ProxyModeSystem,
		Version:     "v26.1227.1",
	}
	var panel *Panel
	reg.Register(settingsfeature.New(settingsfeature.Options{
		GetState: func() settingsfeature.State { return state },
		ApplyTrigger: func(mode, shortcut string) error {
			state.TriggerMode = mode
			state.TriggerShortcut = shortcut
			if panel != nil {
				panel.SetTriggerHint(config.TriggerDisplayLabel(mode, shortcut))
			}
			return nil
		},
		ApplyProxy: func(mode, addr string) (string, error) {
			state.ProxyMode = mode
			state.ProxyAddr = addr
			return addr, nil
		},
		SetOpenAtLogin: func(enabled bool) error {
			state.OpenAtLogin = enabled
			return nil
		},
	}))

	// 1. Settings is excluded from Plugin Market catalog even though registered.
	for _, entry := range reg.Catalog([]string{"clipboard"}, "") {
		if entry.Meta.ID == settingsfeature.FeatureID {
			t.Fatal("Settings should not appear in Plugin Market toggle catalog")
		}
	}

	panel = NewPanel(Options{
		Registry:       reg,
		TriggerHint:    "双击 Ctrl",
		InitialEnabled: []string{"clipboard"},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	// 2. Settings tile is pinned on home screen without needing Plugin Market enablement.
	texts := tt.Texts()
	if !slices.Contains(texts, "设置") {
		t.Fatalf("expected pinned 设置 tile on home screen, texts=%v", texts)
	}

	// 3. Searching "代理" finds Settings even though it is not in enabled_plugins.
	matches := reg.Search("", "代理", []string{"clipboard"})
	foundSettings := false
	for _, r := range matches {
		if r.FeatureID == settingsfeature.FeatureID {
			foundSettings = true
		}
	}
	if !foundSettings {
		t.Fatalf("expected search for 代理 to match Settings, got %+v", matches)
	}

	// 4. Enter Settings, switch trigger, verify footer hint updates, and return home via ×.
	tt.Click("设置")
	if panel.activeFeature.Peek() != settingsfeature.FeatureID {
		t.Fatalf("activeFeature = %q, want %q", panel.activeFeature.Peek(), settingsfeature.FeatureID)
	}
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "全局唤醒快捷键") || !strings.Contains(joined, "v26.1227.1") {
		t.Fatalf("Settings view did not render expected controls:\n%s", joined)
	}

	tt.Click("Option")
	if got := panel.triggerHint.Peek(); got != "双击 Option" {
		t.Fatalf("panel triggerHint = %q, want 双击 Option", got)
	}

	tt.Click("返回首页")
	if panel.activeFeature.Peek() != "" {
		t.Fatalf("expected return to home screen, activeFeature=%q", panel.activeFeature.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reactive reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
}
