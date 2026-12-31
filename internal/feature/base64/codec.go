package base64feature

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Mode selects decode or encode behavior in the Base64 tool view.
type Mode int

const (
	// ModeDecode decodes Base64 text (default).
	ModeDecode Mode = iota
	// ModeEncode encodes plain text to standard Base64 without line breaks.
	ModeEncode
)

var (
	// ErrInvalidBase64 indicates malformed Base64 syntax or unsupported characters.
	ErrInvalidBase64 = errors.New("无效的 Base64 编码，请检查输入格式")
	// ErrNotReadableText indicates valid Base64 bytes that do not form readable UTF-8 text.
	ErrNotReadableText = errors.New("解码结果不是可读文本（可能为二进制数据）")
)

// Encode encodes plain text using standard Base64 without line breaks.
// Empty input produces an empty result.
func Encode(input string) string {
	if input == "" {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(input))
}

// Decode decodes standard or URL-safe Base64 (with or without '=' padding, and
// tolerating line wraps) into readable UTF-8 text.
// Empty or whitespace-only input returns ("", nil).
func Decode(input string) (string, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return "", nil
	}

	cleaned := stripLineBreaks(trimmed)
	if cleaned == "" {
		return "", nil
	}

	decoded, err := decodeBytesStrict(cleaned)
	if err != nil {
		return "", ErrInvalidBase64
	}
	if len(decoded) == 0 || !utf8.Valid(decoded) {
		return "", ErrNotReadableText
	}
	text := string(decoded)
	if !isReadableText(text) {
		return "", ErrNotReadableText
	}
	return text, nil
}

func stripLineBreaks(s string) string {
	if !strings.ContainsAny(s, "\r\n") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\r' || s[i] == '\n' {
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func decodeBytesStrict(cleaned string) ([]byte, error) {
	hasStdSym := false
	hasURLSym := false
	padCount := 0
	seenPad := false

	for i := 0; i < len(cleaned); i++ {
		c := cleaned[i]
		if c == '=' {
			seenPad = true
			padCount++
			continue
		}
		if seenPad {
			return nil, ErrInvalidBase64
		}
		switch {
		case (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9'):
		case c == '+' || c == '/':
			hasStdSym = true
		case c == '-' || c == '_':
			hasURLSym = true
		default:
			return nil, ErrInvalidBase64
		}
	}

	if hasStdSym && hasURLSym {
		return nil, ErrInvalidBase64
	}
	if padCount > 2 {
		return nil, ErrInvalidBase64
	}
	bodyLen := len(cleaned) - padCount
	if bodyLen == 0 || bodyLen%4 == 1 {
		return nil, ErrInvalidBase64
	}
	if padCount > 0 && len(cleaned)%4 != 0 {
		return nil, ErrInvalidBase64
	}

	var enc *base64.Encoding
	switch {
	case hasURLSym && padCount > 0:
		enc = base64.URLEncoding.Strict()
	case hasURLSym:
		enc = base64.RawURLEncoding.Strict()
	case padCount > 0:
		enc = base64.StdEncoding.Strict()
	default:
		enc = base64.RawStdEncoding.Strict()
	}
	return enc.DecodeString(cleaned)
}

func isReadableText(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r == utf8.RuneError {
			return false
		}
		if r == '\n' || r == '\r' || r == '\t' || r == '\u200d' {
			continue
		}
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// DetectContextDecode inspects home launcher text and returns decoded preview text
// only when the input has strong Base64 signals and decodes cleanly to readable UTF-8 text.
// Plain words, CamelCase identifiers, numbers, hex hashes, UUIDs, slugs, paths, and URLs are rejected.
func DetectContextDecode(raw string) (string, bool) {
	if len(raw) > maxContextAnalyzeBytes {
		return "", false
	}
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) < 8 || strings.ContainsAny(trimmed, " \t\r\n") {
		return "", false
	}

	hasUpper, hasLower, hasDigit := false, false, false
	hasStdSym, hasURLSym, hasPad := false, false, false
	allHex := true

	for i := 0; i < len(trimmed); i++ {
		c := trimmed[i]
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
			if c > 'F' {
				allHex = false
			}
		case c >= 'a' && c <= 'z':
			hasLower = true
			if c > 'f' {
				allHex = false
			}
		case c >= '0' && c <= '9':
			hasDigit = true
		case c == '+' || c == '/':
			hasStdSym = true
			allHex = false
		case c == '-' || c == '_':
			hasURLSym = true
			allHex = false
		case c == '=':
			hasPad = true
			allHex = false
		default:
			return "", false
		}
	}

	if hasStdSym && hasURLSym {
		return "", false
	}
	// Reject pure numbers, pure lowercase words, pure uppercase words, and hex digests (MD5/SHA1/SHA256).
	if allHex {
		return "", false
	}
	hasSym := hasStdSym || hasURLSym || hasPad
	if !(hasUpper && hasLower) && !hasSym && !(hasDigit && (hasUpper || hasLower)) {
		return "", false
	}
	// Reject slugs / snake_case / UUIDs / ALL_CAPS constants when '-' or '_' appear without '=' padding.
	if hasURLSym && !hasPad && !(hasUpper && hasLower) {
		return "", false
	}

	decoded, err := Decode(trimmed)
	if err != nil || len(decoded) < 2 || decoded == trimmed {
		return "", false
	}

	// For unpadded pure-alphanumeric inputs (highest collision risk with identifiers),
	// ensure decoded runes look like real text rather than accidental symbol noise.
	if !hasSym && !isPlausibleUnpaddedDecodedText(decoded) {
		return "", false
	}
	return decoded, true
}

func isPlausibleUnpaddedDecodedText(s string) bool {
	total := 0
	readable := 0
	wordRunes := 0

	for _, r := range s {
		total++
		switch {
		case isCommonWordRune(r):
			readable++
			wordRunes++
		case r == ' ' || r == '\t' || r == '\n' || r == '\r':
			readable++
		case isCommonPunct(r):
			readable++
		default:
			// Reject unexpected exotic/obscure Unicode characters in unpadded guesses.
			return false
		}
	}
	if total < 2 || wordRunes == 0 {
		return false
	}
	// Require the majority of runes to be normal letters/digits/CJK/whitespace or standard punctuation,
	// and at least a meaningful share of word runes so random ASCII punctuation strings don't match.
	return readable == total && wordRunes*3 >= total
}

func isCommonWordRune(r rune) bool {
	if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
		return true
	}
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}

func isCommonPunct(r rune) bool {
	if r >= 0x21 && r <= 0x7E {
		// Reject obscure control/noise-prone characters only if needed; standard ASCII punctuation is allowed.
		switch r {
		case '.', ',', '!', '?', ':', ';', '-', '_', '/', '\\',
			'"', '\'', '(', ')', '[', ']', '{', '}',
			'@', '#', '$', '%', '&', '*', '+', '=', '<', '>', '|':
			return true
		}
		return false
	}
	// Common CJK punctuation.
	switch r {
	case '，', '。', '！', '？', '：', '；', '、', '（', '）', '【', '】', '《', '》', '“', '”', '‘', '’', '—', '…':
		return true
	}
	return false
}
