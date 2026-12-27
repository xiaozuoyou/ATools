package appview

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	translatefeature "atools/internal/feature/translate"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (fn rtFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func newRecorderClient(h http.Handler) *http.Client {
	return &http.Client{
		Timeout: 2 * time.Second,
		Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}
}

func waitText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(text) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %q; texts=%q", text, tt.Texts())
}

func TestTranslateContextInjectionAndEnablement(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	googleClient := newRecorderClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("tl") == "en" {
			_, _ = w.Write([]byte(`[[["Hello world","你好世界"]],null,"zh-CN"]`))
			return
		}
		_, _ = w.Write([]byte(`[[["人工智能","artificial intelligence"]],null,"en"]`))
	}))

	youdaoClient := newRecorderClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":"EN2ZH_CN","errorCode":0,"translateResult":[[{"src":"artificial intelligence","tgt":"人工智能（有道）"}]]}`))
	}))

	var copied []string
	buildPanel := func(loadedCfg config.Config, initialEnabled []string) *Panel {
		reg := feature.NewRegistry()
		reg.SetMarketVersion("v26.1227.1")
		var panel *Panel
		reg.Register(translatefeature.NewWithOptions(translatefeature.Options{
			CopyText: func(s string) error {
				copied = append(copied, s)
				return nil
			},
			Providers: []translatefeature.Provider{
				translatefeature.NewClient("https://google.test/single", googleClient),
				translatefeature.NewYoudaoProvider("https://youdao.test/translate", youdaoClient),
			},
			DefaultProviderID: loadedCfg.TranslateProvider,
			OnSelectProvider: func(id string) {
				cfg.TranslateProvider = id
				_ = config.Save(dir, cfg)
				if panel != nil {
					panel.Refresh()
				}
			},
		}))
		panel = NewPanel(Options{
			Registry:       reg,
			InitialEnabled: initialEnabled,
		})
		return panel
	}

	// Disabled translate plugin must NOT suggest translations on home screen.
	panel := buildPanel(cfg, []string{})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("artificial intelligence")
	tt.Frame()
	if tt.HasText("翻译：artificial intelligence") {
		t.Fatalf("disabled translate plugin must not suggest translation: %q", tt.Texts())
	}

	// Enable translate via Plugin Market and verify default Google suggestion -> auto translate -> copy.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("添加 翻译"); err != nil {
		t.Fatalf("enable 翻译 in market: %v", err)
	}
	tt.Frame()
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("artificial intelligence")
	tt.Frame()
	if !tt.HasText("翻译：artificial intelligence") || !tt.HasText("Google翻译") {
		t.Fatalf("expected default Google translate suggestion: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEnter)
	waitText(t, tt, "人工智能")

	if err := tt.Click("复制译文"); err != nil {
		t.Fatalf("click 复制译文: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "人工智能" {
		t.Fatalf("copied = %v, want [人工智能]", copied)
	}

	// Switch provider to 有道 inside panel -> re-translates via Youdao and persists to config.json.
	if err := tt.Click("有道"); err != nil {
		t.Fatalf("click 有道 provider: %v", err)
	}
	waitText(t, tt, "人工智能（有道）")

	// Simulate app restart by reloading config.json and creating a fresh Panel.
	reloadedCfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if reloadedCfg.TranslateProvider != translatefeature.ProviderYoudao {
		t.Fatalf("reloaded TranslateProvider = %q, want youdao", reloadedCfg.TranslateProvider)
	}

	panel2 := buildPanel(reloadedCfg, []string{"translate"})
	tt2 := ui.NewTester(panel2.View, PanelWidth, PanelHeight)
	if err := tt2.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt2.Type("artificial intelligence")
	tt2.Frame()
	if !tt2.HasText("有道翻译") {
		t.Fatalf("home suggestion after restart should use persisted 有道翻译: %q", tt2.Texts())
	}
	tt2.Key(0, ui.KeyEnter)
	waitText(t, tt2, "人工智能（有道）")

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if u := tt2.Untracked(); len(u) > 0 {
		t.Errorf("tt2 untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
	if st := tt2.StaticEffects(); len(st) > 0 {
		t.Errorf("tt2 static effects: %v", st)
	}
}
