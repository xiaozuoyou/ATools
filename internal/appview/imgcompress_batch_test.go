package appview

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	imgcompressfeature "atools/internal/feature/imgcompress"
)

func makeBatchJPEGFile(t *testing.T, path string, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			noise := uint8((x*29 + y*53 + (x*y)%17) & 0x1f)
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(min(255, (x*200)/max(1, w)+int(noise))),
				G: uint8(min(255, (y*200)/max(1, h)+int(noise))),
				B: uint8(min(255, ((x^y)*3)&0xdf)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 96}); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestHomeMultiImageDropToVisuallyLosslessCompressorAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "a.png")
	p2 := filepath.Join(dir, "b.jpg")

	orig1, err := os.ReadFile(filepath.Join("..", "..", "resources", "icon.png"))
	if err != nil {
		t.Fatalf("read resources/icon.png: %v", err)
	}
	if err := os.WriteFile(p1, orig1, 0o644); err != nil {
		t.Fatal(err)
	}
	orig2 := makeBatchJPEGFile(t, p2, 320, 220)

	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(imgcompressfeature.NewWithOptions(imgcompressfeature.Options{}))

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"imgcompress"},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Drop 2 image files (PNG + JPEG) onto the home launcher.
	tt.DropFiles(ui.Point{X: PanelWidth / 2, Y: PanelHeight / 2}, p1, p2)
	tt.Frame()
	if !tt.HasText("a.png 等 2 张图片") || !tt.HasText("图片压缩") || !tt.HasText("共 2 张图片") {
		t.Fatalf("expected multi-image chip and suggestion: %q", tt.Texts())
	}

	// Press Enter -> enters compressor with both images listed.
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("a.png") || !tt.HasText("b.jpg") {
		t.Fatalf("expected both images listed in batch panel: %q", tt.Texts())
	}

	hasPNGQuant, hasCJPEG := imgcompressfeature.ToolsAvailable()
	if hasPNGQuant && hasCJPEG {
		if !tt.HasText("已优化 2 张") {
			t.Fatalf("expected both images optimized via pngquant/mozjpeg: %q", tt.Texts())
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
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
