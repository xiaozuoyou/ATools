package cropfeature

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/appview"
	"atools/internal/feature"
)

func sample(t *testing.T) []byte {
	src := image.NewNRGBA(image.Rect(0, 0, 40, 30))
	for row := range 30 {
		for col := range 40 {
			src.SetNRGBA(col, row, color.NRGBA{uint8(col), uint8(row), 55, 91})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCrop(t *testing.T) {
	src, err := decode(feature.ImageAttachment{Data: sample(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ area, want image.Rectangle }{
		{image.Rect(-3, 7, 9, 40), image.Rect(0, 7, 9, 30)},
		{centered(src.Bounds(), 1, 1), image.Rect(5, 0, 35, 30)},
		{centered(src.Bounds(), 4, 3), image.Rect(0, 0, 40, 30)},
		{centered(src.Bounds(), 16, 9), image.Rect(4, 6, 36, 24)},
	} {
		data, err := src.encode(tc.area, "png")
		if err != nil {
			t.Fatal(err)
		}
		out, err := png.Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if out.Bounds().Size() != tc.want.Size() {
			t.Fatal(out.Bounds(), tc.want)
		}
		for row := range tc.want.Dy() {
			for col := range tc.want.Dx() {
				if out.At(col, row) != src.At(col+tc.want.Min.X, row+tc.want.Min.Y) {
					t.Fatal(col, row)
				}
			}
		}
	}
	if _, err := src.encode(image.Rect(50, 50, 60, 60), "png"); err == nil {
		t.Fatal("outside bounds")
	}
}

func TestRegistry(t *testing.T) {
	reg := feature.NewRegistry()
	reg.Register(New(Options{}))
	input := feature.InputPayload{Kind: feature.InputImage, ImageData: sample(t)}
	if got := reg.SearchInput("", input, "", nil); len(got) != 0 {
		t.Fatal(got)
	}
	got := reg.SearchInput("", input, "", []string{"crop"})
	if len(got) != 1 || got[0].Payload == nil || !bytes.Equal(got[0].Payload.ImageData, input.ImageData) {
		t.Fatal(got)
	}
}

func TestEditor(t *testing.T) {
	raw := sample(t)
	path := filepath.Join(t.TempDir(), "input.png")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var copied, saved []byte
	plugin := New(Options{
		PickFiles: func(done func([]string, error)) { done([]string{path}, nil) },
		CopyImage: func(data []byte) error { copied = data; return nil },
		SaveFile:  func(name string, data []byte, done func(string, error)) { saved = data; done(name, nil) },
	})
	tt := ui.NewTester(func() { plugin.RenderView(feature.ViewHost{}) }, 680, 340)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw))))
	click("粘贴图片")
	click("1:1")
	click("复制图片")
	out, err := png.Decode(bytes.NewReader(copied))
	if err != nil || out.Bounds().Dx() != 30 {
		t.Fatal(err)
	}
	click("选择图片")
	click("4:3")
	if err := tt.Focus("剪裁宽"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("12")
	tt.Frame()
	click("另存为")
	out, err = png.Decode(bytes.NewReader(saved))
	if err != nil || out.Bounds().Dx() != 12 {
		t.Fatal(err)
	}
	click("覆盖原图")
	click("取消")
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, raw) {
		t.Fatal("original changed")
	}
	click("覆盖原图")
	click("确认覆盖")
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, saved) {
		t.Fatal("overwrite failed")
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}

func TestHomePasteAndDrop(t *testing.T) {
	reg := feature.NewRegistry()
	reg.Register(New(Options{}))
	panel := appview.NewPanel(appview.Options{Registry: reg, InitialEnabled: []string{FeatureID}})
	tt := ui.NewTester(panel.View, appview.PanelWidth, appview.PanelHeight)
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	raw := sample(t)
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, raw))))
	tt.Command("paste")
	tt.Frame()
	if !tt.HasText("图片剪裁") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("输出 40 × 30") || tt.HasText("覆盖原图") {
		t.Fatal(tt.Texts())
	}
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	tt.DropFiles(ui.Point{X: appview.PanelWidth / 2, Y: appview.PanelHeight / 2}, path)
	tt.Frame()
	if !tt.HasText("覆盖原图") {
		t.Fatal(tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}

func TestJPEGOverwrite(t *testing.T) {
	var data bytes.Buffer
	if err := jpeg.Encode(&data, image.NewGray(image.Rect(0, 0, 80, 60)), nil); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "photo.jpg")
	if err := os.WriteFile(path, data.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := decode(feature.ImageAttachment{Data: data.Bytes(), SourcePath: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := src.overwrite(image.Rect(11, 8, 51, 43)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(raw))
	if err != nil || cfg.Width != 40 || cfg.Height != 35 {
		t.Fatal(cfg, err)
	}
}
