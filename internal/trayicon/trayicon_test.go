package trayicon

import (
	"bytes"
	"image/png"
	"testing"
)

func TestPNGDecodesAtRequestedSize(t *testing.T) {
	for _, size := range []int{16, 32, 64} {
		data := PNG(size)
		if len(data) == 0 {
			t.Fatalf("PNG(%d) returned no data", size)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("PNG(%d) decode: %v", size, err)
		}
		if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != size || h != size {
			t.Fatalf("PNG(%d) = %dx%d, want %dx%d", size, w, h, size, size)
		}
	}
}

func TestRenderCutsGlyphOutOfBadge(t *testing.T) {
	img := render(defaults(32))
	cases := []struct {
		name string
		x, y int
		want uint8
	}{
		{"corner outside the badge", 0, 0, 0},
		{"badge above the glyph", 16, 4, 255},
		{"badge below the glyph", 16, 28, 255},
		{"left leg", 13, 16, 0},
		{"crossbar", 16, 19, 0},
	}
	for _, c := range cases {
		if got := img.NRGBAAt(c.x, c.y).A; got != c.want {
			t.Errorf("%s: alpha at (%d,%d) = %d, want %d", c.name, c.x, c.y, got, c.want)
		}
	}

	// The right leg keeps a half tone so the logo's blue leg still reads.
	if got := img.NRGBAAt(18, 16).A; got < 120 || got > 135 {
		t.Errorf("right leg: alpha at (18,16) = %d, want about 128", got)
	}
}

func TestRenderRightLegCutKnob(t *testing.T) {
	o := defaults(32)
	o.rightCut = 1
	if got := render(o).NRGBAAt(18, 16).A; got != 0 {
		t.Fatalf("fully cut right leg alpha = %d, want 0", got)
	}
}

func TestRenderIsBlackTemplate(t *testing.T) {
	img := render(defaults(32))
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if c := img.NRGBAAt(x, y); c.R != 0 || c.G != 0 || c.B != 0 {
				t.Fatalf("pixel (%d,%d) = %v, template icons must be black", x, y, c)
			}
		}
	}
}
