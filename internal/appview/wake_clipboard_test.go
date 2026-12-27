package appview

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	imgcompressfeature "atools/internal/feature/imgcompress"
	timestampfeature "atools/internal/feature/timestamp"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/quickaction"
	"atools/internal/theme"
)

func TestWakeAutoReadClipboardImagePathURLAndManualSearch(t *testing.T) {
	home := t.TempDir()
	downloads := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		t.Fatal(err)
	}
	sampleFile := filepath.Join(downloads, "notes.txt")
	if err := os.WriteFile(sampleFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	var revealed, openedPath, openedURL, copiedText string
	var openErr error
	hiddenCount := 0

	reg := feature.NewRegistry()
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{
		RevealPath: func(path string) error {
			if openErr != nil {
				return openErr
			}
			revealed = path
			return nil
		},
		OpenPath: func(path string) error {
			openedPath = path
			return nil
		},
		OpenURL: func(raw string) error {
			openedURL = raw
			return nil
		},
		CopyText: func(s string) error {
			copiedText = s
			return nil
		},
		UserHomeDir: func() (string, error) { return home, nil },
	}))
	reg.Register(imgcompressfeature.New(nil, nil))
	reg.Register(timestampfeature.New(nil))
	reg.Register(urlencodefeature.New(nil))

	var snap *ClipboardSnapshot
	panel := NewPanel(Options{
		Registry:        reg,
		TriggerHint:     "双击 Ctrl",
		InitialEnabled:  []string{"imgcompress", "urlencode"},
		OnReadClipboard: func() *ClipboardSnapshot { return snap },
		OnHide:          func() { hiddenCount++ },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	// 1. Clipboard has an existing local path -> auto-suggests reveal & open even without enabling any plugin.
	snap = &ClipboardSnapshot{Text: "~/Downloads/notes.txt"}
	panel.PrepareShow()
	tt.Frame()
	if panel.isHomeGridPeek() {
		t.Fatal("expected wake with existing local path to show contextual suggestions instead of home grid")
	}
	joined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(joined, "在文件夹中显示") || !strings.Contains(joined, "打开文件") {
		t.Fatalf("missing local path suggestions:\n%s", joined)
	}

	// Execute error surfaces friendly banner and keeps window open.
	openErr = errors.New("reveal unavailable")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if hiddenCount != 0 || !strings.Contains(strings.Join(tt.Texts(), "\n"), "在文件夹中显示失败") {
		t.Fatalf("expected error banner without hiding: hidden=%d texts=%v", hiddenCount, tt.Texts())
	}

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hiddenCount != 0 || tt.HasText("动作错误提示") || !tt.HasText("在文件夹中显示") {
		t.Fatal("Esc should only dismiss the error", tt.Texts())
	}

	// Succeeding reveal invokes handler and hides panel.
	openErr = nil
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if revealed != sampleFile || hiddenCount != 1 {
		t.Fatalf("reveal = (%q, hidden=%d), want (%q, 1)", revealed, hiddenCount, sampleFile)
	}
	_ = openedPath

	// 2. Clipboard has a non-existent path -> no false positive, normal home grid shown.
	snap = &ClipboardSnapshot{Text: "~/Downloads/missing-file.txt"}
	panel.PrepareShow()
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatalf("expected normal home grid for non-existent path, results=%+v", panel.results.Peek())
	}

	// 3. Clipboard has an HTTP URL -> shows "在浏览器中打开" (system) AND "URL 编码" (enabled plugin),
	// while disabled timestamp plugin does not appear.
	snap = &ClipboardSnapshot{Text: "https://example.com/docs"}
	panel.PrepareShow()
	tt.Frame()
	res := panel.results.Peek()
	if len(res) < 2 || res[0].Title != "在浏览器中打开" {
		t.Fatalf("expected browser open first + urlencode suggestion, got %+v", res)
	}
	hasURLEncode := slices.ContainsFunc(res, func(r feature.Result) bool { return r.FeatureID == "urlencode" })
	if !hasURLEncode {
		t.Fatalf("expected enabled urlencode plugin suggestion alongside browser open, got %+v", res)
	}

	// Typing manually into the search box seamlessly switches to normal manual search without interference.
	tt.Focus("万能搜索框")
	tt.Type("插件")
	tt.Frame()
	if !slices.ContainsFunc(panel.results.Peek(), func(r feature.Result) bool { return r.FeatureID == feature.MarketID }) {
		t.Fatalf("expected manual search for 插件 to match Plugin Market, got %+v", panel.results.Peek())
	}
	// Clearing typed text returns to clipboard URL suggestion; Enter opens URL.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if openedURL != "https://example.com/docs" || hiddenCount != 2 {
		t.Fatalf("openURL = (%q, hidden=%d), want (https://example.com/docs, 2)", openedURL, hiddenCount)
	}

	// 4. Disabled plugin (timestamp) produces NO wake suggestion for a Unix timestamp.
	snap = &ClipboardSnapshot{Text: "1735286400"}
	panel.PrepareShow()
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatalf("expected disabled timestamp plugin to produce no wake suggestion, got %+v", panel.results.Peek())
	}

	// 5. Clipboard has a math expression -> system quick action works regardless of enabled plugins.
	snap = &ClipboardSnapshot{Text: "18 * 4 + 2"}
	panel.PrepareShow()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if copiedText != "74" || hiddenCount != 3 {
		t.Fatalf("copied math = (%q, hidden=%d), want (74, 3)", copiedText, hiddenCount)
	}

	// 6. Clipboard has a raw PNG image -> auto-attaches image chip and shows enabled imgcompress;
	// typing and clearing query keeps the image chip active for re-matching.
	imageConsumed := false
	snap = &ClipboardSnapshot{Image: samplePNG(t), Consume: func() { imageConsumed = true }}
	panel.PrepareShow()
	tt.Frame()
	if panel.attachedImage.Peek() == nil {
		t.Fatal("expected clipboard image to auto-attach on wake")
	}
	if !slices.ContainsFunc(panel.results.Peek(), func(r feature.Result) bool { return r.FeatureID == "imgcompress" }) {
		t.Fatalf("expected imgcompress suggestion for wake clipboard image, got %+v", panel.results.Peek())
	}
	tt.Focus("万能搜索框")
	tt.Type("不存在的工具")
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if panel.attachedImage.Peek() == nil || !slices.ContainsFunc(panel.results.Peek(), func(r feature.Result) bool { return r.FeatureID == "imgcompress" }) {
		t.Fatal("clearing typed query should keep wake clipboard image and its suggestions intact")
	}

	// Clearing image chip via Backspace returns cleanly to the home tool grid.
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if panel.attachedImage.Peek() != nil || !panel.isHomeGridPeek() {
		t.Fatal("Backspace with empty query should dismiss image chip and return to home grid")
	}

	if !imageConsumed {
		t.Fatal("image dismissal did not consume")
	}
	imageConsumed = false
	panel.PrepareShow()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !imageConsumed || panel.activeFeature.Peek() != "imgcompress" {
		t.Fatal("image tool did not consume")
	}

	// 7. Ordinary text / empty clipboard -> stays on normal home navigation grid.
	snap = &ClipboardSnapshot{Text: "普通一段中文内容"}
	panel.PrepareShow()
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatalf("ordinary text should stay on home grid, got %+v", panel.results.Peek())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reactive reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
}

func TestWakePreviewLayoutAndDismiss(t *testing.T) {
	const url = "https://example.com/docs"
	reg := feature.NewRegistry()
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{OpenURL: func(string) error { return nil }}))
	hidden := false
	consumed := false
	panel := NewPanel(Options{
		Registry: reg,
		OnReadClipboard: func() *ClipboardSnapshot {
			if consumed {
				return nil
			}
			return &ClipboardSnapshot{Text: url, Consume: func() { consumed = true }}
		},
		OnHide: func() { hidden = true },
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()
	panel.PrepareShow()
	tt.Frame()
	if slices.Contains(tt.Texts(), "剪贴板") || !slices.Contains(tt.Texts(), url) || !tt.HasText("×") {
		t.Error("expected only URL preview and clear button", tt.Texts())
	}
	for _, label := range []string{"万能搜索框", "清除剪贴板建议", "在浏览器中打开"} {
		box, ok := tt.Find(label)
		if label == "清除剪贴板建议" && (box.W < 24 || box.H < 24) {
			t.Errorf("clear target too small: %+v", box)
		}
		if !ok || tt.DragRegionAt(ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}) {
			t.Errorf("%s missing or draggable", label)
		}
	}
	chip, ok := tt.Find("剪贴板上下文")
	if !ok || chip.X != theme.SpaceXL || chip.Y != theme.SpaceMD || chip.H > 30 {
		t.Fatalf("unexpected preview bounds: %+v", chip)
	}
	input, _ := tt.Find("万能搜索框")
	row, _ := tt.Find("在浏览器中打开")
	headerBottom := max(chip.Y+chip.H, input.Y+input.H)
	if row.Y < headerBottom || row.Y > headerBottom+theme.Space5XL ||
		row.H < theme.IconSizeRow+2*theme.SpaceSM || row.H > 56 ||
		row.X != theme.SpaceMD || row.X+row.W != PanelWidth-theme.SpaceMD || row.Y+row.H > PanelHeight {
		t.Fatalf("unexpected suggestion bounds: %+v, header bottom: %.1f", row, headerBottom)
	}
	if !tt.DragRegionAt(ui.Point{X: chip.X / 2, Y: chip.Y + chip.H/2}) {
		t.Error("blank header margin should drag the window")
	}
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("query")
	tt.Frame()
	if tt.HasText("剪贴板上下文") {
		t.Fatal("search should replace the preview")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden || consumed || !tt.HasText("在浏览器中打开") {
		t.Fatal("Esc should clear search and restore the preview", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden || !consumed || !tt.HasText("插件市场") {
		t.Fatal("Esc back-out should return home and consume the suggestion", tt.Texts())
	}
	// 后退已消费本次读取，再次唤醒不应重复识别。
	panel.PrepareShow()
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatal("suggestion should not return after Esc back-out consumed it")
	}
	if hidden {
		t.Error("PrepareShow should not hide the panel")
	}
	tt.Key(0, ui.KeyEscape)
	if !hidden {
		t.Error("home Esc should hide")
	}
	hidden = false
	consumed = false
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("清除剪贴板建议"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatal("clear button did not restore home")
	}
	panel.PrepareShow()
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatal("closed suggestion returned")
	}
	consumed = false
	panel.PrepareShow()
	tt.Frame()
	tt.Focus("万能搜索框")
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !panel.isHomeGridPeek() {
		t.Fatal("Backspace did not restore home")
	}
	if !consumed {
		t.Fatal("Backspace did not consume")
	}
	consumed = false
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("在浏览器中打开"); err != nil {
		t.Fatal(err)
	}
	if !consumed {
		t.Fatal("click did not consume")
	}
	consumed = false
	panel.PrepareShow()
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	if !consumed {
		t.Fatal("Enter did not consume")
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: %v %v", tt.Untracked(), tt.StaticEffects())
	}
}
