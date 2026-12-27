package imgresizefeature

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"atools/internal/feature"
)

func TestTarget(t *testing.T) {
	for _, tc := range []struct {
		spec sizing
		want image.Point
	}{
		{sizing{percent: 50}, image.Pt(151, 100)},
		{sizing{width: 90}, image.Pt(90, 60)},
		{sizing{height: 100}, image.Pt(151, 100)},
		{sizing{width: 80, height: 80}, image.Pt(80, 80)},
		{sizing{percent: 1}, image.Pt(3, 2)},
		{sizing{}, image.Point{}}, {sizing{width: 99999999}, image.Point{}},
	} {
		if got := tc.spec.target(image.Pt(301, 200)); got != tc.want {
			t.Errorf("%+v: got %v want %v", tc.spec, got, tc.want)
		}
	}
}

func TestResizeTargetNoUpscale(t *testing.T) {
	for _, tc := range []struct {
		spec      sizing
		src       image.Point
		noUpscale bool
		want      image.Point
	}{
		{sizing{width: 1920}, image.Pt(800, 600), true, image.Pt(800, 600)},
		{sizing{width: 1920}, image.Pt(800, 600), false, image.Pt(1920, 1440)},
		{sizing{width: 1920}, image.Pt(3840, 2160), true, image.Pt(1920, 1080)},
		{sizing{percent: 50}, image.Pt(800, 600), true, image.Pt(400, 300)},
	} {
		if got := resizeTarget(tc.spec, tc.src, tc.noUpscale); got != tc.want {
			t.Errorf("%+v src=%v noUpscale=%v: got %v want %v", tc.spec, tc.src, tc.noUpscale, got, tc.want)
		}
	}
}

func sample(t *testing.T, jpg bool) feature.ImageAttachment {
	t.Helper()
	src := image.NewNRGBA(image.Rect(0, 0, 20, 10))
	for y := range 10 {
		for x := range 20 {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 128})
		}
	}
	var buf bytes.Buffer
	if jpg {
		if err := jpeg.Encode(&buf, src, nil); err != nil {
			t.Fatal(err)
		}
	} else if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	return feature.ImageAttachment{Name: "test.png", Data: buf.Bytes()}
}

func TestResize(t *testing.T) {
	for _, format := range []string{"png", "jpeg"} {
		att := sample(t, format == "jpeg")
		item, err := inspect(att)
		if err != nil {
			t.Fatal(err)
		}
		if item.thumb == nil {
			t.Fatal("missing thumbnail")
		}
		tw, th := item.thumb.Size()
		if tw <= 0 || th <= 0 || tw > thumbPixelSide || th > thumbPixelSide || tw != 2*th {
			t.Fatalf("unexpected thumbnail size %dx%d", tw, th)
		}
		raw, err := item.render(item.size, false)
		if err != nil || !bytes.Equal(raw, att.Data) {
			t.Fatal("unchanged image reencoded")
		}
		raw, err = item.render(image.Pt(10, 5), false)
		if err != nil {
			t.Fatal(err)
		}
		result, kind, err := image.Decode(bytes.NewReader(raw))
		if err != nil || kind != format || result.Bounds().Size() != image.Pt(10, 5) {
			t.Fatal(kind, err)
		}
		if format == "png" {
			_, _, _, alpha := result.At(4, 2).RGBA()
			if alpha != 128*257 {
				t.Fatal(alpha)
			}
		}
	}
}

func TestFileSafety(t *testing.T) {
	dir := t.TempDir()
	att := sample(t, false)
	att.SourcePath = filepath.Join(dir, att.Name)
	pic, err := inspect(att)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(att.SourcePath, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if pic.save("", att.Data) == nil {
		t.Fatal("replaced changed file")
	}
	for range 2 {
		if err = pic.save(dir, att.Data); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"test-resized.png", "test-resized-2.png"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || !bytes.Equal(data, att.Data) {
			t.Fatal(name, err)
		}
	}
	var buf bytes.Buffer
	if err = gif.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 4)), nil); err != nil {
		t.Fatal(err)
	}
	att.Data = buf.Bytes()
	pic, err = inspect(att)
	if err != nil || pic.canReplace() {
		t.Fatal("GIF overwrite", err)
	}
	raw, err := pic.render(pic.size, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = png.Decode(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
}
