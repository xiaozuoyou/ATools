package appview

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	jsonformatfeature "atools/internal/feature/jsonformat"
)

func TestJSONFormatContextTreeFoldPathAndActions(t *testing.T) {
	var copied []string
	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.6")
	reg.Register(jsonformatfeature.New(func(s string) error {
		copied = append(copied, s)
		return nil
	}))

	// 1. Disabled plugin must not propose JSON 格式化 on home screen.
	panel := NewPanel(Options{Registry: reg, InitialEnabled: []string{}})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	sampleJSON := `{"icons":{"16":"icon16.png","48":"icon48.png"},"count":42,"active":true,"extra":null,"tags":["ui","json"]}`
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type(sampleJSON)
	tt.Frame()
	if tt.HasText("JSON 格式化") {
		t.Fatalf("disabled jsonformat plugin must not suggest on home screen: %q", tt.Texts())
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

	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	// Verify parsed tree rendered key, string, number, bool, null, and container counts.
	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{`"icons"`, `"16"`, `"icon16.png"`, `42`, `true`, `null`, `2 keys`, `2 items`} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected tree output to contain %q; got:\n%s", want, joined)
		}
	}

	// 3. Click node JSON.icons.16 -> updates path bar and copies path.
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

	// 4. Fold JSON.icons via arrow -> hides children and displays "{…} 2 keys"; unfold restores.
	if err := tt.Click("折叠 JSON.icons"); err != nil {
		t.Fatalf("click 折叠 JSON.icons: %v", err)
	}
	tt.Frame()
	foldedTexts := strings.Join(tt.Texts(), "\n")
	if !strings.Contains(foldedTexts, "{…} 2 keys") {
		t.Fatalf("expected collapsed summary '{…} 2 keys'; got:\n%s", foldedTexts)
	}
	if strings.Contains(foldedTexts, `"icon16.png"`) {
		t.Fatalf("expected icon16.png to be hidden while JSON.icons is collapsed; got:\n%s", foldedTexts)
	}
	if err := tt.Click("展开 JSON.icons"); err != nil {
		t.Fatalf("click 展开 JSON.icons: %v", err)
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), `"icon16.png"`) {
		t.Fatalf("expected icon16.png to reappear after unfolding; texts=%q", tt.Texts())
	}

	// 4b. Collapse all & expand all toolbar buttons.
	if err := tt.Click("折叠全部节点"); err != nil {
		t.Fatalf("click 折叠全部节点: %v", err)
	}
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), "\n"), `"icon16.png"`) {
		t.Fatalf("expected nested children hidden after collapse all; texts=%q", tt.Texts())
	}
	if err := tt.Click("展开全部节点"); err != nil {
		t.Fatalf("click 展开全部节点: %v", err)
	}
	tt.Frame()
	if !strings.Contains(strings.Join(tt.Texts(), "\n"), `"icon16.png"`) {
		t.Fatalf("expected nested children visible after expand all; texts=%q", tt.Texts())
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
	if len(copied) != 2 || !strings.Contains(copied[1], "\n  \"icons\": {") {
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
	if len(copied) != 3 || copied[2] != sampleJSON {
		t.Fatalf("copied compact = %q, want %q", copied[2], sampleJSON)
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
		pathBar, pathOK := tt.Find("节点路径")
		if !leftOK || !rightOK || !pathOK || left.X+left.W >= right.X || right.X+right.W > size.Width ||
			left.Y != right.Y || left.Y+left.H > size.Height || pathBar.Y+pathBar.H > size.Height ||
			right.Y+right.H >= pathBar.Y || left.W < 180 || right.W < 260 || left.H < 180 || right.H < 140 {
			t.Fatalf("panel %v layout invalid: left=%+v right=%+v path=%+v", size, left, right, pathBar)
		}
	}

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
