package appview

import (
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	clipboardfeature "atools/internal/feature/clipboard"
	"atools/internal/history"
)

func TestClipboardCategoryTabsKeyboardAndFileWriteBack(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("alpha text entry"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddImage(samplePNG(t)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddFiles([]string{"/Users/demo/Downloads/design.fig"}); err != nil {
		t.Fatal(err)
	}

	var wrote []history.Item
	hidden := 0
	reg := feature.NewRegistry()
	reg.Register(clipboardfeature.New(store, func(it history.Item) error {
		wrote = append(wrote, it)
		return nil
	}))

	panel := NewPanel(Options{
		Registry:       reg,
		TriggerHint:    "双击 Ctrl",
		InitialEnabled: []string{clipboardfeature.FeatureID},
		OnHide:         func() { hidden++ },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	// Enter clipboard view -> defaults to "全部" tab with all 3 items.
	tt.Click("剪贴板")
	tt.Frame()
	if panel.activeTab.Peek() != clipboardfeature.TabAll {
		t.Fatalf("initial tab = %q, want %q", panel.activeTab.Peek(), clipboardfeature.TabAll)
	}
	if got := panel.results.Peek(); len(got) != 3 {
		t.Fatalf("TabAll results = %d, want 3", len(got))
	}
	joined := strings.Join(tt.Texts(), "\n")
	for _, label := range []string{"全部", "文本", "图片", "文件", "3 条"} {
		if !strings.Contains(joined, label) {
			t.Fatalf("missing tab/count %q in:\n%s", label, joined)
		}
	}

	// Click "文本" tab -> shows only text item without leading icon.
	tt.Click("分类 文本")
	tt.Frame()
	textRes := panel.results.Peek()
	if panel.activeTab.Peek() != clipboardfeature.TabText || len(textRes) != 1 || textRes[0].Title != "alpha text entry" {
		t.Fatalf("TabText state = (%q, %+v)", panel.activeTab.Peek(), textRes)
	}
	if len(textRes[0].IconPNG) != 0 {
		t.Fatalf("text item should have no leading IconPNG")
	}

	// Keyboard Tab cycles: 文本 -> 图片 -> 文件.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if panel.activeTab.Peek() != clipboardfeature.TabImage || len(panel.results.Peek()) != 1 {
		t.Fatalf("expected TabImage after KeyTab, got (%q, %+v)", panel.activeTab.Peek(), panel.results.Peek())
	}

	tt.Key(0, ui.KeyTab)
	tt.Frame()
	fileRes := panel.results.Peek()
	if panel.activeTab.Peek() != clipboardfeature.TabFiles || len(fileRes) != 1 || fileRes[0].Title != "design.fig" {
		t.Fatalf("expected TabFiles after second KeyTab, got (%q, %+v)", panel.activeTab.Peek(), fileRes)
	}

	// Searching inside active "文件" tab filters only file entries.
	tt.Focus("万能搜索框")
	tt.Type("alpha")
	tt.Frame()
	if len(panel.results.Peek()) != 0 || !slices.Contains(tt.Texts(), "无匹配结果") {
		t.Fatalf("search for text inside TabFiles should return empty, got %+v", panel.results.Peek())
	}

	// Search matching filename inside TabFiles and press Enter to write files back to clipboard.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("design")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(wrote) != 1 || wrote[0].Kind != history.KindFiles || wrote[0].Files[0] != "/Users/demo/Downloads/design.fig" {
		t.Fatalf("expected file writeBack on Enter, wrote=%+v", wrote)
	}
	if hidden != 1 {
		t.Fatalf("expected panel to hide after successful writeBack, hidden=%d", hidden)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reactive reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
}

func TestClipboardRootSearchShowsIconAndScopedOmitsIcon(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("alpha root query"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddFiles([]string{"/Users/demo/Downloads/brief.pdf"}); err != nil {
		t.Fatal(err)
	}

	reg := feature.NewRegistry()
	clipFeat := clipboardfeature.New(store, nil)
	reg.Register(clipFeat)

	panel := NewPanel(Options{
		Registry:       reg,
		TriggerHint:    "双击 Ctrl",
		InitialEnabled: []string{clipboardfeature.FeatureID},
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	// Root text search: clipboard text item has clipboard IconPNG.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("alpha")
	tt.Frame()
	res := panel.results.Peek()
	if len(res) != 1 || res[0].Title != "alpha root query" || len(res[0].IconPNG) == 0 {
		t.Fatalf("root text clipboard result should carry IconPNG, got %+v", res)
	}

	// Root file search: clipboard file item has clipboard IconPNG.
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("brief")
	tt.Frame()
	res = panel.results.Peek()
	if len(res) != 1 || res[0].Title != "brief.pdf" || len(res[0].IconPNG) == 0 {
		t.Fatalf("root file clipboard result should carry IconPNG, got %+v", res)
	}

	// Return home and enter clipboard tool: text and file items omit IconPNG.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click("剪贴板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	scoped := panel.results.Peek()
	if len(scoped) != 2 {
		t.Fatalf("scoped clipboard results len = %d, want 2", len(scoped))
	}
	for _, r := range scoped {
		if len(r.IconPNG) != 0 {
			t.Fatalf("scoped clipboard row %q should omit IconPNG, got %d bytes", r.Title, len(r.IconPNG))
		}
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reactive reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}
}
