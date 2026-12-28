package appview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	jsonformatfeature "atools/internal/feature/jsonformat"
	"atools/internal/quickaction"
)

func TestJSONFormatContextTreeFoldPathAndActions(t *testing.T) {
	var copied []string
	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.6")
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{
		CopyText: func(s string) error {
			copied = append(copied, s)
			return nil
		},
	}))
	reg.Register(jsonformatfeature.New(func(s string) error {
		copied = append(copied, s)
		return nil
	}))

	// 1. Disabled plugin must not propose JSON 格式化 (nor any quickaction JSON entry) on home screen.
	panel := NewPanel(Options{Registry: reg, InitialEnabled: []string{}})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	sampleJSON := `{"icons":{"16":"icon16.png","48":"icon48.png"},"count":42,"active":true,"extra":null,"tags":["ui","json"]}`
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type(sampleJSON)
	tt.Frame()
	if tt.HasText("JSON 格式化") || tt.HasText("格式化 JSON") {
		t.Fatalf("disabled jsonformat plugin must not suggest JSON entries on home screen: %q", tt.Texts())
	}

	// 2. Enable via Plugin Market, return home, enter with JSON payload -> renders tree immediately.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("添加 JSON 格式化"); err != nil {
		t.Fatalf("enable JSON 格式化 in market: %v", err)
	}
	tt.Frame()
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type(sampleJSON)
	tt.Frame()
	if !tt.HasText("JSON 格式化") {
		t.Fatalf("expected JSON 格式化 contextual suggestion: %q", tt.Texts())
	}
	if tt.HasText("格式化 JSON") {
		t.Fatalf("unexpected duplicate quickaction 格式化 JSON suggestion: %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	// Verify parsed tree rendered key, string, number, bool, null, and container counts.
	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{`"icons"`, `"16"`, `"icon16.png"`, `42`, `true`, `null`, `2 keys`, `2 items`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected tree output to contain %q; got:\n%s", want, joined)
		}
	}

	// 3. Click node JSON.icons.16 -> updates path bar and copies path, key, and value.
	if err := tt.Click("JSON.icons.16"); err != nil {
		t.Fatalf("click node JSON.icons.16: %v", err)
	}
	tt.Frame()
	if !tt.HasText("JSON.icons.16") {
		t.Fatalf("expected path bar to show JSON.icons.16; texts=%q", tt.Texts())
	}
	if err := tt.Click("复制路径"); err != nil {
		t.Fatalf("click 复制路径: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || copied[0] != "JSON.icons.16" {
		t.Fatalf("copied path = %v, want [JSON.icons.16]", copied)
	}
	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click 复制 Key: %v", err)
	}
	tt.Frame()
	if len(copied) != 2 || copied[1] != "16" {
		t.Fatalf("copied key = %v, want [16]", copied)
	}
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value: %v", err)
	}
	tt.Frame()
	if len(copied) != 3 || copied[2] != "icon16.png" {
		t.Fatalf("copied value = %v, want [icon16.png]", copied)
	}

	// 4. Fold JSON.icons via arrow -> hides child rows and displays "{…} 2 keys" with inline preview; also brings JSON.tags[0] into view.
	if err := tt.Click("折叠 JSON.icons"); err != nil {
		t.Fatalf("click 折叠 JSON.icons: %v", err)
	}
	tt.Frame()
	foldedTexts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(foldedTexts, "{…} 2 keys") {
		t.Fatalf("expected collapsed summary '{…} 2 keys'; got:\n%s", foldedTexts)
	}
	if !strings.Contains(foldedTexts, `16: "icon16.png"`) {
		t.Fatalf("expected collapsed inline preview for JSON.icons; got:\n%s", foldedTexts)
	}
	if _, ok := tt.Find("JSON.icons.16"); ok {
		t.Fatalf("expected child row JSON.icons.16 to be hidden while JSON.icons is collapsed")
	}

	// 4a. Click array element JSON.tags[0] -> 复制 Key is disabled, 复制 Value copies element.
	if err := tt.Click("JSON.tags[0]"); err != nil {
		t.Fatalf("click node JSON.tags[0]: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click disabled 复制 Key on array element: %v", err)
	}
	tt.Frame()
	if len(copied) != 3 {
		t.Fatalf("disabled 复制 Key on array element must not copy; copied=%v", copied)
	}
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value on array element: %v", err)
	}
	tt.Frame()
	if len(copied) != 4 || copied[3] != "ui" {
		t.Fatalf("copied array element value = %v, want [ui]", copied)
	}

	if err := tt.Click("展开 JSON.icons"); err != nil {
		t.Fatalf("click 展开 JSON.icons: %v", err)
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), `"icon16.png"`) {
		t.Fatalf("expected icon16.png to reappear after unfolding; texts=%q", tt.Texts())
	}

	// 4b. Collapse all & expand all icon toolbar buttons.
	if err := tt.Click("折叠全部节点"); err != nil {
		t.Fatalf("click 折叠全部节点: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("JSON.icons.16"); ok {
		t.Fatalf("expected nested child row JSON.icons.16 hidden after collapse all")
	}
	if err := tt.Click("展开全部节点"); err != nil {
		t.Fatalf("click 展开全部节点: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("JSON.icons.16"); !ok {
		t.Fatalf("expected nested child row JSON.icons.16 visible after expand all")
	}

	// 5. Format, copy formatted, minify, copy compact.
	if err := tt.Click("格式化 JSON"); err != nil {
		t.Fatalf("click 格式化 JSON: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制格式化结果"); err != nil {
		t.Fatalf("click 复制格式化结果 (pretty): %v", err)
	}
	tt.Frame()
	if len(copied) != 5 || !strings.Contains(copied[4], "\n  \"icons\": {") {
		t.Fatalf("copied pretty = %v", copied)
	}

	if err := tt.Click("压缩 JSON"); err != nil {
		t.Fatalf("click 压缩 JSON: %v", err)
	}
	tt.Frame()
	if err := tt.Click("复制格式化结果"); err != nil {
		t.Fatalf("click 复制格式化结果 (compact): %v", err)
	}
	tt.Frame()
	if len(copied) != 6 || copied[5] != sampleJSON {
		t.Fatalf("copied compact = %q, want %q", copied[5], sampleJSON)
	}

	// 6. Responsive layout check across min/default/large panel sizes (no overlap or clipping).
	for _, size := range []ui.Size{
		{Width: PanelMinWidth, Height: PanelMinHeight},
		{Width: PanelWidth, Height: PanelHeight},
		{Width: 1040, Height: 680},
	} {
		tt.Resize(size.Width, size.Height)
		tt.Frame()
		left, leftOK := tt.Find("JSON 输入")
		right, rightOK := tt.Find("JSON 树形区域")
		inspector, inspOK := tt.Find("节点详情")
		pathText, pathOK := tt.Find("节点路径")
		btnPath, btnPathOK := tt.Find("复制路径")
		btnKey, btnKeyOK := tt.Find("复制 Key")
		btnVal, btnValOK := tt.Find("复制 Value")
		if !leftOK || !rightOK || !inspOK || !pathOK || !btnPathOK || !btnKeyOK || !btnValOK ||
			left.X+left.W >= right.X || right.X+right.W > size.Width ||
			left.Y != right.Y || left.Y+left.H > size.Height || inspector.Y+inspector.H > size.Height ||
			right.Y+right.H >= inspector.Y || left.W < 180 || right.W < 260 || left.H < 180 || right.H < 120 ||
			pathText.X+pathText.W > btnPath.X+0.5 ||
			btnPath.Y+btnPath.H > btnKey.Y+0.5 || btnKey.X+btnKey.W >= btnVal.X ||
			btnPath.X+btnPath.W > right.X+right.W+0.5 || btnVal.X+btnVal.W > right.X+right.W+0.5 {
			t.Fatalf("panel %v layout invalid: left=%+v right=%+v insp=%+v path=%+v btnPath=%+v btnKey=%+v btnVal=%+v",
				size, left, right, inspector, pathText, btnPath, btnKey, btnVal)
		}
	}

	// 6b. Pure-tree JSON-handle layout check (input pane toggled off -> side inspector).
	if err := tt.Click("切换输入区"); err != nil {
		t.Fatalf("click 切换输入区: %v", err)
	}
	tt.Frame()
	treeBox, treeOK := tt.Find("JSON 树形区域")
	sideBox, sideOK := tt.Find("节点详情面板")
	if !treeOK || !sideOK || treeBox.X+treeBox.W >= sideBox.X || sideBox.X+sideBox.W > 1040 {
		t.Fatalf("pure-tree layout invalid: tree=%+v side=%+v", treeBox, sideBox)
	}
	if err := tt.Click("切换输入区"); err != nil {
		t.Fatalf("restore input pane: %v", err)
	}
	tt.Frame()

	// 7. Clear input resets view cleanly.
	if err := tt.Click("清空输入"); err != nil {
		t.Fatalf("click 清空输入: %v", err)
	}
	tt.Frame()
	if !tt.HasText("粘贴 JSON 后自动渲染树形视图") {
		t.Fatalf("expected empty placeholder after clear; texts=%q", tt.Texts())
	}

	// 8. Reactive hygiene assertions (required by AGENTS.md).
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}

func TestJSONFormatInvalidErrorAndLargeJSONVirtualization(t *testing.T) {
	reg := feature.NewRegistry()
	reg.Register(jsonformatfeature.New(nil))

	// 1. Invalid JSON entered from home shows line & column error.
	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{jsonformatfeature.FeatureID},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type(`{"broken": 1,}`)
	tt.Frame()
	if !tt.HasText("JSON 格式化") {
		t.Fatalf("expected JSON 格式化 suggestion for broken JSON starting with '{': %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	errJoined := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(errJoined, "第 1 行，第 14 列") {
		t.Fatalf("expected line/column error message; got:\n%s", errJoined)
	}

	// 2. Large JSON (~1,200 nodes) enters cleanly and renders auto-collapsed virtualized tree.
	var b strings.Builder
	b.WriteString(`{"records":[`)
	for i := 0; i < 300; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"title":"row-%d","ok":true}`, i, i)
	}
	b.WriteString(`]}`)
	largeJSON := b.String()

	panel.enterFeatureWithPayload(jsonformatfeature.FeatureID, &feature.InputPayload{
		Kind: feature.InputText,
		Text: largeJSON,
	})
	tt.Frame()
	waitText(t, tt, "1202 节点")

	largeTexts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(largeTexts, "{…} 3 keys") {
		t.Fatalf("expected large JSON nested objects to auto-collapse with '{…} 3 keys'; got:\n%s", largeTexts)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("tt untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("tt static effects: %v", st)
	}
}
