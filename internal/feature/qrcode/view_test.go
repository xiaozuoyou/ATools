package qrcodefeature

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func TestFeatureRegistrationAndSearch(t *testing.T) {
	reg := feature.NewRegistry()
	f := New(Options{})
	reg.Register(f)

	meta := f.Meta()
	if meta.ID != FeatureID || meta.Name != "二维码" || len(meta.IconPNG) == 0 || !meta.DefaultEnabled {
		t.Fatalf("unexpected metadata: %+v", meta)
	}

	enabled := []string{FeatureID}
	for _, kw := range []string{"二维码", "qrcode", "qr", "扫码"} {
		got := reg.Search("", kw, enabled)
		if len(got) == 0 || got[0].FeatureID != FeatureID {
			t.Fatalf("Search(%q) = %+v, want %s", kw, got, FeatureID)
		}
	}

	imgPayload := feature.InputPayload{
		Kind:      feature.InputImage,
		ImageData: []byte{1, 2, 3},
		ImageName: "code.png",
	}
	if got := reg.SearchInput("", imgPayload, "", enabled); len(got) == 0 || got[0].FeatureID != FeatureID {
		t.Fatalf("SearchInput(image, enabled) = %+v, want %s", got, FeatureID)
	}
	if got := reg.SearchInput("", imgPayload, "", nil); len(got) != 0 {
		t.Fatalf("SearchInput(image, disabled) = %+v, want empty", got)
	}
}

func TestGenerateViewWorkflow(t *testing.T) {
	var copiedImg, savedImg []byte
	var savedName string
	tool := New(Options{
		CopyImage: func(data []byte) error {
			copiedImg = bytes.Clone(data)
			return nil
		},
		SaveFile: func(name string, data []byte, done func(string, error)) {
			savedName = name
			savedImg = bytes.Clone(data)
			done(filepath.Join("/tmp", name), nil)
		},
	})

	tt := ui.NewTester(func() {
		tool.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{
				Kind: feature.InputText,
				Text: "https://atools.example.com",
			},
		})
	}, 680, 400)
	tt.Frame()

	if !tt.HasText("512×512 · M") {
		t.Fatalf("expected initial 512x512 M QR meta, got texts: %v", tt.Texts())
	}

	// Switch error correction to H and size to 256.
	if err := tt.Click("H"); err != nil {
		t.Fatalf("click H: %v", err)
	}
	tt.Frame()
	if err := tt.Click("256"); err != nil {
		t.Fatalf("click 256: %v", err)
	}
	tt.Frame()
	if !tt.HasText("256×256 · H") {
		t.Fatalf("expected 256x256 H QR meta, got texts: %v", tt.Texts())
	}

	// Regenerate button.
	if err := tt.Click("重新生成"); err != nil {
		t.Fatalf("click 重新生成: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已重新生成") {
		t.Fatalf("expected 已重新生成 status, got texts: %v", tt.Texts())
	}

	// Copy image and verify decoded content matches.
	if err := tt.Click("复制图片"); err != nil {
		t.Fatalf("click 复制图片: %v", err)
	}
	tt.Frame()
	if len(copiedImg) == 0 {
		t.Fatal("expected CopyImage to receive PNG bytes")
	}
	gotText, err := DecodeBytes(copiedImg)
	if err != nil || gotText != "https://atools.example.com" {
		t.Fatalf("DecodeBytes(copiedImg) = %q, %v", gotText, err)
	}

	// Save PNG.
	if err := tt.Click("保存 PNG"); err != nil {
		t.Fatalf("click 保存 PNG: %v", err)
	}
	tt.Frame()
	if savedName != "qrcode-256.png" || !bytes.Equal(savedImg, copiedImg) {
		t.Fatalf("unexpected save: name=%q len=%d", savedName, len(savedImg))
	}
	if !tt.HasText("已保存 PNG") {
		t.Fatalf("expected 已保存 PNG status, got texts: %v", tt.Texts())
	}

	// Clear content.
	if err := tt.Click("清空"); err != nil {
		t.Fatalf("click 清空: %v", err)
	}
	tt.Frame()
	if !tt.HasText("输入内容后自动生成二维码") {
		t.Fatalf("expected empty placeholder after clear, got texts: %v", tt.Texts())
	}

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestDecodeViewWorkflow(t *testing.T) {
	const wantText = "https://github.com/xiaozuoyou/ATools"
	qrPNG, err := GeneratePNG(wantText, LevelMedium, 256)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	qrPath := filepath.Join(dir, "valid.png")
	if err := os.WriteFile(qrPath, qrPNG, 0o600); err != nil {
		t.Fatal(err)
	}

	// Create a blank PNG with no QR code.
	blank := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 100; x++ {
			blank.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var blankBuf bytes.Buffer
	if err := png.Encode(&blankBuf, blank); err != nil {
		t.Fatal(err)
	}
	blankPath := filepath.Join(dir, "blank.png")
	if err := os.WriteFile(blankPath, blankBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	var copiedText string
	tool := New(Options{
		CopyText: func(s string) error {
			copiedText = s
			return nil
		},
		PickFile: func(done func([]string, error)) {
			done([]string{qrPath}, nil)
		},
	})

	tt := ui.NewTester(func() {
		tool.RenderView(feature.ViewHost{})
	}, 680, 400)
	tt.Frame()

	waitForText := func(target string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if tt.HasText(target) {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %q; texts=%v", target, tt.Texts())
	}

	// Switch to Decode mode and pick a valid QR file.
	if err := tt.Click("识别"); err != nil {
		t.Fatalf("click 识别: %v", err)
	}
	tt.Frame()
	if err := tt.Click("选择图片…"); err != nil {
		t.Fatalf("click 选择图片…: %v", err)
	}
	waitForText(wantText)

	// Copy decoded text.
	if err := tt.Click("复制文本"); err != nil {
		t.Fatalf("click 复制文本: %v", err)
	}
	tt.Frame()
	if copiedText != wantText {
		t.Fatalf("copiedText = %q, want %q", copiedText, wantText)
	}
	if !tt.HasText("已复制") {
		t.Fatalf("expected 已复制 label, got texts: %v", tt.Texts())
	}

	// Drop a blank PNG without a QR code -> friendly error.
	tt.DropFiles(ui.Point{X: 160, Y: 200}, blankPath)
	waitForText(ErrNoQRCode.Error())

	// Paste a valid QR file from clipboard.
	fileData, err := transfer.FileData(qrPath)
	if err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(fileData)
	if err := tt.Click("粘贴"); err != nil {
		t.Fatalf("click 粘贴: %v", err)
	}
	waitForText(wantText)

	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

