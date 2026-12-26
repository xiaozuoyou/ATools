package appview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"atools/internal/history"
)

func samplePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 64, 32))
	for y := range 32 {
		for x := range 64 {
			img.SetNRGBA(x, y, color.NRGBA{R: 50, G: 130, B: 220, A: 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestPanelSearchKeyboardClickAndEscape(t *testing.T) {
	now := time.Date(2026, 12, 27, 15, 30, 0, 0, time.Local)
	pngBytes := samplePNG(t)

	var selected []history.Item
	hidden := 0

	panel := NewPanel(Options{
		Shortcut: "Alt+Space",
		OnSelect: func(it history.Item) error {
			selected = append(selected, it)
			return nil
		},
		OnHide: func() { hidden++ },
		LoadImage: func(history.Item) ([]byte, error) {
			return pngBytes, nil
		},
		Now: func() time.Time { return now },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	if !tt.HasText("暂无剪贴板记录") {
		t.Fatalf("expected empty state, got %q", tt.Texts())
	}

	items := []history.Item{
		{ID: "1", Kind: history.KindText, Text: "hello world", Hash: "h1", UpdatedAt: now},
		{ID: "2", Kind: history.KindImage, ImageFile: "images/img.png", Width: 64, Height: 32, Hash: "h2", UpdatedAt: now.Add(-time.Minute)},
		{ID: "3", Kind: history.KindText, Text: "golang clipboard tool", Hash: "h3", UpdatedAt: now.Add(-2 * time.Minute)},
	}
	panel.SetItems(items)
	tt.Frame()

	if !tt.HasText("hello world") || !tt.HasText("图片 · 64×32") {
		t.Fatalf("items not rendered, texts=%q", tt.Texts())
	}

	// Search filters in real time, Down selects next item, Enter writes back & hides.
	if err := tt.Focus("搜索剪贴板历史"); err != nil {
		t.Fatal(err)
	}
	tt.Type("o")
	tt.Frame()
	if tt.HasText("图片 · 64×32") {
		t.Fatalf("image row should be filtered out by query 'o', texts=%q", tt.Texts())
	}

	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(selected) != 1 || selected[0].ID != "3" || hidden != 1 {
		t.Fatalf("after Down+Enter: selected=%+v hidden=%d", selected, hidden)
	}

	// PrepareShow resets query; single click on image row writes back & hides.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("图片 · 64×32"); err != nil {
		t.Fatalf("Click image row: %v", err)
	}
	tt.Frame()
	if len(selected) != 2 || selected[1].ID != "2" || hidden != 2 {
		t.Fatalf("after Click: selected=%+v hidden=%d", selected, hidden)
	}

	// Escape hides immediately.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden != 3 {
		t.Fatalf("after Escape: hidden=%d, want 3", hidden)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
