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

	"atools/internal/appview"
	"atools/internal/config"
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
