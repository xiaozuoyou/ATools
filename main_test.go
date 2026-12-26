package main

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/apptest"
)

func TestMain(m *testing.M) {
	os.Exit(apptest.Run(m))
}

type fakeDoubleCtrlListener struct {
	active   atomic.Bool
	onToggle func()
	startErr error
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
