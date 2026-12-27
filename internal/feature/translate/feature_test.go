package translatefeature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func waitForCondition(t *testing.T, tt *ui.Tester, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
}

func newTestHTTPClient(h http.Handler, timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			type res struct {
				resp *http.Response
			}
			ch := make(chan res, 1)
			go func() {
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				ch <- res{resp: rec.Result()}
			}()
			select {
			case <-req.Context().Done():
				return nil, req.Context().Err()
			case r := <-ch:
				return r.resp, nil
			}
		}),
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}

func TestGoogleClientRequestParsingAndDirections(t *testing.T) {
	const input = "Hello, C++ & Go? #世界=100%"
	var gotSL, gotTL, gotQ string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "clients5.google.com" || r.URL.Path != "/translate_a/t" {
			t.Errorf("unexpected Google request: %s %s", r.Method, r.URL)
		}
		query := r.URL.Query()
		gotSL, gotTL, gotQ = query.Get("sl"), query.Get("tl"), query.Get("q")
		if len(query) != 4 || query.Get("client") != "dict-chrome-ex" || gotQ == "" {
			t.Errorf("unexpected query: %v", query)
		}
		if gotSL != "auto" {
			_, _ = w.Write([]byte(`["ok"]`))
			return
		}
		_, _ = w.Write([]byte(`[["你好，","en"],["世界！","en"]]`))
	})
	client := NewClient("", newTestHTTPClient(handler, 2*time.Second))
	resp, err := client.Translate(context.Background(), input, ModeAuto)
	if err != nil || gotSL != "auto" || gotTL != "zh-CN" || gotQ != input {
		t.Fatalf("English auto direction: %s/%s, q=%q, err=%v", gotSL, gotTL, gotQ, err)
	}
	if resp.Translated != "你好，世界！" || resp.DetectedLang != "en" {
		t.Fatalf("unexpected response: %+v", resp)
	}

	// Auto mode on Chinese text -> sl=auto, tl=en.
	if _, err := client.Translate(context.Background(), "早上好，今天天气不错", ModeAuto); err != nil {
		t.Fatalf("Translate ZH->EN auto failed: %v", err)
	}
	if gotSL != "auto" || gotTL != "en" {
		t.Fatalf("Chinese auto direction got sl=%q tl=%q, want auto/en", gotSL, gotTL)
	}

	// Explicit ModeEnToZh & ModeZhToEn.
	if _, err := client.Translate(context.Background(), "测试", ModeEnToZh); err != nil {
		t.Fatal(err)
	}
	if gotSL != "en" || gotTL != "zh-CN" {
		t.Fatalf("ModeEnToZh got sl=%q tl=%q", gotSL, gotTL)
	}
	if _, err := client.Translate(context.Background(), "test", ModeZhToEn); err != nil {
		t.Fatal(err)
	}
	if gotSL != "zh-CN" || gotTL != "en" {
		t.Fatalf("ModeZhToEn got sl=%q tl=%q", gotSL, gotTL)
	}
}

func TestParseGoogleResponse(t *testing.T) {
	for _, test := range []struct{ body, text, lang string }{
		{`[["你好","en"]]`, "你好", "en"},
		{`["Hello world"]`, "Hello world", ""},
		{`[["Hello ","zh-CN"],["world!","zh-CN"]]`, "Hello world!", "zh-CN"},
		{`[[["你好，","Hello, ",null,null,1],["世界！","world!",null,null,1]],null,"en"]`, "你好，世界！", "en"},
	} {
		translated, lang, err := parseGoogleResponse([]byte(test.body))
		if err != nil || translated != test.text || lang != test.lang {
			t.Errorf("parse %s: got %q, %q, %v", test.body, translated, lang, err)
		}
	}
}

func TestGoogleClientErrorToleranceAndTimeout(t *testing.T) {
	// Malformed JSON and empty segments must fail gracefully without panicking.
	for _, body := range []string{"not-json", "[]", "[null]", `[[[null,"x"]]]`, `{}`, `[[" ","en"]]`, `[[null,"en"]]`} {
		if _, _, err := parseGoogleResponse([]byte(body)); err == nil {
			t.Fatalf("expected parse error for %q", body)
		}
	}

	// HTTP 429 rate-limit error.
	c429 := NewClient("https://translate.test/429", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}), 2*time.Second))
	if _, err := c429.Translate(context.Background(), "hello", ModeAuto); err == nil || !strings.Contains(err.Error(), "429") || !strings.Contains(err.Error(), "请求过于频繁，请稍后重试") {
		t.Fatalf("expected 429 error, got %v", err)
	}

	// Timeout error.
	cSlow := NewClient("https://translate.test/slow", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(300 * time.Millisecond):
			_, _ = w.Write([]byte(`[[["ok","ok"]],null,"en"]`))
		case <-r.Context().Done():
		}
	}), 40*time.Millisecond))
	if _, err := cSlow.Translate(context.Background(), "hello", ModeAuto); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestTranslateContextMatcherRules(t *testing.T) {
	f := New(nil)

	// English sentence suggests EN -> ZH with preview.
	enMatches := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "Good morning, how are you?"})
	if len(enMatches) != 1 || !strings.HasPrefix(enMatches[0].Title, "翻译：") || !strings.Contains(enMatches[0].Subtitle, "英文 → 中文") {
		t.Fatalf("unexpected EN context match: %+v", enMatches)
	}

	// Chinese sentence suggests ZH -> EN.
	zhMatches := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "今天的工作进展顺利"})
	if len(zhMatches) != 1 || !strings.Contains(zhMatches[0].Subtitle, "中文 → 英文") {
		t.Fatalf("unexpected ZH context match: %+v", zhMatches)
	}

	// Ignore URLs, pure timestamps, images, and the exact keyword "翻译".
	for _, payload := range []feature.InputPayload{
		{Kind: feature.InputText, Text: "https://example.com/a"},
		{Kind: feature.InputText, Text: "1798331400"},
		{Kind: feature.InputText, Text: "翻译"},
		{Kind: feature.InputText, Text: "a"},
		{Kind: feature.InputImage, ImageData: []byte{1, 2, 3}},
	} {
		if got := f.MatchInput(payload); len(got) != 0 {
			t.Fatalf("expected no translate suggestion for %+v, got %+v", payload, got)
		}
	}
}

func TestTranslateCustomViewInteractiveAndRetry(t *testing.T) {
	var calls atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		q := r.URL.Query()
		if n == 1 {
			// Fail first call to verify error UI + Retry button.
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if q.Get("tl") == "en" {
			_, _ = w.Write([]byte(`[[["Good morning","早上好"]],null,"zh-CN"]`))
			return
		}
		_, _ = w.Write([]byte(`[[["你好世界","hello world"]],null,"en"]`))
	})

	var copied []string
	f := NewWithEndpoint(func(s string) error {
		copied = append(copied, s)
		return nil
	}, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	f.debounceDelay = 0

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{
				Kind: feature.InputText,
				Text: "hello world",
			},
		})
	}, 680, 380)

	// Initial auto-translate triggers and hits first-call 502 error.
	waitForCondition(t, tt, func() bool { return tt.HasText("HTTP 502") && tt.HasText("重试") }, "error banner and retry button")

	// Clicking Retry succeeds and shows translated result.
	if err := tt.Click("重试翻译"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	waitForCondition(t, tt, func() bool { return tt.HasText("你好世界") }, "translated text 你好世界")

	// Copy result invokes callback and shows feedback.
	if err := tt.Click("复制译文"); err != nil {
		t.Fatalf("click copy: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "你好世界" || !tt.HasText("已复制") {
		t.Fatalf("copy result failed: copied=%v texts=%q", copied, tt.Texts())
	}

	// Switching direction to 中 → 英 re-translates immediately.
	if err := tt.Click("中 → 英"); err != nil {
		t.Fatalf("switch direction: %v", err)
	}
	waitForCondition(t, tt, func() bool { return tt.HasText("Good morning") }, "re-translated Good morning")

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestYoudaoProviderRequestParsingAndErrors(t *testing.T) {
	var gotDoctype, gotType, gotI string
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		gotDoctype = q.Get("doctype")
		gotType = q.Get("type")
		gotI = q.Get("i")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"type": "EN2ZH_CN",
			"errorCode": 0,
			"translateResult": [
				[{"src":"Hello, ","tgt":"你好，"},{"src":"world!","tgt":"世界！"}],
				[{"src":"Second line.","tgt":"第二行。"}]
			]
		}`))
	})

	yd := NewYoudaoProvider("https://youdao.test/translate", newTestHTTPClient(handler, 2*time.Second))
	resp, err := yd.Translate(context.Background(), "Hello, world!\nSecond line.", ModeAuto)
	if err != nil {
		t.Fatalf("Youdao EN->ZH failed: %v", err)
	}
	if gotDoctype != "json" || gotType != "EN2ZH_CN" || !strings.Contains(gotI, "Hello") {
		t.Fatalf("unexpected youdao query: doctype=%q type=%q i=%q", gotDoctype, gotType, gotI)
	}
	if resp.Translated != "你好，世界！\n第二行。" || resp.DetectedLang != "en" || resp.ProviderID != ProviderYoudao {
		t.Fatalf("unexpected youdao response: %+v", resp)
	}

	// Chinese auto direction -> ZH_CN2EN.
	if _, err := yd.Translate(context.Background(), "早上好，世界", ModeAuto); err != nil {
		t.Fatal(err)
	}
	if gotType != "ZH_CN2EN" {
		t.Fatalf("Chinese auto youdao type = %q, want ZH_CN2EN", gotType)
	}

	// Fallback `translation` array variant parses cleanly.
	if txt, _, err := parseYoudaoResponse([]byte(`{"errorCode":0,"translation":["备用译文"]}`)); err != nil || txt != "备用译文" {
		t.Fatalf("fallback translation parse = (%q, %v)", txt, err)
	}

	// Non-zero errorCode, malformed JSON, HTTP 429, timeout all carry "有道翻译" attribution.
	if _, _, err := parseYoudaoResponse([]byte(`{"errorCode":40}`)); err == nil || !strings.Contains(err.Error(), "有道翻译") {
		t.Fatalf("expected youdao errorCode message, got %v", err)
	}
	if _, _, err := parseYoudaoResponse([]byte(`not-json`)); err == nil || !strings.Contains(err.Error(), "有道翻译") {
		t.Fatalf("expected youdao parse error, got %v", err)
	}

	yd429 := NewYoudaoProvider("https://youdao.test/429", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}), 2*time.Second))
	if _, err := yd429.Translate(context.Background(), "hello", ModeAuto); err == nil || !strings.Contains(err.Error(), "有道翻译") || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected youdao 429 error, got %v", err)
	}

	ydSlow := NewYoudaoProvider("https://youdao.test/slow", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(250 * time.Millisecond):
			_, _ = w.Write([]byte(`{"errorCode":0,"translation":["ok"]}`))
		case <-r.Context().Done():
		}
	}), 40*time.Millisecond))
	if _, err := ydSlow.Translate(context.Background(), "hello", ModeAuto); err == nil || !strings.Contains(err.Error(), "有道翻译") || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected youdao timeout error, got %v", err)
	}
}

func TestMultiProviderSwitchPersistenceAndErrorAttribution(t *testing.T) {
	googleProv := NewClient("https://google.test/single", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}), 2*time.Second))

	youdaoProv := NewYoudaoProvider("https://youdao.test/translate", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":"EN2ZH_CN","errorCode":0,"translateResult":[[{"src":"fast tool","tgt":"高效工具"}]]}`))
	}), 2*time.Second))

	var persisted []string
	f := NewWithOptions(Options{
		Providers:         []Provider{googleProv, youdaoProv},
		DefaultProviderID: ProviderGoogle,
		OnSelectProvider: func(id string) {
			persisted = append(persisted, id)
		},
		DebounceDelay: time.Millisecond,
	})

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "fast tool"},
		})
	}, 680, 380)

	// Google fails first with explicit Google attribution.
	waitForCondition(t, tt, func() bool {
		return tt.HasText("Google 翻译") && tt.HasText("HTTP 502")
	}, "Google provider error attribution")

	// Switching to 有道 persists choice and immediately translates via Youdao.
	if err := tt.Click("有道"); err != nil {
		t.Fatalf("switch to 有道: %v", err)
	}
	waitForCondition(t, tt, func() bool {
		return tt.HasText("高效工具") && tt.HasText("译文 · 有道")
	}, "Youdao translation after provider switch")
	if len(persisted) != 1 || persisted[0] != ProviderYoudao || f.ActiveProviderID() != ProviderYoudao {
		t.Fatalf("persisted=%v active=%q, want [youdao]", persisted, f.ActiveProviderID())
	}

	// Re-mounting the view (simulating reopen) starts with 有道 as default and translates directly.
	tt2 := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "fast tool"},
		})
	}, 680, 380)
	waitForCondition(t, tt2, func() bool {
		return tt2.HasText("高效工具") && tt2.HasText("译文 · 有道")
	}, "Youdao active by default on reopen")

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked: %v", u)
	}
	if u := tt2.Untracked(); len(u) > 0 {
		t.Errorf("tt2 untracked: %v", u)
	}
}
