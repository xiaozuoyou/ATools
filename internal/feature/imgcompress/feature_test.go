package imgcompressfeature

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func makeRichColorPNG(t *testing.T, w, h int, withAlpha bool) []byte {
	t.Helper()
	// Draw realistic UI / graphic composition: smooth background, layered colored circles,
	// rounded cards, anti-aliased edges, and optional semi-transparent region.
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if withAlpha && x < w/4 {
				a = 96
			}
			// Soft radial + linear backdrop
			dx1 := float64(x - w/3)
			dy1 := float64(y - h/2)
			d1 := dx1*dx1 + dy1*dy1
			dx2 := float64(x - 2*w/3)
			dy2 := float64(y - h/3)
			d2 := dx2*dx2 + dy2*dy2

			r := uint8(40 + (x*160)/max(1, w))
			g := uint8(60 + (y*140)/max(1, h))
			b := uint8(180 - (x*90)/max(1, w))

			if d1 < float64(h*h)/9 {
				tVal := 1.0 - d1/(float64(h*h)/9)
				r = uint8(min(255, int(float64(r)+tVal*180)))
				g = uint8(min(255, int(float64(g)+tVal*90)))
				b = uint8(max(0, int(float64(b)-tVal*80)))
			}
			if d2 < float64(h*h)/12 {
				tVal := 1.0 - d2/(float64(h*h)/12)
				r = uint8(max(0, int(float64(r)-tVal*70)))
				g = uint8(min(255, int(float64(g)+tVal*160)))
				b = uint8(min(255, int(float64(b)+tVal*120)))
			}
			// Simulate crisp UI bar / diagonal stripes
			if y > h*3/4 && y < h*3/4+18 && x > w/6 && x < w*5/6 {
				r, g, b = 245, 247, 250
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeRichColorJPEGWithExif(t *testing.T, w, h, quality, orientation, extraPadding int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Distinct bright red top-left corner so EXIF rotation is visually/programmatically verifiable.
			if x < w/5 && y < h/5 {
				img.SetRGBA(x, y, color.RGBA{R: 240, G: 20, B: 20, A: 255})
				continue
			}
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
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if orientation == 0 && extraPadding == 0 {
		return raw
	}

	// Build minimal valid Big-Endian TIFF APP1 EXIF segment with Orientation tag (0x0112).
	var tiff bytes.Buffer
	tiff.WriteString("MM")
	_ = binary.Write(&tiff, binary.BigEndian, uint16(42))
	_ = binary.Write(&tiff, binary.BigEndian, uint32(8))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(1))      // 1 IFD entry
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0x0112)) // Orientation
	_ = binary.Write(&tiff, binary.BigEndian, uint16(3))      // SHORT
	_ = binary.Write(&tiff, binary.BigEndian, uint32(1))      // count
	_ = binary.Write(&tiff, binary.BigEndian, uint16(orientation))
	_ = binary.Write(&tiff, binary.BigEndian, uint16(0)) // padding
	_ = binary.Write(&tiff, binary.BigEndian, uint32(0)) // next IFD
	if extraPadding > 0 {
		tiff.Write(bytes.Repeat([]byte("E"), extraPadding))
	}

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	var out bytes.Buffer
	out.Write(raw[:2]) // SOI
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(payload)+2))
	out.Write(payload)
	out.Write(raw[2:])
	return out.Bytes()
}

func TestExifOrientationParsingAndTransform(t *testing.T) {
	jpg := makeRichColorJPEGWithExif(t, 120, 80, 90, 6, 64)
	if got := readJPEGExifOrientation(jpg); got != 6 {
		t.Fatalf("readJPEGExifOrientation = %d, want 6", got)
	}
	img, err := jpeg.Decode(bytes.NewReader(jpg))
	if err != nil {
		t.Fatal(err)
	}
	rotated := applyExifOrientation(img, 6)
	if rotated.Bounds().Dx() != 80 || rotated.Bounds().Dy() != 120 {
		t.Fatalf("rotated bounds = %v, want 80x120", rotated.Bounds())
	}
	// Original red patch was at top-left (x<24, y<16); after 90 CW rotation it moves to top-right (x near 79, y near 0).
	c := rotated.NRGBAAt(75, 4)
	if c.R < 180 || c.G > 80 {
		t.Fatalf("expected rotated red patch at top-right, got %+v", c)
	}
}

func TestPNGQuantVisuallyLosslessAndAlphaPreservation(t *testing.T) {
	hasPNGQuant, _ := ToolsAvailable()
	if !hasPNGQuant {
		t.Skip("pngquant binary not available in this environment")
	}

	// Already BestCompression PNG with rich colors + semi-transparent alpha region.
	raw := makeRichColorPNG(t, 360, 240, true)
	res, err := OptimizeImage(raw)
	if err != nil {
		t.Fatalf("OptimizeImage PNG failed: %v", err)
	}
	if res.Status != StatusCompressed || res.Engine != "pngquant" {
		t.Fatalf("expected pngquant compression: status=%s engine=%q orig=%d out=%d", res.Status, res.Engine, res.OrigBytes, res.OutBytes)
	}
	savedRatio := float64(res.OrigBytes-res.OutBytes) / float64(res.OrigBytes)
	if savedRatio < 0.10 {
		t.Fatalf("expected meaningful PNG savings (>=10%%), got %.1f%% (%d -> %d)", savedRatio*100, res.OrigBytes, res.OutBytes)
	}

	// Verify high compression ratio on a real 1024x1024 graphic PNG in the repo (resources/icon.png).
	if iconBytes, err := os.ReadFile(filepath.Join("..", "..", "..", "resources", "icon.png")); err == nil {
		iconRes, err := OptimizeImage(iconBytes)
		if err != nil {
			t.Fatalf("OptimizeImage resources/icon.png failed: %v", err)
		}
		iconRatio := float64(iconRes.OrigBytes-iconRes.OutBytes) / float64(iconRes.OrigBytes)
		if iconRes.Status != StatusCompressed || iconRes.Engine != "pngquant" || iconRatio < 0.50 {
			t.Fatalf("expected >=50%% savings on resources/icon.png, got %.1f%% (%d -> %d, status=%s)",
				iconRatio*100, iconRes.OrigBytes, iconRes.OutBytes, iconRes.Status)
		}
	}

	decoded, err := png.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode optimized PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 360 || decoded.Bounds().Dy() != 240 {
		t.Fatalf("dimensions changed: %v", decoded.Bounds())
	}
	// Verify alpha channel preserved in left quarter (originally alpha=80/255 ≈ 31%).
	_, _, _, a16 := decoded.At(10, 120).RGBA()
	if a16 == 0 || a16 > 45000 {
		t.Fatalf("expected semi-transparent alpha preserved, got alpha16=%d", a16)
	}

	// Tiny 4x4 flat PNG must never grow larger than original.
	tinyImg := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	var tinyBuf bytes.Buffer
	_ = (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&tinyBuf, tinyImg)
	tinyRes, err := OptimizeImage(tinyBuf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if tinyRes.OutBytes > tinyRes.OrigBytes {
		t.Fatalf("tiny PNG grew larger: %d -> %d", tinyRes.OrigBytes, tinyRes.OutBytes)
	}
}

func TestMozJPEGVisuallyLosslessAndExifOrientation(t *testing.T) {
	_, hasCJPEG := ToolsAvailable()
	if !hasCJPEG {
		t.Skip("mozjpeg cjpeg binary not available in this environment")
	}

	// High-quality JPEG (96) with EXIF Orientation=6 (90 CW) and 4KB EXIF payload.
	raw := makeRichColorJPEGWithExif(t, 360, 240, 96, 6, 4096)
	res, err := OptimizeImage(raw)
	if err != nil {
		t.Fatalf("OptimizeImage JPEG failed: %v", err)
	}
	if res.Status != StatusCompressed || res.Engine != "mozjpeg" {
		t.Fatalf("expected mozjpeg compression: status=%s engine=%q orig=%d out=%d", res.Status, res.Engine, res.OrigBytes, res.OutBytes)
	}
	savedRatio := float64(res.OrigBytes-res.OutBytes) / float64(res.OrigBytes)
	if savedRatio < 0.30 {
		t.Fatalf("expected significant JPEG savings (>=30%%), got %.1f%% (%d -> %d)", savedRatio*100, res.OrigBytes, res.OutBytes)
	}
	// Orientation=6 rotated 360x240 into canonical 240x360 and stripped EXIF orientation.
	if res.Width != 240 || res.Height != 360 {
		t.Fatalf("expected rotated dimensions 240x360, got %dx%d", res.Width, res.Height)
	}
	if gotOrient := readJPEGExifOrientation(res.Data); gotOrient != 1 {
		t.Fatalf("expected stripped EXIF orientation=1, got %d", gotOrient)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(res.Data))
	if err != nil {
		t.Fatalf("decode optimized JPEG: %v", err)
	}
	r, g, _, _ := decoded.At(225, 10).RGBA()
	if r < 40000 || g > 25000 {
		t.Fatalf("expected red corner rotated to top-right, got r=%d g=%d", r, g)
	}

	// Already mozjpeg-compressed JPEG must not grow on a second pass (stays unchanged or never grows).
	secondRes, err := OptimizeImage(res.Data)
	if err != nil {
		t.Fatal(err)
	}
	if secondRes.OutBytes > secondRes.OrigBytes {
		t.Fatalf("second-pass JPEG grew larger: %d -> %d", secondRes.OrigBytes, secondRes.OutBytes)
	}

	// Non-JPEG/PNG format (GIF) must be preserved untouched as StatusUnchanged.
	tinyGIF := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")
	gifRes, err := OptimizeImage(tinyGIF)
	if err != nil {
		t.Fatal(err)
	}
	if gifRes.Status != StatusUnchanged || !bytes.Equal(gifRes.Data, tinyGIF) {
		t.Fatalf("expected GIF untouched: status=%s orig=%d out=%d", gifRes.Status, gifRes.OrigBytes, gifRes.OutBytes)
	}
}

func TestContextMatcherSupportsSingleAndMultipleImages(t *testing.T) {
	f := New(nil, nil)
	if got := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "hello"}); len(got) != 0 {
		t.Fatalf("text input should not match imgcompress: %+v", got)
	}

	p1 := makeRichColorPNG(t, 80, 60, false)
	p2 := makeRichColorJPEGWithExif(t, 100, 80, 90, 1, 512)
	multi := f.MatchInput(feature.InputPayload{
		Kind: feature.InputImage,
		Images: []feature.ImageAttachment{
			{Data: p1, Name: "a.png", Width: 80, Height: 60},
			{Data: p2, Name: "b.jpg", Width: 100, Height: 80},
		},
	})
	if len(multi) != 1 || multi[0].Title != "图片压缩" || !strings.Contains(multi[0].Subtitle, "共 2 张图片") || multi[0].Meta != "视觉无损压缩" {
		t.Fatalf("unexpected multi-image match: %+v", multi)
	}
}

func TestBatchOverwriteConfirmationAndSaveAsToDir(t *testing.T) {
	hasPNGQuant, hasCJPEG := ToolsAvailable()
	if !hasPNGQuant || !hasCJPEG {
		t.Skip("pngquant/mozjpeg binaries not available in this environment")
	}

	srcDir := t.TempDir()
	outDir := t.TempDir()

	p1Path := filepath.Join(srcDir, "one.png")
	p2Path := filepath.Join(srcDir, "two.jpg")
	p3Path := filepath.Join(srcDir, "anim.gif")

	p1Orig := makeRichColorPNG(t, 280, 180, true)
	p2Orig := makeRichColorJPEGWithExif(t, 280, 180, 96, 1, 2048)
	p3Orig := []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")

	if err := os.WriteFile(p1Path, p1Orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2Path, p2Orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p3Path, p3Orig, 0o644); err != nil {
		t.Fatal(err)
	}

	// Pre-create conflicting file in outDir to test non-destructive collision handling.
	if err := os.WriteFile(filepath.Join(outDir, "one.png"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}

	var copied []byte
	f := NewWithOptions(Options{
		CopyImage: func(data []byte) error {
			copied = bytes.Clone(data)
			return nil
		},
		PickFiles: func(done func([]string, error)) {
			done([]string{p1Path, p2Path, p3Path}, nil)
		},
		PickDirectory: func(done func(string, error)) {
			done(outDir, nil)
		},
	})

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{})
	}, 680, 380)

	if err := tt.Click("选择图片文件"); err != nil {
		t.Fatalf("click 选择图片文件: %v", err)
	}
	waitForText(t, tt, "已优化 2 张")
	if !tt.HasText("one.png") || !tt.HasText("two.jpg") || !tt.HasText("anim.gif") || !tt.HasText("已优化 2 张") || !tt.HasText("无需压缩") {
		t.Fatalf("missing batch items/statuses: %q", tt.Texts())
	}

	if !tt.HasText("批量另存为") || !tt.HasText("覆盖原文件") || !tt.HasText("共减少") {
		t.Fatalf("missing batch actions or savings: %q", tt.Texts())
	}
	if err := tt.Click("复制 one.png"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	// 1) Save As to directory writes all 3 files without overwriting existing one.png.
	if err := tt.Click("另存为"); err != nil {
		t.Fatalf("click 另存为: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已另存 3 个文件") {
		t.Fatalf("expected save-as feedback: %q", tt.Texts())
	}
	existingData, _ := os.ReadFile(filepath.Join(outDir, "one.png"))
	if string(existingData) != "existing" {
		t.Fatalf("save-as overwrote existing file in outDir")
	}
	copyData, err := os.ReadFile(filepath.Join(outDir, "one-compressed.png"))
	if err != nil || len(copyData) >= len(p1Orig) {
		t.Fatalf("expected compressed copy one-compressed.png: err=%v len=%d vs %d", err, len(copyData), len(p1Orig))
	}

	if !bytes.Equal(copied, copyData) {
		t.Fatal("row copy should use the selected compressed PNG")
	}
	if !tt.HasText(FormatByteSize(len(p1Orig))+" → "+FormatByteSize(len(copyData))) || !tt.HasText(FormatSavedPercent(len(p1Orig), len(copyData))) {
		t.Fatalf("missing size comparison: %q", tt.Texts())
	}

	// 2) Overwrite Original requires confirmation first.
	if err := tt.Click("覆盖原文件"); err != nil {
		t.Fatalf("click 覆盖原文件: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认覆盖 2 个原文件") {
		t.Fatalf("expected overwrite confirmation prompt for 2 shrinkable files: %q", tt.Texts())
	}
	if err := tt.Click("取消覆盖"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText("确认覆盖 2 个原文件") {
		t.Fatal("confirmation still visible after cancellation")
	}
	if err := tt.Click("覆盖原文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	beforeConfirm, _ := os.ReadFile(p1Path)
	if len(beforeConfirm) != len(p1Orig) {
		t.Fatal("original file was modified before user confirmed")
	}

	if err := tt.Click("确认覆盖原文件"); err != nil {
		t.Fatalf("click 确认覆盖原文件: %v", err)
	}
	tt.Frame()
	if !tt.HasText("280×180 · 已覆盖") || !tt.HasText("已覆盖 2 个原文件") || tt.HasText("覆盖原文件") {
		t.Fatalf("expected overwrite completion feedback: %q", tt.Texts())
	}
	p1After, _ := os.ReadFile(p1Path)
	p2After, _ := os.ReadFile(p2Path)
	p3After, _ := os.ReadFile(p3Path)
	if len(p1After) >= len(p1Orig) || len(p2After) >= len(p2Orig) {
		t.Fatalf("expected p1/p2 shrunk on disk: p1=%d->%d p2=%d->%d", len(p1Orig), len(p1After), len(p2Orig), len(p2After))
	}
	if !bytes.Equal(p3After, p3Orig) {
		t.Fatal("unchanged tiny.jpg should not be modified on disk")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestSingleClipboardImageCopyAndSaveAs(t *testing.T) {
	raw := makeRichColorPNG(t, 240, 160, true)
	var copiedPNG []byte
	var savedName string

	f := NewWithOptions(Options{
		CopyImage: func(pngData []byte) error {
			copiedPNG = bytes.Clone(pngData)
			return nil
		},
		SaveFile: func(defaultName string, _ []byte, done func(string, error)) {
			savedName = defaultName
			done(filepath.Join("/tmp", defaultName), nil)
		},
	})

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{})
	}, 680, 380)

	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw))))
	if err := tt.Click("粘贴剪贴板图片"); err != nil {
		t.Fatal(err)
	}
	waitForText(t, tt, "240×160")
	if !tt.HasText("剪贴板图片.png") || !tt.HasText("240×160") || tt.HasText("覆盖原文件") || !tt.HasText("图片另存为") {
		t.Fatalf("expected single clipboard image listed: %q", tt.Texts())
	}

	if err := tt.Click("复制图片"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("另存为"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copiedPNG) == 0 {
		t.Fatal("expected PNG copied to clipboard")
	}
	if _, err := png.Decode(bytes.NewReader(copiedPNG)); err != nil {
		t.Fatalf("copied clipboard bytes must be valid PNG: %v", err)
	}
	if savedName != "剪贴板图片-compressed.png" {
		t.Fatalf("savedName = %q, want 剪贴板图片-compressed.png", savedName)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestMixedClipboardAndFailedFileActions(t *testing.T) {
	input := feature.InputPayload{Kind: feature.InputImage, Images: []feature.ImageAttachment{
		{Name: "截图.png", Data: makeRichColorPNG(t, 240, 160, true)},
		{Name: "broken.png", SourcePath: filepath.Join(t.TempDir(), "broken.png"), Data: []byte("broken")},
	}}
	tt := ui.NewTester(func() {
		New(nil, nil).RenderView(feature.ViewHost{InitialInput: &input})
	}, 680, 380)
	tt.Frame()
	waitForText(t, tt, "完成 1 张 · 失败 1 张")
	if !tt.HasText("压缩失败") || !tt.HasText("完成 1 张 · 失败 1 张") || tt.HasText("覆盖原文件") || !tt.HasText("图片另存为") || !tt.HasText("复制图片") {
		t.Fatalf("expected actions for the only valid clipboard image: %q", tt.Texts())
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func waitForText(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !tt.HasText(label) {
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %q: %q", label, tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
}
