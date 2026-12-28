package appview

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	"atools/internal/ocr"
	"atools/internal/quickaction"
)

func waitForPanel(t *testing.T, tt *ui.Tester, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s; texts=%q", desc, tt.Texts())
}

func TestImageOCRPasteWakeErrorsAndCancelFlow(t *testing.T) {
	var (
		mu         sync.Mutex
		copiedText string
		recogText  = "ATools 文字识别\nHello World"
		recogErr   error
		blockCh    chan struct{}
		startedCh  chan struct{}
	)

	reg := feature.NewRegistry()
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{
		CopyText: func(s string) error {
			mu.Lock()
			copiedText = s
			mu.Unlock()
			return nil
		},
		RecognizeText: func(raw []byte) (string, error) {
			mu.Lock()
			sc := startedCh
			bc := blockCh
			mu.Unlock()
			if sc != nil {
				select {
				case sc <- struct{}{}:
				default:
				}
			}
			if bc != nil {
				<-bc
			}
			mu.Lock()
			defer mu.Unlock()
			return recogText, recogErr
		},
	}))

	var snap *ClipboardSnapshot
	panel := NewPanel(Options{
		Registry:        reg,
		InitialEnabled:  nil, // no plugins enabled: OCR must still work as a system capability
		OnReadClipboard: func() *ClipboardSnapshot { return snap },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	// 1. Paste PNG into home search box -> OCR suggestion appears even with all plugins disabled.
	pngBytes := samplePNG(t)
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBytes))))
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()

	if !tt.HasText("识别图片中的文字") {
		t.Fatalf("expected OCR suggestion after pasting image, texts=%q", tt.Texts())
	}

	// Block recognition to verify non-blocking loading state on the row.
	mu.Lock()
	blockCh = make(chan struct{})
	startedCh = make(chan struct{}, 1)
	mu.Unlock()

	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	select {
	case <-startedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("async OCR did not start")
	}
	tt.Frame()
	if panel.activeFeature.Peek() != "" {
		t.Fatalf("OCR must not enter a new feature view, activeFeature=%q", panel.activeFeature.Peek())
	}
	if !tt.HasText("正在识别…") {
		t.Fatalf("expected in-progress status '正在识别…', texts=%q", tt.Texts())
	}

	// Unblock -> text is copied to clipboard, toast shows, panel stays on current view.
	close(blockCh)
	waitForPanel(t, tt, func() bool {
		return tt.HasText("已复制文字") && panel.busyActionID.Peek() == ""
	}, "OCR completion toast")

	mu.Lock()
	gotCopied := copiedText
	mu.Unlock()
	if gotCopied != "ATools 文字识别\nHello World" {
		t.Fatalf("copiedText = %q, want recognized text", gotCopied)
	}
	if panel.activeFeature.Peek() != "" {
		t.Fatalf("OCR must remain on current view, activeFeature=%q", panel.activeFeature.Peek())
	}

	// 2. No-text error surfaces clear error banner without overwriting clipboard.
	mu.Lock()
	copiedText = ""
	blockCh = nil
	startedCh = nil
	recogErr = ocr.ErrNoText
	mu.Unlock()

	tt.Key(0, ui.KeyEnter)
	waitForPanel(t, tt, func() bool {
		return strings.Contains(strings.Join(tt.Texts(), "\n"), ocr.ErrNoText.Error())
	}, "no-text error banner")
	mu.Lock()
	if copiedText != "" {
		t.Fatalf("clipboard should not be written on ErrNoText, got %q", copiedText)
	}
	mu.Unlock()

	// 3. Non-darwin unsupported error surfaces clear error banner.
	mu.Lock()
	recogErr = ocr.ErrUnsupportedPlatform
	mu.Unlock()

	tt.Key(0, ui.KeyEnter)
	waitForPanel(t, tt, func() bool {
		return strings.Contains(strings.Join(tt.Texts(), "\n"), ocr.ErrUnsupportedPlatform.Error())
	}, "unsupported platform error banner")

	// 4. Wake with clipboard image -> Enter triggers OCR and consumes clipboard wake state.
	consumed := false
	snap = &ClipboardSnapshot{
		Image:   pngBytes,
		Consume: func() { consumed = true },
	}
	mu.Lock()
	recogErr = nil
	recogText = "唤醒截图文字"
	copiedText = ""
	mu.Unlock()

	panel.PrepareShow()
	tt.Frame()
	if !tt.HasText("识别图片中的文字") {
		t.Fatalf("expected OCR suggestion on wake clipboard image, texts=%q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	waitForPanel(t, tt, func() bool {
		return tt.HasText("已复制文字") && panel.busyActionID.Peek() == ""
	}, "wake OCR completion")
	mu.Lock()
	gotWakeCopied := copiedText
	mu.Unlock()
	if gotWakeCopied != "唤醒截图文字" || !consumed {
		t.Fatalf("wake OCR: copied=%q consumed=%v", gotWakeCopied, consumed)
	}

	// 5. Esc cancels an in-flight OCR and drops late callback without overwriting clipboard.
	mu.Lock()
	copiedText = ""
	recogText = "late-stale-text"
	blockCh = make(chan struct{})
	startedCh = make(chan struct{}, 1)
	mu.Unlock()

	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	select {
	case <-startedCh:
	case <-time.After(3 * time.Second):
		t.Fatal("cancellable OCR did not start")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if panel.busyActionID.Peek() != "" {
		t.Fatalf("Esc should cancel in-flight OCR, busy=%q", panel.busyActionID.Peek())
	}
	close(blockCh)
	time.Sleep(40 * time.Millisecond)
	tt.Frame()
	mu.Lock()
	lateCopied := copiedText
	mu.Unlock()
	if lateCopied != "" {
		t.Fatalf("late canceled OCR unexpectedly overwrote clipboard with %q", lateCopied)
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

// Verify non-generic error propagation for CopyText failures too.
func TestImageOCRCopyErrorShowsBanner(t *testing.T) {
	reg := feature.NewRegistry()
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{
		CopyText: func(string) error {
			return errors.New("pasteboard busy")
		},
		RecognizeText: func([]byte) (string, error) {
			return "hello", nil
		},
	}))

	panel := NewPanel(Options{Registry: reg})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, samplePNG(t)))))
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)

	waitForPanel(t, tt, func() bool {
		return strings.Contains(strings.Join(tt.Texts(), "\n"), "复制到剪贴板失败")
	}, "copy failure banner")

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}
