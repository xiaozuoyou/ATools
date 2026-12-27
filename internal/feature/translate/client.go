package translatefeature

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"
)

const (
	ProviderGoogle = "google"
	ProviderYoudao = "youdao"

	defaultEndpoint = "https://clients5.google.com/translate_a/t"
	defaultTimeout  = 8 * time.Second
	maxResponseBody = 2 << 20 // 2 MiB safety cap
)

// Provider abstracts a pluggable translation backend (Google, Youdao, etc.).
type Provider interface {
	ID() string
	Name() string
	Translate(ctx context.Context, text string, mode DirectionMode) (Response, error)
}

// DirectionMode selects source/target language behavior.
type DirectionMode int

const (
	ModeAuto DirectionMode = iota
	ModeEnToZh
	ModeZhToEn
)

// Response holds a parsed translation result from a translation provider.
type Response struct {
	Translated   string
	DetectedLang string
	SourceLang   string
	TargetLang   string
	ProviderID   string
	ProviderName string
}

// Client calls the public Google Translate endpoint using Go's net/http and system proxy defaults.
type Client struct {
	endpoint   string
	httpClient *http.Client
}

var _ Provider = (*Client)(nil)

func newDefaultHTTPClient() *http.Client {
	return newHTTPClientWithProxy(nil)
}

func newHTTPClientWithProxy(getUserSettings func() ProxySettings) *http.Client {
	var transport http.RoundTripper
	if dt, ok := http.DefaultTransport.(*http.Transport); ok {
		tr := dt.Clone()
		tr.Proxy = proxyFuncWithUser(getUserSettings)
		transport = tr
	}
	return &http.Client{
		Timeout:   defaultTimeout,
		Transport: transport,
	}
}

// NewClient creates a Google Translate client with sensible timeout and combined proxy support.
func NewClient(endpoint string, httpClient *http.Client) *Client {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = defaultEndpoint
	}
	if httpClient == nil {
		httpClient = newDefaultHTTPClient()
	}
	return &Client{
		endpoint:   endpoint,
		httpClient: httpClient,
	}
}

// ID returns the stable identifier for Google Translate.
func (c *Client) ID() string { return ProviderGoogle }

// Name returns the display name for Google Translate.
func (c *Client) Name() string { return "Google" }

// ResolveLanguages decides (sourceLang, targetLang) for mode and input text.
func ResolveLanguages(mode DirectionMode, text string) (srcLang, tgtLang string) {
	switch mode {
	case ModeEnToZh:
		return "en", "zh-CN"
	case ModeZhToEn:
		return "zh-CN", "en"
	default:
		if isPredominantlyChinese(text) {
			return "auto", "en"
		}
		return "auto", "zh-CN"
	}
}

// DirectionLabel returns a compact human-readable direction tag for UI display.
func DirectionLabel(mode DirectionMode, text string) string {
	_, tl := ResolveLanguages(mode, text)
	if tl == "en" {
		return "中文 → 英文"
	}
	return "英文 → 中文"
}

// LangDisplayName maps common Google language codes to concise Chinese labels.
func LangDisplayName(code string) string {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "en":
		return "英文"
	case "zh", "zh-cn", "zh-tw", "zh-hans", "zh-hant":
		return "中文"
	case "ja":
		return "日文"
	case "ko":
		return "韩文"
	case "fr":
		return "法文"
	case "de":
		return "德文"
	case "es":
		return "西班牙文"
	case "ru":
		return "俄文"
	default:
		return strings.TrimSpace(code)
	}
}

// Translate sends text to the configured Google Translate endpoint and parses the response.
func (c *Client) Translate(ctx context.Context, text string, mode DirectionMode) (Response, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Response{}, nil
	}

	sl, tl := ResolveLanguages(mode, trimmed)
	reqURL, err := c.buildURL(trimmed, sl, tl)
	if err != nil {
		return Response{}, fmt.Errorf("构造翻译请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return Response{}, fmt.Errorf("创建翻译请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return Response{}, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) || isTimeoutError(err) {
			return Response{}, errors.New("Google 翻译请求超时，请检查网络或代理设置后重试")
		}
		return Response{}, fmt.Errorf("Google 翻译网络请求失败，请检查网络连接或代理设置 (%v)", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return Response{}, errors.New("Google 翻译请求过于频繁，请稍后重试（HTTP 429）")
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("Google 翻译接口返回异常状态码 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return Response{}, fmt.Errorf("读取 Google 翻译响应失败: %w", err)
	}

	translated, detected, err := parseGoogleResponse(body)
	if err != nil {
		return Response{}, err
	}
	return Response{
		Translated:   translated,
		DetectedLang: detected,
		SourceLang:   sl,
		TargetLang:   tl,
		ProviderID:   c.ID(),
		ProviderName: c.Name(),
	}, nil
}

func (c *Client) buildURL(text, sl, tl string) (string, error) {
	u, err := url.Parse(c.endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("client", "dict-chrome-ex")
	q.Set("sl", sl)
	q.Set("tl", tl)
	q.Set("q", text)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func parseGoogleResponse(body []byte) (translated, detectedLang string, err error) {
	var root []any
	if err := json.Unmarshal(body, &root); err != nil {
		return "", "", errors.New("Google 翻译结果解析失败：接口返回格式异常")
	}
	if len(root) == 0 {
		return "", "", errors.New("Google 翻译结果为空")
	}

	segments := root
	legacy := false
	if first, ok := root[0].([]any); ok && len(first) > 0 {
		_, legacy = first[0].([]any)
		if legacy {
			segments = first
			if len(root) > 2 {
				detectedLang, _ = root[2].(string)
			}
		}
	}

	var sb strings.Builder
	for _, segment := range segments {
		switch value := segment.(type) {
		case string:
			sb.WriteString(value)
		case []any:
			if len(value) == 0 {
				continue
			}
			piece, ok := value[0].(string)
			if !ok {
				continue
			}
			sb.WriteString(piece)
			if !legacy && detectedLang == "" && len(value) > 1 {
				detectedLang, _ = value[1].(string)
			}
		}
	}
	detectedLang = strings.TrimSpace(detectedLang)
	out := sb.String()
	if strings.TrimSpace(out) == "" {
		return "", detectedLang, errors.New("Google 翻译未返回有效译文")
	}
	return out, detectedLang, nil
}

func isPredominantlyChinese(s string) bool {
	hanCount, latinCount := countScriptRunes(s)
	return hanCount > 0 && hanCount >= latinCount
}

func countScriptRunes(s string) (han, latin int) {
	for _, r := range s {
		switch {
		case unicode.Is(unicode.Han, r):
			han++
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'):
			latin++
		}
	}
	return han, latin
}

func isTimeoutError(err error) bool {
	var netErr interface{ Timeout() bool }
	return errors.As(err, &netErr) && netErr.Timeout()
}
