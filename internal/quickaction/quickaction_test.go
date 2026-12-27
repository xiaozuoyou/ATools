package quickaction

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"atools/internal/feature"
)

func TestLocalPathRecognitionExpansionAndErrors(t *testing.T) {
	home := t.TempDir()
	subDir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(subDir, "demo.png")
	if err := os.WriteFile(sampleFile, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}

	var revealed, opened string
	var revealErr error
	p := New(Options{
		RevealPath: func(path string) error {
			if revealErr != nil {
				return revealErr
			}
			revealed = path
			return nil
		},
		OpenPath: func(path string) error {
			opened = path
			return nil
		},
		UserHomeDir: func() (string, error) { return home, nil },
	})

	// 1. Tilde-expanded file path matches Reveal + Open file.
	res := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "~/Downloads/demo.png"})
	if len(res) != 2 {
		t.Fatalf("got %d results for existing file, want 2", len(res))
	}
	if res[0].Title != "在文件夹中显示" || res[1].Title != "打开文件" {
		t.Fatalf("titles = (%q, %q), want (在文件夹中显示, 打开文件)", res[0].Title, res[1].Title)
	}
	if res[0].Meta != "文件管理器" || res[1].Meta != "默认打开" {
		t.Fatalf("labels = (%q, %q), want (文件管理器, 默认打开)", res[0].Meta, res[1].Meta)
	}
	if err := res[0].Execute(); err != nil {
		t.Fatalf("reveal execute: %v", err)
	}
	if revealed != sampleFile {
		t.Fatalf("revealed = %q, want %q", revealed, sampleFile)
	}
	if err := res[1].Execute(); err != nil {
		t.Fatalf("open execute: %v", err)
	}
	if opened != sampleFile {
		t.Fatalf("opened = %q, want %q", opened, sampleFile)
	}

	// 2. Quoted directory path matches Open folder.
	dirRes := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: `"` + subDir + `"`})
	if len(dirRes) != 2 || dirRes[1].Title != "打开目录" {
		t.Fatalf("dir results = %+v, want 打开目录", dirRes)
	}

	// 3. Non-existent path must NOT produce false positives.
	if missing := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "~/Downloads/does-not-exist.txt"}); len(missing) != 0 {
		t.Fatalf("expected no match for non-existent path, got %+v", missing)
	}
	if dateSlash := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "2026/12/27"}); len(dateSlash) != 0 {
		t.Fatalf("expected no match for date string, got %+v", dateSlash)
	}

	// 4. Reveal error surfaces a friendly Chinese message.
	revealErr = errors.New("permission denied")
	if err := res[0].Execute(); err == nil || !strings.Contains(err.Error(), "在文件夹中显示失败") {
		t.Fatalf("expected friendly error, got %v", err)
	}
}

func TestWebURLAndEmailActions(t *testing.T) {
	var openedURL string
	p := New(Options{
		OpenURL: func(raw string) error {
			openedURL = raw
			return nil
		},
	})

	urlRes := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "https://github.com/xiaozuoyou/ATools"})
	if len(urlRes) != 1 || urlRes[0].Title != "在浏览器中打开" {
		t.Fatalf("url results = %+v", urlRes)
	}
	if err := urlRes[0].Execute(); err != nil || openedURL != "https://github.com/xiaozuoyou/ATools" {
		t.Fatalf("open url = (%q, %v)", openedURL, err)
	}

	emailRes := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "hello@example.com"})
	if len(emailRes) != 1 || emailRes[0].Title != "发送邮件" {
		t.Fatalf("email results = %+v", emailRes)
	}
	if err := emailRes[0].Execute(); err != nil || openedURL != "mailto:hello@example.com" {
		t.Fatalf("open mailto = (%q, %v)", openedURL, err)
	}
}

func TestColorJSONBase64AndMathQuickActions(t *testing.T) {
	var copied string
	p := New(Options{
		CopyText: func(s string) error {
			copied = s
			return nil
		},
	})

	// Hex color swatch + RGB copy.
	colorRes := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "#3b82f6"})
	if len(colorRes) != 1 || len(colorRes[0].IconPNG) == 0 || colorRes[0].Title != "rgb(59, 130, 246)" {
		t.Fatalf("color results = %+v", colorRes)
	}
	if err := colorRes[0].Execute(); err != nil || copied != "rgb(59, 130, 246)" {
		t.Fatalf("copied color = (%q, %v)", copied, err)
	}

	// JSON formatting.
	jsonRes := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: `{"name":"ATools","ok":true}`})
	if len(jsonRes) != 1 || jsonRes[0].Title != "格式化 JSON" {
		t.Fatalf("json results = %+v", jsonRes)
	}
	if err := jsonRes[0].Execute(); err != nil || !strings.Contains(copied, "\n  \"name\": \"ATools\"") {
		t.Fatalf("copied json = (%q, %v)", copied, err)
	}

	// Base64 decode.
	b64Res := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "SGVsbG8gQVRvb2xzIQ=="})
	if len(b64Res) != 1 || b64Res[0].Title != "Base64 解码" || b64Res[0].Subtitle != "Hello ATools!" {
		t.Fatalf("base64 results = %+v", b64Res)
	}
	if err := b64Res[0].Execute(); err != nil || copied != "Hello ATools!" {
		t.Fatalf("copied base64 = (%q, %v)", copied, err)
	}

	// Math expression (and ensure bare timestamp / date do NOT false-trigger).
	mathRes := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "(12 + 8) * 3.5"})
	if len(mathRes) != 1 || mathRes[0].Title != "= 70" {
		t.Fatalf("math results = %+v", mathRes)
	}
	if err := mathRes[0].Execute(); err != nil || copied != "70" {
		t.Fatalf("copied math = (%q, %v)", copied, err)
	}

	// Plain text, plain numbers, and dates must not false-trigger quick actions.
	for _, plain := range []string{"hello world", "今天天气不错", "1735286400", "2026-12-27", "my-slug-name"} {
		if got := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: plain}); len(got) != 0 {
			t.Fatalf("unexpected quickaction match for %q: %+v", plain, got)
		}
	}
}
