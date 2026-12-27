package main

import (
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/config"
	"atools/internal/feature"
	"atools/internal/hotkey"
)

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

type fakeDoubleCtrlListener struct {
	active   atomic.Bool
	onToggle func()
	startErr error
	mu       sync.Mutex
	mod      hotkey.Modifier
}

func (f *fakeDoubleCtrlListener) Start() error {
	if f.startErr != nil {
		return f.startErr
	}
	f.active.Store(true)
	return nil
}

func (f *fakeDoubleCtrlListener) Active() bool { return f.active.Load() }
func (f *fakeDoubleCtrlListener) Stop()        { f.active.Store(false) }
func (f *fakeDoubleCtrlListener) SetModifier(mod hotkey.Modifier) {
	f.mu.Lock()
	f.mod = mod
	f.mu.Unlock()
}
func (f *fakeDoubleCtrlListener) Modifier() hotkey.Modifier {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mod
}

func runOnMain(fn func()) {
	done := make(chan struct{})
	mygo.App.WhenReady(func() {
		defer close(done)
		fn()
	})
	<-done
}

func TestWindowCloseHidesAndDoubleCtrlReopensWithoutQuitting(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	var fake *fakeDoubleCtrlListener
	app := newAToolsApp()
	app.readClipboard = func() *appview.ClipboardSnapshot { return nil }
	app.newListener = func(_ time.Duration, onToggle func()) doubleCtrlListener {
		fake = &fakeDoubleCtrlListener{onToggle: onToggle}
		return fake
	}

	runOnMain(app.ready)
	t.Cleanup(func() {
		runOnMain(func() {
			app.shutdown()
			if app.win != nil && !app.win.IsDestroyed() {
				app.win.Destroy()
			}
		})
	})

	if app.tray == nil {
		t.Fatal("expected tray icon to be created")
	}
	if app.win == nil || app.win.IsDestroyed() {
		t.Fatal("expected panel window to be initialized")
	}
	if app.win.IsVisible() {
		t.Fatal("expected panel window to start hidden when double-Ctrl is active")
	}

	// Simulate double-Ctrl -> shows panel.
	fake.onToggle()
	runOnMain(func() {}) // drain posted toggle
	if !app.win.IsVisible() {
		t.Fatal("expected panel to become visible on first double-Ctrl")
	}
	origWin := app.win
	if !origWin.IsResizable() {
		t.Fatal("panel should allow edge resizing")
	}
	origWin.SetSize(960, 620)

	// Closing the window (e.g. close button / Cmd+W / Window.Close) must hide and reuse it, NOT destroy or quit.
	app.win.SetPosition(120, 140)
	app.win.Close()
	if origWin.IsDestroyed() {
		t.Fatal("window was destroyed on Close instead of hidden")
	}
	if origWin.IsVisible() {
		t.Fatal("window should be hidden after Close")
	}
	if app.tray == nil || !fake.Active() {
		t.Fatal("tray or double-Ctrl listener unexpectedly stopped after window Close")
	}

	// Double-Ctrl again reopens the reused window and remembers dragged position on the same display.
	fake.onToggle()
	runOnMain(func() {})
	if app.win != origWin || !app.win.IsVisible() {
		t.Fatalf("expected same window to reappear on double-Ctrl (same=%v visible=%v)", app.win == origWin, app.win.IsVisible())
	}
	if width, height := app.win.Size(); width != 960 || height != 620 {
		t.Fatalf("reopened size = %dx%d, want 960x620", width, height)
	}
	if x, y := app.win.Position(); x != 120 || y != 140 {
		t.Fatalf("reopened position = (%d, %d), want preserved (120, 140)", x, y)
	}

	// Double-Ctrl while visible hides it cleanly.
	fake.onToggle()
	runOnMain(func() {})
	if app.win.IsVisible() {
		t.Fatal("expected second double-Ctrl to hide panel")
	}

	// Even if the native window is forcibly destroyed, app stays alive and next double-Ctrl recreates it.
	origWin.Destroy()
	if !origWin.IsDestroyed() {
		t.Fatal("expected origWin to be destroyed")
	}
	if app.win != nil {
		t.Fatal("expected OnClosed to clear destroyed window reference")
	}

	fake.onToggle()
	runOnMain(func() {})
	if app.win == nil || app.win == origWin || app.win.IsDestroyed() || !app.win.IsVisible() {
		t.Fatal("expected double-Ctrl to recreate and show panel after forced destroy")
	}
}

func TestSettingsHotSwitchTriggerProxyAndLogin(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	var fake *fakeDoubleCtrlListener
	registered := map[string]func(){}
	var conflictAcc string
	openAtLogin := false

	app := newAToolsApp()
	app.readClipboard = func() *appview.ClipboardSnapshot { return nil }
	app.newListener = func(_ time.Duration, onToggle func()) doubleCtrlListener {
		fake = &fakeDoubleCtrlListener{onToggle: onToggle}
		return fake
	}
	app.registerShortcut = func(acc string, fn func()) error {
		if acc == conflictAcc {
			return errors.New("already in use")
		}
		registered[acc] = fn
		return nil
	}
	app.unregisterShortcut = func(acc string) {
		delete(registered, acc)
	}
	app.openAtLoginGet = func() bool { return openAtLogin }
	app.openAtLoginSet = func(enabled bool) error {
		openAtLogin = enabled
		return nil
	}

	runOnMain(app.ready)
	t.Cleanup(func() {
		runOnMain(func() {
			app.shutdown()
			if app.win != nil && !app.win.IsDestroyed() {
				app.win.Destroy()
			}
		})
	})

	// 1. Default double-Ctrl -> switch to double-Option live without restart.
	if fake.Modifier() != hotkey.ModCtrl || !fake.Active() {
		t.Fatalf("initial listener = (%v, active=%v), want (ModCtrl, true)", fake.Modifier(), fake.Active())
	}
	runOnMain(func() {
		if err := app.applyTriggerConfig(config.TriggerDoubleOption, ""); err != nil {
			t.Fatalf("apply double_option: %v", err)
		}
	})
	if fake.Modifier() != hotkey.ModOption || !fake.Active() {
		t.Fatalf("after double_option = (%v, active=%v), want (ModOption, true)", fake.Modifier(), fake.Active())
	}

	// 2. Switch to combo shortcut Alt+Space: stops double-tap listener and registers global shortcut.
	runOnMain(func() {
		if err := app.applyTriggerConfig(config.TriggerShortcut, "Alt+Space"); err != nil {
			t.Fatalf("apply Alt+Space: %v", err)
		}
	})
	if fake.Active() {
		t.Fatal("expected double-tap listener to stop when combo shortcut is active")
	}
	if _, ok := registered["Alt+Space"]; !ok {
		t.Fatal("expected Alt+Space to be registered")
	}

	// 3. Pause during shortcut recording and restore when recording stops.
	runOnMain(func() { app.setRecordingShortcut(true) })
	if _, ok := registered["Alt+Space"]; ok {
		t.Fatal("expected Alt+Space to be temporarily unregistered while recording")
	}
	runOnMain(func() { app.setRecordingShortcut(false) })
	if _, ok := registered["Alt+Space"]; !ok {
		t.Fatal("expected Alt+Space to be restored after recording finishes")
	}

	// 4. Conflicting combo shortcut fails cleanly without breaking Alt+Space.
	conflictAcc = "Ctrl+Shift+Space"
	var conflictErr error
	runOnMain(func() {
		conflictErr = app.applyTriggerConfig(config.TriggerShortcut, "Ctrl+Shift+Space")
	})
	if conflictErr == nil {
		t.Fatal("expected conflict error")
	}
	if _, ok := registered["Alt+Space"]; !ok {
		t.Fatal("existing Alt+Space should remain registered after conflict failure")
	}

	// 5. Proxy hot-reload + persistence.
	runOnMain(func() {
		normalized, err := app.applyProxyConfig(config.ProxyModeManual, "127.0.0.1:7890")
		if err != nil {
			t.Fatalf("apply manual proxy: %v", err)
		}
		if normalized != "http://127.0.0.1:7890" {
			t.Fatalf("normalized = %q, want http://127.0.0.1:7890", normalized)
		}
		if err := app.setOpenAtLogin(true); err != nil {
			t.Fatalf("setOpenAtLogin: %v", err)
		}
	})
	if got := app.getProxySettings(); got.Mode != config.ProxyModeManual || got.Addr != "http://127.0.0.1:7890" {
		t.Fatalf("getProxySettings() = %+v, want manual http://127.0.0.1:7890", got)
	}
	if !openAtLogin {
		t.Fatal("expected openAtLogin to become true")
	}

	// 6. Verify persisted config.json contains shortcut + proxy settings.
	reloaded, err := config.Load(dir)
	if err != nil {
		t.Fatalf("reload config: %v", err)
	}
	if reloaded.TriggerMode != config.TriggerShortcut || reloaded.TriggerShortcut != "Alt+Space" {
		t.Fatalf("reloaded trigger = (%q, %q), want (shortcut, Alt+Space)", reloaded.TriggerMode, reloaded.TriggerShortcut)
	}
	if reloaded.ProxyMode != config.ProxyModeManual || reloaded.ProxyAddr != "http://127.0.0.1:7890" {
		t.Fatalf("reloaded proxy = (%q, %q), want (manual, http://127.0.0.1:7890)", reloaded.ProxyMode, reloaded.ProxyAddr)
	}

	// 7. Restore default double-Ctrl unregisters combo shortcut and reactivates listener.
	runOnMain(func() {
		if err := app.applyTriggerConfig(config.TriggerDoubleCtrl, ""); err != nil {
			t.Fatalf("restore double_ctrl: %v", err)
		}
	})
	if len(registered) != 0 {
		t.Fatalf("expected all combo shortcuts unregistered, remaining=%v", registered)
	}
	if fake.Modifier() != hotkey.ModCtrl || !fake.Active() {
		t.Fatalf("after restore = (%v, active=%v), want (ModCtrl, true)", fake.Modifier(), fake.Active())
	}
}

type appSpyCustomFeature struct {
	id         string
	name       string
	cleanedUp  atomic.Int32
	mountCount atomic.Int32
}

func (f *appSpyCustomFeature) Meta() feature.Metadata {
	return feature.Metadata{
		ID:          f.id,
		Name:        f.name,
		Placeholder: "测试输入",
	}
}
func (f *appSpyCustomFeature) Match(string) []feature.Result       { return nil }
func (f *appSpyCustomFeature) MatchScoped(string) []feature.Result { return nil }
func (f *appSpyCustomFeature) RenderView(host feature.ViewHost) {
	f.mountCount.Add(1)
	ui.OnCleanup(func() { f.cleanedUp.Add(1) })
	ui.Text(f.name)
}

func TestComputeDetachedWindowPosition(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 25, Width: 1440, Height: 875}
	w, h := appview.DetachedWidth, appview.DetachedHeight
	wantCenter := mygo.Point{X: 310, Y: 182}

	// 1. First window of a tool opens centered in WorkArea.
	got1 := computeDetachedWindowPosition(wa, w, h, nil)
	if got1 != wantCenter {
		t.Fatalf("first pos = %+v, want centered %+v", got1, wantCenter)
	}

	// 2. Second window of the same tool offsets slightly (+28, +28) to avoid overlap.
	got2 := computeDetachedWindowPosition(wa, w, h, []mygo.Point{got1})
	want2 := mygo.Point{X: wantCenter.X + detachedCascadeStep, Y: wantCenter.Y + detachedCascadeStep}
	if got2 != want2 {
		t.Fatalf("second pos = %+v, want %+v", got2, want2)
	}

	// 3. Third window continues cascading cleanly.
	got3 := computeDetachedWindowPosition(wa, w, h, []mygo.Point{got1, got2})
	want3 := mygo.Point{X: wantCenter.X + 2*detachedCascadeStep, Y: wantCenter.Y + 2*detachedCascadeStep}
	if got3 != want3 {
		t.Fatalf("third pos = %+v, want %+v", got3, want3)
	}

	// 4. If the existing window was dragged away from center, the new one centers again.
	gotReCenter := computeDetachedWindowPosition(wa, w, h, []mygo.Point{{X: 80, Y: 60}})
	if gotReCenter != wantCenter {
		t.Fatalf("when existing moved away, pos = %+v, want centered %+v", gotReCenter, wantCenter)
	}

	// 5. Secondary monitor offset coordinates are respected.
	wa2 := mygo.Rectangle{X: 1440, Y: 0, Width: 1920, Height: 1080}
	gotSec := computeDetachedWindowPosition(wa2, w, h, nil)
	wantSec := mygo.Point{X: 1990, Y: 260}
	if gotSec != wantSec {
		t.Fatalf("secondary display pos = %+v, want %+v", gotSec, wantSec)
	}

	// 6. Clamps cleanly inside a small work area.
	small := mygo.Rectangle{X: 10, Y: 25, Width: 700, Height: 450}
	sw, sh := detachedWindowSize(small)
	if sw > small.Width || sh > small.Height {
		t.Fatalf("detachedWindowSize(small) = %dx%d, exceeds %dx%d", sw, sh, small.Width, small.Height)
	}
	gotSmall := computeDetachedWindowPosition(small, sw, sh, nil)
	if gotSmall.X < small.X || gotSmall.Y < small.Y {
		t.Fatalf("small work area pos = %+v, out of bounds %+v", gotSmall, small)
	}
}

func TestDetachedWindowLifecyclePinningBlurIsolationAndCleanup(t *testing.T) {
	apptest.Reset()
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	var fake *fakeDoubleCtrlListener
	app := newAToolsApp()
	app.readClipboard = func() *appview.ClipboardSnapshot { return nil }
	app.newListener = func(_ time.Duration, onToggle func()) doubleCtrlListener {
		fake = &fakeDoubleCtrlListener{onToggle: onToggle}
		return fake
	}

	runOnMain(app.ready)
	spy := &appSpyCustomFeature{id: "spy-detach", name: "独立测试工具"}
	spy2 := &appSpyCustomFeature{id: "spy-detach-2", name: "第二个测试工具"}
	runOnMain(func() {
		app.registry.Register(spy)
		app.registry.Register(spy2)
	})
	t.Cleanup(func() {
		runOnMain(func() {
			app.shutdown()
			if app.win != nil && !app.win.IsDestroyed() {
				app.win.Destroy()
			}
		})
	})

	// Show main panel first.
	runOnMain(app.show)
	if !app.win.IsVisible() {
		t.Fatal("expected main panel to be visible")
	}

	// Non-custom feature (clipboard) must not open a detached window.
	var nonCustomWin *mygo.Window
	runOnMain(func() {
		nonCustomWin = app.detachFeature(appview.DetachRequest{FeatureID: "clipboard"})
	})
	if nonCustomWin != nil {
		t.Fatal("expected nil window when detaching non-CustomViewFeature")
	}

	// Detach custom feature into an independent custom-titlebar window centered on screen.
	var w1 *mygo.Window
	var workArea mygo.Rectangle
	runOnMain(func() {
		workArea = app.detachedDisplay().WorkArea
		w1 = app.detachFeature(appview.DetachRequest{
			FeatureID:    spy.id,
			InitialQuery: "abc",
		})
	})
	if w1 == nil || w1 == app.win || w1.IsDestroyed() || !w1.IsVisible() {
		t.Fatalf("expected visible independent detached window, got %v", w1)
	}
	if w1.IsPanel() {
		t.Fatal("detached window must be a standard window, not a Panel")
	}
	if w1.Title() != spy.name {
		t.Fatalf("detached title = %q, want %q", w1.Title(), spy.name)
	}
	if !w1.IsResizable() {
		t.Fatal("detached window must be resizable")
	}
	if w1.IsAlwaysOnTop() {
		t.Fatal("detached window should start unpinned (not always on top)")
	}
	wantCenter := computeDetachedWindowPosition(workArea, appview.DetachedWidth, appview.DetachedHeight, nil)
	x1, y1 := w1.Position()
	if x1 != wantCenter.X || y1 != wantCenter.Y {
		t.Fatalf("first detached window position = (%d,%d), want centered (%d,%d)", x1, y1, wantCenter.X, wantCenter.Y)
	}
	if got := len(app.detachedSnapshot()); got != 1 {
		t.Fatalf("detached count = %d, want 1", got)
	}

	// Full-screen capability is preserved on the detached custom-titlebar window.
	runOnMain(func() { w1.ToggleFullScreen() })
	if !w1.IsFullScreen() {
		t.Fatal("expected detached window to enter full screen")
	}
	runOnMain(func() { w1.ToggleFullScreen() })
	if w1.IsFullScreen() {
		t.Fatal("expected detached window to exit full screen")
	}

	// Toggle pin / always-on-top via DetachedView.
	entry := app.detachedSnapshot()[0]
	runOnMain(func() { entry.view.TogglePinned() })
	if !w1.IsAlwaysOnTop() || !entry.view.Pinned() {
		t.Fatalf("expected w1 AlwaysOnTop=true after pin toggle (win=%v view=%v)", w1.IsAlwaysOnTop(), entry.view.Pinned())
	}
	runOnMain(func() { entry.view.TogglePinned() })
	if w1.IsAlwaysOnTop() || entry.view.Pinned() {
		t.Fatalf("expected w1 AlwaysOnTop=false after second toggle (win=%v view=%v)", w1.IsAlwaysOnTop(), entry.view.Pinned())
	}

	// Detached window must NOT hide on blur.
	w1.Blur()
	if !w1.IsVisible() || w1.IsDestroyed() {
		t.Fatalf("detached window must stay visible on blur (visible=%v destroyed=%v)", w1.IsVisible(), w1.IsDestroyed())
	}

	// Main panel OnBlur hides main panel without affecting detached window.
	app.win.Blur()
	if app.win.IsVisible() {
		t.Fatal("expected main panel to hide on blur")
	}
	if !w1.IsVisible() || w1.IsDestroyed() {
		t.Fatal("main panel hiding on blur must not affect detached window")
	}

	// Dialog parent prefers the focused detached window rather than hidden main panel.
	w1.Focus()
	var dlgParent *mygo.Window
	runOnMain(func() { dlgParent = app.dialogParent() })
	if dlgParent != w1 {
		t.Fatalf("dialogParent() = %v, want focused detached window %v", dlgParent, w1)
	}

	// Dialog open guard still suppresses main panel hide on blur.
	runOnMain(app.show)
	app.dialogOpen.Add(1)
	app.win.Blur()
	if !app.win.IsVisible() {
		t.Fatal("main panel should stay visible while dialogOpen > 0")
	}
	app.dialogOpen.Add(-1)
	app.win.Blur()
	if app.win.IsVisible() {
		t.Fatal("main panel should hide on blur once dialog closes")
	}

	// Open a second detached window of the SAME tool -> slight offset from center to avoid overlap.
	var w2 *mygo.Window
	runOnMain(func() {
		w2 = app.detachFeature(appview.DetachRequest{FeatureID: spy.id})
	})
	if w2 == nil || w2 == w1 || !w2.IsVisible() {
		t.Fatalf("expected second independent detached window, got %v", w2)
	}
	x2, y2 := w2.Position()
	if x2 != wantCenter.X+detachedCascadeStep || y2 != wantCenter.Y+detachedCascadeStep {
		t.Fatalf("second same-tool window pos = (%d,%d), want (%d,%d)", x2, y2, wantCenter.X+detachedCascadeStep, wantCenter.Y+detachedCascadeStep)
	}

	// Open first detached window of a DIFFERENT tool -> centered on screen.
	var w3 *mygo.Window
	runOnMain(func() {
		w3 = app.detachFeature(appview.DetachRequest{FeatureID: spy2.id})
	})
	if w3 == nil || !w3.IsVisible() {
		t.Fatalf("expected third detached window for different tool, got %v", w3)
	}
	x3, y3 := w3.Position()
	if x3 != wantCenter.X || y3 != wantCenter.Y {
		t.Fatalf("first window of different tool pos = (%d,%d), want centered (%d,%d)", x3, y3, wantCenter.X, wantCenter.Y)
	}
	if got := len(app.detachedSnapshot()); got != 3 {
		t.Fatalf("detached count = %d, want 3", got)
	}

	runOnMain(func() {
		if err := app.applyAppearanceConfig(config.AppearanceDark); err != nil {
			t.Fatalf("applyAppearanceConfig dark: %v", err)
		}
	})

	// Closing w1 destroys only w1, removes it from tracking, and leaves w2/w3 & app alive.
	w1.Close()
	if !w1.IsDestroyed() {
		t.Fatal("expected w1 to be destroyed on Close")
	}
	if !w2.IsVisible() || w2.IsDestroyed() || !w3.IsVisible() || w3.IsDestroyed() {
		t.Fatal("closing w1 must not affect w2 or w3")
	}
	if got := len(app.detachedSnapshot()); got != 2 {
		t.Fatalf("detached count after closing w1 = %d, want 2", got)
	}

	// Closing remaining detached windows keeps app & double-Ctrl alive.
	w2.Close()
	w3.Close()
	if !w2.IsDestroyed() || !w3.IsDestroyed() {
		t.Fatal("expected w2 and w3 to be destroyed on Close")
	}
	if got := len(app.detachedSnapshot()); got != 0 {
		t.Fatalf("detached count after closing all = %d, want 0", got)
	}
	if app.tray == nil || !fake.Active() {
		t.Fatal("tray or double-Ctrl unexpectedly stopped after closing all detached windows")
	}

	// Main panel can still be reopened via double-Ctrl.
	fake.onToggle()
	runOnMain(func() {})
	if !app.win.IsVisible() {
		t.Fatal("expected double-Ctrl to reopen main panel after detached windows closed")
	}
}
