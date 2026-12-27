package appview

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	translatefeature "atools/internal/feature/translate"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (fn rtFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestTranslateContextInjectionAndEnablement(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("tl") == "en" {
			_, _ = w.Write([]byte(`[[["Hello world","你好世界"]],null,"zh-CN"]`))
			return
		}
		_, _ = w.Write([]byte(`[[["人工智能","artificial intelligence"]],null,"en"]`))
	})
	httpClient := &http.Client{
		Timeout: 2 * time.Second,
		Transport: rtFunc(func(req *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec.Result(), nil
		}),
	}

	var copied []string
	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(translatefeature.NewWithEndpoint(func(s string) error {
		copied = append(copied, s)
		return nil
	}, "https://translate.test/single", httpClient))

	// Disabled translate plugin must NOT suggest translations on home screen.
	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("artificial intelligence")
	tt.Frame()
	if tt.HasText("翻译：artificial intelligence") {
		t.Fatalf("disabled translate plugin must not suggest translation: %q", tt.Texts())
	}

	// Enable translate via Plugin Market and verify contextual suggestion -> auto translate -> copy.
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
	if !tt.HasText("翻译：artificial intelligence") || !tt.HasText("英文 → 中文") {
		t.Fatalf("expected translate context suggestion: %q", tt.Texts())
	}

	// Press Enter -> enters translate panel, prefills source text, and auto-translates.
	tt.Key(0, ui.KeyEnter)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText("人工智能") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !tt.HasText("翻译") || !tt.HasText("人工智能") {
		t.Fatalf("expected auto-translated text 人工智能: %q", tt.Texts())
	}

	if err := tt.Click("复制译文"); err != nil {
		t.Fatalf("click 复制译文: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "人工智能" {
		t.Fatalf("copied = %v, want [人工智能]", copied)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
