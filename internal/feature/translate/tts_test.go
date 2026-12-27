package translatefeature

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestSplitTTSText(t *testing.T) {
	if got := SplitTTSText("   \n\t  ", 200); got != nil {
		t.Fatalf("whitespace input = %#v, want nil", got)
	}

	short := "Hello world! 你好世界。"
	if got := SplitTTSText(short, 200); !reflect.DeepEqual(got, []string{short}) {
		t.Fatalf("short input = %#v, want [%q]", got, short)
	}

	// Paragraph boundary splitting.
	paras := "First paragraph is here.\n\nSecond paragraph follows."
	gotParas := SplitTTSText(paras, 28)
	wantParas := []string{"First paragraph is here.", "Second paragraph follows."}
	if !reflect.DeepEqual(gotParas, wantParas) {
		t.Fatalf("paragraph split = %#v, want %#v", gotParas, wantParas)
	}

	// Sentence boundary splitting without breaking decimals like 3.14 or domains like example.com.
	decimalText := "Pi is 3.14159 and visits example.com daily. Next sentence is short!"
	gotDec := SplitTTSText(decimalText, 48)
	wantDec := []string{"Pi is 3.14159 and visits example.com daily.", "Next sentence is short!"}
	if !reflect.DeepEqual(gotDec, wantDec) {
		t.Fatalf("decimal/domain split = %#v, want %#v", gotDec, wantDec)
	}

	// Chinese sentence splitting with closing quotes.
	zhText := "第一句话说完了。“第二句话在这里！”第三句也很短。"
	gotZh := SplitTTSText(zhText, 16)
	wantZh := []string{"第一句话说完了。", "“第二句话在这里！”", "第三句也很短。"}
	if !reflect.DeepEqual(gotZh, wantZh) {
		t.Fatalf("chinese sentence split = %#v, want %#v", gotZh, wantZh)
	}

	// Clause splitting without breaking numeric commas like 1,000,000.
	clauseText := "Total is 1,000,000 units, plus extra items for testing"
	gotClause := SplitTTSText(clauseText, 30)
	wantClause := []string{"Total is 1,000,000 units,", "plus extra items for testing"}
	if !reflect.DeepEqual(gotClause, wantClause) {
		t.Fatalf("clause split = %#v, want %#v", gotClause, wantClause)
	}

	// Word boundary splitting and hard rune splitting fallback.
	words := "alpha beta gamma delta epsilon"
	gotWords := SplitTTSText(words, 12)
	for _, chunk := range gotWords {
		if strings.TrimSpace(chunk) == "" || utf8.RuneCountInString(chunk) > 12 {
			t.Fatalf("invalid word chunk %q", chunk)
		}
	}
	if strings.Join(gotWords, " ") != words {
		t.Fatalf("word chunks lost content: %#v", gotWords)
	}

	longNoBreak := strings.Repeat("汉", 450)
	gotHard := SplitTTSText(longNoBreak, 0) // defaults to 200
	if len(gotHard) != 3 || utf8.RuneCountInString(gotHard[0]) != 200 || utf8.RuneCountInString(gotHard[1]) != 200 || utf8.RuneCountInString(gotHard[2]) != 50 {
		t.Fatalf("hard split counts = [%d, %d, %d], want [200, 200, 50]",
			len([]rune(gotHard[0])), len([]rune(gotHard[1])), len([]rune(gotHard[2])))
	}
}

func TestResolveSpeechLanguages(t *testing.T) {
	tests := []struct {
		name         string
		mode         DirectionMode
		sourceText   string
		detectedLang string
		targetLang   string
		wantSrc      string
		wantTgt      string
	}{
		{
			name:         "auto uses detected lang",
			mode:         ModeAuto,
			sourceText:   "こんにちは",
			detectedLang: "ja",
			targetLang:   "zh-CN",
			wantSrc:      "ja",
			wantTgt:      "zh-CN",
		},
		{
			name:         "auto normalizes zh",
			mode:         ModeAuto,
			sourceText:   "你好世界",
			detectedLang: "zh",
			targetLang:   "en",
			wantSrc:      "zh-CN",
			wantTgt:      "en",
		},
		{
			name:         "auto fallback when detected empty (en)",
			mode:         ModeAuto,
			sourceText:   "Good morning",
			detectedLang: "",
			targetLang:   "",
			wantSrc:      "en",
			wantTgt:      "zh-CN",
		},
		{
			name:         "auto fallback when detected empty (zh)",
			mode:         ModeAuto,
			sourceText:   "早上好",
			detectedLang: "auto",
			targetLang:   "",
			wantSrc:      "zh-CN",
			wantTgt:      "en",
		},
		{
			name:         "manual en to zh overrides detected",
			mode:         ModeEnToZh,
			sourceText:   "hello",
			detectedLang: "fr",
			targetLang:   "ja",
			wantSrc:      "en",
			wantTgt:      "zh-CN",
		},
		{
			name:         "manual zh to en",
			mode:         ModeZhToEn,
			sourceText:   "你好",
			detectedLang: "en",
			targetLang:   "zh-CN",
			wantSrc:      "zh-CN",
			wantTgt:      "en",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveSourceSpeechLang(tc.mode, tc.sourceText, tc.detectedLang); got != tc.wantSrc {
				t.Errorf("ResolveSourceSpeechLang = %q, want %q", got, tc.wantSrc)
			}
			if got := ResolveTargetSpeechLang(tc.mode, tc.sourceText, tc.targetLang); got != tc.wantTgt {
				t.Errorf("ResolveTargetSpeechLang = %q, want %q", got, tc.wantTgt)
			}
		})
	}
}

func TestFetchTTSURLAndErrorHandling(t *testing.T) {
	var gotURL *url.URL
	var gotReferer string
	client := NewClient("", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL
		gotReferer = r.Header.Get("Referer")
		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte("ID3-mock-mp3"))
	}), 2*time.Second))

	data, err := client.FetchTTS(context.Background(), "Hello & world!", "zh")
	if err != nil {
		t.Fatalf("FetchTTS failed: %v", err)
	}
	if string(data) != "ID3-mock-mp3" {
		t.Fatalf("audio = %q, want ID3-mock-mp3", data)
	}
	if gotURL == nil || gotURL.Host != "translate.google.com" || gotURL.Path != "/translate_tts" {
		t.Fatalf("unexpected TTS URL: %v", gotURL)
	}
	q := gotURL.Query()
	if q.Get("ie") != "UTF-8" || q.Get("client") != "tw-ob" || q.Get("tl") != "zh-CN" || q.Get("q") != "Hello & world!" {
		t.Fatalf("unexpected TTS query: %v", q)
	}
	if gotReferer != "https://translate.google.com/" {
		t.Fatalf("unexpected Referer: %q", gotReferer)
	}

	// Verify proxy wiring on NewWithOptions reaches TTS HTTP transport.
	var proxyCalled atomic.Bool
	proxied := NewWithOptions(Options{
		GetProxySettings: func() ProxySettings {
			proxyCalled.Store(true)
			return ProxySettings{Mode: "manual", Addr: "ftp://invalid-proxy"}
		},
	})
	if _, err := proxied.client.FetchTTS(context.Background(), "hi", "en"); err == nil || !proxyCalled.Load() {
		t.Fatalf("expected TTS client to invoke user proxy settings, err=%v, called=%v", err, proxyCalled.Load())
	}

	// 429 rate-limit, HTML error page, empty audio, and timeout.
	c429 := NewClient("", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}), 2*time.Second))
	if _, err := c429.FetchTTS(context.Background(), "hi", "en"); err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected 429 error, got %v", err)
	}

	cHTML := NewClient("", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<html>blocked</html>"))
	}), 2*time.Second))
	if _, err := cHTML.FetchTTS(context.Background(), "hi", "en"); err == nil || !strings.Contains(err.Error(), "有效音频") {
		t.Fatalf("expected invalid audio error, got %v", err)
	}

	cEmpty := NewClient("", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/mpeg")
	}), 2*time.Second))
	if _, err := cEmpty.FetchTTS(context.Background(), "hi", "en"); err == nil || !strings.Contains(err.Error(), "为空") {
		t.Fatalf("expected empty audio error, got %v", err)
	}

	cSlow := NewClient("", newTestHTTPClient(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}), 30*time.Millisecond))
	if _, err := cSlow.FetchTTS(context.Background(), "hi", "en"); err == nil || !strings.Contains(err.Error(), "超时") {
		t.Fatalf("expected timeout error, got %v", err)
	}
}

func TestSpeakChunksOrderPrefetchAndCancel(t *testing.T) {
	// Construct text exceeding 200 runes across 3 distinct chunks.
	c1 := strings.Repeat("a", 150) + "."
	c2 := strings.Repeat("b", 150) + "."
	c3 := strings.Repeat("c", 50) + "."
	longText := c1 + " " + c2 + " " + c3

	var mu sync.Mutex
	var fetched []string
	var played []string
	var playingSignalCount atomic.Int32

	fetch := func(_ context.Context, chunk, lang string) ([]byte, error) {
		if lang != "en" {
			t.Errorf("unexpected lang %q", lang)
		}
		mu.Lock()
		fetched = append(fetched, chunk)
		mu.Unlock()
		return []byte("mp3:" + chunk), nil
	}
	play := func(_ context.Context, audio []byte) error {
		mu.Lock()
		played = append(played, strings.TrimPrefix(string(audio), "mp3:"))
		mu.Unlock()
		return nil
	}

	err := speakChunks(context.Background(), fetch, play, longText, "en", func() {
		playingSignalCount.Add(1)
	})
	if err != nil {
		t.Fatalf("speakChunks failed: %v", err)
	}
	if playingSignalCount.Load() != 1 {
		t.Fatalf("onPlaying calls = %d, want 1", playingSignalCount.Load())
	}
	wantOrder := []string{c1, c2, c3}
	if !reflect.DeepEqual(fetched, wantOrder) {
		t.Fatalf("fetched = %#v, want %#v", fetched, wantOrder)
	}
	if !reflect.DeepEqual(played, wantOrder) {
		t.Fatalf("played = %#v, want %#v", played, wantOrder)
	}

	// Verify mid-playback cancellation aborts prefetch and remaining chunks cleanly.
	ctx, cancel := context.WithCancel(context.Background())
	playStarted := make(chan struct{})
	prefetchCanceled := make(chan struct{})
	var fetchCalls atomic.Int32

	err = func() error {
		go func() {
			<-playStarted
			cancel()
		}()
		return speakChunks(ctx,
			func(fctx context.Context, chunk, _ string) ([]byte, error) {
				if fetchCalls.Add(1) == 1 {
					return []byte("first"), nil
				}
				<-fctx.Done()
				close(prefetchCanceled)
				return nil, fctx.Err()
			},
			func(pctx context.Context, _ []byte) error {
				close(playStarted)
				<-pctx.Done()
				return pctx.Err()
			},
			longText, "en", nil,
		)
	}()
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	select {
	case <-prefetchCanceled:
	case <-time.After(time.Second):
		t.Fatal("prefetch goroutine was not canceled")
	}
}
