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
	defer tt.Close()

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

func TestTranslatePasteSubmitAndScroll(t *testing.T) {
	source := strings.Repeat("Hello world\n", 80) + "End"
	handler := http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		if request.URL.Query().Get("q") != source {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		_, _ = w.Write([]byte("[[[\"" + strings.Repeat("你好世界\\n", 80) + "结束\",\"\"]],null,\"en\"]"))
	})
	tool := NewWithEndpoint(nil, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	tool.debounceDelay = time.Hour
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{}) }, 680, 300)
	defer tt.Close()
	if err := tt.Focus("原文输入"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboard(source)
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Key(ui.Cmd, ui.KeyEnter)
	waitForCondition(t, tt, func() bool { return tt.HasText("结束") }, "Cmd+Enter with pasted text")
	left, _ := tt.Find("原文输入")
	right, _ := tt.Find("译文区域")
	result, _ := tt.Find("译文结果")
	caret, active := tt.TextCaret()
	tt.Scroll(ui.Point{X: left.X + left.W/2, Y: left.Y + left.H/2}, 0, -60)
	moved, _ := tt.TextCaret()
	if !active || moved.Y <= caret.Y {
		t.Errorf("source did not scroll: caret %v -> %v", caret, moved)
	}
	if after, _ := tt.Find("译文结果"); after.Y != result.Y {
		t.Error("scrolling the source moved the translation")
	}
	tt.Scroll(ui.Point{X: right.X + right.W/2, Y: right.Y + right.H/2}, 0, 60)
	if after, _ := tt.Find("译文结果"); after.Y >= result.Y {
		t.Errorf("translation did not scroll: %v -> %v", result, after)
	}
	if err := tt.Click("清空原文"); err != nil || tt.HasText("结束") {
		t.Fatalf("clear failed: %v", err)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestTranslateSupersedingRequestCancelsPrevious(t *testing.T) {
	firstStarted := make(chan struct{}, 1)
	firstCanceled := make(chan struct{}, 1)
	var calls atomic.Int32
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			firstStarted <- struct{}{}
			<-r.Context().Done()
			firstCanceled <- struct{}{}
			return
		}
		_, _ = w.Write([]byte(`[["最新译文","en"]]`))
	})
	tool := NewWithEndpoint(nil, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	tool.debounceDelay = 0
	tt := ui.NewTester(func() {
		tool.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "hello"},
		})
	}, 680, 320)
	defer tt.Close()

	// Pump frames so c.After(0, ...) fires the initial request.
	deadline := time.Now().Add(3 * time.Second)
	for {
		tt.Frame()
		select {
		case <-firstStarted:
			goto started
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("first translation request did not start")
		}
		time.Sleep(5 * time.Millisecond)
	}
started:
	if err := tt.Click("英 → 中"); err != nil {
		t.Fatalf("switch direction: %v", err)
	}
	select {
	case <-firstCanceled:
	case <-time.After(3 * time.Second):
		t.Fatal("first in-flight request was not canceled by superseding request")
	}
	waitForCondition(t, tt, func() bool { return tt.HasText("最新译文") }, "superseding translation")
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}
