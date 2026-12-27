package removebg

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
)

func TestVisionOnSystemPhoto(t *testing.T) {
	raw, err := os.ReadFile("/Library/User Pictures/Animals/Parrot.heic")
	if os.IsNotExist(err) || !loadVision() {
		t.Skip("macOS Vision or system photo unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	_, out, err := cutout(raw)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	var transparent, opaque bool
	for row := range img.Bounds().Dy() {
		for col := range img.Bounds().Dx() {
			_, _, _, alpha := img.At(col, row).RGBA()
			transparent = transparent || alpha == 0
			opaque = opaque || alpha == 65535
		}
	}
	if !transparent || !opaque {
		t.Fatal("expected transparent background and opaque foreground")
	}
}

func TestVisionInvalidAndBlankInputsDarwin(t *testing.T) {
	if !loadVision() {
		t.Skip("macOS Vision unavailable")
	}
	if _, _, err := cutout([]byte("not-an-image")); err == nil || err.Error() != "无法读取图片" {
		t.Fatalf("corrupt input err = %v, want 无法读取图片", err)
	}
	blank := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			blank.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, blank); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cutout(buf.Bytes()); err == nil || err.Error() != "未识别到主体" {
		t.Fatalf("blank image err = %v, want 未识别到主体", err)
	}
}
