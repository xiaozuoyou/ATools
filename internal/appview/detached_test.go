package appview

import (
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	timestampfeature "atools/internal/feature/timestamp"
	urlencodefeature "atools/internal/feature/urlencode"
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
	if req.InitialQuery != "1700000001" {
		t.Fatalf("InitialQuery = %q, want %q", req.InitialQuery, "1700000001")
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

func TestDetachedViewPinToggleShortcutsAppearanceAndCleanup(t *testing.T) {
	spy := &spyCustomFeature{
		meta: feature.Metadata{
			ID:          "spy",
			Name:        "测试工具",
			Placeholder: "输入测试内容…",
		},
	}

	var pinCalls []bool
	closed := 0
	quit := 0
	dv := NewDetachedView(DetachedOptions{
		Feature:           spy,
		InitialInput:      &feature.InputPayload{Kind: feature.InputText, Text: `{"a":1}`},
		InitialQuery:      "hello",
		InitialAppearance: config.AppearanceAuto,
		OnSetPinned:       func(p bool) { pinCalls = append(pinCalls, p) },
		OnClose:           func() { closed++ },
		OnQuit:            func() { quit++ },
	})

	tt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	tt.Frame()

	if spy.renderCount.Load() != 1 {
		t.Fatalf("RenderView calls = %d, want 1", spy.renderCount.Load())
	}
	if !spy.lastHost.Detached {
		t.Fatal("expected host.Detached == true")
	}
	if spy.lastHost.Hide != nil {
		t.Fatal("expected host.Hide == nil in detached window")
	}
	if !tt.HasText("spy-body:测试工具") || !tt.HasText(`spy-init:{"a":1}`) || !tt.HasText("spy-query:hello") {
		t.Fatalf("missing expected detached content: %q", tt.Texts())
	}

	// Pin toggle via button click.
	if dv.Pinned() || !tt.HasText("置顶") {
		t.Fatalf("expected unpinned initial state, pinned=%v texts=%q", dv.Pinned(), tt.Texts())
	}
	if err := tt.Click("窗口置顶"); err != nil {
		t.Fatalf("click pin: %v", err)
	}
	tt.Frame()
	if !dv.Pinned() || !tt.HasText("已置顶") {
		t.Fatalf("expected pinned after click, pinned=%v texts=%q", dv.Pinned(), tt.Texts())
	}
	if err := tt.Click("窗口置顶"); err != nil {
		t.Fatalf("click unpin: %v", err)
	}
	tt.Frame()
	if dv.Pinned() || !tt.HasText("置顶") {
		t.Fatalf("expected unpinned after second click, pinned=%v texts=%q", dv.Pinned(), tt.Texts())
	}
	if len(pinCalls) != 2 || !pinCalls[0] || pinCalls[1] {
		t.Fatalf("pinCalls = %v, want [true false]", pinCalls)
	}

	// Enter submits to host.Submit.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if spy.submits.Load() != 1 {
		t.Fatalf("submits = %d, want 1", spy.submits.Load())
	}

	// Esc clears non-empty query without closing.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if spy.lastQuery != "" || closed != 0 {
		t.Fatalf("after first Esc: query=%q closed=%d, want empty query and closed=0", spy.lastQuery, closed)
	}
	// Second Esc on empty query must STILL not close the detached window.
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

	// Live appearance switching (Light / Dark / Auto).
	if canvasIsDark(tt) {
		t.Fatal("auto appearance should start light on default tester")
	}
	dv.SetAppearance(config.AppearanceDark)
	tt.Frame()
	if !canvasIsDark(tt) {
		t.Fatal("dark appearance should switch detached canvas dark")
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

func TestDetachedViewWithoutPlaceholderAndIndependentFromPanel(t *testing.T) {
	spy := &spyCustomFeature{
		meta: feature.Metadata{
			ID:   "no-placeholder",
			Name: "无搜索框工具",
		},
	}
	reg := feature.NewRegistry()
	reg.Register(spy)

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"no-placeholder"},
	})
	pt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer pt.Close()
	panel.OpenFeature("no-placeholder")
	pt.Frame()
	panelRenders := spy.renderCount.Load()
	panelCleanups := spy.cleanupCnt.Load()

	dv := NewDetachedView(DetachedOptions{Feature: spy})
	dt := ui.NewTester(dv.View, DetachedWidth, DetachedHeight)
	dt.Frame()

	if !dt.HasText("无搜索框工具") || !dt.HasText("置顶") {
		t.Fatalf("missing title or pin button: %q", dt.Texts())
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
	if !pt.HasText("spy-body:无搜索框工具") {
		t.Fatalf("panel view unexpectedly affected by detached close: %q", pt.Texts())
	}
	if u := pt.Untracked(); len(u) != 0 {
		t.Errorf("panel untracked signal reads: %v", u)
	}
	if st := pt.StaticEffects(); len(st) != 0 {
		t.Errorf("panel static effects: %v", st)
	}
}
