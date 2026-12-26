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
	randomfeature "atools/internal/feature/random"
	timestampfeature "atools/internal/feature/timestamp"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/history"
	"atools/internal/recent"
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

func TestHomeGridNavigationRecentOrderToolsAndPermissionBanner(t *testing.T) {
	dir := t.TempDir()
	store, err := history.Open(dir, 200)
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

	recentStore, err := recent.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	var wroteItems []history.Item
	var copiedTexts []string
	hidden := 0
	requestedPerm := 0
	recheckedPerm := 0

	reg := feature.NewRegistry()
	reg.Register(clipboardfeature.New(store, func(it history.Item) error {
		wroteItems = append(wroteItems, it)
		return nil
	}))
	copyFn := func(s string) error {
		copiedTexts = append(copiedTexts, s)
		return nil
	}
	reg.Register(timestampfeature.New(copyFn))
	reg.Register(urlencodefeature.New(copyFn))
	reg.Register(randomfeature.New(copyFn))

	panel := NewPanel(Options{
		Registry:      reg,
		TriggerHint:   "双击 Ctrl",
		InitialRecent: recentStore.Order(),
		OnRecordRecent: func(id string) []string {
			_ = recentStore.Record(id)
			return recentStore.Order()
		},
		OnHide:              func() { hidden++ },
		OnRequestPermission: func() { requestedPerm++ },
		OnRecheckPermission: func() { recheckedPerm++ },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Home screen shows "最近使用" + all 4 tool tiles, NOT raw clipboard history items.
	if !tt.HasText("最近使用") || !tt.HasText("剪贴板") || !tt.HasText("时间戳转换") || !tt.HasText("URL 编解码") || !tt.HasText("随机数生成") {
		t.Fatalf("missing home tool tiles: %q", tt.Texts())
	}
	if tt.HasText("hello world") || tt.HasText("图片 · 64×32") {
		t.Fatalf("home screen must not dump clipboard history items: %q", tt.Texts())
	}

	// Permission banner appears and disappears properly.
	panel.SetPermissionNeeded(true)
	tt.Frame()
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

	// Keyboard Right moves selection from "剪贴板" to "时间戳转换", Enter opens it and records MRU.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if hidden != 0 || !tt.HasText("时间戳转换 ×") {
		t.Fatalf("expected to enter 时间戳转换 without hiding: hidden=%d texts=%q", hidden, tt.Texts())
	}
	if order := recentStore.Order(); len(order) == 0 || order[0] != "timestamp" {
		t.Fatalf("recent order = %v, want timestamp first", order)
	}

	// Clicking chip returns to home grid, now with "时间戳转换" first.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatalf("click 返回首页: %v", err)
	}
	tt.Frame()
	if !tt.HasText("最近使用") {
		t.Fatalf("expected home grid after exiting feature: %q", tt.Texts())
	}

	// Clicking "剪贴板" tile opens full clipboard history (with text + image thumbnail).
	if err := tt.Click("剪贴板"); err != nil {
		t.Fatalf("click 剪贴板 tile: %v", err)
	}
	tt.Frame()
	if !tt.HasText("剪贴板 ×") || !tt.HasText("hello world") || !tt.HasText("图片 · 64×32") {
		t.Fatalf("clipboard view missing items: %q", tt.Texts())
	}

	// Clicking image item writes back & hides.
	if err := tt.Click("图片 · 64×32"); err != nil {
		t.Fatalf("click image item: %v", err)
	}
	tt.Frame()
	if len(wroteItems) != 1 || wroteItems[0].Kind != history.KindImage || hidden != 1 {
		t.Fatalf("after clicking image: wrote=%+v hidden=%d", wroteItems, hidden)
	}

	// PrepareShow resets to home; typing encoded URL in search box offers instant URL decode.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello%20world")
	tt.Frame()
	if !tt.HasText("hello world") {
		t.Fatalf("expected instant URL decode result: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(copiedTexts) != 1 || copiedTexts[0] != "hello world" || hidden != 2 {
		t.Fatalf("instant URL decode execute: copied=%v hidden=%d", copiedTexts, hidden)
	}

	// Escape and Cmd+W both hide.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyW)
	tt.Frame()
	if hidden != 4 {
		t.Fatalf("hidden = %d, want 4", hidden)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}
