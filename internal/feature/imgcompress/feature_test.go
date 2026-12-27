package imgcompressfeature

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func makePNGWithLevel(t *testing.T, w, h int, withAlpha bool, level png.CompressionLevel) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if withAlpha && x < w/3 {
				a = 96
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / max(1, w)),
				G: uint8((y * 255) / max(1, h)),
				B: uint8(((x ^ y) * 3) & 0xff),
				A: a,
			})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: level}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func injectPNGTextChunk(t *testing.T, raw []byte, key, value string) []byte {
	t.Helper()
	// Insert a tEXt chunk right before IEND (last 12 bytes).
	if len(raw) < 20 {
		t.Fatal("invalid png")
	}
	payload := append([]byte(key), 0)
	payload = append(payload, []byte(value)...)
	chunkType := []byte("tEXt")

	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(len(payload)))
	chunk.Write(chunkType)
	chunk.Write(payload)
	crc := crc32.NewIEEE()
	_, _ = crc.Write(chunkType)
	_, _ = crc.Write(payload)
	_ = binary.Write(&chunk, binary.BigEndian, crc.Sum32())

	out := make([]byte, 0, len(raw)+chunk.Len())
	out = append(out, raw[:len(raw)-12]...)
	out = append(out, chunk.Bytes()...)
	out = append(out, raw[len(raw)-12:]...)
	return out
}

func makeJPEGWithMetadata(t *testing.T, w, h int, extraBytes int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x * 5) & 0xff),
				G: uint8((y * 7) & 0xff),
				B: uint8(((x + y) * 3) & 0xff),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if extraBytes <= 0 {
		return raw
	}
	// Inject an APP1 EXIF-like metadata segment + COM segment right after SOI (FF D8).
	exifPayload := append([]byte("Exif\x00\x00"), bytes.Repeat([]byte("M"), extraBytes)...)
	comPayload := []byte("created by camera firmware")

	var out bytes.Buffer
	out.Write(raw[:2])
	// APP1 (FF E1)
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(exifPayload)+2))
	out.Write(exifPayload)
	// COM (FF FE)
	out.Write([]byte{0xFF, 0xFE})
	_ = binary.Write(&out, binary.BigEndian, uint16(len(comPayload)+2))
	out.Write(comPayload)
	out.Write(raw[2:])
	return out.Bytes()
}

func assertImagesPixelEqual(t *testing.T, aBytes, bBytes []byte) {
	t.Helper()
	imgA, _, err := image.Decode(bytes.NewReader(aBytes))
	if err != nil {
		t.Fatalf("decode image A: %v", err)
	}
	imgB, _, err := image.Decode(bytes.NewReader(bBytes))
	if err != nil {
		t.Fatalf("decode image B: %v", err)
	}
	if imgA.Bounds().Dx() != imgB.Bounds().Dx() || imgA.Bounds().Dy() != imgB.Bounds().Dy() {
		t.Fatalf("dimension mismatch: %v vs %v", imgA.Bounds(), imgB.Bounds())
	}
	b := imgA.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r1, g1, b1, a1 := imgA.At(x, y).RGBA()
			r2, g2, b2, a2 := imgB.At(x, y).RGBA()
			if r1 != r2 || g1 != g2 || b1 != b2 || a1 != a2 {
				t.Fatalf("pixel (%d,%d) differs: (%d,%d,%d,%d) vs (%d,%d,%d,%d)", x, y, r1, g1, b1, a1, r2, g2, b2, a2)
			}
		}
	}
}

func TestLosslessPNGShrinksPreservesAlphaAndExactPixels(t *testing.T) {
	// Large uncompressed PNG + bulky tEXt metadata shrinks significantly with 100% identical pixels.
	raw := makePNGWithLevel(t, 240, 160, true, png.NoCompression)
	raw = injectPNGTextChunk(t, raw, "Comment", strings.Repeat("metadata-padding-", 120))

	res, err := OptimizeLossless(raw)
	if err != nil {
		t.Fatalf("OptimizeLossless PNG failed: %v", err)
	}
	if res.Status != StatusCompressed || res.OutBytes >= res.OrigBytes {
		t.Fatalf("expected PNG to shrink: status=%s orig=%d out=%d", res.Status, res.OrigBytes, res.OutBytes)
	}
	assertImagesPixelEqual(t, raw, res.Data)

	// Already optimally compressed tiny PNG must NOT grow; returns StatusUnchanged and original bytes.
	tiny := makePNGWithLevel(t, 8, 8, false, png.BestCompression)
	tinyRes, err := OptimizeLossless(tiny)
	if err != nil {
		t.Fatal(err)
	}
	if tinyRes.Status != StatusUnchanged || !bytes.Equal(tinyRes.Data, tiny) {
		t.Fatalf("expected tiny optimal PNG unchanged, got status=%s orig=%d out=%d", tinyRes.Status, tinyRes.OrigBytes, tinyRes.OutBytes)
	}
}

func TestLosslessJPEGStripsMetadataWithoutReencoding(t *testing.T) {
	rawWithExif := makeJPEGWithMetadata(t, 160, 120, 4096)
	res, err := OptimizeLossless(rawWithExif)
	if err != nil {
		t.Fatalf("OptimizeLossless JPEG failed: %v", err)
	}
	if res.Status != StatusCompressed || res.OutBytes >= res.OrigBytes-4000 {
		t.Fatalf("expected JPEG metadata stripped: status=%s orig=%d out=%d", res.Status, res.OrigBytes, res.OutBytes)
	}
	// Exact pixel equality proves zero DCT re-quantization loss.
	assertImagesPixelEqual(t, rawWithExif, res.Data)

	// Clean JPEG with no metadata stays untouched (StatusUnchanged).
	clean := makeJPEGWithMetadata(t, 64, 64, 0)
	cleanRes, err := OptimizeLossless(clean)
	if err != nil {
		t.Fatal(err)
	}
	if cleanRes.Status != StatusUnchanged || !bytes.Equal(cleanRes.Data, clean) {
		t.Fatalf("expected clean JPEG unchanged: status=%s orig=%d out=%d", cleanRes.Status, cleanRes.OrigBytes, cleanRes.OutBytes)
	}
}

func TestContextMatcherSupportsSingleAndMultipleImages(t *testing.T) {
	f := New(nil, nil)
	if got := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "hello"}); len(got) != 0 {
		t.Fatalf("text input should not match imgcompress: %+v", got)
	}

	p1 := makePNGWithLevel(t, 80, 60, false, png.NoCompression)
	p2 := makeJPEGWithMetadata(t, 100, 80, 1024)
	multi := f.MatchInput(feature.InputPayload{
		Kind: feature.InputImage,
		Images: []feature.ImageAttachment{
			{Data: p1, Name: "a.png", Width: 80, Height: 60},
			{Data: p2, Name: "b.jpg", Width: 100, Height: 80},
		},
	})
	if len(multi) != 1 || multi[0].Title != "图片压缩" || !strings.Contains(multi[0].Subtitle, "共 2 张图片") {
		t.Fatalf("unexpected multi-image match: %+v", multi)
	}
}

func TestBatchOverwriteConfirmationAndSaveAsToDir(t *testing.T) {
	srcDir := t.TempDir()
	outDir := t.TempDir()

	p1Path := filepath.Join(srcDir, "one.png")
	p2Path := filepath.Join(srcDir, "two.jpg")
	p3Path := filepath.Join(srcDir, "optimal.png")

	p1Orig := makePNGWithLevel(t, 180, 120, true, png.NoCompression)
	p2Orig := makeJPEGWithMetadata(t, 120, 90, 2048)
	p3Orig := makePNGWithLevel(t, 8, 8, false, png.BestCompression)

	if err := os.WriteFile(p1Path, p1Orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p2Path, p2Orig, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p3Path, p3Orig, 0o644); err != nil {
		t.Fatal(err)
	}

	// Pre-create a conflicting file in outDir to test non-destructive collision handling.
	if err := os.WriteFile(filepath.Join(outDir, "one.png"), []byte("existing"), 0o644); err != nil {
		t.Fatal(err)
	}

	f := NewWithOptions(Options{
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

	// Empty state -> click 选择图片文件 to batch load 3 files.
	if err := tt.Click("选择图片文件"); err != nil {
		t.Fatalf("click 选择图片文件: %v", err)
	}
	tt.Frame()
	if !tt.HasText("one.png") || !tt.HasText("two.jpg") || !tt.HasText("optimal.png") || !tt.HasText("已压缩") || !tt.HasText("无需压缩") {
		t.Fatalf("missing batch items/statuses: %q", tt.Texts())
	}

	// 1) Save As to directory writes all 3 files without overwriting existing one.png.
	if err := tt.Click("另存为"); err != nil {
		t.Fatalf("click 另存为: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已另存 3 个文件") {
		t.Fatalf("expected save-as feedback: %q", tt.Texts())
	}
	// Existing file must remain untouched; compressed copy gets -compressed suffix.
	existingData, _ := os.ReadFile(filepath.Join(outDir, "one.png"))
	if string(existingData) != "existing" {
		t.Fatalf("save-as overwrote existing file in outDir")
	}
	copyData, err := os.ReadFile(filepath.Join(outDir, "one-compressed.png"))
	if err != nil || len(copyData) >= len(p1Orig) {
		t.Fatalf("expected compressed copy one-compressed.png: err=%v len=%d vs %d", err, len(copyData), len(p1Orig))
	}

	// 2) Overwrite Original requires confirmation first (does not touch files before confirm).
	if err := tt.Click("覆盖原文件"); err != nil {
		t.Fatalf("click 覆盖原文件: %v", err)
	}
	tt.Frame()
	if !tt.HasText("确认覆盖 2 个原文件") {
		t.Fatalf("expected overwrite confirmation prompt for 2 shrinkable files: %q", tt.Texts())
	}
	beforeConfirm, _ := os.ReadFile(p1Path)
	if len(beforeConfirm) != len(p1Orig) {
		t.Fatal("original file was modified before user confirmed")
	}

	// Confirm overwrite -> p1 and p2 are replaced atomically with smaller lossless versions; p3 untouched.
	if err := tt.Click("确认覆盖原文件"); err != nil {
		t.Fatalf("click 确认覆盖原文件: %v", err)
	}
	tt.Frame()
	if !tt.HasText("已覆盖 2 个原文件") {
		t.Fatalf("expected overwrite completion feedback: %q", tt.Texts())
	}
	p1After, _ := os.ReadFile(p1Path)
	p2After, _ := os.ReadFile(p2Path)
	p3After, _ := os.ReadFile(p3Path)
	if len(p1After) >= len(p1Orig) || len(p2After) >= len(p2Orig) {
		t.Fatalf("expected p1/p2 shrunk on disk: p1=%d->%d p2=%d->%d", len(p1Orig), len(p1After), len(p2Orig), len(p2After))
	}
	assertImagesPixelEqual(t, p1Orig, p1After)
	assertImagesPixelEqual(t, p2Orig, p2After)
	if !bytes.Equal(p3After, p3Orig) {
		t.Fatal("unchanged optimal.png should not be modified on disk")
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestSingleClipboardImageCopyAndSaveAs(t *testing.T) {
	raw := makePNGWithLevel(t, 160, 100, true, png.NoCompression)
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
	tt.Frame()
	if !tt.HasText("剪贴板图片.png") || !tt.HasText("已压缩") {
		t.Fatalf("expected single clipboard image compressed: %q", tt.Texts())
	}

	if err := tt.Click("复制图片"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("另存为"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copiedPNG) == 0 || len(copiedPNG) >= len(raw) {
		t.Fatalf("expected compressed PNG copied to clipboard, len=%d vs orig=%d", len(copiedPNG), len(raw))
	}
	assertImagesPixelEqual(t, raw, copiedPNG)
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
