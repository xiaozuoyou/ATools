package removebg

import (
	"bytes"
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
