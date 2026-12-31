package base64feature

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/theme"
	"atools/internal/toast"
)

func TestEncodeAndDecodeBoundaries(t *testing.T) {
	// Empty and whitespace-only handling.
	if got := Encode(""); got != "" {
		t.Fatalf("Encode empty = %q, want empty", got)
	}
	if got, err := Decode(""); err != nil || got != "" {
		t.Fatalf("Decode empty = (%q, %v), want empty nil", got, err)
	}
	if got, err := Decode("   \t\r\n  "); err != nil || got != "" {
		t.Fatalf("Decode whitespace = (%q, %v), want empty nil", got, err)
	}

	// Standard Base64 encoding preserves leading/trailing whitespace and emits no line breaks.
	longPlain := strings.Repeat("ATools Base64 中文测试🚀 ", 10)
	encodedLong := Encode(longPlain)
	if strings.ContainsAny(encodedLong, "\r\n") {
		t.Fatalf("Encode must not emit line breaks: %q", encodedLong)
	}
	if decodedLong, err := Decode(encodedLong); err != nil || decodedLong != longPlain {
		t.Fatalf("roundtrip long text = (%q, %v), want %q", decodedLong, err, longPlain)
	}

	paddedWhitespace := "  hello\nworld  "
	if got := Encode(paddedWhitespace); got != base64.StdEncoding.EncodeToString([]byte(paddedWhitespace)) {
		t.Fatalf("Encode whitespace-preserved = %q", got)
	}

	// Decode compatibility: standard padded, standard unpadded, URL-safe padded/unpadded, line-wrapped, UTF-8 Chinese.
	decodeCases := []struct {
		name  string
		input string
		want  string
	}{
		{name: "std padded ==", input: "SGVsbG8gQVRvb2xzIQ==", want: "Hello ATools!"},
		{name: "std padded =", input: "aGVsbG8=", want: "hello"},
		{name: "std unpadded", input: "SGVsbG8gV29ybGQ", want: "Hello World"},
		{name: "std with + and /", input: base64.StdEncoding.EncodeToString([]byte("中文测试?a=1&b=2~")), want: "中文测试?a=1&b=2~"},
		{name: "url-safe unpadded with -", input: base64.RawURLEncoding.EncodeToString([]byte("中文测试")), want: "中文测试"},
		{name: "url-safe padded with _", input: base64.URLEncoding.EncodeToString([]byte("???>>>")), want: "???>>>"},
		{name: "line-wrapped base64", input: "SGVsbG8g\r\nQVRvb2xz\nIQ==", want: "Hello ATools!"},
		{name: "trimmed surrounding spaces", input: "  5L2g5aW9  ", want: "你好"},
		{name: "multiline decoded text", input: base64.StdEncoding.EncodeToString([]byte("line1\n\tline2\r\nline3")), want: "line1\n\tline2\r\nline3"},
	}
	for _, tc := range decodeCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Decode(tc.input)
			if err != nil {
				t.Fatalf("Decode(%q) unexpected error: %v", tc.input, err)
			}
			if got != tc.want {
				t.Fatalf("Decode(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}

	// Invalid Base64 syntax cases.
	invalidCases := []string{
		"not base64 with spaces",
		"SGVsbG8!",
		"====",
		"==",
		"abcde",        // len % 4 == 1
		"SGVsbG=",      // len 7 with padding
		"SGVs=G8=",     // padding in middle
		"SGVs===",      // >2 padding chars
		"ab+cd-ef",     // mixed std '+' and url-safe '-'
		"ab/cd_ef",     // mixed std '/' and url-safe '_'
		"SGVsbG8gQ===", // excessive padding
	}
	for _, raw := range invalidCases {
		if got, err := Decode(raw); !errors.Is(err, ErrInvalidBase64) {
			t.Fatalf("Decode(%q) = (%q, %v), want ErrInvalidBase64", raw, got, err)
		}
	}

	// Binary / non-UTF-8 / non-printable control-char payloads must return ErrNotReadableText.
	binaryPayloads := [][]byte{
		{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d},
		{0xff, 0xfe, 0xfd, 0xfc},
		[]byte("hello\x00world"),
		{0x01, 0x02, 0x03, 0x04, 0x05, 0x06},
	}
	for i, bin := range binaryPayloads {
		encoded := base64.StdEncoding.EncodeToString(bin)
		if got, err := Decode(encoded); !errors.Is(err, ErrNotReadableText) {
			t.Fatalf("binary case %d Decode(%q) = (%q, %v), want ErrNotReadableText", i, encoded, got, err)
		}
	}
}

func TestContextMatcherDetectionAndFalsePositives(t *testing.T) {
	f := New(nil)

	// Positive cases: standard, URL-safe, unpadded, Chinese UTF-8, JWT payload.
	positives := []struct {
		input       string
		wantPreview string
	}{
		{input: "SGVsbG8gQVRvb2xzIQ==", wantPreview: "Hello ATools!"},
		{input: "SGVsbG8gV29ybGQ", wantPreview: "Hello World"},
		{input: "aGVsbG8=", wantPreview: "hello"},
		{input: "QVRvb2xz", wantPreview: "ATools"},
		{input: "5L2g5aW9", wantPreview: "你好"},
		{input: base64.RawURLEncoding.EncodeToString([]byte("中文测试")), wantPreview: "中文测试"},
		{input: base64.URLEncoding.EncodeToString([]byte("user?id=42&role=admin")), wantPreview: "user?id=42&role=admin"},
		{input: "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9", wantPreview: `{"alg":"HS256","typ":"JWT"}`},
		{input: "  SGVsbG8gQVRvb2xzIQ==  ", wantPreview: "Hello ATools!"},
	}

	for _, tc := range positives {
		res := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: tc.input})
		if len(res) != 1 {
			t.Fatalf("MatchInput(%q) got %d results (%+v), want 1", tc.input, len(res), res)
		}
		r := res[0]
		if r.FeatureID != FeatureID || r.Kind != feature.ResultEnter || r.Title != "Base64 解码" {
			t.Fatalf("MatchInput(%q) unexpected result: %+v", tc.input, r)
		}
		if r.Subtitle != tc.wantPreview {
			t.Fatalf("MatchInput(%q) subtitle = %q, want %q", tc.input, r.Subtitle, tc.wantPreview)
		}
		if len(r.IconPNG) == 0 || r.Payload == nil || r.Payload.Action != "decode" || r.Payload.Text != strings.TrimSpace(tc.input) {
			t.Fatalf("MatchInput(%q) unexpected payload/icon: %+v", tc.input, r)
		}
	}

	// Negative / false-positive rejection cases: words, CamelCase, numbers, paths, URLs,
	// emails, hex colors, hex hashes, UUIDs, slugs, constants, JSON, keywords, binary Base64, short strings.
	negatives := []string{
		"",
		"YWJj",
		"base64",
		"b64",
		"编码",
		"加密",
		"Base64 编解码",
		"base64decode",
		"hello",
		"helloworld",
		"HELLOWORLD",
		"Password",
		"Settings",
		"HelloWorld",
		"TypeScript",
		"JavaScript",
		"UserProfile",
		"CamelCaseName",
		"AToolsApp",
		"Base64Tool",
		"Hello world from ATools",
		"今天天气不错",
		"1735286400",
		"123456789012",
		"2026-12-31",
		"/Users/demo/Documents",
		"~/Downloads/demo.png",
		"internal/feature/base64",
		"src/app/index",
		"https://github.com/xiaozuoyou/ATools",
		"http://localhost:8080/api",
		"nsh.dev",
		"www.example.com",
		"README.md",
		"hello@example.com",
		"#3b82f6",
		`{"name":"ATools","ok":true}`,
		"(12 + 8) * 3",
		"my-slug-name",
		"hello_world_test",
		"FOO_BAR_BAZ",
		"550e8400-e29b-41d4-a716-446655440000",
		"e3b0c44298fc1c149afbf4c8996fb924",
		"DEADBEEF12345678",
		"iVBORw0KGgo=",     // PNG header bytes (non-UTF8 binary)
		"aGVsbG8Ad29ybGQ=", // contains NUL byte
	}

	for _, raw := range negatives {
		if got := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: raw}); len(got) != 0 {
			t.Fatalf("MatchInput(%q) unexpectedly matched: %+v", raw, got)
		}
	}

	// Non-text payload must never match.
	if got := f.MatchInput(feature.InputPayload{Kind: feature.InputImage, ImageData: []byte("img")}); len(got) != 0 {
		t.Fatalf("MatchInput(image) unexpectedly matched: %+v", got)
	}
}

func TestBase64ViewInteractionsAndVerticalLayout(t *testing.T) {
	var copied []string
	f := New(func(s string) error {
		copied = append(copied, s)
		return nil
	})

	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		f.RenderView(feature.ViewHost{})
		toast.Mount(theme.ToastTopOffsetPanel)
	}, 680, 460)
	defer tt.Close()

	// 1. Default mode is Decode and TextArea is auto-focused so typing works immediately without Focus().
	if !tt.HasText("Base64 输入") || !tt.HasText("解码结果") {
		t.Fatalf("expected default decode headers; texts=%q", tt.Texts())
	}
	tt.Type("SGVsbG8gQVRvb2xzIQ==")
	tt.Frame()
	if !tt.HasText("Hello ATools!") {
		t.Fatalf("expected auto-focused input to decode 'Hello ATools!'; texts=%q", tt.Texts())
	}

	// 2. Copy invokes callback, shows toast, and preserves input & output.
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click 复制结果: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "Hello ATools!" {
		t.Fatalf("copied = %v, want [Hello ATools!]", copied)
	}
	if !tt.HasText("已复制") {
		t.Fatalf("expected toast '已复制'; texts=%q", tt.Texts())
	}
	if !tt.HasText("Hello ATools!") {
		t.Fatalf("copy must not clear decoded result; texts=%q", tt.Texts())
	}

	// 3. Clear resets input & output cleanly, and Copy becomes disabled.
	if err := tt.Click("清空输入"); err != nil {
		t.Fatalf("click 清空输入: %v", err)
	}
	tt.Frame()
	if tt.HasText("Hello ATools!") || !tt.HasText("输入 Base64 编码后自动解码为可读文本") {
		t.Fatalf("expected cleared state; texts=%q", tt.Texts())
	}
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click disabled copy: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 {
		t.Fatalf("disabled copy on empty state must not copy; copied=%v", copied)
	}

	// 5. Invalid Base64 shows clear inline error and keeps Copy disabled.
	if err := tt.Focus("内容输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("not-valid-base64!!!")
	tt.Frame()
	if !tt.HasText(ErrInvalidBase64.Error()) {
		t.Fatalf("expected invalid base64 inline error; texts=%q", tt.Texts())
	}
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click disabled copy on error: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 {
		t.Fatalf("copy on invalid input must remain disabled; copied=%v", copied)
	}

	// 6. Binary payload shows non-readable text error.
	if err := tt.Click("清空输入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.SetClipboard("iVBORw0KGgo=")
	if err := tt.Click("粘贴输入"); err != nil {
		t.Fatalf("click 粘贴输入: %v", err)
	}
	tt.Frame()
	if !tt.HasText(ErrNotReadableText.Error()) {
		t.Fatalf("expected non-readable binary error; texts=%q", tt.Texts())
	}

	// 7. Paste URL-safe unpadded Chinese Base64 decodes immediately.
	urlSafeChinese := base64.RawURLEncoding.EncodeToString([]byte("中文测试-URL安全"))
	tt.SetClipboard(urlSafeChinese)
	if err := tt.Click("粘贴输入"); err != nil {
		t.Fatalf("click 粘贴输入 (url-safe): %v", err)
	}
	tt.Frame()
	if !tt.HasText("中文测试-URL安全") {
		t.Fatalf("expected decoded URL-safe Chinese; texts=%q", tt.Texts())
	}

	// 8. Switch to Encode mode -> encodes current input to standard Base64 without line breaks.
	if err := tt.Click("编码"); err != nil {
		t.Fatalf("click 编码 segment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("原文输入") || !tt.HasText("Base64 结果") {
		t.Fatalf("expected encode headers; texts=%q", tt.Texts())
	}
	if err := tt.Click("清空输入"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("内容输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("你好 ATools")
	tt.Frame()
	wantEncoded := Encode("你好 ATools")
	if !tt.HasText(wantEncoded) {
		t.Fatalf("expected encoded %q; texts=%q", wantEncoded, tt.Texts())
	}
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click 复制结果 (encode): %v", err)
	}
	tt.Frame()
	if len(copied) != 2 || copied[1] != wantEncoded {
		t.Fatalf("copied = %v, want second=%q", copied, wantEncoded)
	}
	if !tt.HasText(wantEncoded) {
		t.Fatalf("copy in encode mode must not clear result; texts=%q", tt.Texts())
	}

	// 8b. Switch back to Decode mode -> headers & output recompute immediately.
	if err := tt.Click("解码"); err != nil {
		t.Fatalf("click 解码 segment: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Base64 输入") || !tt.HasText("解码结果") || !tt.HasText(ErrInvalidBase64.Error()) {
		t.Fatalf("expected decode mode recomputation for plain text input; texts=%q", tt.Texts())
	}

	// 9. Empty clipboard paste shows error toast without panicking.
	tt.SetClipboard("")
	if err := tt.Click("粘贴输入"); err != nil {
		t.Fatalf("click 粘贴输入 (empty): %v", err)
	}
	tt.Frame()
	if !tt.HasText("剪贴板为空") {
		t.Fatalf("expected empty clipboard toast; texts=%q", tt.Texts())
	}

	// 10. Responsive vertical layout check across min/default/large sizes.
	for _, sz := range []ui.Size{
		{Width: 680, Height: 400},
		{Width: 680, Height: 460},
		{Width: 1040, Height: 680},
	} {
		tt.Resize(sz.Width, sz.Height)
		tt.Frame()
		inRect, inOK := tt.Find("内容输入")
		outRect, outOK := tt.Find("结果区域")
		if !inOK || !outOK {
			t.Fatalf("size %v: missing input/output rects (inOK=%v outOK=%v)", sz, inOK, outOK)
		}
		// Vertical layout: input strictly above output, matching horizontal width, within bounds.
		if inRect.Y+inRect.H >= outRect.Y ||
			inRect.X != outRect.X || inRect.W != outRect.W ||
			inRect.W < sz.Width*0.7 ||
			inRect.H < 60 || outRect.H < 60 ||
			outRect.Y+outRect.H > sz.Height {
			t.Fatalf("size %v: invalid vertical layout: input=%+v output=%+v", sz, inRect, outRect)
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}

func TestBase64ViewInitialInputAutoDecodes(t *testing.T) {
	f := New(nil)
	tt := ui.NewTester(func() {
		ui.Current().SetTheme(theme.LightTheme())
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{
				Kind:   feature.InputText,
				Text:   "5L2g5aW977yMQVRvb2xz",
				Action: "decode",
			},
		})
	}, 680, 460)
	defer tt.Close()

	if !tt.HasText("你好，ATools") {
		t.Fatalf("expected immediate auto-decoded text on first frame; texts=%q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}
