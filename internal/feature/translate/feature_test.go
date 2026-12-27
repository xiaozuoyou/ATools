package translatefeature

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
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

func TestTranslateTTSViewInteractionsAndStop(t *testing.T) {
	var ttsMu sync.Mutex
	type ttsCall struct {
		lang string
		text string
	}
	var ttsCalls []ttsCall
	var failTTS atomic.Bool

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tts" {
			if failTTS.Load() {
				w.WriteHeader(http.StatusBadGateway)
				return
			}
			q := r.URL.Query()
			ttsMu.Lock()
			ttsCalls = append(ttsCalls, ttsCall{lang: q.Get("tl"), text: q.Get("q")})
			ttsMu.Unlock()
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-audio:" + q.Get("tl")))
			return
		}
		q := r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(q.Get("q"), "bonjour") {
			_, _ = w.Write([]byte(`[[["你好","bonjour"]],null,"fr"]`))
			return
		}
		_, _ = w.Write([]byte(`[[["你好世界","hello world"]],null,"en"]`))
	})

	type playEvent struct {
		started  chan struct{}
		canceled chan struct{}
		release  chan struct{}
	}
	var playMu sync.Mutex
	var activePlay *playEvent
	newPlay := func() *playEvent {
		ev := &playEvent{
			started:  make(chan struct{}),
			canceled: make(chan struct{}),
			release:  make(chan struct{}),
		}
		playMu.Lock()
		activePlay = ev
		playMu.Unlock()
		return ev
	}

	var playCount atomic.Int32
	f := NewWithEndpoint(nil, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	f.client.SetTTSEndpoint("https://translate.test/tts")
	f.debounceDelay = 0
	f.playAudio = func(ctx context.Context, _ []byte) error {
		playCount.Add(1)
		ev := newPlay()
		close(ev.started)
		select {
		case <-ctx.Done():
			close(ev.canceled)
			return ctx.Err()
		case <-ev.release:
			return nil
		}
	}

	tt := ui.NewTester(func() { f.RenderView(feature.ViewHost{}) }, 680, 360)
	defer tt.Close()

	// Empty state: speech icon buttons are disabled, accessible, and clicking must not invoke TTS.
	if node, ok := tt.AccessNamed("朗读原文"); !ok || node.Role != ui.RoleButton {
		t.Fatalf("expected accessible 朗读原文 button, got %+v (%v)", node, ok)
	}
	if node, ok := tt.AccessNamed("朗读译文"); !ok || node.Role != ui.RoleButton {
		t.Fatalf("expected accessible 朗读译文 button, got %+v (%v)", node, ok)
	}
	texts := tt.Texts()
	if slices.Contains(texts, "朗读") || slices.Contains(texts, "停止") || slices.Contains(texts, "加载中…") {
		t.Fatalf("speech button must not render text labels; texts=%q", texts)
	}
	_ = tt.Click("朗读原文")
	_ = tt.Click("朗读译文")
	tt.Frame()
	if playCount.Load() != 0 {
		t.Fatalf("empty text must not start TTS, playCount=%d", playCount.Load())
	}

	// Type English text and wait for translation.
	if err := tt.Focus("原文输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello world")
	waitForCondition(t, tt, func() bool { return tt.HasText("你好世界") }, "translated text 你好世界")

	// Click 朗读原文 -> starts playback with detectedLang "en" and switches label to "停止朗读原文".
	if err := tt.Click("朗读原文"); err != nil {
		t.Fatalf("click 朗读原文: %v", err)
	}
	// 播放 goroutine 与 UI 标签更新存在竞态：标签可能在 playAudio 启动前就位，
	// 必须同时等待 activePlay 非空，避免在慢速/无头平台上拿到 nil。
	waitForCondition(t, tt, func() bool {
		_, ok := tt.AccessNamed("停止朗读原文")
		playMu.Lock()
		started := activePlay != nil
		playMu.Unlock()
		return ok && started
	}, "source playback active")
	playMu.Lock()
	firstPlay := activePlay
	playMu.Unlock()
	if firstPlay == nil {
		t.Fatal("firstPlay not started")
	}
	<-firstPlay.started

	// Switch to 朗读译文 -> cancels first playback and starts target playback ("zh-CN").
	if err := tt.Click("朗读译文"); err != nil {
		t.Fatalf("click 朗读译文: %v", err)
	}
	select {
	case <-firstPlay.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("switching to target did not cancel source playback")
	}
	waitForCondition(t, tt, func() bool {
		_, ok := tt.AccessNamed("停止朗读译文")
		return playCount.Load() == 2 && ok
	}, "target playback active")
	playMu.Lock()
	secondPlay := activePlay
	playMu.Unlock()
	<-secondPlay.started

	// Clicking 停止朗读译文 stops playback and restores "朗读译文".
	if err := tt.Click("停止朗读译文"); err != nil {
		t.Fatalf("click 停止朗读译文 to stop: %v", err)
	}
	select {
	case <-secondPlay.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("clicking active 停止朗读译文 did not stop playback")
	}
	waitForCondition(t, tt, func() bool {
		_, stopped := tt.AccessNamed("朗读译文")
		_, loading := tt.Find("译文朗读加载中")
		return stopped && !loading
	}, "playback stopped state")

	// Start source playback then clear text -> must cancel playback immediately.
	if err := tt.Click("朗读原文"); err != nil {
		t.Fatalf("click 朗读原文 again: %v", err)
	}
	waitForCondition(t, tt, func() bool {
		_, ok := tt.AccessNamed("停止朗读原文")
		return playCount.Load() == 3 && ok
	}, "third playback active")
	playMu.Lock()
	thirdPlay := activePlay
	playMu.Unlock()
	<-thirdPlay.started

	if err := tt.Click("清空原文"); err != nil {
		t.Fatalf("click 清空原文: %v", err)
	}
	select {
	case <-thirdPlay.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("clearing text did not cancel playback")
	}
	waitForCondition(t, tt, func() bool {
		_, ok := tt.AccessNamed("朗读原文")
		return ok
	}, "playback reset after clear")

	// Type French text -> detectedLang "fr" used for source TTS, and StopSpeech() cancels on window hide.
	if err := tt.Focus("原文输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("bonjour")
	waitForCondition(t, tt, func() bool { return tt.HasText("检测：法文") }, "french detected")

	if err := tt.Click("朗读原文"); err != nil {
		t.Fatalf("click 朗读原文 for French: %v", err)
	}
	waitForCondition(t, tt, func() bool {
		_, ok := tt.AccessNamed("停止朗读原文")
		return playCount.Load() == 4 && ok
	}, "fourth playback active")
	playMu.Lock()
	fourthPlay := activePlay
	playMu.Unlock()
	<-fourthPlay.started

	f.StopSpeech()
	select {
	case <-fourthPlay.canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("StopSpeech did not cancel playback")
	}
	waitForCondition(t, tt, func() bool {
		_, ok := tt.AccessNamed("朗读原文")
		return ok
	}, "playback reset after StopSpeech")

	// TTS HTTP failure displays speech error banner without triggering translation retry button.
	failTTS.Store(true)
	if err := tt.Click("朗读原文"); err != nil {
		t.Fatalf("click 朗读原文 on TTS error: %v", err)
	}
	waitForCondition(t, tt, func() bool { return tt.HasText("HTTP 502") }, "TTS HTTP 502 error")
	if tt.HasText("重试翻译") {
		t.Fatalf("TTS failure must not show translate retry button; texts=%q", tt.Texts())
	}

	ttsMu.Lock()
	gotCalls := append([]ttsCall(nil), ttsCalls...)
	ttsMu.Unlock()
	wantCalls := []ttsCall{
		{lang: "en", text: "hello world"},
		{lang: "zh-CN", text: "你好世界"},
		{lang: "en", text: "hello world"},
		{lang: "fr", text: "bonjour"},
	}
	if len(gotCalls) != len(wantCalls) {
		t.Fatalf("ttsCalls = %+v, want %+v", gotCalls, wantCalls)
	}
	for i := range wantCalls {
		if gotCalls[i] != wantCalls[i] {
			t.Fatalf("ttsCalls[%d] = %+v, want %+v", i, gotCalls[i], wantCalls[i])
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestTranslateTTSLoadingCancelAndManualDirection(t *testing.T) {
	fetchStarted := make(chan struct{}, 1)
	fetchCanceled := make(chan struct{}, 1)
	var ttsMu sync.Mutex
	var gotLangs []string

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tts" {
			lang := r.URL.Query().Get("tl")
			ttsMu.Lock()
			gotLangs = append(gotLangs, lang)
			count := len(gotLangs)
			ttsMu.Unlock()
			if count == 1 {
				fetchStarted <- struct{}{}
				<-r.Context().Done()
				fetchCanceled <- struct{}{}
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-ok"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("tl") == "en" {
			_, _ = w.Write([]byte(`[[["Good morning","早上好"]],null,"zh-CN"]`))
			return
		}
		_, _ = w.Write([]byte(`[[["早上好","Good morning"]],null,"en"]`))
	})

	playEntered := make(chan struct{}, 1)
	playCanceled := make(chan struct{}, 1)
	f := NewWithEndpoint(nil, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	f.client.SetTTSEndpoint("https://translate.test/tts")
	f.debounceDelay = 0
	f.playAudio = func(ctx context.Context, _ []byte) error {
		playEntered <- struct{}{}
		<-ctx.Done()
		playCanceled <- struct{}{}
		return ctx.Err()
	}

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "早上好"},
		})
	}, 680, 340)
	closed := false
	defer func() {
		if !closed {
			tt.Close()
		}
	}()

	waitForCondition(t, tt, func() bool { return tt.HasText("Good morning") }, "initial translation")

	// Click 朗读原文 while fetch hangs -> shows spinner and switches label to "停止朗读原文",
	// clicking again cancels in-flight HTTP fetch.
	if err := tt.Click("朗读原文"); err != nil {
		t.Fatalf("click 朗读原文: %v", err)
	}
	select {
	case <-fetchStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("TTS fetch did not start")
	}
	waitForCondition(t, tt, func() bool {
		_, spinner := tt.Find("原文朗读加载中")
		_, stopLabel := tt.AccessNamed("停止朗读原文")
		return spinner && stopLabel
	}, "loading feedback")

	if err := tt.Click("停止朗读原文"); err != nil {
		t.Fatalf("cancel loading 停止朗读原文: %v", err)
	}
	select {
	case <-fetchCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("clicking during loading did not cancel TTS HTTP request")
	}
	waitForCondition(t, tt, func() bool {
		_, spinner := tt.Find("原文朗读加载中")
		_, idleLabel := tt.AccessNamed("朗读原文")
		return !spinner && idleLabel
	}, "loading cleared after cancel")

	// Switch to manual 英 → 中 and speak target ("zh-CN"), then close tester (ui.OnCleanup) -> cancels playback.
	if err := tt.Click("英 → 中"); err != nil {
		t.Fatalf("switch to 英 → 中: %v", err)
	}
	waitForCondition(t, tt, func() bool { return tt.HasText("早上好") && tt.HasText("英文 → 中文") }, "manual 英 → 中 translation")

	if err := tt.Click("朗读译文"); err != nil {
		t.Fatalf("click 朗读译文: %v", err)
	}
	select {
	case <-playEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("target TTS playback did not start")
	}
	waitForCondition(t, tt, func() bool {
		_, spinner := tt.Find("译文朗读加载中")
		_, stopLabel := tt.AccessNamed("停止朗读译文")
		return !spinner && stopLabel
	}, "playing feedback")

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}

	tt.Close()
	closed = true
	select {
	case <-playCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("closing view did not cancel active TTS playback")
	}

	ttsMu.Lock()
	langs := append([]string(nil), gotLangs...)
	ttsMu.Unlock()
	if len(langs) != 2 || langs[0] != "zh-CN" || langs[1] != "zh-CN" {
		t.Fatalf("gotLangs = %v, want [zh-CN zh-CN]", langs)
	}
}

func TestTranslateSpeechIconStatesAndThemes(t *testing.T) {
	if u := speakerIdleIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("speakerIdleIcon unsupported SVG features: %v", u)
	}
	if u := speakerPlayingIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("speakerPlayingIcon unsupported SVG features: %v", u)
	}

	fetchStarted := make(chan struct{}, 1)
	releaseFetch := make(chan struct{})
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tts" {
			select {
			case fetchStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseFetch:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-ok"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[[["你好","hello"]],null,"en"]`))
	})

	playEntered := make(chan struct{}, 1)
	releasePlay := make(chan struct{})
	f := NewWithEndpoint(nil, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	f.client.SetTTSEndpoint("https://translate.test/tts")
	f.debounceDelay = 0
	f.playAudio = func(ctx context.Context, _ []byte) error {
		select {
		case playEntered <- struct{}{}:
		default:
		}
		select {
		case <-releasePlay:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	var uiCtx *ui.Context
	tt := ui.NewTester(func() {
		uiCtx = ui.Current()
		uiCtx.SetTheme(theme.LightTheme())
		f.RenderView(feature.ViewHost{})
	}, 680, 340)
	defer func() {
		close(releasePlay)
		tt.Close()
	}()
	tt.SetScale(2)

	regionPixels := func(label string) []byte {
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("element %q not found", label)
		}
		img := tt.Image()
		x0, y0 := int(r.X*2), int(r.Y*2)
		x1, y1 := int((r.X+r.W)*2), int((r.Y+r.H)*2)
		out := make([]byte, 0, (x1-x0)*(y1-y0)*4)
		for y := y0; y < y1; y++ {
			for x := x0; x < x1; x++ {
				c := img.RGBAAt(x, y)
				out = append(out, c.R, c.G, c.B, c.A)
			}
		}
		return out
	}

	// 1. Disabled state (empty source).
	tt.Frame()
	disabledPix := regionPixels("朗读原文")

	// 2. Idle state (non-empty source).
	if err := tt.Focus("原文输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello")
	waitForCondition(t, tt, func() bool { return tt.HasText("你好") }, "translation ready")
	idlePix := regionPixels("朗读原文")
	if string(disabledPix) == string(idlePix) {
		t.Fatal("disabled and idle speaker icon pixels must differ")
	}

	// Hover state changes pixels cleanly.
	if err := tt.Hover("朗读原文"); err != nil {
		t.Fatal(err)
	}
	hoverPix := regionPixels("朗读原文")
	if string(hoverPix) == string(idlePix) {
		t.Fatal("hover state must update speaker icon button appearance")
	}
	tt.MoveTo(ui.Point{X: 2, Y: 2})

	// 3. Loading state (spinner shown).
	if err := tt.Click("朗读原文"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-fetchStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("TTS fetch did not start")
	}
	waitForCondition(t, tt, func() bool {
		_, ok := tt.Find("原文朗读加载中")
		return ok
	}, "loading spinner shown")
	loadingPix := regionPixels("停止朗读原文")
	if string(loadingPix) == string(idlePix) {
		t.Fatal("loading spinner pixels must differ from idle icon")
	}

	// 4. Playing state (accent active speaker icon).
	close(releaseFetch)
	select {
	case <-playEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("playback did not start")
	}
	waitForCondition(t, tt, func() bool {
		_, spinner := tt.Find("原文朗读加载中")
		_, stopBtn := tt.AccessNamed("停止朗读原文")
		return !spinner && stopBtn
	}, "playing state active")
	playingPix := regionPixels("停止朗读原文")
	if string(playingPix) == string(idlePix) || string(playingPix) == string(loadingPix) {
		t.Fatal("playing state pixels must differ from idle and loading states")
	}

	// Dark theme switches appearance cleanly too.
	uiCtx.SetTheme(theme.DarkTheme())
	tt.Frame()
	darkPlayingPix := regionPixels("停止朗读原文")
	if string(darkPlayingPix) == string(playingPix) {
		t.Fatal("dark theme playing pixels must differ from light theme")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestDetachedTranslateSpeechIsolatedFromPanelStopSpeech(t *testing.T) {
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/tts" {
			w.Header().Set("Content-Type", "audio/mpeg")
			_, _ = w.Write([]byte("ID3-ok"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[[["你好","hello"]],null,"en"]`))
	})

	playCtxCh := make(chan context.Context, 2)
	f := NewWithEndpoint(nil, "https://translate.test/single", newTestHTTPClient(handler, 2*time.Second))
	f.client.SetTTSEndpoint("https://translate.test/tts")
	f.debounceDelay = 0
	f.playAudio = func(ctx context.Context, _ []byte) error {
		playCtxCh <- ctx
		<-ctx.Done()
		return ctx.Err()
	}

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "hello"},
			Detached:     true,
		})
	}, 680, 340)

	waitForCondition(t, tt, func() bool { return tt.HasText("你好") }, "detached translation ready")
	if err := tt.Click("朗读原文"); err != nil {
		t.Fatalf("click 朗读原文: %v", err)
	}
	var detachedPlayCtx context.Context
	select {
	case detachedPlayCtx = <-playCtxCh:
	case <-time.After(2 * time.Second):
		t.Fatal("detached playback did not start")
	}

	// Main panel hide calls StopSpeech: must NOT interrupt detached window's playback.
	f.StopSpeech()
	if detachedPlayCtx.Err() != nil {
		t.Fatal("StopSpeech unexpectedly canceled detached window TTS playback")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}

	// Closing the detached window stops its playback via ui.OnCleanup.
	tt.Close()
	select {
	case <-detachedPlayCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("closing detached window did not cancel TTS playback")
	}
}
