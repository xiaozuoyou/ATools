package appview

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	calculatorfeature "atools/internal/feature/calculator"
	"atools/internal/theme"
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
	if _, ok := tt.Find("万能搜索框"); ok {
		t.Fatal("calculator view must not render host top-bar search input")
	}
	if !tt.Focused("算式输入框") {
		t.Fatal("expected calculator expression input to be auto-focused")
	}
	tt.Type("500*3")
	expect("= 1,500")
	click("复制结果")
	if copied != "1500" {
		t.Fatal(copied)
	}
	if !tt.HasText("已复制") || !tt.HasExactText("复制") {
		t.Fatalf("expected toast 已复制 while keeping button label 复制: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	expect("500*3")
	tt.Type("ans/2=")
	expect("= 750")
	tt.Advance(1600 * time.Millisecond)
	if tt.HasText("已复制") {
		t.Fatal("copy toast did not auto-dismiss after timeout")
	}
	click("新建稿纸")
	click("复用结果 ans/2")
	expect("= 750")
	tt.Type("+50")
	expect("= 800")
	click("清空算式")
	expect("输入算式开始计算")
	click("复用算式 500*3")
	expect("= 1,500")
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
	// First Esc clears non-empty expression input without exiting calculator; second Esc returns home and refocuses home search box.
	tt.Key(0, ui.KeyEscape)
	expect("输入算式开始计算")
	if tt.HasText("最近使用") {
		t.Fatal("first Esc with non-empty expression should clear input instead of exiting")
	}
	tt.Key(0, ui.KeyEscape)
	expect("最近使用")
	if !tt.Focused("万能搜索框") {
		t.Fatal("expected home search box to regain focus after exiting calculator")
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}

func TestCalculatorDetachedWindowAndInitialInput(t *testing.T) {
	var copied string
	calc := calculatorfeature.New(t.TempDir(), func(value string) error { copied = value; return nil })
	closed := 0
	dv := NewDetachedView(DetachedOptions{
		Feature:      calc,
		InitialInput: &feature.InputPayload{Kind: feature.InputText, Text: "120*4"},
		OnClose:      func() { closed++ },
	})
	tt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	defer tt.Close()
	tt.Frame()

	if !tt.Focused("算式输入框") {
		t.Fatal("expected detached calculator expression input to be auto-focused")
	}
	if !tt.HasText("= 480") {
		t.Fatalf("expected InitialInput to evaluate immediately: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("120*4") {
		t.Fatalf("expected recorded formula in sheet/history: %v", tt.Texts())
	}
	tt.Type("ans+20=")
	tt.Frame()
	if !tt.HasText("= 500") {
		t.Fatalf("expected ans evaluation in detached window: %v", tt.Texts())
	}
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("click copy in detached calculator: %v", err)
	}
	tt.Frame()
	if copied != "500" || !tt.HasText("已复制") {
		t.Fatalf("detached copy failed: copied=%q texts=%v", copied, tt.Texts())
	}

	// Typing then pressing Esc clears expression without closing detached window.
	tt.Type("99+1")
	tt.Frame()
	if !tt.HasText("= 100") {
		t.Fatalf("expected live result = 100: %v", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if closed != 0 || !tt.HasText("= 500") {
		t.Fatalf("Esc in detached calculator should clear input and stay open: closed=%d texts=%v", closed, tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if closed != 0 {
		t.Fatalf("second Esc must not close detached window: closed=%d", closed)
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}

func TestCalculatorInput2xOffscreenLightDarkPanelAndDetached(t *testing.T) {
	checkFrame := func(t *testing.T, tt *ui.Tester, mode string, w, h int, topLabel string, wantSurfaceHex, wantCanvasHex string) {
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
		barRect, ok := tt.Find("算式输入栏")
		if !ok || barRect.H < theme.ToolInputHeight-1 || barRect.W < 400 {
			t.Fatalf("%s: invalid expression input bar rect %+v (ok=%v)", mode, barRect, ok)
		}
		fieldRect, ok := tt.Find("算式输入框")
		if !ok || fieldRect.W < 300 {
			t.Fatalf("%s: invalid expression input field rect %+v (ok=%v)", mode, fieldRect, ok)
		}
		sheetRect, ok := tt.Find("计算稿纸")
		if !ok {
			t.Fatalf("%s: missing sheet heading", mode)
		}
		if barRect.Y < topRect.Y+topRect.H || barRect.Y+barRect.H >= sheetRect.Y {
			t.Fatalf("%s: expression bar must sit between %s (%+v) and sheet (%+v), got %+v", mode, topLabel, topRect, sheetRect, barRect)
		}
		if barRect.X < 0 || barRect.X+barRect.W > float32(w)+0.5 {
			t.Fatalf("%s: expression bar out of bounds: %+v", mode, barRect)
		}
		// Sample 2x input bar background (right side away from text) against BgSurface.
		sr, sg, sb := sampleRGB(tt, int((barRect.X+barRect.W-36)*2), int((barRect.Y+barRect.H/2)*2))
		if !closeColor(sr, sg, sb, s.Hex(wantSurfaceHex)) {
			t.Fatalf("%s 2x input bg rgb=(%d,%d,%d), want BgSurface %s", mode, sr, sg, sb, wantSurfaceHex)
		}
		// Sample 2x window canvas margin beside the input bar against BgWindow.
		cr, cg, cb := sampleRGB(tt, int(6*2), int((barRect.Y+barRect.H/2)*2))
		if !closeColor(cr, cg, cb, s.Hex(wantCanvasHex)) {
			t.Fatalf("%s 2x canvas bg rgb=(%d,%d,%d), want BgWindow %s", mode, cr, cg, cb, wantCanvasHex)
		}
	}

	// 1. Main panel (Light + Dark) at 2x scale.
	calcPanel := calculatorfeature.New(t.TempDir(), func(string) error { return nil })
	reg := feature.NewRegistry()
	reg.Register(calcPanel)
	panel := NewPanel(Options{
		Registry:          reg,
		InitialEnabled:    []string{calculatorfeature.FeatureID},
		InitialAppearance: config.AppearanceLight,
		OnDetach:          func(DetachRequest) {},
	})
	pt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer pt.Close()
	pt.SetScale(2)
	panel.enterFeatureWithPayload(calculatorfeature.FeatureID, &feature.InputPayload{Kind: feature.InputText, Text: "256*4"})
	checkFrame(t, pt, "panel-light", PanelWidth, PanelHeight, "顶部输入栏", theme.LightColors.BgSurface, theme.LightColors.BgWindow)
	panel.SetAppearance(config.AppearanceDark)
	checkFrame(t, pt, "panel-dark", PanelWidth, PanelHeight, "顶部输入栏", theme.DarkColors.BgSurface, theme.DarkColors.BgWindow)
	if len(pt.Untracked()) != 0 || len(pt.StaticEffects()) != 0 {
		t.Fatalf("panel reactive issues: %v %v", pt.Untracked(), pt.StaticEffects())
	}

	// 2. Detached window (Light + Dark) at 2x scale.
	calcDetached := calculatorfeature.New(t.TempDir(), func(string) error { return nil })
	dv := NewDetachedView(DetachedOptions{
		Feature:           calcDetached,
		InitialInput:      &feature.InputPayload{Kind: feature.InputText, Text: "256*4"},
		InitialAppearance: config.AppearanceLight,
	})
	dt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	defer dt.Close()
	dt.SetScale(2)
	dt.SetTitleBar(ui.TitleBar{Height: theme.DetachedTitleBarHeight, Left: 68, Bottom: 26, ControlsLeft: 14})
	checkFrame(t, dt, "detached-light", DetachedWidth, DetachedHeight, "独立窗口标题栏", theme.LightColors.BgSurface, theme.LightColors.BgWindow)
	dv.SetAppearance(config.AppearanceDark)
	checkFrame(t, dt, "detached-dark", DetachedWidth, DetachedHeight, "独立窗口标题栏", theme.DarkColors.BgSurface, theme.DarkColors.BgWindow)
	if len(dt.Untracked()) != 0 || len(dt.StaticEffects()) != 0 {
		t.Fatalf("detached reactive issues: %v %v", dt.Untracked(), dt.StaticEffects())
	}
}
