package appview

import (
	"sync/atomic"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	jsonformatfeature "atools/internal/feature/jsonformat"
	timestampfeature "atools/internal/feature/timestamp"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/icons"
	"atools/internal/theme"
	"atools/internal/toast"
)

type spyCustomFeature struct {
	meta        feature.Metadata
	renderCount atomic.Int32
	cleanupCnt  atomic.Int32
	lastHost    feature.ViewHost
	lastQuery   string
	submits     atomic.Int32
	pasted      atomic.Int32
}

func (s *spyCustomFeature) Meta() feature.Metadata       { return s.meta }
func (s *spyCustomFeature) Match(string) []feature.Result       { return nil }
func (s *spyCustomFeature) MatchScoped(string) []feature.Result { return nil }
func (s *spyCustomFeature) RenderView(host feature.ViewHost) {
	s.renderCount.Add(1)
	s.lastHost = host
	if host.SetPasteHandler != nil {
		host.SetPasteHandler(func() { s.pasted.Add(1) })
		ui.OnCleanup(func() { host.SetPasteHandler(nil) })
	}
	if host.Query != nil {
		s.lastQuery = host.Query.Peek()
		ui.Watch(host.Query.Get, func(q, _ string) {
			s.lastQuery = q
		})
	}
	if host.Submit != nil {
		lastSeq := host.Submit.Peek()
		ui.Watch(host.Submit.Get, func(seq, _ uint64) {
			if seq != lastSeq {
				lastSeq = seq
				s.submits.Add(1)
			}
		})
	}
	ui.OnCleanup(func() {
		s.cleanupCnt.Add(1)
	})
	ui.Column().Children(func() {
		ui.Text("spy-body:" + s.meta.Name)
		if host.InitialInput != nil && host.InitialInput.Text != "" {
			ui.Text("spy-init:" + host.InitialInput.Text)
		}
		if host.Query != nil {
			ui.Text(func() string { return "spy-query:" + host.Query.Get() })
		}
	})
}

func TestDetachedIconsSupportedByMyGo(t *testing.T) {
	if u := detachIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("detachIcon unsupported SVG features: %v", u)
	}
	if u := pinIdleIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("pinIdleIcon unsupported SVG features: %v", u)
	}
	if u := pinActiveIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("pinActiveIcon unsupported SVG features: %v", u)
	}
}

func TestPanelDetachEntryShownOnlyForCustomViewsAndKeepsPanelState(t *testing.T) {
	reg := feature.NewRegistry()
	reg.Register(timestampfeature.New(nil))
	reg.Register(urlencodefeature.New(nil))

	var gotReqs []DetachRequest
	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{timestampfeature.FeatureID, urlencodefeature.FeatureID},
		OnDetach: func(req DetachRequest) {
			gotReqs = append(gotReqs, req)
		},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()
	tt.Frame()

	// Home grid: detach button must not appear.
	if _, ok := tt.Find("分离到独立窗口"); ok {
		t.Fatal("detach button must not be visible on home grid")
	}

	// Plugin Market: detach button must not appear.
	if err := tt.Click("插件市场"); err != nil {
		t.Fatalf("enter market: %v", err)
	}
	tt.Frame()
	if _, ok := tt.Find("分离到独立窗口"); ok {
		t.Fatal("detach button must not be visible in Plugin Market")
	}

	// List-based tool (URL 编解码): detach button must not appear.
	panel.OpenFeature(urlencodefeature.FeatureID)
	tt.Frame()
	if _, ok := tt.Find("分离到独立窗口"); ok {
		t.Fatal("detach button must not be visible for non-CustomViewFeature")
	}

	// CustomViewFeature (时间戳转换) with initial input + typed query.
	payload := &feature.InputPayload{Kind: feature.InputText, Text: "1700000000"}
	panel.enterFeatureWithPayload(timestampfeature.FeatureID, payload)
	panel.query.Set("1700000001")
	tt.Frame()

	if _, ok := tt.Find("分离到独立窗口"); !ok {
		t.Fatal("detach button must appear for CustomViewFeature")
	}
	if err := tt.Click("分离到独立窗口"); err != nil {
		t.Fatalf("click detach: %v", err)
	}
	tt.Frame()

	if len(gotReqs) != 1 {
		t.Fatalf("got %d detach requests, want 1", len(gotReqs))
	}
	req := gotReqs[0]
	if req.FeatureID != timestampfeature.FeatureID {
		t.Fatalf("FeatureID = %q, want %q", req.FeatureID, timestampfeature.FeatureID)
	}
	if req.InitialInput == nil || req.InitialInput.Text != "1700000000" {
		t.Fatalf("InitialInput = %+v, want text 1700000000", req.InitialInput)
	}
	// Mutating the cloned payload must not affect the main panel's payload.
	req.InitialInput.Text = "mutated"
	if panel.enteredPayload == nil || panel.enteredPayload.Text != "1700000000" {
		t.Fatalf("panel enteredPayload was mutated: %+v", panel.enteredPayload)
	}
	// Main panel keeps its active feature and query untouched.
	if panel.activeFeature.Peek() != timestampfeature.FeatureID || panel.query.Peek() != "1700000001" {
		t.Fatalf("main panel state unexpectedly changed: active=%q query=%q", panel.activeFeature.Peek(), panel.query.Peek())
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) != 0 {
		t.Errorf("static effects: %v", st)
	}
}

func sampleRGB(tt *ui.Tester, x, y int) (uint8, uint8, uint8) {
	r, g, b, _ := tt.Image().At(x, y).RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}

func closeColor(gotR, gotG, gotB uint8, want s.Color) bool {
	diff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}
	return diff(gotR, want.R) <= 4 && diff(gotG, want.G) <= 4 && diff(gotB, want.B) <= 4
}

func TestDetachedViewCustomTitleBarPinDragDoubleClickAndShortcuts(t *testing.T) {
	spy := &spyCustomFeature{
		meta: feature.Metadata{
			ID:          "spy",
			Name:        "测试工具",
			Placeholder: "输入测试内容…",
			IconPNG:     icons.PNG("timestamp"),
		},
	}

	var pinCalls []bool
	fullScreenToggles := 0
	closed := 0
	quit := 0
	dv := NewDetachedView(DetachedOptions{
		Feature:            spy,
		InitialInput:       &feature.InputPayload{Kind: feature.InputText, Text: `{"a":1}`},
		InitialAppearance:  config.AppearanceAuto,
		OnSetPinned:        func(p bool) { pinCalls = append(pinCalls, p) },
		OnToggleFullScreen: func() { fullScreenToggles++ },
		OnClose:            func() { closed++ },
		OnQuit:             func() { quit++ },
	})

	tt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	tt.SetTitleBar(ui.TitleBar{Height: theme.DetachedTitleBarHeight, Left: 68, Bottom: 26, ControlsLeft: 14})
	tt.Frame()

	if spy.renderCount.Load() != 1 {
		t.Fatalf("RenderView calls = %d, want 1", spy.renderCount.Load())
	}
	if !spy.lastHost.Detached {
		t.Fatal("expected host.Detached == true")
	}
	if spy.lastHost.Hide != nil || spy.lastHost.Query != nil || spy.lastHost.Submit != nil || spy.lastHost.SetPasteHandler != nil {
		t.Fatalf("expected detached host to disconnect panel input signals (Hide/Query/Submit/SetPasteHandler), got %+v", spy.lastHost)
	}
	if !tt.HasText("测试工具") || !tt.HasText("spy-body:测试工具") || !tt.HasText(`spy-init:{"a":1}`) {
		t.Fatalf("missing expected detached title or content: %q", tt.Texts())
	}
	if _, ok := tt.Find("工具输入胶囊"); ok {
		t.Fatal("detached title bar must not render 工具输入胶囊")
	}
	if _, ok := tt.Find("工具输入框"); ok {
		t.Fatal("detached title bar must not render 工具输入框")
	}

	titleBarRect, ok := tt.Find("独立窗口标题栏")
	if !ok || titleBarRect.H < theme.DetachedTitleBarHeight {
		t.Fatalf("title bar rect = %+v (ok=%v), want height >= %.0f", titleBarRect, ok, theme.DetachedTitleBarHeight)
	}
	brandRect, ok := tt.Find("工具标题区")
	if !ok || brandRect.W <= 0 || brandRect.H <= 0 {
		t.Fatalf("expected brand group in title bar, got %+v (ok=%v)", brandRect, ok)
	}
	iconRect, ok := tt.Find("工具图标")
	if !ok || iconRect.W <= 0 || iconRect.H <= 0 {
		t.Fatalf("expected rounded tool icon in title bar, got %+v (ok=%v)", iconRect, ok)
	}
	pinRect, ok := tt.Find("窗口置顶")
	if !ok {
		t.Fatal("expected pin icon button in title bar")
	}
	// Pin button must sit at the far right of the custom title bar on macOS.
	if pinRect.X+pinRect.W < DetachedWidth-theme.Space2XL-2 || pinRect.X+pinRect.W > DetachedWidth-theme.Space2XL+2 {
		t.Fatalf("pin button right edge = %.1f, want ~%.1f", pinRect.X+pinRect.W, DetachedWidth-theme.Space2XL)
	}

	// Blank title bar spacer fills the space between brand and pin button and supports drag + double-click.
	spacerRect, ok := tt.Find("标题栏拖拽区")
	if !ok || spacerRect.W < theme.TitleBarDragMinWidth {
		t.Fatalf("drag spacer rect = %+v (ok=%v), want width >= %.0f", spacerRect, ok, theme.TitleBarDragMinWidth)
	}
	wantSpacerW := pinRect.X - (brandRect.X + brandRect.W) - 2*theme.SpaceLG
	if spacerRect.W < wantSpacerW-2 || spacerRect.W > wantSpacerW+2 {
		t.Fatalf("drag spacer width = %.1f, want ~%.1f (filling gap between brand and pin)", spacerRect.W, wantSpacerW)
	}
	dragPt := ui.Point{X: spacerRect.X + spacerRect.W/2, Y: spacerRect.Y + spacerRect.H/2}
	if !tt.DragRegionAt(dragPt) {
		t.Fatalf("expected title bar spacer at %+v to be a drag region", dragPt)
	}
	tt.PressButton(dragPt, 0, 1)
	tt.ReleaseButton(dragPt, 0)
	if tt.WindowDrags() != 1 {
		t.Fatalf("WindowDrags = %d after drag press, want 1", tt.WindowDrags())
	}
	tt.PressButton(dragPt, 0, 2)
	tt.ReleaseButton(dragPt, 0)
	if tt.TitleBarDoubleClicks() != 1 {
		t.Fatalf("TitleBarDoubleClicks = %d after double-click, want 1", tt.TitleBarDoubleClicks())
	}

	// Pin toggle via icon button click: must NOT trigger drag and must visibly switch to Accent fill.
	pinCornerX, pinCornerY := int(pinRect.X+3), int(pinRect.Y+3)
	if dv.Pinned() {
		t.Fatal("expected unpinned initial state")
	}
	r, g, b := sampleRGB(tt, pinCornerX, pinCornerY)
	if !closeColor(r, g, b, s.Hex(theme.LightColors.BgWindow)) {
		t.Fatalf("unpinned button bg rgb=(%d,%d,%d), want BgWindow %s", r, g, b, theme.LightColors.BgWindow)
	}
	if err := tt.Click("窗口置顶"); err != nil {
		t.Fatalf("click pin: %v", err)
	}
	tt.MoveTo(ui.Point{X: 0, Y: 0}) // clear hover so we check resting pinned color
	tt.Frame()
	if !dv.Pinned() {
		t.Fatal("expected pinned after click")
	}
	if tt.WindowDrags() != 1 {
		t.Fatalf("clicking pin button must not trigger window drag, WindowDrags=%d", tt.WindowDrags())
	}
	r, g, b = sampleRGB(tt, pinCornerX, pinCornerY)
	if !closeColor(r, g, b, s.Hex(theme.LightColors.Accent)) {
		t.Fatalf("pinned button bg rgb=(%d,%d,%d), want Accent %s", r, g, b, theme.LightColors.Accent)
	}

	if err := tt.Click("窗口置顶"); err != nil {
		t.Fatalf("click unpin: %v", err)
	}
	tt.MoveTo(ui.Point{X: 0, Y: 0})
	tt.Frame()
	if dv.Pinned() {
		t.Fatal("expected unpinned after second click")
	}
	if len(pinCalls) != 2 || !pinCalls[0] || pinCalls[1] {
		t.Fatalf("pinCalls = %v, want [true false]", pinCalls)
	}

	// Ctrl+Cmd+F triggers full-screen callback.
	tt.Key(ui.Ctrl|ui.Cmd, ui.KeyF)
	tt.Frame()
	if fullScreenToggles != 1 {
		t.Fatalf("Ctrl+Cmd+F fullScreenToggles = %d, want 1", fullScreenToggles)
	}

	// Esc must never close the detached window.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if closed != 0 {
		t.Fatalf("Esc must never close detached window, closed=%d", closed)
	}

	// Cmd+W triggers OnClose; Cmd+Q triggers OnQuit.
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if closed != 1 {
		t.Fatalf("Cmd+W closed = %d, want 1", closed)
	}
	tt.Key(ui.Cmd, ui.KeyQ)
	tt.Frame()
	if quit != 1 {
		t.Fatalf("Cmd+Q quit = %d, want 1", quit)
	}

	// Live appearance switching (Light / Dark / Auto) + pinned Accent in Dark theme.
	if canvasIsDark(tt) {
		t.Fatal("auto appearance should start light on default tester")
	}
	dv.SetAppearance(config.AppearanceDark)
	dv.SetPinned(true)
	tt.Frame()
	if !canvasIsDark(tt) {
		t.Fatal("dark appearance should switch detached canvas dark")
	}
	r, g, b = sampleRGB(tt, pinCornerX, pinCornerY)
	if !closeColor(r, g, b, s.Hex(theme.DarkColors.Accent)) {
		t.Fatalf("dark pinned button bg rgb=(%d,%d,%d), want Dark Accent %s", r, g, b, theme.DarkColors.Accent)
	}
	dv.SetAppearance(config.AppearanceLight)
	tt.Frame()
	if canvasIsDark(tt) {
		t.Fatal("light appearance should switch detached canvas light")
	}
	dv.SetAppearance(config.AppearanceAuto)
	tt.SetDark(true)
	tt.Frame()
	if !canvasIsDark(tt) {
		t.Fatal("auto appearance should follow dark system")
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) != 0 {
		t.Errorf("static effects: %v", st)
	}

	// Closing the surface must invoke ui.OnCleanup inside the tool view.
	tt.Close()
	if spy.cleanupCnt.Load() != 1 {
		t.Fatalf("cleanup count = %d, want 1", spy.cleanupCnt.Load())
	}
}

func TestDetachedViewTitleBarCrossPlatformInsets(t *testing.T) {
	spy := &spyCustomFeature{
		meta: feature.Metadata{
			ID:      "layout-test",
			Name:    "时间戳转换",
			IconPNG: icons.PNG("timestamp"),
		},
	}
	dv := NewDetachedView(DetachedOptions{Feature: spy})
	tt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	defer tt.Close()

	// 1. macOS windowed: traffic lights on the left -> brand clears Left, pin sits at far right.
	tt.SetTitleBar(ui.TitleBar{Height: theme.DetachedTitleBarHeight, Left: 68, Bottom: 26, ControlsLeft: 14})
	brandMac, ok := tt.Find("工具标题区")
	if !ok {
		t.Fatal("missing brand group on macOS layout")
	}
	pinMac, ok := tt.Find("窗口置顶")
	if !ok {
		t.Fatal("missing pin button on macOS layout")
	}
	if brandMac.X < 68+theme.SpaceXL-1 {
		t.Fatalf("macOS brand X = %.1f, want >= %.1f to clear traffic lights", brandMac.X, 68+theme.SpaceXL)
	}
	if pinMac.X+pinMac.W > DetachedWidth-theme.Space2XL+1 {
		t.Fatalf("macOS pin right edge = %.1f, exceeds right padding", pinMac.X+pinMac.W)
	}

	// 2. Full screen: controls hidden (zero insets) -> brand collapses cleanly to left padding.
	tt.SetTitleBar(ui.TitleBar{})
	brandFS, _ := tt.Find("工具标题区")
	if brandFS.X < theme.Space2XL-1 || brandFS.X > theme.Space2XL+1 {
		t.Fatalf("full-screen brand X = %.1f, want ~%.1f", brandFS.X, theme.Space2XL)
	}

	// 3. Future Windows layout: right-side caption buttons (Right = 138) ->
	// brand starts at left edge, pin button automatically shifts clear of Right.
	tt.SetTitleBar(ui.TitleBar{Height: theme.DetachedTitleBarHeight, Right: 138, Bottom: theme.DetachedTitleBarHeight})
	brandWin, _ := tt.Find("工具标题区")
	pinWin, _ := tt.Find("窗口置顶")
	if brandWin.X < theme.Space2XL-1 || brandWin.X > theme.Space2XL+1 {
		t.Fatalf("Windows brand X = %.1f, want ~%.1f", brandWin.X, theme.Space2XL)
	}
	wantMaxPinRight := float32(DetachedWidth) - 138 - theme.SpaceMD
	if pinWin.X+pinWin.W > wantMaxPinRight+1 {
		t.Fatalf("Windows pin right edge = %.1f, want <= %.1f to avoid system close/max/min buttons", pinWin.X+pinWin.W, wantMaxPinRight)
	}

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) != 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestDetachedViewNeverShowsTitleBarInputAndIndependentFromPanel(t *testing.T) {
	spy := &spyCustomFeature{
		meta: feature.Metadata{
			ID:          "with-placeholder",
			Name:        "带占位符工具",
			Placeholder: "即便配置了占位符也不在分离窗口显示",
		},
	}
	reg := feature.NewRegistry()
	reg.Register(spy)

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"with-placeholder"},
	})
	pt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer pt.Close()
	panel.OpenFeature("with-placeholder")
	pt.Frame()
	panelRenders := spy.renderCount.Load()
	panelCleanups := spy.cleanupCnt.Load()

	dv := NewDetachedView(DetachedOptions{Feature: spy})
	dt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	dt.Frame()

	if !dt.HasText("带占位符工具") {
		t.Fatalf("missing title: %q", dt.Texts())
	}
	if _, ok := dt.Find("窗口置顶"); !ok {
		t.Fatal("missing pin button in detached title bar")
	}
	if _, ok := dt.Find("工具输入胶囊"); ok {
		t.Fatal("input pill must never render in detached title bar")
	}
	if _, ok := dt.Find("工具输入框"); ok {
		t.Fatal("input field must never render in detached title bar")
	}
	if got := spy.renderCount.Load(); got != panelRenders+1 {
		t.Fatalf("expected detached view to create 1 independent RenderView instance: before=%d after=%d", panelRenders, got)
	}

	if u := dt.Untracked(); len(u) != 0 {
		t.Errorf("detached untracked signal reads: %v", u)
	}
	if st := dt.StaticEffects(); len(st) != 0 {
		t.Errorf("detached static effects: %v", st)
	}

	// Closing detached view cleans up only the detached instance; panel stays intact.
	dt.Close()
	if got := spy.cleanupCnt.Load(); got != panelCleanups+1 {
		t.Fatalf("cleanup count after detached close = %d, want %d", got, panelCleanups+1)
	}
	pt.Frame()
	if !pt.HasText("spy-body:带占位符工具") {
		t.Fatalf("panel view unexpectedly affected by detached close: %q", pt.Texts())
	}
	if u := pt.Untracked(); len(u) != 0 {
		t.Errorf("panel untracked signal reads: %v", u)
	}
	if st := pt.StaticEffects(); len(st) != 0 {
		t.Errorf("panel static effects: %v", st)
	}
}

func TestToastInMainPanelAndDetachedWindow(t *testing.T) {
	var copied []string
	jf := jsonformatfeature.New(func(v string) error {
		copied = append(copied, v)
		return nil
	})
	reg := feature.NewRegistry()
	reg.Register(jf)

	// 1. Main panel: toast appears, replaces without stacking, keeps button labels stable,
	// and PrepareShow clears active toast on re-wake.
	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{jsonformatfeature.FeatureID},
	})
	pt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer pt.Close()

	payload := &feature.InputPayload{Kind: feature.InputText, Text: `{"name":"ATools"}`}
	panel.enterFeatureWithPayload(jsonformatfeature.FeatureID, payload)
	pt.Frame()

	if err := pt.Click("JSON.name"); err != nil {
		t.Fatalf("panel select node: %v", err)
	}
	pt.Frame()
	if err := pt.Click("复制路径"); err != nil {
		t.Fatalf("panel click 复制路径: %v", err)
	}
	pt.Frame()
	if !pt.HasText("已复制路径") || !pt.HasExactText("复制路径") {
		t.Fatalf("panel expected toast 已复制路径 and stable button 复制路径: %q", pt.Texts())
	}

	// Re-waking panel via PrepareShow clears active toast immediately.
	panel.PrepareShow()
	pt.Frame()
	if pt.HasText("已复制路径") {
		t.Fatalf("PrepareShow must dismiss stale toast: %q", pt.Texts())
	}

	// 2. Detached window: independent toast lifecycle, replaces and auto-dismisses.
	dv := NewDetachedView(DetachedOptions{
		Feature:      jf,
		InitialInput: payload,
	})
	dt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	defer dt.Close()
	dt.Frame()

	if err := dt.Click("JSON.name"); err != nil {
		t.Fatalf("detached select node: %v", err)
	}
	dt.Frame()
	if err := dt.Click("复制 Key"); err != nil {
		t.Fatalf("detached click 复制 Key: %v", err)
	}
	dt.Frame()
	if !dt.HasText("已复制 Key") || !dt.HasExactText("复制 Key") {
		t.Fatalf("detached expected toast 已复制 Key and stable button: %q", dt.Texts())
	}
	// Panel must remain unaffected by detached window's toast.
	if pt.HasText("已复制 Key") {
		t.Fatalf("detached toast leaked into main panel: %q", pt.Texts())
	}

	// Replace with 复制 Value without stacking and reset timer.
	dt.Advance(800 * time.Millisecond)
	if err := dt.Click("复制 Value"); err != nil {
		t.Fatalf("detached click 复制 Value: %v", err)
	}
	dt.Frame()
	if dt.HasText("已复制 Key") || !dt.HasText("已复制 Value") || !dt.HasExactText("复制 Value") {
		t.Fatalf("detached replace toast failed: %q", dt.Texts())
	}

	dt.Advance(toast.Duration + 100*time.Millisecond)
	if dt.HasText("已复制 Value") {
		t.Fatalf("detached toast did not auto-dismiss: %q", dt.Texts())
	}

	if len(copied) != 3 {
		t.Fatalf("expected 3 copy calls, got %v", copied)
	}
	if u := pt.Untracked(); len(u) != 0 {
		t.Errorf("panel untracked reads: %v", u)
	}
	if st := pt.StaticEffects(); len(st) != 0 {
		t.Errorf("panel static effects: %v", st)
	}
	if u := dt.Untracked(); len(u) != 0 {
		t.Errorf("detached untracked reads: %v", u)
	}
	if st := dt.StaticEffects(); len(st) != 0 {
		t.Errorf("detached static effects: %v", st)
	}
}

func TestDetachedViewTitleBar2xOffscreenLightAndDark(t *testing.T) {
	jf := jsonformatfeature.New(nil)
	dv := NewDetachedView(DetachedOptions{
		Feature:           jf,
		InitialInput:      &feature.InputPayload{Kind: feature.InputText, Text: `{"name":"ATools","ok":true}`},
		InitialAppearance: config.AppearanceLight,
	})
	tt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	defer tt.Close()
	tt.SetScale(2)
	tt.SetTitleBar(ui.TitleBar{Height: theme.DetachedTitleBarHeight, Left: 68, Bottom: 26, ControlsLeft: 14})

	assertLayout := func(mode string, wantBgHex string) {
		tt.Frame()
		img := tt.Image()
		if img.Bounds().Dx() != DetachedWidth*2 || img.Bounds().Dy() != DetachedHeight*2 {
			t.Fatalf("%s 2x image bounds = %v, want %dx%d", mode, img.Bounds(), DetachedWidth*2, DetachedHeight*2)
		}
		if _, ok := tt.Find("工具输入胶囊"); ok {
			t.Fatalf("%s: unexpected input pill", mode)
		}
		brand, ok := tt.Find("工具标题区")
		if !ok {
			t.Fatalf("%s: missing brand", mode)
		}
		spacer, ok := tt.Find("标题栏拖拽区")
		if !ok {
			t.Fatalf("%s: missing drag spacer", mode)
		}
		pin, ok := tt.Find("窗口置顶")
		if !ok {
			t.Fatalf("%s: missing pin button", mode)
		}
		if spacer.X < brand.X+brand.W || spacer.X+spacer.W > pin.X {
			t.Fatalf("%s: unexpected spacer geometry brand=%+v spacer=%+v pin=%+v", mode, brand, spacer, pin)
		}
		// Sample 2x spacer center pixel against BgWindow.
		r, g, b := sampleRGB(tt, int((spacer.X+spacer.W/2)*2), int((spacer.Y+spacer.H/2)*2))
		if !closeColor(r, g, b, s.Hex(wantBgHex)) {
			t.Fatalf("%s 2x spacer bg rgb=(%d,%d,%d), want %s", mode, r, g, b, wantBgHex)
		}
	}

	assertLayout("light", theme.LightColors.BgWindow)

	dv.SetAppearance(config.AppearanceDark)
	assertLayout("dark", theme.DarkColors.BgWindow)

	if u := tt.Untracked(); len(u) != 0 {
		t.Errorf("untracked reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) != 0 {
		t.Errorf("static effects: %v", st)
	}
}
