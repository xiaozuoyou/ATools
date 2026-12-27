package toast

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/theme"
)

func TestToastShowAndAutoDismiss(t *testing.T) {
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		ctx.SetTheme(theme.LightTheme())
		Mount(theme.ToastTopOffsetPanel)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Button("复制").OnClick(func() { Show(ctx, "已复制") })
		})
	}, 680, 460)
	defer tt.Close()

	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click 复制: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已复制") {
		t.Fatalf("expected toast text 已复制, got %q", tt.Texts())
	}
	if !tt.HasExactText("复制") {
		t.Fatalf("button label must remain 复制, got %q", tt.Texts())
	}

	// Still visible just before expiration.
	tt.Advance(Duration - 100*time.Millisecond)
	if !tt.HasText("已复制") {
		t.Fatalf("toast dismissed too early: %q", tt.Texts())
	}

	// Dismissed after Duration elapses.
	tt.Advance(150 * time.Millisecond)
	if tt.HasText("已复制") {
		t.Fatalf("expected toast to auto-dismiss after %v, got %q", Duration, tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestToastReplacesAndResetsTimerWithoutStacking(t *testing.T) {
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		Mount(theme.ToastTopOffsetDetached)
		ui.Row().Style(s.Gap(theme.SpaceMD)).Children(func() {
			ui.Button("复制 Key").OnClick(func() { Show(ctx, "已复制 Key") })
			ui.Button("复制 Value").OnClick(func() { Show(ctx, "已复制 Value") })
		})
	}, 680, 460)
	defer tt.Close()

	if err := tt.Click("复制 Key"); err != nil {
		t.Fatalf("click 复制 Key: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已复制 Key") {
		t.Fatalf("expected 已复制 Key, got %q", tt.Texts())
	}

	// Trigger a second toast mid-way: must replace (not stack) and reset timer.
	tt.Advance(900 * time.Millisecond)
	if err := tt.Click("复制 Value"); err != nil {
		t.Fatalf("click 复制 Value: %v", err)
	}
	tt.Frame()
	if tt.HasText("已复制 Key") {
		t.Fatalf("old toast must be replaced without stacking: %q", tt.Texts())
	}
	if !tt.HasText("已复制 Value") {
		t.Fatalf("expected 已复制 Value, got %q", tt.Texts())
	}

	// Past first toast's original expiry (900 + 800 = 1700ms > 1500ms), second toast must still show.
	tt.Advance(800 * time.Millisecond)
	if !tt.HasText("已复制 Value") {
		t.Fatalf("replaced toast must have a fresh timer: %q", tt.Texts())
	}

	// After second toast's full Duration (800 + 800 = 1600ms > 1500ms), it must disappear.
	tt.Advance(800 * time.Millisecond)
	if tt.HasText("已复制 Value") {
		t.Fatalf("second toast stayed past its timer: %q", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestToastDoesNotBlockUnderlyingInteractionOrPauseOnHover(t *testing.T) {
	var ctx *ui.Context
	clicks := 0
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		Mount(theme.ToastTopOffsetDefault)
		// Place a button right under the top-center toast area.
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Padding(theme.ToastTopOffsetDefault, 0, 0, 0)).Children(func() {
			ui.Button("底部按钮").OnClick(func() {
				clicks++
				Show(ctx, "已复制")
			})
		})
	}, 400, 240)
	defer tt.Close()

	// First click triggers toast directly over the button.
	if err := tt.Click("底部按钮"); err != nil {
		t.Fatalf("first click: %v", err)
	}
	tt.Frame()
	if clicks != 1 || !tt.HasText("已复制") {
		t.Fatalf("clicks=%d texts=%q", clicks, tt.Texts())
	}

	// Clicking the underlying button while toast overlaps it must pass through cleanly.
	if err := tt.Click("底部按钮"); err != nil {
		t.Fatalf("second click under toast: %v", err)
	}
	tt.Frame()
	if clicks != 2 {
		t.Fatalf("toast blocked click on underlying button: clicks=%d", clicks)
	}

	// Resting pointer over the toast area must not stall auto-dismissal.
	tt.MoveTo(ui.Point{X: 200, Y: theme.ToastTopOffsetDefault + 12})
	tt.Advance(Duration + 100*time.Millisecond)
	if tt.HasText("已复制") {
		t.Fatalf("hovering over non-interactive toast stalled auto-dismiss: %q", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestToastErrorDismissAndSafeGuards(t *testing.T) {
	// Nil context and empty message must be safe no-ops.
	Show(nil, "已复制")
	Error(nil, "失败")
	Dismiss(nil)

	var ctx *ui.Context
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		Mount(0) // fallback to ToastTopOffsetDefault
		ui.Row().Children(func() {
			ui.Button("报错").OnClick(func() { Error(ctx, "复制失败") })
			ui.Button("空文案").OnClick(func() { Show(ctx, "   ") })
			ui.Button("关闭").OnClick(func() { Dismiss(ctx) })
		})
	}, 400, 200)
	defer tt.Close()

	if err := tt.Click("空文案"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("   ") {
		t.Fatalf("blank toast should not render: %q", tt.Texts())
	}

	if err := tt.Click("报错"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("复制失败") {
		t.Fatalf("expected error toast, got %q", tt.Texts())
	}

	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("复制失败") {
		t.Fatalf("Dismiss must clear active toast immediately, got %q", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestToastCleanupOnWindowClose(t *testing.T) {
	var ctx *ui.Context
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		Mount(theme.ToastTopOffsetPanel)
		ui.Button("触发").OnClick(func() { Show(ctx, "已复制") })
	}, 400, 200)

	if err := tt.Click("触发"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已复制") {
		t.Fatalf("expected toast before close: %q", tt.Texts())
	}

	// Closing the window while a toast timer is active must cleanly cancel timers without panic.
	tt.Close()
}

func TestToastIconsSupportedByMyGo(t *testing.T) {
	if u := checkIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("checkIcon unsupported SVG features: %v", u)
	}
	if u := errorIcon.Unsupported(); len(u) != 0 {
		t.Fatalf("errorIcon unsupported SVG features: %v", u)
	}
}

func TestToastAutoMountsNonBlockingViewportWhenUnmounted(t *testing.T) {
	var ctx *ui.Context
	clicks := 0
	// Deliberately omit toast.Mount(...) to match standalone feature view tests
	// or windows that call toast.Show directly. Place a button at bottom-center
	// where MyGo's fallback default toast viewport would render and block clicks.
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Justify(s.End),
			s.Align(s.Center),
			s.Padding(0, 0, 16, 0),
		).Children(func() {
			ui.Button("底部操作").OnClick(func() {
				clicks++
				Show(ctx, "已保存：剪贴板图片.webp")
			})
		})
	}, 400, 240)

	if err := tt.Click("底部操作"); err != nil {
		t.Fatalf("first click: %v", err)
	}
	tt.Frame()
	if clicks != 1 || !tt.HasText("已保存：剪贴板图片.webp") {
		t.Fatalf("clicks=%d texts=%q", clicks, tt.Texts())
	}

	// Second click while toast is still visible must not be intercepted.
	if err := tt.Click("底部操作"); err != nil {
		t.Fatalf("toast blocked underlying button when Mount was not called: %v", err)
	}
	tt.Frame()
	if clicks != 2 {
		t.Fatalf("clicks=%d, want 2", clicks)
	}

	// Auto-dismiss still works cleanly on the auto-mounted viewport.
	tt.Advance(Duration + 100*time.Millisecond)
	if tt.HasText("已保存：剪贴板图片.webp") {
		t.Fatalf("auto-mounted toast did not dismiss: %q", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v owned=%v static=%v", tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects())
	}

	if !isMounted(ctx) {
		t.Fatal("expected ctx to be marked mounted after auto-mount")
	}
	tt.Close()
	if isMounted(ctx) {
		t.Fatal("expected ctx mount state to be cleaned up on window close")
	}
}

func TestToastAutoMountsFromOutsideWindowContext(t *testing.T) {
	var ctx *ui.Context
	clicks := 0
	tt := ui.NewTester(func() {
		ctx = ui.Current()
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.Justify(s.End),
			s.Align(s.Center),
			s.Padding(0, 0, 16, 0),
		).Children(func() {
			ui.Button("底部操作").OnClick(func() { clicks++ })
		})
	}, 400, 240)
	defer tt.Close()

	// Calling Show outside any UI handler must not panic and must upgrade the
	// unmounted window to ATools' non-blocking viewport on the next frame.
	Show(ctx, "已保存：剪贴板图片.webp")
	tt.Frame()
	if !tt.HasText("已保存：剪贴板图片.webp") {
		t.Fatalf("expected toast text, got %q", tt.Texts())
	}
	if err := tt.Click("底部操作"); err != nil {
		t.Fatalf("toast blocked underlying button after outside Show: %v", err)
	}
	tt.Frame()
	if clicks != 1 {
		t.Fatalf("clicks=%d, want 1", clicks)
	}
	if len(tt.Untracked()) != 0 || len(tt.OwnedWrites()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v owned=%v static=%v", tt.Untracked(), tt.OwnedWrites(), tt.StaticEffects())
	}
}
