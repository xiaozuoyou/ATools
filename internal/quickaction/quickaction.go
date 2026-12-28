package quickaction

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/publicsuffix"

	"atools/internal/feature"
	"atools/internal/icons"
	"atools/internal/ocr"
)

const (
	maxTextAnalyzeBytes = 64 * 1024
)

// Options injects OS and clipboard callbacks so quick actions remain testable offline.
type Options struct {
	RevealPath    func(path string) error
	OpenPath      func(path string) error
	OpenURL       func(rawURL string) error
	CopyText      func(text string) error
	RecognizeText func(raw []byte) (string, error)
	Stat          func(path string) (os.FileInfo, error)
	UserHomeDir   func() (string, error)
}

// Provider recognizes high-confidence system actions from typed/clipboard text
// (local paths, HTTP/HTTPS URLs, emails, hex colors, Base64, math expressions)
// and contextual images (offline OCR text extraction).
type Provider struct {
	revealPath    func(string) error
	openPath      func(string) error
	openURL       func(string) error
	copyText      func(string) error
	recognizeText func([]byte) (string, error)
	stat          func(string) (os.FileInfo, error)
	userHomeDir   func() (string, error)
}

var _ feature.ContextActionProvider = (*Provider)(nil)

// New creates a system quick-action provider with injected OS handlers.
func New(opts Options) *Provider {
	statFn := opts.Stat
	if statFn == nil {
		statFn = os.Stat
	}
	homeFn := opts.UserHomeDir
	if homeFn == nil {
		homeFn = os.UserHomeDir
	}
	recognizeFn := opts.RecognizeText
	if recognizeFn == nil {
		recognizeFn = ocr.Recognize
	}
	return &Provider{
		revealPath:    opts.RevealPath,
		openPath:      opts.OpenPath,
		openURL:       opts.OpenURL,
		copyText:      opts.CopyText,
		recognizeText: recognizeFn,
		stat:          statFn,
		userHomeDir:   homeFn,
	}
}

// MatchInput inspects input and returns system-level quick action suggestions.
func (p *Provider) MatchInput(input feature.InputPayload) []feature.Result {
	if input.Kind == feature.InputImage {
		return p.matchImageOCR(input)
	}
	if input.Kind != feature.InputText {
		return nil
	}
	if len(input.Text) > maxTextAnalyzeBytes {
		return nil
	}
	trimmed := strings.TrimSpace(input.Text)
	if trimmed == "" {
		return nil
	}

	var out []feature.Result
	if res := p.matchLocalPath(trimmed); len(res) > 0 {
		out = append(out, res...)
		return out
	}
	if res := p.matchWebURL(trimmed); len(res) > 0 {
		out = append(out, res...)
		return out
	}
	if res := p.matchEmail(trimmed); len(res) > 0 {
		out = append(out, res...)
		return out
	}
	if res := p.matchHexColor(trimmed); len(res) > 0 {
		out = append(out, res...)
		return out
	}
	if res := p.matchMath(trimmed); len(res) > 0 {
		out = append(out, res...)
		return out
	}
	if res := p.matchBase64(trimmed); len(res) > 0 {
		out = append(out, res...)
	}
	return out
}

func (p *Provider) matchImageOCR(input feature.InputPayload) []feature.Result {
	atts := input.Attachments()
	if len(atts) != 1 {
		return nil
	}
	att := atts[0]
	att.Data = slices.Clone(att.Data)

	sub := formatImageSubtitle(att)
	return []feature.Result{{
		ID:       "quick:image:ocr",
		Kind:     feature.ResultAction,
		Title:    "识别图片中的文字",
		Subtitle: sub,
		Meta:     "OCR · 提取并复制",
		IconPNG:  icons.PNG("file"),
		Score:    158,
		Async: &feature.AsyncAction{
			BusyMeta: "正在识别…",
			Run: func(ctx context.Context) (func() (string, error), error) {
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				raw := att.Data
				if len(raw) == 0 && att.SourcePath != "" {
					data, err := os.ReadFile(att.SourcePath)
					if err != nil {
						return nil, ocr.ErrInvalidImage
					}
					raw = data
				}
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				text, err := p.recognizeText(raw)
				if err != nil {
					return nil, err
				}
				if err := ctx.Err(); err != nil {
					return nil, err
				}
				if strings.TrimSpace(text) == "" {
					return nil, ocr.ErrNoText
				}
				return func() (string, error) {
					if err := p.copy(text); err != nil {
						return "", err
					}
					return "已复制文字", nil
				}, nil
			},
		},
	}}
}

func formatImageSubtitle(att feature.ImageAttachment) string {
	name := strings.TrimSpace(att.Name)
	switch {
	case name != "" && att.Width > 0 && att.Height > 0:
		return fmt.Sprintf("%s · %d×%d", name, att.Width, att.Height)
	case att.Width > 0 && att.Height > 0:
		return fmt.Sprintf("%d×%d", att.Width, att.Height)
	case name != "":
		return name
	default:
		return "离线提取中英文文字"
	}
}

func (p *Provider) matchLocalPath(trimmed string) []feature.Result {
	if strings.ContainsAny(trimmed, "\r\n") {
		return nil
	}
	candidate := stripSurroundingQuotes(trimmed)
	if candidate == "" {
		return nil
	}
	lower := strings.ToLower(candidate)
	if strings.HasPrefix(lower, "file://") {
		u, err := url.Parse(candidate)
		if err != nil || u.Path == "" {
			return nil
		}
		candidate = u.Path
	}
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return nil
	}

	expanded := candidate
	switch {
	case candidate == "~":
		home, err := p.userHomeDir()
		if err != nil || home == "" {
			return nil
		}
		expanded = home
	case strings.HasPrefix(candidate, "~/"):
		home, err := p.userHomeDir()
		if err != nil || home == "" {
			return nil
		}
		expanded = filepath.Join(home, candidate[2:])
	case filepath.IsAbs(candidate):
		expanded = filepath.Clean(candidate)
	default:
		return nil
	}

	info, err := p.stat(expanded)
	if err != nil {
		return nil
	}

	display := p.compactPath(expanded)
	openTitle := "打开文件"
	openIcon := icons.PNG("file")
	if info.IsDir() {
		openTitle = "打开目录"
		openIcon = icons.PNG("folder")
	}

	target := expanded
	return []feature.Result{
		{
			ID:       "quick:path:reveal",
			Kind:     feature.ResultAction,
			Title:    "在文件夹中显示",
			Subtitle: display,
			Meta:     "文件管理器",
			IconPNG:  icons.PNG("folder"),
			Score:    175,
			Execute: func() error {
				if p.revealPath == nil {
					return errors.New("当前环境不支持在文件夹中显示路径")
				}
				if err := p.revealPath(target); err != nil {
					return fmt.Errorf("在文件夹中显示失败：%v", err)
				}
				return nil
			},
		},
		{
			ID:       "quick:path:open",
			Kind:     feature.ResultAction,
			Title:    openTitle,
			Subtitle: display,
			Meta:     "默认打开",
			IconPNG:  openIcon,
			Score:    170,
			Execute: func() error {
				if p.openPath == nil {
					return errors.New("当前环境不支持打开本地路径")
				}
				if err := p.openPath(target); err != nil {
					return fmt.Errorf("打开路径失败：%v", err)
				}
				return nil
			},
		},
	}
}

func (p *Provider) compactPath(absPath string) string {
	if home, err := p.userHomeDir(); err == nil && home != "" {
		if absPath == home {
			return "~"
		}
		if strings.HasPrefix(absPath, home+string(filepath.Separator)) {
			return "~" + absPath[len(home):]
		}
	}
	return absPath
}

func stripSurroundingQuotes(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return strings.TrimSpace(s[1 : len(s)-1])
		}
	}
	return s
}

// ambiguousFileExtTLDs lists ICANN TLDs that are also very common local file extensions.
// Bare two-label inputs like "README.md" or "main.py" without port/path/query are treated
// as filenames rather than URLs, whereas "www.example.md", "example.sh/install", or
// "https://example.md" are still recognized as URLs.
var ambiguousFileExtTLDs = map[string]struct{}{
	"md":  {},
	"mov": {},
	"pl":  {},
	"py":  {},
	"rs":  {},
	"sh":  {},
	"so":  {},
	"zip": {},
}

func (p *Provider) matchWebURL(trimmed string) []feature.Result {
	target, hostDisplay, ok := parseWebURL(trimmed)
	if !ok {
		return nil
	}

	return []feature.Result{{
		ID:       "quick:url:open",
		Kind:     feature.ResultAction,
		Title:    "在浏览器中打开",
		Subtitle: truncateSingleLine(target, 72),
		Meta:     hostDisplay,
		IconPNG:  icons.PNG("web"),
		Score:    172,
		Execute: func() error {
			if p.openURL == nil {
				return errors.New("当前环境不支持打开网页链接")
			}
			if err := p.openURL(target); err != nil {
				return fmt.Errorf("打开网页失败：%v", err)
			}
			return nil
		},
	}}
}

func parseWebURL(trimmed string) (targetURL, hostDisplay string, ok bool) {
	if trimmed == "" || hasWhitespaceOrControl(trimmed) {
		return "", "", false
	}

	// Explicit scheme branch: only http:// and https:// are supported.
	if strings.Contains(trimmed, "://") {
		lower := strings.ToLower(trimmed)
		var scheme string
		switch {
		case strings.HasPrefix(lower, "http://"):
			scheme = "http"
		case strings.HasPrefix(lower, "https://"):
			scheme = "https"
		default:
			return "", "", false
		}
		u, err := url.Parse(trimmed)
		if err != nil || u.Host == "" {
			return "", "", false
		}
		host := u.Hostname()
		if host == "" {
			return "", "", false
		}
		if portStr := u.Port(); portStr != "" && !isValidPort(portStr) {
			return "", "", false
		}
		if !strings.Contains(host, ".") && !strings.EqualFold(host, "localhost") && net.ParseIP(host) == nil {
			return "", "", false
		}
		target := trimmed
		if !strings.HasPrefix(trimmed, scheme+"://") {
			target = scheme + trimmed[len(scheme):]
		}
		return target, u.Host, true
	}

	// Bare domain / local host branch (no explicit scheme).
	if strings.ContainsRune(trimmed, '\\') {
		return "", "", false
	}
	switch trimmed[0] {
	case '/', '~', '.', '-', '#', '?', ':', '@':
		return "", "", false
	}

	authority := trimmed
	rest := ""
	if idx := strings.IndexAny(trimmed, "/?#"); idx >= 0 {
		authority = trimmed[:idx]
		rest = trimmed[idx:]
	}
	if authority == "" || strings.ContainsRune(authority, '@') {
		return "", "", false
	}

	host := authority
	portStr := ""
	if colonCount := strings.Count(authority, ":"); colonCount > 1 {
		return "", "", false
	} else if colonCount == 1 {
		host, portStr, _ = strings.Cut(authority, ":")
		if !isValidPort(portStr) {
			return "", "", false
		}
	}
	if host == "" {
		return "", "", false
	}

	lowerHost := strings.ToLower(host)
	hasPortOrRest := portStr != "" || rest != ""

	var scheme string
	switch {
	case lowerHost == "localhost":
		if !hasPortOrRest {
			return "", "", false
		}
		scheme = "http"
	case isIPv4Literal(lowerHost):
		if portStr == "" && !strings.HasPrefix(rest, "/") {
			return "", "", false
		}
		scheme = "http"
	case isValidBareDomain(lowerHost, hasPortOrRest):
		scheme = "https"
	default:
		return "", "", false
	}

	normalizedHost := lowerHost
	if portStr != "" {
		normalizedHost += ":" + portStr
	}
	target := scheme + "://" + normalizedHost + rest
	u, err := url.Parse(target)
	if err != nil || u.Host != normalizedHost {
		return "", "", false
	}
	return target, normalizedHost, true
}

func hasWhitespaceOrControl(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) || r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func isValidPort(portStr string) bool {
	if portStr == "" || len(portStr) > 5 {
		return false
	}
	for i := 0; i < len(portStr); i++ {
		if portStr[i] < '0' || portStr[i] > '9' {
			return false
		}
	}
	port, err := strconv.Atoi(portStr)
	return err == nil && port >= 1 && port <= 65535
}

func isIPv4Literal(host string) bool {
	if strings.Count(host, ".") != 3 {
		return false
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.To4() != nil
}

func isValidBareDomain(lowerHost string, hasPortOrRest bool) bool {
	if len(lowerHost) == 0 || len(lowerHost) > 253 {
		return false
	}
	if strings.HasPrefix(lowerHost, ".") || strings.HasSuffix(lowerHost, ".") || strings.Contains(lowerHost, "..") {
		return false
	}
	labels := strings.Split(lowerHost, ".")
	if len(labels) < 2 {
		return false
	}
	for _, label := range labels {
		if !isValidDNSLabel(label) {
			return false
		}
	}
	tld := labels[len(labels)-1]
	if !isValidTLDLabel(tld) {
		return false
	}

	suffix, icann := publicsuffix.PublicSuffix(lowerHost)
	if icann {
		// Reject bare public suffixes like "co.uk" or "com.cn" with no registrable label.
		if suffix == lowerHost {
			return false
		}
	} else {
		// Private PSL entries (e.g. "github.io", "alice.github.io", "foo.vercel.app") return
		// icann=false; verify the top-level label itself is a real ICANN TLD.
		_, tldICANN := publicsuffix.PublicSuffix("a." + tld)
		if !tldICANN {
			return false
		}
	}

	if len(labels) == 2 && !hasPortOrRest {
		if _, ambiguous := ambiguousFileExtTLDs[tld]; ambiguous {
			return false
		}
	}
	return true
}

func isValidDNSLabel(label string) bool {
	if len(label) == 0 || len(label) > 63 {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for i := 0; i < len(label); i++ {
		c := label[i]
		isAlpha := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit && c != '-' {
			return false
		}
	}
	return true
}

func isValidTLDLabel(tld string) bool {
	if len(tld) < 2 {
		return false
	}
	if strings.HasPrefix(tld, "xn--") {
		return len(tld) > 4
	}
	for i := 0; i < len(tld); i++ {
		if tld[i] < 'a' || tld[i] > 'z' {
			return false
		}
	}
	return true
}

func (p *Provider) matchEmail(trimmed string) []feature.Result {
	if strings.ContainsAny(trimmed, " \t\r\n<>\"'") {
		return nil
	}
	at := strings.IndexByte(trimmed, '@')
	if at <= 0 || at >= len(trimmed)-3 || strings.Count(trimmed, "@") != 1 {
		return nil
	}
	domain := trimmed[at+1:]
	if !strings.Contains(domain, ".") || strings.HasPrefix(domain, ".") || strings.HasSuffix(domain, ".") {
		return nil
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return nil
	}

	mailto := "mailto:" + trimmed
	return []feature.Result{{
		ID:       "quick:email:open",
		Kind:     feature.ResultAction,
		Title:    "发送邮件",
		Subtitle: trimmed,
		Meta:     "邮件客户端",
		IconPNG:  icons.PNG("mail"),
		Score:    160,
		Execute: func() error {
			if p.openURL == nil {
				return errors.New("当前环境不支持打开邮件客户端")
			}
			if err := p.openURL(mailto); err != nil {
				return fmt.Errorf("打开邮件客户端失败：%v", err)
			}
			return nil
		},
	}}
}

func (p *Provider) matchHexColor(trimmed string) []feature.Result {
	if !strings.HasPrefix(trimmed, "#") {
		return nil
	}
	hexPart := trimmed[1:]
	if len(hexPart) != 3 && len(hexPart) != 6 && len(hexPart) != 8 {
		return nil
	}
	for i := 0; i < len(hexPart); i++ {
		if !isHexDigit(hexPart[i]) {
			return nil
		}
	}

	var r, g, b, a uint64
	a = 255
	hasAlpha := false
	switch len(hexPart) {
	case 3:
		r, _ = strconv.ParseUint(string([]byte{hexPart[0], hexPart[0]}), 16, 8)
		g, _ = strconv.ParseUint(string([]byte{hexPart[1], hexPart[1]}), 16, 8)
		b, _ = strconv.ParseUint(string([]byte{hexPart[2], hexPart[2]}), 16, 8)
	case 6:
		r, _ = strconv.ParseUint(hexPart[0:2], 16, 8)
		g, _ = strconv.ParseUint(hexPart[2:4], 16, 8)
		b, _ = strconv.ParseUint(hexPart[4:6], 16, 8)
	case 8:
		r, _ = strconv.ParseUint(hexPart[0:2], 16, 8)
		g, _ = strconv.ParseUint(hexPart[2:4], 16, 8)
		b, _ = strconv.ParseUint(hexPart[4:6], 16, 8)
		a, _ = strconv.ParseUint(hexPart[6:8], 16, 8)
		hasAlpha = true
	}

	swatchHex := fmt.Sprintf("#%02X%02X%02X", r, g, b)
	rgbText := fmt.Sprintf("rgb(%d, %d, %d)", r, g, b)
	displayHex := swatchHex
	if hasAlpha {
		displayHex = fmt.Sprintf("#%02X%02X%02X%02X", r, g, b, a)
		rgbText = fmt.Sprintf("rgba(%d, %d, %d, %.2f)", r, g, b, float64(a)/255.0)
	}

	return []feature.Result{{
		ID:       "quick:color:rgb",
		Kind:     feature.ResultAction,
		Title:    rgbText,
		Subtitle: fmt.Sprintf("颜色预览 · %s", displayHex),
		Meta:     "复制 RGB",
		IconPNG:  icons.PNG("swatch"),
		Score:    158,
		Execute: func() error {
			return p.copy(rgbText)
		},
	}}
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func (p *Provider) matchBase64(trimmed string) []feature.Result {
	if len(trimmed) < 8 || strings.ContainsAny(trimmed, " \t\r\n") {
		return nil
	}
	// Require Base64 signals so plain English words or pure numbers never false-trigger.
	hasUpper, hasLower, hasDigit, hasSym := false, false, false, false
	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= '0' && c <= '9':
			hasDigit = true
		case c == '+' || c == '/' || c == '=' || c == '-' || c == '_':
			hasSym = true
		default:
			return nil
		}
	}
	// Avoid false positives on plain words, numbers, or hyphenated slugs.
	if !(hasUpper && hasLower) && !hasSym && !(hasDigit && (hasUpper || hasLower)) {
		return nil
	}
	if !strings.ContainsAny(trimmed, "+/=") && strings.ContainsAny(trimmed, "-_") && !hasUpper {
		return nil
	}

	var decoded []byte
	var err error
	switch {
	case strings.ContainsAny(trimmed, "-_"):
		if len(trimmed)%4 == 0 && strings.Contains(trimmed, "=") {
			decoded, err = base64.URLEncoding.DecodeString(trimmed)
		} else {
			decoded, err = base64.RawURLEncoding.DecodeString(trimmed)
		}
	case len(trimmed)%4 == 0:
		decoded, err = base64.StdEncoding.DecodeString(trimmed)
	default:
		return nil
	}
	if err != nil || len(decoded) < 2 || !utf8.Valid(decoded) {
		return nil
	}
	text := string(decoded)
	if text == trimmed || !isMostlyPrintable(text) {
		return nil
	}

	return []feature.Result{{
		ID:       "quick:base64:decode",
		Kind:     feature.ResultAction,
		Title:    "Base64 解码",
		Subtitle: truncateSingleLine(text, 72),
		Meta:     "复制解码",
		IconPNG:  icons.PNG("base64"),
		Score:    146,
		Execute: func() error {
			return p.copy(text)
		},
	}}
}

func isMostlyPrintable(s string) bool {
	total := 0
	for _, r := range s {
		total++
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return total >= 2
}

func (p *Provider) matchMath(trimmed string) []feature.Result {
	val, ok := evalMathExpr(trimmed)
	if !ok {
		return nil
	}
	formatted := formatMathResult(val)
	return []feature.Result{{
		ID:       "quick:math:eval",
		Kind:     feature.ResultAction,
		Title:    "= " + formatted,
		Subtitle: trimmed,
		Meta:     "复制结果",
		IconPNG:  icons.PNG("calc"),
		Score:    154,
		Execute: func() error {
			return p.copy(formatted)
		},
	}}
}

func (p *Provider) copy(text string) error {
	if p.copyText == nil {
		return errors.New("当前环境不支持写入剪贴板")
	}
	if err := p.copyText(text); err != nil {
		return fmt.Errorf("复制到剪贴板失败：%v", err)
	}
	return nil
}

func truncateSingleLine(s string, maxRunes int) string {
	single := strings.Join(strings.Fields(s), " ")
	runes := []rune(single)
	if len(runes) <= maxRunes {
		return single
	}
	return string(runes[:maxRunes]) + "…"
}

func formatMathResult(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-10 && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// evalMathExpr evaluates basic arithmetic expressions (+, -, *, /, %, parentheses)
// and requires at least one binary operator so bare numbers/timestamps never trigger.
func evalMathExpr(expr string) (float64, bool) {
	if strings.ContainsAny(expr, "\r\n") || len(expr) > 256 {
		return 0, false
	}
	hasOp := false
	for i := 0; i < len(expr); i++ {
		c := expr[i]
		switch {
		case c >= '0' && c <= '9', c == '.', c == ' ', c == '\t', c == '(', c == ')':
		case c == '+' || c == '-' || c == '*' || c == '/' || c == '%':
			if i > 0 {
				hasOp = true
			}
		default:
			return 0, false
		}
	}
	if !hasOp {
		return 0, false
	}
	// Reject date-like strings such as 2026-12-27 or 2026/12/27.
	if looksLikeDate(expr) {
		return 0, false
	}

	parser := &mathParser{src: expr}
	val, ok := parser.parseExpr()
	if !ok {
		return 0, false
	}
	parser.skipSpaces()
	if parser.pos != len(parser.src) || parser.binOps == 0 {
		return 0, false
	}
	if math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return val, true
}

func looksLikeDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	sep := s[4]
	if (sep != '-' && sep != '/') || s[7] != sep {
		return false
	}
	for _, i := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

type mathParser struct {
	src    string
	pos    int
	binOps int
}

func (m *mathParser) skipSpaces() {
	for m.pos < len(m.src) && (m.src[m.pos] == ' ' || m.src[m.pos] == '\t') {
		m.pos++
	}
}

func (m *mathParser) parseExpr() (float64, bool) {
	left, ok := m.parseTerm()
	if !ok {
		return 0, false
	}
	for {
		m.skipSpaces()
		if m.pos >= len(m.src) {
			return left, true
		}
		op := m.src[m.pos]
		if op != '+' && op != '-' {
			return left, true
		}
		m.pos++
		m.binOps++
		right, ok := m.parseTerm()
		if !ok {
			return 0, false
		}
		if op == '+' {
			left += right
		} else {
			left -= right
		}
	}
}

func (m *mathParser) parseTerm() (float64, bool) {
	left, ok := m.parseFactor()
	if !ok {
		return 0, false
	}
	for {
		m.skipSpaces()
		if m.pos >= len(m.src) {
			return left, true
		}
		op := m.src[m.pos]
		if op != '*' && op != '/' && op != '%' {
			return left, true
		}
		m.pos++
		m.binOps++
		right, ok := m.parseFactor()
		if !ok {
			return 0, false
		}
		switch op {
		case '*':
			left *= right
		case '/':
			if right == 0 {
				return 0, false
			}
			left /= right
		case '%':
			if right == 0 {
				return 0, false
			}
			left = math.Mod(left, right)
		}
	}
}

func (m *mathParser) parseFactor() (float64, bool) {
	m.skipSpaces()
	if m.pos >= len(m.src) {
		return 0, false
	}
	switch m.src[m.pos] {
	case '+':
		m.pos++
		return m.parseFactor()
	case '-':
		m.pos++
		v, ok := m.parseFactor()
		return -v, ok
	case '(':
		m.pos++
		v, ok := m.parseExpr()
		if !ok {
			return 0, false
		}
		m.skipSpaces()
		if m.pos >= len(m.src) || m.src[m.pos] != ')' {
			return 0, false
		}
		m.pos++
		return v, true
	}

	start := m.pos
	dotSeen := false
	for m.pos < len(m.src) {
		c := m.src[m.pos]
		if c >= '0' && c <= '9' {
			m.pos++
		} else if c == '.' && !dotSeen {
			dotSeen = true
			m.pos++
		} else {
			break
		}
	}
	if m.pos == start {
		return 0, false
	}
	v, err := strconv.ParseFloat(m.src[start:m.pos], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
