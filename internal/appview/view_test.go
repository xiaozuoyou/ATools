package appview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	clipboardfeature "atools/internal/feature/clipboard"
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

func TestUniversalPanelHomeEnterFeatureSearchAndPermissionBanner(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("golang launcher"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddImage(samplePNG(t)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("hello world"); err != nil {
		t.Fatal(err)
	}

	var wrote []history.Item
	hidden := 0
	requestedPerm := 0
	recheckedPerm := 0

	reg := feature.NewRegistry()
	reg.Register(clipboardfeature.New(store, func(it history.Item) error {
		wrote = append(wrote, it)
		return nil
	}))

	panel := NewPanel(Options{
		Registry:            reg,
		TriggerHint:         "双击 Ctrl",
		OnHide:              func() { hidden++ },
		OnRequestPermission: func() { requestedPerm++ },
		OnRecheckPermission: func() { recheckedPerm++ },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Home view shows clipboard feature entry + recent items.
	if !tt.HasText("剪贴板历史") || !tt.HasText("hello world") || !tt.HasText("图片 · 64×32") {
		t.Fatalf("unexpected home texts: %q", tt.Texts())
	}

	// Permission banner appears when needed and buttons work.
	panel.SetPermissionNeeded(true)
	tt.Frame()
	if !tt.HasText("未开启「输入监控」权限，双击 Ctrl 暂不可用") {
		t.Fatalf("permission banner missing: %q", tt.Texts())
	}
	if err := tt.Click("前往授权"); err != nil {
		t.Fatalf("click 前往授权: %v", err)
	}
	if err := tt.Click("重新检查"); err != nil {
		t.Fatalf("click 重新检查: %v", err)
	}
	if requestedPerm != 1 || recheckedPerm != 1 {
		t.Fatalf("permission callbacks = (%d, %d), want (1, 1)", requestedPerm, recheckedPerm)
	}
	panel.SetPermissionNeeded(false)
	tt.Frame()
	if tt.HasText("未开启「输入监控」权限") {
		t.Fatalf("permission banner should hide after grant: %q", tt.Texts())
	}

	// Entering clipboard feature via Enter switches to scoped mode without hiding.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("jqb")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if hidden != 0 {
		t.Fatalf("entering feature should not hide panel, hidden=%d", hidden)
	}
	if !tt.HasText("剪贴板历史 ×") {
		t.Fatalf("expected active feature chip, texts=%q", tt.Texts())
	}

	// Filter inside scoped clipboard mode, select via Down + Enter -> executes & hides.
	tt.Type("o")
	tt.Frame()
	if tt.HasText("图片 · 64×32") {
		t.Fatalf("image should be filtered out by query 'o': %q", tt.Texts())
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(wrote) != 1 || wrote[0].Text != "golang launcher" || hidden != 1 {
		t.Fatalf("after Down+Enter: wrote=%+v hidden=%d", wrote, hidden)
	}

	// PrepareShow returns to root mode; clicking image item writes back & hides.
	panel.PrepareShow()
	tt.Frame()
	if tt.HasText("剪贴板历史 ×") {
		t.Fatalf("PrepareShow should reset to root mode: %q", tt.Texts())
	}
	if err := tt.Click("图片 · 64×32"); err != nil {
		t.Fatalf("click image item: %v", err)
	}
	tt.Frame()
	if len(wrote) != 2 || wrote[1].Kind != history.KindImage || hidden != 2 {
		t.Fatalf("after clicking image: wrote=%+v hidden=%d", wrote, hidden)
	}

	// Escape and Cmd+W both hide immediately without quitting.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden != 3 {
		t.Fatalf("after Escape: hidden=%d, want 3", hidden)
	}
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if hidden != 4 {
		t.Fatalf("after Cmd+W: hidden=%d, want 4", hidden)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
