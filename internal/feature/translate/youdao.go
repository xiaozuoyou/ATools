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
)

const defaultYoudaoEndpoint = "https://fanyi.youdao.com/translate"

// YoudaoProvider calls the public keyless Youdao Translate endpoint using the shared proxy-aware HTTP client.
type YoudaoProvider struct {
	endpoint   string
	httpClient *http.Client
}

var _ Provider = (*YoudaoProvider)(nil)

// NewYoudaoProvider creates a Youdao Translate provider with sensible timeout and combined proxy support.
func NewYoudaoProvider(endpoint string, httpClient *http.Client) *YoudaoProvider {
	if strings.TrimSpace(endpoint) == "" {
		endpoint = defaultYoudaoEndpoint
	}
	if httpClient == nil {
		httpClient = newDefaultHTTPClient()
	}
	return &YoudaoProvider{
		endpoint:   endpoint,
		httpClient: httpClient,
	}
}

// ID returns the stable identifier for Youdao Translate.
func (p *YoudaoProvider) ID() string { return ProviderYoudao }

// Name returns the display name for Youdao Translate.
func (p *YoudaoProvider) Name() string { return "有道" }

// ResolveYoudaoType maps DirectionMode + text to Youdao's `type` parameter.
func ResolveYoudaoType(mode DirectionMode, text string) string {
	switch mode {
	case ModeEnToZh:
		return "EN2ZH_CN"
	case ModeZhToEn:
		return "ZH_CN2EN"
	default:
		han, latin := countScriptRunes(text)
		switch {
		case han > 0 && han >= latin:
			return "ZH_CN2EN"
		case latin > 0:
			return "EN2ZH_CN"
		default:
			return "AUTO"
		}
	}
}

// Translate sends text to the Youdao public translate endpoint and parses its JSON response.
func (p *YoudaoProvider) Translate(ctx context.Context, text string, mode DirectionMode) (Response, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return Response{}, nil
	}

	youdaoType := ResolveYoudaoType(mode, trimmed)
	sl, tl := ResolveLanguages(mode, trimmed)

	reqURL, err := p.buildURL(trimmed, youdaoType)
	if err != nil {
		return Response{}, fmt.Errorf("构造有道翻译请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return Response{}, fmt.Errorf("创建有道翻译请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := p.httpClient.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return Response{}, context.Canceled
		}
		if errors.Is(err, context.DeadlineExceeded) || isTimeoutError(err) {
			return Response{}, errors.New("有道翻译请求超时，请检查网络或代理设置后重试")
		}
		return Response{}, fmt.Errorf("有道翻译网络请求失败，请检查网络连接后重试 (%v)", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests {
		return Response{}, errors.New("有道翻译请求过于频繁（HTTP 429），请稍后重试")
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("有道翻译接口返回异常状态码 HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return Response{}, fmt.Errorf("读取有道翻译响应失败: %w", err)
	}

	translated, detected, err := parseYoudaoResponse(body)
	if err != nil {
		return Response{}, err
	}
	return Response{
		Translated:   translated,
		DetectedLang: detected,
		SourceLang:   sl,
		TargetLang:   tl,
		ProviderID:   p.ID(),
		ProviderName: p.Name(),
	}, nil
}

func (p *YoudaoProvider) buildURL(text, youdaoType string) (string, error) {
	u, err := url.Parse(p.endpoint)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("doctype", "json")
	q.Set("type", youdaoType)
	q.Set("i", text)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

type youdaoAPIResponse struct {
	Type            string `json:"type"`
	ErrorCode       int    `json:"errorCode"`
	TranslateResult [][]struct {
		Src string `json:"src"`
		Tgt string `json:"tgt"`
	} `json:"translateResult"`
	Translation []string `json:"translation"`
}

func parseYoudaoResponse(body []byte) (translated, detectedLang string, err error) {
	var parsed youdaoAPIResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", "", errors.New("有道翻译结果解析失败：接口返回格式异常")
	}
	if parsed.ErrorCode != 0 {
		return "", "", fmt.Errorf("有道翻译返回错误码 %d，请稍后重试或切换翻译源", parsed.ErrorCode)
	}

	detectedLang = inferYoudaoSourceLang(parsed.Type)

	if len(parsed.TranslateResult) > 0 {
		lines := make([]string, 0, len(parsed.TranslateResult))
		for _, paragraph := range parsed.TranslateResult {
			var sb strings.Builder
			for _, seg := range paragraph {
				sb.WriteString(seg.Tgt)
			}
			if line := sb.String(); line != "" {
				lines = append(lines, line)
			}
		}
		if out := strings.Join(lines, "\n"); strings.TrimSpace(out) != "" {
			return out, detectedLang, nil
		}
	}

	if len(parsed.Translation) > 0 {
		if out := strings.Join(parsed.Translation, "\n"); strings.TrimSpace(out) != "" {
			return out, detectedLang, nil
		}
	}

	return "", detectedLang, errors.New("有道翻译未返回有效译文")
}

func inferYoudaoSourceLang(respType string) string {
	upper := strings.ToUpper(strings.TrimSpace(respType))
	switch {
	case strings.HasPrefix(upper, "EN2"):
		return "en"
	case strings.HasPrefix(upper, "ZH_CN2"), strings.HasPrefix(upper, "ZH2"):
		return "zh-CN"
	case strings.HasPrefix(upper, "JA2"):
		return "ja"
	case strings.HasPrefix(upper, "KR2"), strings.HasPrefix(upper, "KO2"):
		return "ko"
	default:
		return ""
	}
}
