package quickaction

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"atools/internal/feature"
)

const (
	colorFolder = "#3B82F6"
	colorWeb    = "#0EA5E9"
	colorMail   = "#6366F1"
	colorBase64 = "#10B981"
	colorJSON   = "#F59E0B"
	colorCalc   = "#8B5CF6"

	maxTextAnalyzeBytes = 64 * 1024
)

var (
	folderIconSVG = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 19a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h5l2 3h9a2 2 0 0 1 2 2z"/></svg>`)
	fileIconSVG   = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><polyline points="14 2 14 8 20 8"/></svg>`)
	globeIconSVG  = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><line x1="2" y1="12" x2="22" y2="12"/><path d="M12 2a15.3 15.3 0 0 1 4 10 15.3 15.3 0 0 1-4 10 15.3 15.3 0 0 1-4-10 15.3 15.3 0 0 1 4-10z"/></svg>`)
	mailIconSVG   = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 4h16c1.1 0 2 .9 2 2v12c0 1.1-.9 2-2 2H4c-1.1 0-2-.9-2-2V6c0-1.1.9-2 2-2z"/><polyline points="22,6 12,13 2,6"/></svg>`)
	swatchIconSVG = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="13.5" cy="6.5" r=".5" fill="currentColor"/><circle cx="17.5" cy="10.5" r=".5" fill="currentColor"/><circle cx="8.5" cy="7.5" r=".5" fill="currentColor"/><circle cx="6.5" cy="12.5" r=".5" fill="currentColor"/><path d="M12 2C6.5 2 2 6.5 2 12s4.5 10 10 10c.93 0 1.5-.68 1.5-1.5 0-.39-.15-.74-.39-1.01-.23-.26-.38-.61-.38-.99 0-.83.67-1.5 1.5-1.5H16c3.31 0 6-2.69 6-6 0-4.96-4.49-9-10-9z"/></svg>`)
	codeIconSVG   = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="16 18 22 12 16 6"/><polyline points="8 6 2 12 8 18"/></svg>`)
	bracesIconSVG = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3H7a2 2 0 0 0-2 2v5a2 2 0 0 1-2 2 2 2 0 0 1 2 2v5c0 1.1.9 2 2 2h1"/><path d="M16 21h1a2 2 0 0 0 2-2v-5c0-1.1.9-2 2-2a2 2 0 0 1-2-2V5a2 2 0 0 0-2-2h-1"/></svg>`)
	calcIconSVG   = []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="2" width="16" height="20" rx="2"/><line x1="8" y1="6" x2="16" y2="6"/><line x1="8" y1="11" x2="8.01" y2="11"/><line x1="12" y1="11" x2="12.01" y2="11"/><line x1="16" y1="11" x2="16.01" y2="11"/><line x1="8" y1="15" x2="8.01" y2="15"/><line x1="12" y1="15" x2="12.01" y2="15"/><line x1="16" y1="15" x2="16.01" y2="15"/></svg>`)
)

// Options injects OS and clipboard callbacks so quick actions remain testable offline.
type Options struct {
	RevealPath  func(path string) error
	OpenPath    func(path string) error
	OpenURL     func(rawURL string) error
	CopyText    func(text string) error
	Stat        func(path string) (os.FileInfo, error)
	UserHomeDir func() (string, error)
}

// Provider recognizes high-confidence system actions from typed or clipboard text
// (local paths, HTTP/HTTPS URLs, emails, hex colors, Base64, JSON, math expressions).
type Provider struct {
	revealPath  func(string) error
	openPath    func(string) error
	openURL     func(string) error
	copyText    func(string) error
	stat        func(string) (os.FileInfo, error)
	userHomeDir func() (string, error)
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
	return &Provider{
		revealPath:  opts.RevealPath,
		openPath:    opts.OpenPath,
		openURL:     opts.OpenURL,
		copyText:    opts.CopyText,
		stat:        statFn,
		userHomeDir: homeFn,
	}
}

// MatchInput inspects input and returns system-level quick action suggestions.
func (p *Provider) MatchInput(input feature.InputPayload) []feature.Result {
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
	if res := p.matchJSON(trimmed); len(res) > 0 {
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
	openIcon := fileIconSVG
	if info.IsDir() {
		openTitle = "打开文件夹"
		openIcon = folderIconSVG
	}

	target := expanded
	return []feature.Result{
		{
			ID:        "quick:path:reveal",
			Kind:      feature.ResultAction,
			Title:     "在 Finder 中显示",
			Subtitle:  display,
			Meta:      "Finder",
			IconSVG:   folderIconSVG,
			IconColor: colorFolder,
			Score:     175,
			Execute: func() error {
				if p.revealPath == nil {
					return errors.New("当前环境不支持在 Finder 中显示路径")
				}
				if err := p.revealPath(target); err != nil {
					return fmt.Errorf("在 Finder 中显示失败：%v", err)
				}
				return nil
			},
		},
		{
			ID:        "quick:path:open",
			Kind:      feature.ResultAction,
			Title:     openTitle,
			Subtitle:  display,
			Meta:      "系统打开",
			IconSVG:   openIcon,
			IconColor: colorFolder,
			Score:     170,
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

func (p *Provider) matchWebURL(trimmed string) []feature.Result {
	if strings.ContainsAny(trimmed, " \t\r\n") {
		return nil
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return nil
	}
	host := u.Hostname()
	if host == "" || (!strings.Contains(host, ".") && host != "localhost") {
		return nil
	}

	target := trimmed
	return []feature.Result{{
		ID:        "quick:url:open",
		Kind:      feature.ResultAction,
		Title:     "在浏览器中打开",
		Subtitle:  truncateSingleLine(target, 72),
		Meta:      u.Host,
		IconSVG:   globeIconSVG,
		IconColor: colorWeb,
		Score:     172,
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
		ID:        "quick:email:open",
		Kind:      feature.ResultAction,
		Title:     "发送邮件",
		Subtitle:  trimmed,
		Meta:      "邮件客户端",
		IconSVG:   mailIconSVG,
		IconColor: colorMail,
		Score:     160,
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
		ID:        "quick:color:rgb",
		Kind:      feature.ResultAction,
		Title:     rgbText,
		Subtitle:  fmt.Sprintf("颜色预览 · %s", displayHex),
		Meta:      "复制 RGB",
		IconSVG:   swatchIconSVG,
		IconColor: swatchHex,
		Score:     158,
		Execute: func() error {
			return p.copy(rgbText)
		},
	}}
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func (p *Provider) matchJSON(trimmed string) []feature.Result {
	if len(trimmed) < 2 {
		return nil
	}
	first, last := trimmed[0], trimmed[len(trimmed)-1]
	if !((first == '{' && last == '}') || (first == '[' && last == ']')) {
		return nil
	}
	raw := []byte(trimmed)
	if !json.Valid(raw) {
		return nil
	}
	var formatted bytes.Buffer
	if err := json.Indent(&formatted, raw, "", "  "); err != nil {
		return nil
	}
	pretty := formatted.String()
	lines := strings.Count(pretty, "\n") + 1
	subtitle := fmt.Sprintf("有效 JSON · 格式化后 %d 行", lines)

	return []feature.Result{{
		ID:        "quick:json:format",
		Kind:      feature.ResultAction,
		Title:     "格式化 JSON",
		Subtitle:  subtitle,
		Meta:      "复制格式化",
		IconSVG:   bracesIconSVG,
		IconColor: colorJSON,
		Score:     156,
		Execute: func() error {
			return p.copy(pretty)
		},
	}}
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
		ID:        "quick:base64:decode",
		Kind:      feature.ResultAction,
		Title:     "Base64 解码",
		Subtitle:  truncateSingleLine(text, 72),
		Meta:      "复制解码",
		IconSVG:   codeIconSVG,
		IconColor: colorBase64,
		Score:     146,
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
		ID:        "quick:math:eval",
		Kind:      feature.ResultAction,
		Title:     "= " + formatted,
		Subtitle:  trimmed,
		Meta:      "复制结果",
		IconSVG:   calcIconSVG,
		IconColor: colorCalc,
		Score:     154,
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
