package appview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"atools/internal/config"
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

func TestHomeGridPluginMarketEnableDisableAndTools(t *testing.T) {
	dir := t.TempDir()
	store, err := history.Open(dir, 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("hello world"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddImage(samplePNG(t)); err != nil {
		t.Fatal(err)
	}

	recentStore, err := recent.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}

	var wroteItems []history.Item
	var copiedTexts []string
	hidden := 0
	requestedPerm := 0
	recheckedPerm := 0

	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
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
		Registry:       reg,
		TriggerHint:    "双击 Ctrl",
		InitialRecent:  recentStore.Order(),
		InitialEnabled: cfg.EnabledList(),
		OnRecordRecent: func(id string) []string {
			_ = recentStore.Record(id)
			return recentStore.Order()
		},
		OnSetPluginEnabled: func(id string, enabled bool) []string {
			list := cfg.EnabledList()
			if enabled {
				if !slices.Contains(list, id) {
					list = append(list, id)
				}
			} else {
				list = slices.DeleteFunc(list, func(x string) bool { return x == id })
			}
			cfg.SetEnabledList(list)
			_ = config.Save(dir, cfg)
			return cfg.EnabledList()
		},
		OnHide:              func() { hidden++ },
		OnRequestPermission: func() { requestedPerm++ },
		OnRecheckPermission: func() { recheckedPerm++ },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Default home shows Plugin Market + default-enabled Clipboard ONLY (not disabled tools or raw history).
	if !tt.HasText("最近使用") || !tt.HasText("插件市场") || !tt.HasText("剪贴板") {
		t.Fatalf("missing default home tiles: %q", tt.Texts())
	}
	if tt.HasText("时间戳转换") || tt.HasText("URL 编解码") || tt.HasText("随机数生成") {
		t.Fatalf("disabled tools must not show on home: %q", tt.Texts())
	}
	if tt.HasText("hello world") || tt.HasText("图片 · 64×32") {
		t.Fatalf("home must not dump raw clipboard history: %q", tt.Texts())
	}

	// Disabled tool ("URL 编解码") must NOT appear in root search.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello%20world")
	tt.Frame()
	if tt.HasText("hello world") {
		t.Fatalf("disabled urlencode tool should not match in root search: %q", tt.Texts())
	}

	// Return home and enter Plugin Market via click.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("插件市场"); err != nil {
		t.Fatalf("click 插件市场: %v", err)
	}
	tt.Frame()
	if !tt.HasText("插件市场 ×") || !tt.HasText("URL 编解码") || !tt.HasText("时间戳转换") || !tt.HasText("已添加") {
		t.Fatalf("market missing expected entries: %q", tt.Texts())
	}

	// Enable "URL 编解码" and disable "剪贴板" inside Plugin Market.
	if err := tt.Click("添加 URL 编解码"); err != nil {
		t.Fatalf("click 添加 URL 编解码: %v", err)
	}
	tt.Frame()
	if err := tt.Click("移除 剪贴板"); err != nil {
		t.Fatalf("click 移除 剪贴板: %v", err)
	}
	tt.Frame()

	// Verify persistence in config.json.
	reloaded, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := reloaded.EnabledList(); !slices.Equal(got, []string{"urlencode"}) {
		t.Fatalf("persisted enabled plugins = %v, want [urlencode]", got)
	}

	// Return to home: "URL 编解码" is now shown, "剪贴板" is gone.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatalf("click 返回首页: %v", err)
	}
	tt.Frame()
	if !tt.HasText("URL 编解码") || tt.HasText("剪贴板") {
		t.Fatalf("home did not reflect updated plugins: %q", tt.Texts())
	}

	// Now typing encoded URL in root search works and copies decoded text.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello%20world")
	tt.Frame()
	if !tt.HasText("hello world") {
		t.Fatalf("enabled urlencode tool should match in root search: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(copiedTexts) != 1 || copiedTexts[0] != "hello world" || hidden != 1 {
		t.Fatalf("after root URL decode execute: copied=%v hidden=%d", copiedTexts, hidden)
	}

	// Re-enable clipboard, open it, and verify image writeback still works.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("添加 剪贴板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("剪贴板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("图片 · 64×32"); err != nil {
		t.Fatalf("click image item: %v", err)
	}
	tt.Frame()
	if len(wroteItems) != 1 || wroteItems[0].Kind != history.KindImage || hidden != 2 {
		t.Fatalf("after clicking image: wrote=%+v hidden=%d", wroteItems, hidden)
	}

	// Permission banner callbacks still work.
	panel.SetPermissionNeeded(true)
	tt.Frame()
	if err := tt.Click("前往授权"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("重新检查"); err != nil {
		t.Fatal(err)
	}
	if requestedPerm != 1 || recheckedPerm != 1 {
		t.Fatalf("permission callbacks = (%d, %d), want (1, 1)", requestedPerm, recheckedPerm)
	}
	panel.SetPermissionNeeded(false)
	tt.Frame()

	// Escape and Cmd+W hide.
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
