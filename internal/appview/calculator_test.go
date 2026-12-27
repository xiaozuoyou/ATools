package appview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	calculatorfeature "atools/internal/feature/calculator"
)

func TestCalculatorSheet(t *testing.T) {
	var copied string
	registry := feature.NewRegistry()
	registry.Register(calculatorfeature.New(t.TempDir(), func(value string) error { copied = value; return nil }))
	panel := NewPanel(Options{Registry: registry, InitialEnabled: []string{}})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v %v", label, err, tt.Texts())
		}
		tt.Frame()
	}
	expect := func(label string) {
		t.Helper()
		tt.Frame()
		if !tt.HasText(label) {
			t.Fatalf("missing %s: %v", label, tt.Texts())
		}
	}
	click("插件市场")
	click("添加 计算器")
	click("返回首页")
	click("计算器")
	tt.Type("500*3")
	expect("= 1,500")
	click("复制结果")
	if copied != "1500" {
		t.Fatal(copied)
	}
	tt.Key(0, ui.KeyEnter)
	expect("500*3")
	tt.Type("ans/2=")
	expect("= 750")
	if tt.HasText("已复制") {
		t.Fatal("new result retained stale copy status")
	}
	click("新建稿纸")
	click("复用结果 ans/2")
	if panel.query.Peek() != "750" {
		t.Fatal(panel.query.Peek())
	}
	click("复用算式 500*3")
	expect("= 1,500")
	if panel.query.Peek() != "500*3" {
		t.Fatal(panel.query.Peek())
	}
	click("删除算式 500*3")
	if tt.HasText("复用算式 500*3") {
		t.Fatal("deletion failed")
	}
	click("清空历史")
	click("确认清空")
	expect("暂无记录")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("1+")
	tt.Key(0, ui.KeyEnter)
	expect("请检查算式和括号")
	expect("暂无记录")
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}
