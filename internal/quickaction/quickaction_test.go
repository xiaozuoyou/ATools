package quickaction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"atools/internal/feature"
	translatefeature "atools/internal/feature/translate"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/ocr"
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

func TestBareDomainAndLocalHostURLRecognition(t *testing.T) {
	cases := []struct {
		input      string
		wantTarget string
		wantMeta   string
	}{
		{input: "nsh.dev", wantTarget: "https://nsh.dev", wantMeta: "nsh.dev"},
		{input: "NSH.DEV", wantTarget: "https://nsh.dev", wantMeta: "nsh.dev"},
		{input: "www.example.com", wantTarget: "https://www.example.com", wantMeta: "www.example.com"},
		{input: "sub.domain.co.uk", wantTarget: "https://sub.domain.co.uk", wantMeta: "sub.domain.co.uk"},
		{input: "github.io", wantTarget: "https://github.io", wantMeta: "github.io"},
		{input: "alice.github.io", wantTarget: "https://alice.github.io", wantMeta: "alice.github.io"},
		{input: "foo.vercel.app", wantTarget: "https://foo.vercel.app", wantMeta: "foo.vercel.app"},
		{input: "example.com/path?x=1", wantTarget: "https://example.com/path?x=1", wantMeta: "example.com"},
		{input: "Example.COM/CasePath?Key=Val#Top", wantTarget: "https://example.com/CasePath?Key=Val#Top", wantMeta: "example.com"},
		{input: "example.com:8080/a", wantTarget: "https://example.com:8080/a", wantMeta: "example.com:8080"},
		{input: "www.example.md", wantTarget: "https://www.example.md", wantMeta: "www.example.md"},
		{input: "example.sh/install", wantTarget: "https://example.sh/install", wantMeta: "example.sh"},
		{input: "localhost:3000", wantTarget: "http://localhost:3000", wantMeta: "localhost:3000"},
		{input: "localhost:8080/api", wantTarget: "http://localhost:8080/api", wantMeta: "localhost:8080"},
		{input: "localhost/admin", wantTarget: "http://localhost/admin", wantMeta: "localhost"},
		{input: "127.0.0.1:8080", wantTarget: "http://127.0.0.1:8080", wantMeta: "127.0.0.1:8080"},
		{input: "192.168.1.1:3000/login", wantTarget: "http://192.168.1.1:3000/login", wantMeta: "192.168.1.1:3000"},
		{input: "127.0.0.1/health", wantTarget: "http://127.0.0.1/health", wantMeta: "127.0.0.1"},
		{input: "http://example.com/a", wantTarget: "http://example.com/a", wantMeta: "example.com"},
		{input: "HTTPS://Example.COM/Path", wantTarget: "https://Example.COM/Path", wantMeta: "Example.COM"},
	}

	for _, tc := range cases {
		var opened string
		p := New(Options{
			OpenURL: func(raw string) error {
				opened = raw
				return nil
			},
		})
		res := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: tc.input})
		if len(res) != 1 || res[0].ID != "quick:url:open" || res[0].Title != "在浏览器中打开" {
			t.Fatalf("input %q: got %+v, want single quick:url:open", tc.input, res)
		}
		if res[0].Meta != tc.wantMeta {
			t.Fatalf("input %q: meta = %q, want %q", tc.input, res[0].Meta, tc.wantMeta)
		}
		if err := res[0].Execute(); err != nil {
			t.Fatalf("input %q: execute error: %v", tc.input, err)
		}
		if opened != tc.wantTarget {
			t.Fatalf("input %q: opened = %q, want %q", tc.input, opened, tc.wantTarget)
		}
	}
}

func TestBareDomainFalsePositivesRejected(t *testing.T) {
	p := New(Options{
		OpenURL: func(string) error { return nil },
		Stat:    func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
	})

	nonURLs := []string{
		// Filenames and extensions
		"foo.txt",
		"image.png",
		"archive.tar.gz",
		"package.json",
		"main.go",
		"index.html",
		"README.md",
		"main.py",
		"lib.rs",
		"deploy.sh",
		"backup.zip",
		"demo.mov",
		"libfoo.so",
		// File paths
		"/Users/a/b",
		"/Users/a/example.com",
		"~/Downloads/a.com",
		"./foo.com",
		"../foo.com",
		`C:\Users\demo\foo.com`,
		// Emails (must match email or nothing, never quick:url:open)
		"hello@example.com",
		"user@sub.domain.co.uk",
		// Pure numbers, timestamps, versions, math
		"1735286400",
		"3.14",
		"v1.2.3",
		"1.2.3.4",
		"12 + 8",
		"10/2",
		// Plain English / Chinese sentences
		"hello world",
		"visit example.com today",
		"今天天气不错",
		// Bare public suffixes & single labels
		"co.uk",
		"com.cn",
		"com",
		"localhost",
		// Bare IPs without port or path
		"192.168.1.1",
		"127.0.0.1",
		// Unsupported schemes and malformed ports/hosts
		"ftp://example.com",
		"file:///Users/a/b",
		"mailto:hello@example.com",
		"javascript:alert(1)",
		"example.com:99999",
		"example.com:0",
		"example.com:abc",
		"-bad.com",
		"bad-.com",
		"a..b.com",
		".example.com",
		"example.com.",
	}

	for _, input := range nonURLs {
		res := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: input})
		for _, r := range res {
			if r.ID == "quick:url:open" {
				t.Fatalf("input %q unexpectedly matched quick:url:open: %+v", input, r)
			}
		}
	}
}

func TestBareDomainCoexistsWithTranslateAndURLDecode(t *testing.T) {
	reg := feature.NewRegistry()
	var openedURL string
	reg.AddContextActionProvider(New(Options{
		OpenURL: func(raw string) error {
			openedURL = raw
			return nil
		},
	}))
	reg.Register(translatefeature.New(nil))
	reg.Register(urlencodefeature.New(nil))

	enabledAll := []string{translatefeature.FeatureID, urlencodefeature.FeatureID}

	// 1. Bare domain "nsh.dev" yields BOTH "在浏览器中打开" (first) and "翻译：nsh.dev" in SearchContext and SearchInput.
	ctxRes := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "nsh.dev"}, enabledAll)
	if len(ctxRes) < 2 {
		t.Fatalf("SearchContext(nsh.dev) got %d results, want >= 2: %+v", len(ctxRes), ctxRes)
	}
	if ctxRes[0].ID != "quick:url:open" || ctxRes[0].Title != "在浏览器中打开" {
		t.Fatalf("first context result = %+v, want quick:url:open", ctxRes[0])
	}
	hasTranslate := false
	for _, r := range ctxRes[1:] {
		if r.FeatureID == translatefeature.FeatureID && r.Title == "翻译：nsh.dev" {
			hasTranslate = true
			break
		}
	}
	if !hasTranslate {
		t.Fatalf("expected translate suggestion alongside URL open for nsh.dev, got %+v", ctxRes)
	}
	if err := ctxRes[0].Execute(); err != nil || openedURL != "https://nsh.dev" {
		t.Fatalf("open nsh.dev = (%q, %v), want https://nsh.dev", openedURL, err)
	}

	// SearchInput (typing/pasting in search box) also surfaces both.
	inputRes := reg.SearchInput("", feature.InputPayload{Kind: feature.InputText, Text: "nsh.dev"}, "nsh.dev", enabledAll)
	foundURL, foundTrans := false, false
	for _, r := range inputRes {
		if r.ID == "quick:url:open" {
			foundURL = true
		}
		if r.FeatureID == translatefeature.FeatureID && r.Title == "翻译：nsh.dev" {
			foundTrans = true
		}
	}
	if !foundURL || !foundTrans {
		t.Fatalf("SearchInput(nsh.dev): foundURL=%v foundTrans=%v results=%+v", foundURL, foundTrans, inputRes)
	}

	// 2. Bare domain with percent-encoding coexists with URL decode.
	encRes := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "example.com/search?q=%E4%B8%AD%E6%96%87"}, enabledAll)
	foundURL, foundDecode := false, false
	for _, r := range encRes {
		if r.ID == "quick:url:open" {
			foundURL = true
		}
		if r.FeatureID == urlencodefeature.FeatureID && r.Title == "URL 解码" {
			foundDecode = true
		}
	}
	if !foundURL || !foundDecode {
		t.Fatalf("SearchContext(percent-encoded bare URL): foundURL=%v foundDecode=%v results=%+v", foundURL, foundDecode, encRes)
	}

	// 3. Disabling translate keeps quick:url:open and hides translate.
	onlyURL := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "nsh.dev"}, []string{urlencodefeature.FeatureID})
	if len(onlyURL) != 1 || onlyURL[0].ID != "quick:url:open" {
		t.Fatalf("with translate disabled, got %+v, want only quick:url:open", onlyURL)
	}

	// 4. Explicit https:// URL keeps existing behavior: URL open + URL encode, no translate.
	httpsRes := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "https://nsh.dev"}, enabledAll)
	foundURL, foundEncode, foundTrans := false, false, false
	for _, r := range httpsRes {
		switch {
		case r.ID == "quick:url:open":
			foundURL = true
		case r.FeatureID == urlencodefeature.FeatureID && r.Title == "URL 编码":
			foundEncode = true
		case r.FeatureID == translatefeature.FeatureID:
			foundTrans = true
		}
	}
	if !foundURL || !foundEncode || foundTrans {
		t.Fatalf("https://nsh.dev coexistence: url=%v encode=%v translate=%v results=%+v", foundURL, foundEncode, foundTrans, httpsRes)
	}
}

func TestColorBase64AndMathQuickActions(t *testing.T) {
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

	// Plain text, plain numbers, dates, and JSON (handled solely by jsonformat plugin) must not trigger quick actions.
	for _, nonMatch := range []string{
		"hello world",
		"今天天气不错",
		"1735286400",
		"2026-12-27",
		"my-slug-name",
		`{"name":"ATools","ok":true}`,
		`[1,2,3]`,
	} {
		if got := p.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: nonMatch}); len(got) != 0 {
			t.Fatalf("unexpected quickaction match for %q: %+v", nonMatch, got)
		}
	}
}

func TestImageOCRActionMatchExecuteErrorsAndCancel(t *testing.T) {
	var copied string
	var recogText string
	var recogErr error
	p := New(Options{
		CopyText: func(s string) error {
			copied = s
			return nil
		},
		RecognizeText: func(raw []byte) (string, error) {
			if recogErr != nil {
				return "", recogErr
			}
			return recogText, nil
		},
	})

	imgPayload := feature.InputPayload{
		Kind:      feature.InputImage,
		ImageData: []byte("fake-png-bytes"),
		ImageName: "shot.png",
		ImageW:    800,
		ImageH:    600,
	}

	// Single image matches system-level OCR action regardless of plugin enablement.
	reg := feature.NewRegistry()
	reg.AddContextActionProvider(p)
	res := reg.SearchInput("", imgPayload, "", nil)
	if len(res) != 1 || res[0].ID != "quick:image:ocr" || res[0].Title != "识别图片中的文字" {
		t.Fatalf("SearchInput(image, disabled plugins) = %+v", res)
	}
	if res[0].Kind != feature.ResultAction || res[0].Async == nil || res[0].Subtitle != "shot.png · 800×600" {
		t.Fatalf("unexpected OCR result: %+v", res[0])
	}

	// Filtering by "ocr" or "文字" keeps the action; unrelated text filters it out.
	if got := reg.SearchInput("", imgPayload, "ocr", nil); len(got) != 1 {
		t.Fatalf("filter 'ocr' = %+v", got)
	}
	if got := reg.SearchInput("", imgPayload, "文字", nil); len(got) != 1 {
		t.Fatalf("filter '文字' = %+v", got)
	}
	if got := reg.SearchInput("", imgPayload, "无关词", nil); len(got) != 0 {
		t.Fatalf("filter '无关词' = %+v, want empty", got)
	}

	// Multi-image batch does not offer single-image OCR.
	multi := imgPayload
	multi.Images = []feature.ImageAttachment{
		{Data: []byte("a")},
		{Data: []byte("b")},
	}
	if got := p.MatchInput(multi); len(got) != 0 {
		t.Fatalf("expected no OCR suggestion for multi-image batch, got %+v", got)
	}

	// Successful recognition writes text to clipboard on main callback and returns toast message.
	recogText = "第一行\nHello ATools"
	onMain, err := res[0].Async.Run(context.Background())
	if err != nil || onMain == nil {
		t.Fatalf("Async.Run success = (hasOnMain=%v, err=%v)", onMain != nil, err)
	}
	toastMsg, err := onMain()
	if err != nil || toastMsg != "已复制文字" || copied != recogText {
		t.Fatalf("onMain = (%q, %v), copied = %q", toastMsg, err, copied)
	}

	// Empty text surfaces ErrNoText without overwriting clipboard.
	copied = ""
	recogText = "   "
	if _, err := res[0].Async.Run(context.Background()); !errors.Is(err, ocr.ErrNoText) || copied != "" {
		t.Fatalf("empty text = (%v, copied=%q), want ErrNoText", err, copied)
	}

	// Non-darwin unsupported error propagates cleanly.
	recogErr = ocr.ErrUnsupportedPlatform
	if _, err := res[0].Async.Run(context.Background()); !errors.Is(err, ocr.ErrUnsupportedPlatform) || copied != "" {
		t.Fatalf("unsupported err = (%v, copied=%q)", err, copied)
	}

	// Pre-canceled context exits immediately without calling recognizer.
	recogErr = nil
	recogText = "should-not-copy"
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := res[0].Async.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled ctx err = %v, want context.Canceled", err)
	}
}
