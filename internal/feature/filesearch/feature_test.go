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

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/config"
	"atools/internal/feature"
	translatefeature "atools/internal/feature/translate"
	"atools/internal/theme"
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

func waitForView(t *testing.T, tt *ui.Tester, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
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

	// First home search schedules async search without blocking and returns a passive loading row.
	initial := reg.Search("", "notes", enabled)
	if len(initial) != 1 || initial[0].Kind != feature.ResultStatus || initial[0].Title != "正在搜索文件…" {
		t.Fatalf("expected non-blocking loading status row, got %+v", initial)
	}
	waitNotify(t, notifyCh)

	// Cached results now appear in manual Search, capped at homeResultLimit + 1 "more" entry,
	// with low scores so they never outrank tools or contextual actions.
	got := reg.Search("", "notes", enabled)
	if len(got) != homeResultLimit+1 {
		t.Fatalf("expected %d home results (including more), got %d: %+v", homeResultLimit+1, len(got), got)
	}
	if got[0].Score > 60 {
		t.Fatalf("home file result score = %d, want <= 60 so it never hijacks top suggestions", got[0].Score)
	}
	if got[len(got)-1].Kind != feature.ResultEnter || got[len(got)-1].Payload == nil || got[len(got)-1].Payload.Text != "notes" {
		t.Fatalf("expected trailing enter-more result with payload, got %+v", got[len(got)-1])
	}

	// File search must NEVER participate in clipboard wake SearchContext (even after cache warm-up).
	if ctxGot := reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "notes"}, enabled); len(ctxGot) != 0 {
		t.Fatalf("filesearch must not match SearchContext on clipboard wake, got %+v", ctxGot)
	}
	if len(reg.SearchContext(feature.InputPayload{Kind: feature.InputText, Text: "notes"}, nil)) != 0 {
		t.Fatal("disabled plugin must not appear in SearchContext")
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
	if _, ok := tt.Find("万能搜索框"); ok {
		t.Fatal("filesearch custom view must not render host top-bar search input")
	}
	if !tt.Focused("文件搜索输入框") {
		t.Fatal("expected internal filesearch input to be auto-focused upon entering")
	}
	if !tt.HasText("输入文件名关键词开始搜索") {
		t.Fatalf("expected empty prompt, got %v", tt.Texts())
	}

	// Typing immediately into the auto-focused internal search input runs live search.
	tt.Type("alpha")
	waitForView(t, tt, func() bool {
		return tt.HasText("alpha.md") && tt.HasText("alpha-dir")
	}, "alpha search results")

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

	// Clear button clears query & results while keeping focus in the search input.
	if err := tt.Click("清空搜索"); err != nil {
		t.Fatalf("click clear search: %v", err)
	}
	tt.Frame()
	if !tt.HasText("输入文件名关键词开始搜索") || tt.HasText("alpha.md") {
		t.Fatalf("clear button did not reset results: %v", tt.Texts())
	}
	if !tt.Focused("文件搜索输入框") {
		t.Fatal("expected clear button to keep focus in search input")
	}

	// First Esc clears non-empty input; second Esc returns to home and refocuses home search box.
	tt.Type("alpha")
	waitForView(t, tt, func() bool {
		return tt.HasText("alpha.md")
	}, "alpha search results before Esc")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText("输入文件名关键词开始搜索") || tt.HasText("最近使用") {
		t.Fatalf("first Esc should clear input without leaving filesearch: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText("最近使用") || !tt.Focused("万能搜索框") {
		t.Fatalf("second Esc should return home and focus home search box: texts=%v", tt.Texts())
	}

	// Verify no reactive untracked reads or static effects.
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestFileSearchSVGIconsSupportedByMyGo(t *testing.T) {
	if u := fsSearchIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("fsSearchIcon unsupported SVG features: %v", u)
	}
	if u := fsClearIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("fsClearIcon unsupported SVG features: %v", u)
	}
}

func TestCustomViewDetachedWindowAndInitialInput(t *testing.T) {
	home := t.TempDir()
	docA := filepath.Join(home, "Documents", "report-2026.md")
	docB := filepath.Join(home, "Desktop", "report-draft.txt")
	for _, p := range []string{docA, docB} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var opened string
	tool := New(Options{
		Supported:   boolPtr(true),
		UserHomeDir: func() (string, error) { return home, nil },
		Debounce:    10 * time.Millisecond,
		OpenPath: func(path string) error {
			opened = path
			return nil
		},
		Searcher: func(_ context.Context, query string, _ int) ([]string, error) {
			q := strings.ToLower(query)
			switch {
			case strings.Contains(q, "report"):
				return []string{docA, docB}, nil
			case strings.Contains(q, "draft"):
				return []string{docB}, nil
			default:
				return nil, nil
			}
		},
	})
	t.Cleanup(tool.Close)

	closed := 0
	dv := appview.NewDetachedView(appview.DetachedOptions{
		Feature:      tool,
		InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "report"},
		OnClose:      func() { closed++ },
	})
	tt := ui.NewTester(dv.View, appview.DetachedWidth, appview.DetachedHeight)
	defer tt.Close()

	waitForView(t, tt, func() bool {
		return tt.HasText("report-2026.md") && tt.HasText("report-draft.txt")
	}, "detached initial report results")
	if !tt.Focused("文件搜索输入框") {
		t.Fatal("expected detached filesearch input to be auto-focused")
	}

	// Pressing Enter opens selected item in detached mode without closing the window.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if opened != docA || closed != 0 {
		t.Fatalf("detached open: opened=%q closed=%d", opened, closed)
	}

	// Clear, type a new query directly in detached window, and verify fresh results.
	if err := tt.Click("清空搜索"); err != nil {
		t.Fatalf("click clear in detached window: %v", err)
	}
	tt.Frame()
	if !tt.HasText("输入文件名关键词开始搜索") {
		t.Fatalf("expected empty prompt after clear: %v", tt.Texts())
	}
	tt.Type("draft")
	waitForView(t, tt, func() bool {
		return tt.HasText("report-draft.txt") && !tt.HasText("report-2026.md")
	}, "detached draft results")

	// Esc clears query without closing detached window.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if closed != 0 || !tt.HasText("输入文件名关键词开始搜索") {
		t.Fatalf("detached Esc failed: closed=%d texts=%v", closed, tt.Texts())
	}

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

func TestHomeMoreResultsPrefillsFileSearchInput(t *testing.T) {
	home := t.TempDir()
	var files []string
	for i := 0; i < 8; i++ {
		p := filepath.Join(home, "Documents", fmt.Sprintf("invoice-%02d.pdf", i))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, p)
	}

	notifyCh := make(chan struct{}, 4)
	var panel *appview.Panel
	tool := New(Options{
		Supported:   boolPtr(true),
		UserHomeDir: func() (string, error) { return home, nil },
		Debounce:    10 * time.Millisecond,
		Notify: func() {
			notifyCh <- struct{}{}
		},
		Searcher: func(_ context.Context, query string, _ int) ([]string, error) {
			if strings.Contains(strings.ToLower(query), "invoice") {
				return files, nil
			}
			return nil, nil
		},
	})
	t.Cleanup(tool.Close)

	reg := feature.NewRegistry()
	reg.Register(tool)
	panel = appview.NewPanel(appview.Options{
		Registry:       reg,
		InitialEnabled: []string{FeatureID},
	})
	tt := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	defer tt.Close()

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("invoice")
	tt.Frame()
	waitNotify(t, notifyCh)
	panel.Refresh()
	tt.Frame()

	if err := tt.Click("在「文件搜索」中查看更多结果"); err != nil {
		t.Fatalf("click more results: %v (%v)", err, tt.Texts())
	}
	waitForView(t, tt, func() bool {
		return tt.HasText("找到 8 项") && tt.HasText("invoice-00.pdf")
	}, "prefilled invoice search results")
	// ui.List is virtualized: navigate down to scroll the 8th item (beyond homeResultLimit)
	// into the viewport rather than assuming all 8 rows fit under every platform's font metrics.
	for range len(files) - 1 {
		tt.Key(0, ui.KeyDown)
	}
	tt.Frame()
	if !tt.HasText("invoice-07.pdf") {
		t.Fatalf("expected 8th result invoice-07.pdf after scrolling list; texts=%q", tt.Texts())
	}
	if !tt.Focused("文件搜索输入框") {
		t.Fatal("expected internal file search input to be focused after entering via more results")
	}
	if _, ok := tt.Find("清空搜索"); !ok {
		t.Fatal("expected clear button visible for prefilled search query")
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestFileSearchInput2xOffscreenLightDarkPanelAndDetached(t *testing.T) {
	home := t.TempDir()
	docA := filepath.Join(home, "Documents", "design-spec.md")
	dirB := filepath.Join(home, "Desktop", "design-assets")
	if err := os.MkdirAll(filepath.Dir(docA), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(docA, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o755); err != nil {
		t.Fatal(err)
	}

	tool := New(Options{
		Supported:   boolPtr(true),
		UserHomeDir: func() (string, error) { return home, nil },
		Debounce:    10 * time.Millisecond,
		Searcher: func(_ context.Context, query string, _ int) ([]string, error) {
			if strings.Contains(strings.ToLower(query), "design") {
				return []string{docA, dirB}, nil
			}
			return nil, nil
		},
	})
	t.Cleanup(tool.Close)

	closeRGB := func(gotR, gotG, gotB uint8, want s.Color) bool {
		diff := func(a, b uint8) int {
			if a > b {
				return int(a - b)
			}
			return int(b - a)
		}
		return diff(gotR, want.R) <= 4 && diff(gotG, want.G) <= 4 && diff(gotB, want.B) <= 4
	}
	sampleAt := func(tt *ui.Tester, x, y int) (uint8, uint8, uint8) {
		r, g, b, _ := tt.Image().At(x, y).RGBA()
		return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
	}
	checkFrame := func(t *testing.T, tt *ui.Tester, mode string, w, h int, topLabel, wantSurfaceHex, wantCanvasHex string) {
		t.Helper()
		tt.Frame()
		img := tt.Image()
		if img.Bounds().Dx() != w*2 || img.Bounds().Dy() != h*2 {
			t.Fatalf("%s 2x bounds = %v, want %dx%d", mode, img.Bounds(), w*2, h*2)
		}
		if _, ok := tt.Find("万能搜索框"); ok {
			t.Fatalf("%s: unexpected host search input", mode)
		}
		topRect, ok := tt.Find(topLabel)
		if !ok {
			t.Fatalf("%s: missing %s", mode, topLabel)
		}
		barRect, ok := tt.Find("文件搜索栏")
		if !ok || barRect.H < theme.ToolInputHeight-1 || barRect.W < 400 {
			t.Fatalf("%s: invalid search bar rect %+v (ok=%v)", mode, barRect, ok)
		}
		rowRect, ok := tt.Find("design-spec.md")
		if !ok {
			t.Fatalf("%s: missing search result row", mode)
		}
		if barRect.Y < topRect.Y+topRect.H || barRect.Y+barRect.H > rowRect.Y+1 {
			t.Fatalf("%s: search bar must sit between %s (%+v) and result row (%+v), got %+v", mode, topLabel, topRect, rowRect, barRect)
		}
		if barRect.X < 0 || barRect.X+barRect.W > float32(w)+0.5 {
			t.Fatalf("%s: search bar out of bounds: %+v", mode, barRect)
		}
		sr, sg, sb := sampleAt(tt, int((barRect.X+barRect.W-36)*2), int((barRect.Y+barRect.H/2)*2))
		if !closeRGB(sr, sg, sb, s.Hex(wantSurfaceHex)) {
			t.Fatalf("%s 2x input bg rgb=(%d,%d,%d), want BgSurface %s", mode, sr, sg, sb, wantSurfaceHex)
		}
		cr, cg, cb := sampleAt(tt, int(6*2), int((barRect.Y+barRect.H/2)*2))
		if !closeRGB(cr, cg, cb, s.Hex(wantCanvasHex)) {
			t.Fatalf("%s 2x canvas bg rgb=(%d,%d,%d), want BgWindow %s", mode, cr, cg, cb, wantCanvasHex)
		}
	}

	// 1. Main panel (Light + Dark) at 2x scale.
	reg := feature.NewRegistry()
	reg.Register(tool)
	panel := appview.NewPanel(appview.Options{
		Registry:          reg,
		InitialEnabled:    []string{FeatureID},
		InitialAppearance: config.AppearanceLight,
		OnDetach:          func(appview.DetachRequest) {},
	})
	pt := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	defer pt.Close()
	pt.SetScale(2)
	panel.OpenFeature(FeatureID)
	pt.Frame()
	pt.Type("design")
	waitForView(t, pt, func() bool {
		return pt.HasText("design-spec.md")
	}, "panel design search results")
	checkFrame(t, pt, "panel-light", appview.PanelWidth, appview.PanelHeight, "顶部输入栏", theme.LightColors.BgSurface, theme.LightColors.BgWindow)
	panel.SetAppearance(config.AppearanceDark)
	checkFrame(t, pt, "panel-dark", appview.PanelWidth, appview.PanelHeight, "顶部输入栏", theme.DarkColors.BgSurface, theme.DarkColors.BgWindow)
	if len(pt.Untracked()) != 0 || len(pt.StaticEffects()) != 0 {
		t.Fatalf("panel reactive issues: %v %v", pt.Untracked(), pt.StaticEffects())
	}

	// 2. Detached window (Light + Dark) at 2x scale.
	dv := appview.NewDetachedView(appview.DetachedOptions{
		Feature:           tool,
		InitialInput:      &feature.InputPayload{Kind: feature.InputText, Text: "design"},
		InitialAppearance: config.AppearanceLight,
	})
	dt := ui.NewTester(dv.View, appview.DetachedWidth, appview.DetachedHeight)
	defer dt.Close()
	dt.SetScale(2)
	dt.SetTitleBar(ui.TitleBar{Height: theme.DetachedTitleBarHeight, Left: 68, Bottom: 26, ControlsLeft: 14})
	waitForView(t, dt, func() bool {
		return dt.HasText("design-spec.md")
	}, "detached design search results")
	checkFrame(t, dt, "detached-light", appview.DetachedWidth, appview.DetachedHeight, "独立窗口标题栏", theme.LightColors.BgSurface, theme.LightColors.BgWindow)
	dv.SetAppearance(config.AppearanceDark)
	checkFrame(t, dt, "detached-dark", appview.DetachedWidth, appview.DetachedHeight, "独立窗口标题栏", theme.DarkColors.BgSurface, theme.DarkColors.BgWindow)
	if len(dt.Untracked()) != 0 || len(dt.StaticEffects()) != 0 {
		t.Fatalf("detached reactive issues: %v %v", dt.Untracked(), dt.StaticEffects())
	}
}

func TestClipboardWakeAndHomeSearchDoNotHijackWithFileSearch(t *testing.T) {
	home := t.TempDir()
	docPath := filepath.Join(home, "Documents", "report-summary.md")
	onlyFile := filepath.Join(home, "Documents", "9988_only_file.txt")
	for _, p := range []string{docPath, onlyFile} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("ok"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	blockReport := make(chan struct{})
	blockOnlyFile := make(chan struct{})
	var searchCalls atomic.Int32
	notifyCh := make(chan struct{}, 8)
	var opened string

	var panel *appview.Panel
	tool := New(Options{
		Supported:   boolPtr(true),
		UserHomeDir: func() (string, error) { return home, nil },
		Debounce:    10 * time.Millisecond,
		Notify: func() {
			notifyCh <- struct{}{}
		},
		OpenPath: func(path string) error {
			opened = path
			return nil
		},
		Searcher: func(ctx context.Context, query string, _ int) ([]string, error) {
			searchCalls.Add(1)
			q := strings.ToLower(query)
			switch {
			case strings.Contains(q, "report"):
				select {
				case <-blockReport:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				return []string{docPath}, nil
			case strings.Contains(q, "9988"):
				select {
				case <-blockOnlyFile:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
				return []string{onlyFile}, nil
			default:
				return nil, nil
			}
		},
	})
	t.Cleanup(tool.Close)

	reg := feature.NewRegistry()
	reg.Register(tool)
	reg.Register(translatefeature.New(nil))

	var snap *appview.ClipboardSnapshot
	panel = appview.NewPanel(appview.Options{
		Registry:        reg,
		InitialEnabled:  []string{FeatureID},
		OnReadClipboard: func() *appview.ClipboardSnapshot { return snap },
	})
	tt := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	defer tt.Close()

	// 1. Copying plain text and waking ATools with filesearch enabled must stay on the home grid
	// and never trigger Spotlight or pretend to enter File Search.
	snap = &appview.ClipboardSnapshot{Text: "report"}
	panel.PrepareShow()
	tt.Frame()
	if !tt.HasText("最近使用") {
		t.Fatalf("wake with copied plain text should remain on home grid, texts=%q", tt.Texts())
	}
	if tt.HasText("正在搜索文件…") || tt.HasText("report-summary.md") {
		t.Fatalf("wake clipboard text must not trigger file search UI, texts=%q", tt.Texts())
	}
	if searchCalls.Load() != 0 {
		t.Fatalf("wake clipboard text should not invoke Spotlight searcher, calls=%d", searchCalls.Load())
	}

	// 2. Wake with translate + filesearch enabled: shows ONLY translate suggestion, never filesearch.
	panel.SetEnabledPlugins([]string{FeatureID, translatefeature.FeatureID})
	panel.PrepareShow()
	tt.Frame()
	if !tt.HasText("翻译：report") || tt.HasText("正在搜索文件…") {
		t.Fatalf("wake with translate should not show file search loading, texts=%q", tt.Texts())
	}
	if searchCalls.Load() != 0 {
		t.Fatalf("wake with translate should not trigger filesearch, calls=%d", searchCalls.Load())
	}

	// 3. Typing/pasting "report" into home search box runs filesearch asynchronously,
	// shows the loading placeholder row without blocking UI, and keeps translate as default selection.
	snap = nil
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("report")
	tt.Frame()
	if !tt.HasText("翻译：report") || !tt.HasText("正在搜索文件…") {
		t.Fatalf("expected translate + file search loading row while blocked, texts=%q", tt.Texts())
	}

	// Unblock searcher and refresh: file result arrives below translate without stealing selection.
	close(blockReport)
	waitNotify(t, notifyCh)
	panel.Refresh()
	tt.Frame()
	if !tt.HasText("report-summary.md") || tt.HasText("正在搜索文件…") {
		t.Fatalf("expected file result to replace loading row, texts=%q", tt.Texts())
	}

	// Pressing Enter activates the default selection (translate), NOT file search.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if opened != "" || !tt.HasText("翻译") {
		t.Fatalf("Enter should activate translate rather than opening file: opened=%q texts=%q", opened, tt.Texts())
	}

	// 4. Typing a file-only query while searcher is blocked shows loading row,
	// and pressing Enter during loading must NOT enter File Search or hide.
	panel.SetEnabledPlugins([]string{FeatureID})
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("9988")
	tt.Frame()
	if !tt.HasText("正在搜索文件…") {
		t.Fatalf("expected loading row for file-only query, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if tt.HasText("文件搜索输入框") || opened != "" {
		t.Fatalf("pressing Enter on loading status row must be a no-op: opened=%q texts=%q", opened, tt.Texts())
	}

	close(blockOnlyFile)
	waitNotify(t, notifyCh)
	panel.Refresh()
	tt.Frame()
	if !tt.HasText("9988_only_file.txt") || tt.HasText("正在搜索文件…") {
		t.Fatalf("expected async file result after loading completes, texts=%q", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

