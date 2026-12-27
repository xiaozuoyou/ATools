package filesearchfeature

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/feature"
)

func boolPtr(v bool) *bool { return &v }

func waitNotify(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for async search notify")
	}
}

func waitUntil(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestBuildSpotlightQueryAndEscaping(t *testing.T) {
	if expr, _, ok := BuildSpotlightQuery("   \t\n "); ok || expr != "" {
		t.Fatalf("expected empty query to be rejected, got ok=%v expr=%q", ok, expr)
	}

	expr, terms, ok := BuildSpotlightQuery("Design Draft")
	if !ok {
		t.Fatal("expected valid multi-term query")
	}
	wantExpr := "kMDItemFSName == \"*Design*\"cd && kMDItemFSName == \"*Draft*\"cd"
	if expr != wantExpr {
		t.Fatalf("expr = %q, want %q", expr, wantExpr)
	}
	if !slices.Equal(terms, []string{"design", "draft"}) {
		t.Fatalf("terms = %v", terms)
	}

	// Special Spotlight wildcards, quotes, backslashes, and shell metacharacters are safely escaped/literal.
	inj := "a\"b*c?d\\e; $(rm -rf /)"
	expr, _, ok = BuildSpotlightQuery(inj)
	if !ok {
		t.Fatal("expected escaped query to remain valid")
	}
	wantFirst := "kMDItemFSName == \"*a\\\"b\\*c\\?d\\\\e;*\"cd"
	if !strings.HasPrefix(expr, wantFirst) {
		t.Fatalf("escaped expr = %q, want prefix %q", expr, wantFirst)
	}

	// Excess terms are capped at maxQueryTerms.
	expr, terms, ok = BuildSpotlightQuery("t1 t2 t3 t4 t5 t6 t7 t8")
	if !ok || len(terms) != maxQueryTerms {
		t.Fatalf("expected %d terms, got %d (%q)", maxQueryTerms, len(terms), expr)
	}
}

func TestShouldAutoSearch(t *testing.T) {
	for _, reject := range []string{
		"",
		"   ",
		"line1\nline2",
		"https://example.com/file.pdf",
		"http://localhost:8080",
		"file:///tmp/a.txt",
		"/Users/demo/notes.txt",
		"~/Downloads/notes.txt",
		"~",
		strings.Repeat("a", maxQueryRunes+1),
	} {
		if ShouldAutoSearch(reject) {
			t.Fatalf("expected ShouldAutoSearch(%q) = false", reject)
		}
	}
	for _, allow := range []string{"README", "设计稿", "report 2026", "config.json"} {
		if !ShouldAutoSearch(allow) {
			t.Fatalf("expected ShouldAutoSearch(%q) = true", allow)
		}
	}
}

func TestParseNULOutput(t *testing.T) {
	raw := []byte("/a/one file.txt\x00/a/two.md\x00/a/one file.txt\x00\x00/a/three.pdf\x00")
	got := ParseNULOutput(raw, 2)
	want := []string{"/a/one file.txt", "/a/two.md"}
	if !slices.Equal(got, want) {
		t.Fatalf("ParseNULOutput = %v, want %v", got, want)
	}

	newlineRaw := []byte("/x/a.txt\n/x/b.txt\n")
	if got := ParseNULOutput(newlineRaw, 10); !slices.Equal(got, []string{"/x/a.txt", "/x/b.txt"}) {
		t.Fatalf("newline fallback = %v", got)
	}
}

func TestRankEntriesOrderingFilteringAndLimits(t *testing.T) {
	home := t.TempDir()
	mustWrite := func(rel string) string {
		full := filepath.Join(home, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		return full
	}
	mustDir := func(rel string) string {
		full := filepath.Join(home, rel)
		if err := os.MkdirAll(full, 0o755); err != nil {
			t.Fatal(err)
		}
		return full
	}

	exactDoc := mustWrite("Documents/report.pdf")
	prefixDoc := mustWrite("Documents/report-2026.md")
	containsDir := mustDir("Desktop/my-report-folder")
	noisyMod := mustWrite("go/pkg/mod/example.com/report.pdf")
	hiddenFile := mustWrite(".secret/report.txt")
	missingPath := filepath.Join(home, "Documents/report-missing.txt")

	paths := []string{noisyMod, hiddenFile, missingPath, containsDir, prefixDoc, exactDoc, exactDoc}
	entries := RankEntries(paths, "report", home, os.Stat, 4)
	if len(entries) != 4 {
		t.Fatalf("expected 4 entries, got %d: %+v", len(entries), entries)
	}
	if entries[0].Path != exactDoc || entries[0].KindLabel != "PDF" || entries[0].DisplayPath != "~/Documents/report.pdf" {
		t.Fatalf("unexpected rank #0: %+v", entries[0])
	}
	if entries[1].Path != prefixDoc || entries[1].KindLabel != "MD" {
		t.Fatalf("unexpected rank #1: %+v", entries[1])
	}
	if entries[2].Path != containsDir || !entries[2].IsDir || entries[2].KindLabel != "文件夹" {
		t.Fatalf("unexpected rank #2: %+v", entries[2])
	}
	for _, e := range entries {
		if e.Path == missingPath {
			t.Fatal("missing file should have been filtered out")
		}
	}

	// Verify noisy/hidden paths rank behind normal user documents.
	all := RankEntries([]string{noisyMod, hiddenFile, exactDoc}, "report", home, os.Stat, 10)
	if len(all) != 3 || all[0].Path != exactDoc {
		t.Fatalf("expected exactDoc first over noisy/hidden paths, got %+v", all)
	}
}

func TestHomeSearchContextEnablementLimitAndOpenAction(t *testing.T) {
	home := t.TempDir()
	var files []string
	for i := 0; i < 8; i++ {
		p := filepath.Join(home, "Documents", fmt.Sprintf("notes-%02d.txt", i))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}

	var opened string
	var openErr error
	notifyCh := make(chan struct{}, 4)

	tool := New(Options{
		Supported:   boolPtr(true),
		UserHomeDir: func() (string, error) { return home, nil },
		Debounce:    10 * time.Millisecond,
		Notify:      func() { notifyCh <- struct{}{} },
		OpenPath: func(path string) error {
			if openErr != nil {
				return openErr
			}
			opened = path
			return nil
		},
		Searcher: func(_ context.Context, query string, _ int) ([]string, error) {
			if strings.Contains(strings.ToLower(query), "notes") {
				return files, nil
			}
			return nil, nil
		},
	})
	t.Cleanup(tool.Close)

	reg := feature.NewRegistry()
	reg.Register(tool)
	enabled := []string{FeatureID}

	// Disabled plugin never returns results in Search or SearchContext.
	if got := reg.Search("", "notes", nil); len(got) != 0 {
		t.Fatalf("disabled plugin appeared in Search: %+v", got)
	}
	if got := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "notes"}, nil); len(got) != 0 {
		t.Fatalf("disabled plugin appeared in SearchContext: %+v", got)
	}

	// First home search schedules async search without blocking and notifies once ready.
	if got := reg.Search("", "notes", enabled); len(got) != 0 {
		t.Fatalf("expected non-blocking empty initial result, got %+v", got)
	}
	waitNotify(t, notifyCh)

	// Cached results now appear in Search and SearchContext, capped at homeResultLimit + 1 "more" entry.
	got := reg.Search("", "notes", enabled)
	if len(got) != homeResultLimit+1 {
		t.Fatalf("expected %d home results (including more), got %d: %+v", homeResultLimit+1, len(got), got)
	}
	if got[len(got)-1].Kind != feature.ResultEnter || got[len(got)-1].Payload == nil || got[len(got)-1].Payload.Text != "notes" {
		t.Fatalf("expected trailing enter-more result with payload, got %+v", got[len(got)-1])
	}

	ctxGot := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "notes"}, enabled)
	if len(ctxGot) != homeResultLimit+1 {
		t.Fatalf("expected SearchContext to return cached matches when enabled, got %d", len(ctxGot))
	}
	if len(reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "notes"}, nil)) != 0 {
		t.Fatal("disabled plugin must not appear in SearchContext even after cache warm-up")
	}

	// Open error surfaces friendly message; success opens expected path.
	openErr = errors.New("permission denied")
	if err := got[0].Execute(); err == nil || !strings.Contains(err.Error(), "无法打开") {
		t.Fatalf("expected friendly open error, got %v", err)
	}
	openErr = nil
	if err := got[0].Execute(); err != nil {
		t.Fatalf("unexpected open error: %v", err)
	}
	if opened != files[0] {
		t.Fatalf("opened = %q, want %q", opened, files[0])
	}
}

func TestUnsupportedPlatformAndErrors(t *testing.T) {
	unsupported := New(Options{Supported: boolPtr(false)})
	t.Cleanup(unsupported.Close)
	if unsupported.Supported() {
		t.Fatal("expected Supported() = false")
	}
	if got := unsupported.Match("readme"); len(got) != 0 {
		t.Fatalf("expected nil home matches on unsupported platform, got %+v", got)
	}
	if _, err := unsupported.SearchSync(context.Background(), "readme", 10); !errors.Is(err, ErrUnsupportedPlatform) {
		t.Fatalf("expected ErrUnsupportedPlatform, got %v", err)
	}

	// Timeout error mapping.
	timeoutTool := New(Options{
		Supported: boolPtr(true),
		Timeout:   25 * time.Millisecond,
		Searcher: func(ctx context.Context, _ string, _ int) ([]string, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	})
	t.Cleanup(timeoutTool.Close)
	if _, err := timeoutTool.SearchSync(context.Background(), "slow", 10); !errors.Is(err, ErrSearchTimeout) {
		t.Fatalf("expected ErrSearchTimeout, got %v", err)
	}

	// Spotlight missing error passthrough.
	missingTool := New(Options{
		Supported: boolPtr(true),
		Searcher: func(_ context.Context, _ string, _ int) ([]string, error) {
			return nil, ErrSpotlightUnavailable
		},
	})
	t.Cleanup(missingTool.Close)
	if _, err := missingTool.SearchSync(context.Background(), "demo", 10); !errors.Is(err, ErrSpotlightUnavailable) {
		t.Fatalf("expected ErrSpotlightUnavailable, got %v", err)
	}
}

func TestCustomViewSearchNavigationActionsAndReactivity(t *testing.T) {
	home := t.TempDir()
	docA := filepath.Join(home, "Documents", "alpha.md")
	dirB := filepath.Join(home, "Desktop", "alpha-dir")
	if err := os.MkdirAll(filepath.Dir(docA), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docA, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatal(err)
	}

	var opened, revealed, copied string
	var openErr error
	var hidden atomic.Int32
	var searchErr error

	tool := New(Options{
		Supported:   boolPtr(true),
		UserHomeDir: func() (string, error) { return home, nil },
		Debounce:    10 * time.Millisecond,
		OpenPath: func(path string) error {
			if openErr != nil {
				return openErr
			}
			opened = path
			return nil
		},
		RevealPath: func(path string) error {
			revealed = path
			return nil
		},
		CopyText: func(text string) error {
			copied = text
			return nil
		},
		Searcher: func(_ context.Context, query string, _ int) ([]string, error) {
			if searchErr != nil {
				return nil, searchErr
			}
			if strings.Contains(strings.ToLower(query), "alpha") {
				return []string{docA, dirB}, nil
			}
			return nil, nil
		},
	})
	t.Cleanup(tool.Close)

	reg := feature.NewRegistry()
	reg.Register(tool)
	panel := appview.NewPanel(appview.Options{
		Registry:       reg,
		InitialEnabled: []string{FeatureID},
		OnHide:         func() { hidden.Add(1) },
	})

	tt := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	defer tt.Close()

	panel.OpenFeature(FeatureID)
	tt.Frame()
	if !tt.HasText("输入文件名关键词开始搜索") {
		t.Fatalf("expected empty prompt, got %v", tt.Texts())
	}

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alpha")
	tt.Frame()
	waitUntil(t, func() bool {
		tt.Frame()
		return tt.HasText("alpha.md") && tt.HasText("alpha-dir")
	})

	// Move down to select alpha-dir, then copy its path.
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if err := tt.Click("复制路径"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if copied != dirB || !tt.HasText("已复制") {
		t.Fatalf("copy failed: copied=%q texts=%v", copied, tt.Texts())
	}

	// Reveal selected directory in Finder.
	if err := tt.Click("在文件夹中显示"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if revealed != dirB || hidden.Load() != 1 {
		t.Fatalf("reveal failed: revealed=%q hidden=%d", revealed, hidden.Load())
	}

	// Move back up to alpha.md; test open error keeps window open, then retry succeeds.
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	openErr = errors.New("app crashed")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if hidden.Load() != 1 || !strings.Contains(strings.Join(tt.Texts(), "\n"), "无法打开「alpha.md」") {
		t.Fatalf("expected error banner without hiding: hidden=%d texts=%v", hidden.Load(), tt.Texts())
	}
	openErr = nil
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if opened != docA || hidden.Load() != 2 {
		t.Fatalf("open failed: opened=%q hidden=%d", opened, hidden.Load())
	}

	// Verify no reactive untracked reads or static effects.
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestCustomViewUnsupportedMessage(t *testing.T) {
	tool := New(Options{Supported: boolPtr(false)})
	t.Cleanup(tool.Close)

	reg := feature.NewRegistry()
	reg.Register(tool)
	panel := appview.NewPanel(appview.Options{
		Registry:       reg,
		InitialEnabled: []string{FeatureID},
	})

	tt := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	defer tt.Close()

	panel.OpenFeature(FeatureID)
	tt.Frame()
	if !tt.HasText("当前系统不支持文件搜索") {
		t.Fatalf("expected unsupported message, got %v", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

