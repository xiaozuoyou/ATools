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
	googleClient := newRecorderClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("tl") == "en" {
			_, _ = w.Write([]byte(`[[["Hello world","你好世界"]],null,"zh-CN"]`))
			return
		}
		_, _ = w.Write([]byte(`[[["人工智能","artificial intelligence"]],null,"en"]`))
	}))

	var copied []string
	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(translatefeature.NewWithEndpoint(func(s string) error {
		copied = append(copied, s)
		return nil
	}, "https://google.test/single", googleClient))
	panel := NewPanel(Options{Registry: reg, InitialEnabled: []string{}})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()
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

	for _, size := range []ui.Size{{Width: PanelWidth, Height: PanelHeight}, {Width: 1040, Height: 680}, {Width: PanelMinWidth, Height: PanelMinHeight}} {
		tt.Resize(size.Width, size.Height)
		tt.Frame()
		left, inputOK := tt.Find("原文输入")
		right, outputOK := tt.Find("译文区域")
		if !inputOK || !outputOK || left.X+left.W >= right.X || right.X+right.W > size.Width ||
			left.W != right.W || left.Y != right.Y || left.H != right.H || left.Y+left.H > size.Height ||
			left.W < size.Width/3 || left.H < size.Height/3 {
			t.Fatalf("panel %v: input=%v output=%v", size, left, right)
		}
	}

	if err := tt.Click("复制译文"); err != nil {
		t.Fatalf("click 复制译文: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "人工智能" {
		t.Fatalf("copied = %v, want [人工智能]", copied)
	}

	if !tt.HasText("译文 · Google") {
		t.Fatalf("missing Google result title: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}

}
