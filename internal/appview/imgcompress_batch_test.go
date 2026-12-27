package appview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	imgcompressfeature "atools/internal/feature/imgcompress"
)

func makeUncompressedPNGFile(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 180, A: 255})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestHomeMultiImageDropToLosslessCompressorAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.png")
	p2 := filepath.Join(dir, "b.png")
	orig1 := makeUncompressedPNGFile(t, p1, 140, 90)
	orig2 := makeUncompressedPNGFile(t, p2, 120, 80)

	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(imgcompressfeature.NewWithOptions(imgcompressfeature.Options{}))

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"imgcompress"},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Drop 2 image files onto the home launcher.
	tt.DropFiles(ui.Point{X: PanelWidth / 2, Y: PanelHeight / 2}, p1, p2)
	tt.Frame()
	if !tt.HasText("a.png 等 2 张图片") || !tt.HasText("图片压缩") || !tt.HasText("共 2 张图片") {
		t.Fatalf("expected multi-image chip and suggestion: %q", tt.Texts())
	}

	// Press Enter -> enters compressor with both images automatically compressed.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("a.png") || !tt.HasText("b.png") || !tt.HasText("已无损压缩 2 张") {
		t.Fatalf("expected both images compressed in batch panel: %q", tt.Texts())
	}

	// Click 覆盖原文件 -> confirmation bar appears -> confirm -> both files shrunk on disk.
	if err := tt.Click("覆盖原文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("确认覆盖 2 个原文件") {
		t.Fatalf("expected overwrite confirmation bar: %q", tt.Texts())
	}
	if err := tt.Click("确认覆盖原文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("已覆盖 2 个原文件") {
		t.Fatalf("expected overwrite success feedback: %q", tt.Texts())
	}

	after1, _ := os.ReadFile(p1)
	after2, _ := os.ReadFile(p2)
	if len(after1) >= len(orig1) || len(after2) >= len(orig2) {
		t.Fatalf("expected disk files shrunk: p1 %d->%d, p2 %d->%d", len(orig1), len(after1), len(orig2), len(after2))
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
