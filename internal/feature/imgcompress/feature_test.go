package imgcompressfeature

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
)

func makeGradientPNG(t *testing.T, w, h int, withAlpha bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(255)
			if withAlpha && x < w/4 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / max(1, w)),
				G: uint8((y * 255) / max(1, h)),
				B: uint8(((x + y) * 127) / max(1, w+h)),
				A: a,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompressCoreJPEGPNGRelationAndResize(t *testing.T) {
	raw := makeGradientPNG(t, 400, 200, true)

	// JPEG compression reduces size and flattens alpha onto white (top-left pixel becomes bright white).
	jRes, err := Compress(raw, CompressOptions{Format: FormatJPEG, Quality: 65, MaxWidth: 0})
	if err != nil {
		t.Fatal(err)
	}
	if jRes.OutW != 400 || jRes.OutH != 200 || jRes.Ext != ".jpg" {
		t.Fatalf("unexpected jpeg meta: %+v", jRes)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(jRes.Data))
	if err != nil {
		t.Fatalf("decode jpeg output: %v", err)
	}
	r, g, b, _ := decoded.At(2, 2).RGBA()
	if r < 60000 || g < 60000 || b < 60000 {
		t.Fatalf("transparent region should flatten to white, got rgb=(%d,%d,%d)", r, g, b)
	}

	// Lower JPEG quality produces smaller output than quality 95.
	hiRes, err := Compress(raw, CompressOptions{Format: FormatJPEG, Quality: 95})
	if err != nil {
		t.Fatal(err)
	}
	loRes, err := Compress(raw, CompressOptions{Format: FormatJPEG, Quality: 35})
	if err != nil {
		t.Fatal(err)
	}
	if loRes.OutBytes >= hiRes.OutBytes {
		t.Fatalf("expected quality 35 (%d B) < quality 95 (%d B)", loRes.OutBytes, hiRes.OutBytes)
	}

	// PNG + MaxWidth resizes proportionally.
	pRes, err := Compress(raw, CompressOptions{Format: FormatPNG, MaxWidth: 200, BestPNG: true})
	if err != nil {
		t.Fatal(err)
	}
	if pRes.OutW != 200 || pRes.OutH != 100 || pRes.Ext != ".png" {
		t.Fatalf("unexpected resized png meta: %+v", pRes)
	}
}

func TestContextMatcherRecognizesImageOnly(t *testing.T) {
	f := New(nil, nil)
	if got := f.MatchInput(feature.InputPayload{Kind: feature.InputText, Text: "hello"}); len(got) != 0 {
		t.Fatalf("text input should not match imgcompress: %+v", got)
	}
	raw := makeGradientPNG(t, 120, 80, false)
	got := f.MatchInput(feature.InputPayload{
		Kind:      feature.InputImage,
		ImageData: raw,
		ImageName: "shot.png",
		ImageW:    120,
		ImageH:    80,
	})
	if len(got) != 1 || got[0].Title != "图片压缩" || got[0].Kind != feature.ResultEnter || got[0].Payload == nil {
		t.Fatalf("unexpected image match: %+v", got)
	}
	if !strings.Contains(got[0].Subtitle, "120×80") || !strings.Contains(got[0].Subtitle, "shot.png") {
		t.Fatalf("unexpected subtitle: %q", got[0].Subtitle)
	}
}

func TestImageCompressCustomViewInteractive(t *testing.T) {
	raw := makeGradientPNG(t, 320, 160, false)
	var copiedPNG []byte
	var savedName string
	var savedBytes []byte

	f := New(
		func(pngData []byte) error {
			copiedPNG = bytes.Clone(pngData)
			return nil
		},
		func(defaultName string, data []byte, done func(string, error)) {
			savedName = defaultName
			savedBytes = bytes.Clone(data)
			done(filepath.Join("/tmp", defaultName), nil)
		},
	)

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{
			InitialInput: &feature.InputPayload{
				Kind:      feature.InputImage,
				ImageData: raw,
				ImageName: "demo.png",
				ImageW:    320,
				ImageH:    160,
			},
		})
	}, 680, 380)

	if !tt.HasText("demo.png") || !tt.HasText("320×160") || !tt.HasText("→") {
		t.Fatalf("missing preview & stats: %q", tt.Texts())
	}

	// Copy compressed image (must write valid PNG bytes to copyImage callback).
	if err := tt.Click("复制图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copiedPNG) == 0 {
		t.Fatal("expected copied PNG bytes")
	}
	if _, err := png.Decode(bytes.NewReader(copiedPNG)); err != nil {
		t.Fatalf("copied clipboard bytes must be valid PNG: %v", err)
	}

	// Save as JPEG by default.
	if err := tt.Click("保存文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if savedName != "demo-compressed.jpg" || len(savedBytes) == 0 {
		t.Fatalf("saved = (%q, %d bytes), want demo-compressed.jpg", savedName, len(savedBytes))
	}

	// Switch format to PNG and save again.
	if err := tt.Click("PNG"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("保存文件"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if savedName != "demo-compressed.png" || len(savedBytes) == 0 {
		t.Fatalf("saved png = (%q, %d bytes)", savedName, len(savedBytes))
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestImageCompressEmptyStatePasteFromClipboard(t *testing.T) {
	raw := makeGradientPNG(t, 160, 120, false)
	f := New(nil, nil)

	tt := ui.NewTester(func() {
		f.RenderView(feature.ViewHost{})
	}, 680, 380)
	if !tt.HasText("等待图片输入") {
		t.Fatalf("expected empty state: %q", tt.Texts())
	}

	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw))))
	if err := tt.Click("粘贴剪贴板图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("剪贴板图片.png") || !tt.HasText("160×120") {
		t.Fatalf("expected pasted image stats: %q", tt.Texts())
	}
}
