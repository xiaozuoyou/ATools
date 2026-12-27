package translatefeature

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	defaultTTSEndpoint = "https://translate.google.com/translate_tts"
	maxTTSTextRunes    = 200
	maxTTSResponseBody = 4 << 20 // 4 MiB safety cap per MP3 chunk
)

// NormalizeSpeechLang normalizes common Google language codes for TTS requests.
func NormalizeSpeechLang(code string) string {
	trimmed := strings.TrimSpace(code)
	if trimmed == "" {
		return ""
	}
	switch strings.ToLower(trimmed) {
	case "zh", "zh-cn", "zh-hans":
		return "zh-CN"
	case "zh-tw", "zh-hant":
		return "zh-TW"
	case "en":
		return "en"
	default:
		return trimmed
	}
}

// ResolveSourceSpeechLang determines the TTS language code for the source text.
func ResolveSourceSpeechLang(mode DirectionMode, sourceText, detectedLang string) string {
	switch mode {
	case ModeEnToZh:
		return "en"
	case ModeZhToEn:
		return "zh-CN"
	default:
		if norm := NormalizeSpeechLang(detectedLang); norm != "" && !strings.EqualFold(norm, "auto") {
			return norm
		}
		if isPredominantlyChinese(sourceText) {
			return "zh-CN"
		}
		return "en"
	}
}

// ResolveTargetSpeechLang determines the TTS language code for the translated text.
func ResolveTargetSpeechLang(mode DirectionMode, sourceText, targetLang string) string {
	switch mode {
	case ModeEnToZh:
		return "zh-CN"
	case ModeZhToEn:
		return "en"
	default:
		if norm := NormalizeSpeechLang(targetLang); norm != "" && !strings.EqualFold(norm, "auto") {
			return norm
		}
		_, tl := ResolveLanguages(ModeAuto, sourceText)
		return NormalizeSpeechLang(tl)
	}
}

// SplitTTSText splits text into chunks of at most maxRunes runes, preferring
// paragraph, sentence, clause, and word boundaries so long text plays smoothly.
func SplitTTSText(text string, maxRunes int) []string {
	if maxRunes <= 0 {
		maxRunes = maxTTSTextRunes
	}
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil
	}
	if utf8.RuneCountInString(trimmed) <= maxRunes {
		return []string{trimmed}
	}

	var chunks []string
	for _, rawPara := range strings.Split(trimmed, "\n") {
		para := strings.TrimSpace(strings.TrimRight(rawPara, "\r"))
		if para == "" {
			continue
		}
		chunks = append(chunks, splitParagraph(para, maxRunes)...)
	}
	return chunks
}

func splitParagraph(para string, maxRunes int) []string {
	runes := []rune(para)
	var out []string
	for pos := 0; pos < len(runes); {
		for pos < len(runes) && unicode.IsSpace(runes[pos]) {
			pos++
		}
		if pos >= len(runes) {
			break
		}
		if len(runes)-pos <= maxRunes {
			if piece := strings.TrimSpace(string(runes[pos:])); piece != "" {
				out = append(out, piece)
			}
			break
		}
		end := bestChunkEnd(runes, pos, pos+maxRunes)
		if piece := strings.TrimSpace(string(runes[pos:end])); piece != "" {
			out = append(out, piece)
		}
		pos = end
	}
	return out
}

func bestChunkEnd(r []rune, start, maxEnd int) int {
	if sentEnd := findLastSentenceBreak(r, start, maxEnd); sentEnd > start {
		return sentEnd
	}
	if clauseEnd := findLastClauseBreak(r, start, maxEnd); clauseEnd > start {
		return clauseEnd
	}
	if spaceEnd := findLastSpaceBreak(r, start, maxEnd); spaceEnd > start {
		return spaceEnd
	}
	return maxEnd
}

func findLastSentenceBreak(r []rune, start, maxEnd int) int {
	for i := maxEnd - 1; i >= start; i-- {
		if !isSentenceTerminator(r, i) {
			continue
		}
		end := consumeClosingPunct(r, i+1, maxEnd)
		if strings.TrimSpace(string(r[start:end])) != "" {
			return end
		}
	}
	return -1
}

func isSentenceTerminator(r []rune, idx int) bool {
	ch := r[idx]
	switch ch {
	case '。', '！', '？', '；', '…':
		return true
	case '!', '?', ';':
		return true
	case '.':
		// Avoid splitting decimals, domains, or ellipses in the middle.
		if idx+1 < len(r) && r[idx+1] == '.' {
			return false
		}
		if idx+1 == len(r) {
			return true
		}
		next := r[idx+1]
		if unicode.IsSpace(next) || isClosingPunct(next) || isCJKOrFullWidth(next) {
			return true
		}
		return false
	default:
		return false
	}
}

func findLastClauseBreak(r []rune, start, maxEnd int) int {
	for i := maxEnd - 1; i >= start; i-- {
		if !isClauseSeparator(r, i) {
			continue
		}
		end := i + 1
		if strings.TrimSpace(string(r[start:end])) != "" {
			return end
		}
	}
	return -1
}

func isClauseSeparator(r []rune, idx int) bool {
	switch r[idx] {
	case '，', '、', '：', '—':
		return true
	case ',', ':':
		if idx > 0 && idx+1 < len(r) && unicode.IsDigit(r[idx-1]) && unicode.IsDigit(r[idx+1]) {
			return false
		}
		return idx+1 == len(r) || unicode.IsSpace(r[idx+1]) || isCJKOrFullWidth(r[idx+1])
	default:
		return false
	}
}

func findLastSpaceBreak(r []rune, start, maxEnd int) int {
	for i := maxEnd - 1; i > start; i-- {
		if unicode.IsSpace(r[i]) && strings.TrimSpace(string(r[start:i])) != "" {
			return i
		}
	}
	return -1
}

func consumeClosingPunct(r []rune, pos, maxEnd int) int {
	for pos < maxEnd && isClosingPunct(r[pos]) {
		pos++
	}
	return pos
}

func isClosingPunct(ch rune) bool {
	switch ch {
	case '"', '\'', ')', ']', '”', '’', '）', '」', '』', '》':
		return true
	default:
		return false
	}
}

func isCJKOrFullWidth(ch rune) bool {
	return unicode.Is(unicode.Han, ch) ||
		(ch >= 0x3040 && ch <= 0x30ff) || // Hiragana & Katakana
		(ch >= 0xac00 && ch <= 0xd7af) || // Hangul
		(ch >= 0xff00 && ch <= 0xffef)
}

func (c *Client) buildTTSURL(text, lang string) (string, error) {
	endpoint := strings.TrimSpace(c.ttsEndpoint)
	if endpoint == "" {
		endpoint = defaultTTSEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("ie", "UTF-8")
	q.Set("client", "tw-ob")
	q.Set("tl", lang)
	q.Set("q", text)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// FetchTTS downloads an MP3 speech clip for a single chunk from Google Translate TTS.
func (c *Client) FetchTTS(ctx context.Context, text, lang string) ([]byte, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return nil, nil
	}
	lang = NormalizeSpeechLang(lang)
	if lang == "" {
		lang = "en"
	}

	reqURL, err := c.buildTTSURL(trimmed, lang)
	if err != nil {
		return nil, fmt.Errorf("构造语音请求失败: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建语音请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Referer", "https://translate.google.com/")
	req.Header.Set("Accept", "audio/mpeg, audio/*;q=0.9, */*;q=0.8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) || isTimeoutError(err) {
			return nil, errors.New("Google 语音朗读请求超时，请检查网络或代理设置后重试")
		}
		return nil, fmt.Errorf("Google 语音朗读请求失败，请检查网络连接或代理设置 (%v)", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return nil, errors.New("Google 语音朗读请求过于频繁，请稍后重试（HTTP 429）")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Google 语音朗读接口返回异常状态码 HTTP %d", resp.StatusCode)
	}

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/json") {
		return nil, errors.New("Google 语音朗读未返回有效音频")
	}

	audio, err := io.ReadAll(io.LimitReader(resp.Body, maxTTSResponseBody))
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, context.Canceled
		}
		return nil, fmt.Errorf("读取语音数据失败: %w", err)
	}
	if len(audio) == 0 {
		return nil, errors.New("Google 语音朗读返回音频为空")
	}
	return audio, nil
}

func speakChunks(
	ctx context.Context,
	fetch func(context.Context, string, string) ([]byte, error),
	play func(context.Context, []byte) error,
	text string,
	lang string,
	onPlaying func(),
) error {
	chunks := SplitTTSText(text, maxTTSTextRunes)
	if len(chunks) == 0 {
		return nil
	}

	speakCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	curAudio, err := fetch(speakCtx, chunks[0], lang)
	if err != nil {
		return err
	}
	if speakCtx.Err() != nil {
		return speakCtx.Err()
	}

	if onPlaying != nil {
		onPlaying()
	}

	type fetchResult struct {
		data []byte
		err  error
	}

	var wg sync.WaitGroup
	defer wg.Wait()

	for i := 0; i < len(chunks); i++ {
		var nextCh chan fetchResult
		if i+1 < len(chunks) {
			nextCh = make(chan fetchResult, 1)
			nextChunk := chunks[i+1]
			wg.Add(1)
			go func() {
				defer wg.Done()
				data, err := fetch(speakCtx, nextChunk, lang)
				nextCh <- fetchResult{data: data, err: err}
			}()
		}

		if err := play(speakCtx, curAudio); err != nil {
			cancel()
			return err
		}

		if nextCh != nil {
			var res fetchResult
			select {
			case res = <-nextCh:
			case <-speakCtx.Done():
				return speakCtx.Err()
			}
			if res.err != nil {
				return res.err
			}
			curAudio = res.data
		}
	}
	return nil
}
