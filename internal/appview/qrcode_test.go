package appview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	qrcodefeature "atools/internal/feature/qrcode"
)

func TestQRCodePanelFlow(t *testing.T) {
	registry := feature.NewRegistry()
	registry.Register(qrcodefeature.New(qrcodefeature.Options{}))
	panel := NewPanel(Options{
		Registry:       registry,
		InitialEnabled: []string{qrcodefeature.FeatureID},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	panel.PrepareShow()
	tt.Frame()

	if err := tt.Click("二维码"); err != nil {
		t.Fatalf("click 二维码: %v (%v)", err, tt.Texts())
	}
	tt.Frame()

	// Switch to decode mode and paste a generated QR PNG via the launcher paste command.
	if err := tt.Click("识别"); err != nil {
		t.Fatalf("click 识别: %v", err)
	}
	tt.Frame()

	const want = "https://atools.local/qr-panel"
	qrPNG, err := qrcodefeature.GeneratePNG(want, qrcodefeature.LevelMedium, 256)
	if err != nil {
		t.Fatal(err)
	}
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, qrPNG))))
	tt.Command("paste")

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if tt.HasText(want) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !tt.HasText(want) {
		t.Fatalf("expected decoded text %q, got %v", want, tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

