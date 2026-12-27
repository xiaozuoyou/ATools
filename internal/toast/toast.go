// Package toast provides a unified, non-blocking native toast overlay for ATools
// windows, built on MyGo's per-window ToastViewportBase layer and theme tokens.
package toast

import (
	"strings"
	"sync"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"atools/internal/theme"
)

const (
	// Duration is the default auto-dismiss duration for transient toasts.
	Duration = theme.ToastDuration

	slotID    = "atools.toast"
	kindError = "error"
)

var (
	mountedMu  sync.Mutex
	mountedCtx = make(map[*ui.Context]uint64)
	mountSeq   uint64

	checkIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<circle cx="8" cy="8" r="6.25" stroke="currentColor" stroke-width="1.4"/>` +
			`<path d="M5.2 8.2L7.1 10.1L10.9 6.1" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"/>` +
			`</svg>`,
	))
	errorIcon = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none">` +
			`<circle cx="8" cy="8" r="6.25" stroke="currentColor" stroke-width="1.4"/>` +
			`<path d="M8 5V8.6" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"/>` +
			`<circle cx="8" cy="10.9" r="0.85" fill="currentColor"/>` +
			`</svg>`,
	))

	toastTransition = &ui.Transition{
		Animation: ui.Animation{
			Duration: theme.ToastEnterDuration,
			Ease:     ui.EaseOut,
		},
		Opacity:      true,
		Pose:         true,
		ExitDuration: theme.ToastExitDuration,
		ExitEase:     ui.EaseIn,
		AfterExits:   true,
	}

	toastMotionStyle = s.Of(
		ui.Animate(toastTransition),
		s.Enter(s.Opacity(0), s.Y(theme.ToastMotionOffsetY)),
		s.Exit(s.Opacity(0), s.Y(theme.ToastMotionOffsetY)),
	)

	toastSuccessIconStyle = s.Of(theme.ToastIconStyle, s.TextColor(theme.ToastIconSuccess))
	toastErrorIconStyle   = s.Of(theme.ToastIconStyle, s.TextColor(theme.ToastIconError))
)

// Mount registers ATools' styled, non-blocking toast viewport on the current
// window's MyGo UI context. Call once at the root of each window View (main
// launcher panel and every detached tool window).
//
// If topOffset <= 0, theme.ToastTopOffsetDefault is used.
func Mount(topOffset float32) {
	c := ui.Current()
	if topOffset <= 0 {
		topOffset = theme.ToastTopOffsetDefault
	}
	viewportStyle := s.Of(
		s.Position(s.Absolute),
		s.Top(topOffset),
		s.Left(0),
		s.Right(0),
		s.Align(s.Center),
	)
	ui.ToastViewportBase(func(v ui.Element) {
		gen := markMounted(c)
		ui.OnCleanup(func() {
			unmarkMounted(c, gen)
		})
		v.IgnoreInput(true).Style(viewportStyle)
	}, func(t ui.ToastParts) {
		t.Root.IgnoreInput(true).Style(theme.ToastStyle, toastMotionStyle)
		if t.Type == kindError {
			ui.Icon(errorIcon).Style(toastErrorIconStyle)
		} else {
			ui.Icon(checkIcon).Style(toastSuccessIconStyle)
		}
		ui.Text(t.Title).Style(theme.ToastTextStyle)
	})
}

func markMounted(c *ui.Context) uint64 {
	mountedMu.Lock()
	defer mountedMu.Unlock()
	mountSeq++
	gen := mountSeq
	mountedCtx[c] = gen
	return gen
}

func unmarkMounted(c *ui.Context, gen uint64) {
	mountedMu.Lock()
	defer mountedMu.Unlock()
	if mountedCtx[c] == gen {
		delete(mountedCtx, c)
	}
}

func isMounted(c *ui.Context) bool {
	mountedMu.Lock()
	defer mountedMu.Unlock()
	_, ok := mountedCtx[c]
	return ok
}

func currentContext() (c *ui.Context) {
	defer func() {
		_ = recover()
	}()
	return ui.Current()
}

// ensureMounted guarantees ATools' non-blocking toast viewport is installed on
// c before a toast is shown. Without it, MyGo falls back to its built-in
// bottom-centered viewport whose hover-tracked container intercepts hit-testing
// and can block bottom action bars in standalone plugin views or tests.
func ensureMounted(c *ui.Context) {
	if isMounted(c) {
		return
	}
	if currentContext() == c {
		Mount(0)
		return
	}
	c.Post(func() {
		if !isMounted(c) {
			Mount(0)
		}
	})
}

// Show displays a transient confirmation toast in c's window, replacing any
// active toast and resetting its auto-dismiss timer.
func Show(c *ui.Context, message string) {
	show(c, message, "")
}

// Error displays a transient error toast in c's window, replacing any active
// toast and resetting its auto-dismiss timer.
func Error(c *ui.Context, message string) {
	show(c, message, kindError)
}

func show(c *ui.Context, message, kind string) {
	if c == nil {
		return
	}
	msg := strings.TrimSpace(message)
	if msg == "" {
		return
	}
	ensureMounted(c)
	c.AddToast(ui.Toast{
		ID:      slotID,
		Title:   msg,
		Type:    kind,
		Timeout: Duration,
	})
}

// Dismiss immediately clears any active ATools toast in c's window.
func Dismiss(c *ui.Context) {
	if c == nil {
		return
	}
	c.CloseToast(slotID)
}
