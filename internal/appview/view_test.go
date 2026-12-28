package appview

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"slices"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/config"
	"atools/internal/feature"
	clipboardfeature "atools/internal/feature/clipboard"
	imgcompressfeature "atools/internal/feature/imgcompress"
	imgresizefeature "atools/internal/feature/imgresize"
	randomfeature "atools/internal/feature/random"
	timestampfeature "atools/internal/feature/timestamp"
	urlencodefeature "atools/internal/feature/urlencode"
	"atools/internal/history"
	"atools/internal/recent"
	"atools/internal/theme"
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
	// Fixture: start from a single enabled plugin so the enable/disable flow
	// below stays deterministic whatever the shipped defaults are.
	cfg.SetEnabledList([]string{clipboardfeature.FeatureID})

	var wroteItems []history.Item
	var copiedTexts []string
	hidden := 0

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
		OnHide: func() { hidden++ },
	})

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Home shows Plugin Market + the enabled Clipboard ONLY (not disabled tools or raw history).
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
	if !tt.HasText("插件市场") || !tt.HasText("/") || !tt.HasText("×") || !tt.HasText("URL 编解码") || !tt.HasText("时间戳转换") || !tt.HasText("已添加") {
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

	// Now typing encoded URL in root search suggests URL 解码 with preview;
	// pressing Enter carries it into URL 编解码, and pressing Enter again copies the decoded text.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("hello%20world")
	tt.Frame()
	if !tt.HasText("URL 解码") || !tt.HasText("hello world") {
		t.Fatalf("enabled urlencode tool should suggest URL 解码 with preview: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("URL 编解码") || !tt.HasText("hello world") {
		t.Fatalf("expected to enter urlencode tool with prefilled query: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(copiedTexts) != 1 || copiedTexts[0] != "hello world" || hidden != 1 {
		t.Fatalf("after URL decode execute: copied=%v hidden=%d", copiedTexts, hidden)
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

	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden != 2 || !tt.HasText("插件市场") || !tt.HasText("Esc 隐藏") {
		t.Fatal("Esc should return to home", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden != 3 {
		t.Fatalf("home Esc: hidden = %d, want 3", hidden)
	}
	panel.PrepareShow()
	tt.Frame()
	if tt.HasText("前往授权") || tt.HasText("需授权") {
		t.Fatal("wake should not ask for permissions")
	}
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("URL")
	tt.Frame()
	if tt.HasText("剪贴板") || !tt.HasText("URL 编解码") {
		t.Fatal("expected filtered market", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden != 3 || !tt.HasText("剪贴板") || !tt.HasText("返回首页") {
		t.Fatal("Esc should clear the market filter without exiting", tt.Texts())
	}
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

type layoutStubFeature struct {
	meta feature.Metadata
}

func (f layoutStubFeature) Meta() feature.Metadata              { return f.meta }
func (f layoutStubFeature) Match(string) []feature.Result       { return nil }
func (f layoutStubFeature) MatchScoped(string) []feature.Result { return nil }

func TestHomeGridCompactLayoutAndIconSizing(t *testing.T) {
	reg := feature.NewRegistry()
	names := []string{"剪贴板", "时间戳转换", "URL 编解码", "随机数生成", "工具五", "超出磁贴宽度的工具名称"}
	enabled := make([]string, 0, len(names))
	for i, name := range names {
		id := string(rune('a' + i))
		enabled = append(enabled, id)
		reg.Register(layoutStubFeature{meta: feature.Metadata{
			ID:          id,
			Name:        name,
			Description: "测试工具",
			Version:     "v26.1227.1",
		}})
	}

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: enabled,
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Plugin Market + 6 enabled tools = 7 tiles must all fit on ONE horizontal row.
	defer tt.Close()
	firstTile, ok := tt.Find("插件市场")
	if !ok {
		t.Fatal("missing 插件市场 tile")
	}
	if firstTile.W < 70 || firstTile.W > 80 {
		t.Fatalf("tile width = %.1f, want compact ~76 DIP", firstTile.W)
	}
	right := firstTile.X + firstTile.W
	for _, name := range names {
		box, ok := tt.Find(name)
		if !ok {
			t.Fatalf("missing tile %q", name)
		}
		if box.X < right || box.X+box.W > PanelWidth || box.W != firstTile.W {
			t.Fatalf("tile %q does not fit after x=%.1f: %+v", name, right, box)
		}
		if box.Y < firstTile.Y-2 || box.Y > firstTile.Y+2 || box.H > firstTile.H+4 {
			t.Fatalf("tile %q misaligned or wrapped: %+v, first: %+v", name, box, firstTile)
		}
		right = box.X + box.W
	}

	// Home icon box must be 42x42 DIP (within 40-44pt target).
	iconBox, ok := tt.Find("剪贴板图标")
	if !ok {
		t.Fatal("missing home icon box")
	}
	if iconBox.W != tileIconSize || iconBox.H != tileIconSize {
		t.Fatalf("home icon size = %.0fx%.0f, want %.0fx%.0f", iconBox.W, iconBox.H, tileIconSize, tileIconSize)
	}

	// Plugin Market icon box must match the same 42x42 DIP size.
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	marketIcon, ok := tt.Find("剪贴板市场图标")
	if !ok {
		t.Fatal("missing market icon box")
	}
	if marketIcon.W != tileIconSize || marketIcon.H != tileIconSize {
		t.Fatalf("market icon size = %.0fx%.0f, want %.0fx%.0f", marketIcon.W, marketIcon.H, tileIconSize, tileIconSize)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: %v %v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestSearchDrag(t *testing.T) {
	var moves [][2]int
	panel := NewPanel(Options{OnMoveWindowBy: func(dx, dy int) { moves = append(moves, [2]int{dx, dy}) }})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	box, ok := tt.Find("万能搜索框")
	if !ok {
		t.Fatal("missing search input")
	}
	center := ui.Point{X: box.X + box.W/2, Y: box.Y + box.H/2}
	tt.ClickAt(center)
	tt.PressButton(center, 0, 1)
	tt.MoveTo(ui.Point{X: center.X + 2, Y: center.Y + 1})
	if !tt.Focused("万能搜索框") || len(moves) != 0 || tt.WindowDrags() != 0 {
		t.Fatal("click or jitter stole input focus or moved window")
	}
	end := ui.Point{X: center.X + 20, Y: center.Y + 1}
	tt.MoveTo(end)
	tt.ReleaseButton(end, 0)
	tt.MoveTo(center)
	if len(moves) != 1 || moves[0] != ([2]int{20, 1}) {
		t.Fatalf("empty search drag: %v", moves)
	}
	tt.Compose("ni", 2)
	tt.Type("你")
	tt.SetClipboard("好")
	tt.Command("paste")
	if got := panel.query.Peek(); got != "你好" {
		t.Fatalf("IME and paste: %q", got)
	}
	start := ui.Point{X: box.X + 1, Y: center.Y}
	tt.Drag(start, center)
	tt.Type("abc")
	if got := panel.query.Peek(); got != "abc" || len(moves) != 1 {
		t.Fatalf("drag selection: query=%q moves=%v", got, moves)
	}
	tt.Drag(start, ui.Point{X: start.X + 12, Y: start.Y + 28})
	tt.Type("!")
	if got := panel.query.Peek(); got != "!abc" || len(moves) != 2 || moves[1] != ([2]int{12, 28}) {
		t.Fatalf("vertical drag: query=%q moves=%v", got, moves)
	}
	tt.ClickAt(center)
	tt.Type("?")
	if got := panel.query.Peek(); got != "!abc?" || len(moves) != 2 {
		t.Fatalf("click to position caret: query=%q moves=%v", got, moves)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: %v %v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestWindowDragRegionsAndInteractiveExclusions(t *testing.T) {
	dir := t.TempDir()
	store, err := history.Open(dir, 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("drag test entry"); err != nil {
		t.Fatal(err)
	}

	var moves int
	reg := feature.NewRegistry()
	reg.Register(clipboardfeature.New(store, nil))

	panel := NewPanel(Options{
		OnMoveWindowBy: func(dx, dy int) { moves++ },
		Registry:       reg,
		InitialEnabled: []string{"clipboard"},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}

	// Blank panel background, section header area, and footer must start window drags
	// without stealing keyboard focus or triggering system title-bar double-click zoom.
	blankBg := ui.Point{X: PanelWidth - 40, Y: PanelHeight / 2}
	footerPt := ui.Point{X: PanelWidth / 2, Y: PanelHeight - 12}
	if !tt.DragRegionAt(blankBg) {
		t.Fatal("expected blank home background to be a window drag region")
	}
	if !tt.DragRegionAt(footerPt) {
		t.Fatal("expected footer bar to be a window drag region")
	}
	tt.ClickAt(blankBg)
	tt.ClickCount(blankBg, 2)
	if tt.WindowDrags() == 0 {
		t.Fatal("expected pressing blank background to trigger WindowDrag")
	}
	if tt.TitleBarDoubleClicks() != 0 {
		t.Fatalf("double-clicking blank area should not trigger TitleBarDoubleClick, got %d", tt.TitleBarDoubleClicks())
	}
	if !tt.Focused("万能搜索框") {
		t.Fatal("window drag press should keep keyboard focus in search input")
	}

	// Interactive controls (search input and tool tiles) must NOT be swallowed by window drag.
	inputBox, ok := tt.Find("万能搜索框")
	if !ok {
		t.Fatal("missing search input")
	}
	inputCenter := ui.Point{X: inputBox.X + inputBox.W/2, Y: inputBox.Y + inputBox.H/2}
	if tt.DragRegionAt(inputCenter) {
		t.Fatal("search input must not be a drag region")
	}

	tileBox, ok := tt.Find("剪贴板")
	if !ok {
		t.Fatal("missing clipboard tile")
	}
	tileCenter := ui.Point{X: tileBox.X + tileBox.W/2, Y: tileBox.Y + tileBox.H/2}
	if tt.DragRegionAt(tileCenter) {
		t.Fatal("clickable tool tile must not be a drag region")
	}

	// Clicking the tile still enters clipboard view cleanly.
	if err := tt.Click("剪贴板"); err != nil {
		t.Fatalf("click 剪贴板 after drag: %v", err)
	}
	tt.Frame()
	if !tt.HasText("剪贴板") || !tt.HasText("/") || !tt.HasText("drag test entry") {
		t.Fatalf("expected clipboard view after click, texts=%q", tt.Texts())
	}

	// Inside a tool view, the back close button and list rows must remain interactive (not drag regions).
	chipBox, ok := tt.Find("返回首页")
	if !ok {
		t.Fatal("missing back close button in clipboard view")
	}
	if tt.DragRegionAt(ui.Point{X: chipBox.X + chipBox.W/2, Y: chipBox.Y + chipBox.H/2}) {
		t.Fatal("back close button must not be a drag region")
	}
	rowBox, ok := tt.Find("drag test entry")
	if !ok {
		t.Fatal("missing clipboard list row")
	}
	if tt.DragRegionAt(ui.Point{X: rowBox.X + rowBox.W/2, Y: rowBox.Y + rowBox.H/2}) {
		t.Fatal("clipboard list row must not be a drag region")
	}
	inputBox, ok = tt.Find("万能搜索框")
	if !ok || moves != 0 {
		t.Fatalf("tool input present=%v, unexpected moves=%d", ok, moves)
	}
	inputCenter = ui.Point{X: inputBox.X + inputBox.W/2, Y: inputBox.Y + inputBox.H/2}
	tt.Drag(inputCenter, ui.Point{X: inputCenter.X + 16, Y: inputCenter.Y})
	if moves != 1 || !tt.Focused("万能搜索框") {
		t.Fatalf("tool search drag: moves=%d", moves)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: %v %v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestHeaderSegmentedPillAndCustomToolPanels(t *testing.T) {
	var copied []string
	copyFn := func(s string) error {
		copied = append(copied, s)
		return nil
	}

	reg := feature.NewRegistry()
	reg.Register(randomfeature.New(copyFn))
	reg.Register(timestampfeature.New(copyFn))
	reg.Register(urlencodefeature.New(copyFn))

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"random", "timestamp", "urlencode"},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Home search bar has no magnifying glass icon or tool badge.
	if _, ok := tt.Find("工具顶栏图标"); ok {
		t.Fatal("home header should not show tool badge icon")
	}
	homeInput, ok := tt.Find("万能搜索框")
	if !ok {
		t.Fatal("missing home search input")
	}
	if homeInput.X > 32 {
		t.Fatalf("expected clean home input near left edge without magnifying glass, got x=%.1f", homeInput.X)
	}

	// Enter 随机密码 / 随机数生成 custom panel: pure label header (no "/" or host search input).
	if err := tt.Click("随机数生成"); err != nil {
		t.Fatalf("click 随机数生成: %v", err)
	}
	tt.Frame()
	if !tt.HasText("随机密码") || !tt.HasText("小写 abc") || !tt.HasText("×") {
		t.Fatalf("expected random custom view & header: %q", tt.Texts())
	}
	if tt.HasText("/") {
		t.Fatalf("custom view header must not render '/': %q", tt.Texts())
	}
	if _, ok := tt.Find("万能搜索框"); ok {
		t.Fatal("custom view header must not render 万能搜索框")
	}
	headerIcon, ok := tt.Find("工具顶栏图标")
	if !ok || headerIcon.W != headerIconSize || headerIcon.H != headerIconSize {
		t.Fatalf("header tool icon = %+v (ok=%v), want %.0fx%.0f", headerIcon, ok, headerIconSize, headerIconSize)
	}
	pillBox, ok := tt.Find("顶部输入栏")
	if !ok {
		t.Fatal("missing header bar")
	}
	tagBox, ok := tt.Find("工具顶栏标签")
	if !ok {
		t.Fatal("missing custom tool tag")
	}
	spacerBox, ok := tt.Find("顶栏拖拽区")
	if !ok || spacerBox.W < 100 {
		t.Fatalf("expected draggable header spacer, got %+v (ok=%v)", spacerBox, ok)
	}
	closeBox, ok := tt.Find("返回首页")
	if !ok {
		t.Fatal("missing header close button")
	}
	wantRight := float32(PanelWidth - theme.Space4XL)
	if pillBox.X+pillBox.W < wantRight-2 || pillBox.W < 500 {
		t.Fatalf("expected full-width header bar, got %+v, want right ~%.1f", pillBox, wantRight)
	}
	if tagBox.X+tagBox.W > spacerBox.X+1 || spacerBox.X+spacerBox.W > closeBox.X+1 {
		t.Fatalf("unexpected custom header layout: tag=%+v spacer=%+v close=%+v", tagBox, spacerBox, closeBox)
	}
	if !tt.DragRegionAt(ui.Point{X: spacerBox.X + spacerBox.W/2, Y: spacerBox.Y + spacerBox.H/2}) {
		t.Fatal("custom view header spacer must be a drag region")
	}
	if err := tt.Click("复制结果"); err != nil {
		t.Fatalf("copy random password: %v", err)
	}
	tt.Frame()
	if len(copied) != 1 || len(copied[0]) != 16 {
		t.Fatalf("copied from random panel = %v, want 16-char password", copied)
	}

	// Close back to home via × button -> home search box regains focus automatically.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatalf("click 返回首页: %v", err)
	}
	tt.Frame()
	if !tt.HasText("最近使用") {
		t.Fatalf("expected home grid after clicking ×: %q", tt.Texts())
	}
	if !tt.Focused("万能搜索框") {
		t.Fatal("expected home search input to regain focus after closing custom view")
	}

	// Enter 时间戳转换 custom panel and verify interactive controls.
	if err := tt.Click("时间戳转换"); err != nil {
		t.Fatalf("click 时间戳转换: %v", err)
	}
	tt.Frame()
	if !tt.HasText("秒 (s)") || !tt.HasText("毫秒 (ms)") || !tt.HasText("时间戳 → 日期") || !tt.HasText("日期 → 时间戳") {
		t.Fatalf("expected timestamp custom view controls: %q", tt.Texts())
	}
	if err := tt.Click("复制当前时间戳"); err != nil {
		t.Fatalf("copy current timestamp: %v", err)
	}
	tt.Frame()
	if len(copied) != 2 || copied[1] == "" {
		t.Fatalf("copied from timestamp panel = %v", copied)
	}

	// Return home and verify URL encode/decode still uses generic scoped list.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("URL 编解码"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("a%20b")
	tt.Frame()
	if !tt.HasText("a b") {
		t.Fatalf("expected urlencode scoped list result: %q", tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestSelectedRowStyles(t *testing.T) {
	for _, row := range []struct {
		name            string
		title, selected style.Attr
	}{
		{"market", marketTitleStyle, marketRowSelected},
		{"results", titleStyle, rowSelected},
	} {
		if got := style.Resolve(row.title).TextColor(); got != theme.TextPrimary {
			t.Errorf("%s title color = %v, want theme.TextPrimary", row.name, got)
		}
		if got := style.Resolve(row.selected).Background(); got != theme.BgSelected {
			t.Errorf("%s selected background = %v, want theme.BgSelected", row.name, got)
		}
	}
}

func checkTitlePixels(t *testing.T, name string, count int) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		if runtime.GOOS != "darwin" {
			t.Skip("text pixel checks require macOS; headless mygo may render without system fonts or text libraries")
		}
		if count == 0 {
			t.Fatal("selected row has no readable title pixels")
		}
	})
}

func TestSelectionAppearanceKeepFocusAndUniformButtons(t *testing.T) {
	dir := t.TempDir()
	store, err := history.Open(dir, 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("alpha clipboard item"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("beta clipboard item"); err != nil {
		t.Fatal(err)
	}

	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(clipboardfeature.New(store, nil))
	reg.Register(timestampfeature.New(nil))
	reg.Register(urlencodefeature.New(nil))

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"clipboard"},
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	// Enter Plugin Market and move selection to 时间戳转换 (2nd row).
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("万能搜索框") {
		t.Fatal("expected search input to stay focused upon entering market")
	}
	tt.Key(0, ui.KeyDown)
	tt.Frame()

	// Clicking a market row or action button keeps keyboard focus in the search input.
	if err := tt.Click("时间戳转换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("万能搜索框") {
		t.Fatal("expected clicking market row to keep focus in search input")
	}

	// Uniform action button heights ("添加" vs "移除").
	addBox, ok := tt.Find("添加 时间戳转换")
	if !ok {
		t.Fatal("missing 添加 时间戳转换 button")
	}
	removeBox, ok := tt.Find("移除 剪贴板")
	if !ok {
		t.Fatal("missing 移除 剪贴板 button")
	}
	if addBox.H != removeBox.H {
		t.Fatalf("button heights differ: 添加=%.1f, 移除=%.1f, want uniform height", addBox.H, removeBox.H)
	}

	// Verify rendered pixels of the selected market row ("时间戳转换"):
	// 1) Row interior uses soft neutral selection background (not pure white, not heavy blue Accent).
	// 2) Title text has dark readable pixels on macOS.
	// 3) No bright blue focus ring around the row edges.
	tsBox, ok := tt.Find("时间戳转换")
	if !ok {
		t.Fatal("missing 时间戳转换 row/title box")
	}
	img := tt.Image()
	bounds := img.Bounds()
	darkPixels := 0
	pureWhiteInsideRow := 0
	softRowBgPixels := 0
	saturatedBlueEdge := 0
	innerTop := min(bounds.Max.Y, int(tsBox.Y)+6)
	innerBot := min(bounds.Max.Y, int(tsBox.Y+tsBox.H)-6)
	for y := innerTop; y < innerBot; y++ {
		for x := int(tsBox.X); x < int(tsBox.X+tsBox.W) && x < bounds.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R < 90 && c.G < 90 && c.B < 90 {
				darkPixels++
			}
			if c.R > 250 && c.G > 250 && c.B > 250 {
				pureWhiteInsideRow++
			}
			if c.R >= 225 && c.R <= 245 && c.G >= 230 && c.G <= 248 && c.B >= 235 && c.B <= 252 {
				softRowBgPixels++
			}
		}
	}
	checkTitlePixels(t, "marketDarkText", darkPixels)
	if softRowBgPixels == 0 {
		t.Fatalf("expected soft neutral selection background in selected market row (dark=%d, pureWhite=%d)", darkPixels, pureWhiteInsideRow)
	}
	for x := max(0, int(tsBox.X)-60); x < min(bounds.Max.X, int(tsBox.X)+200); x++ {
		for _, y := range []int{max(0, int(tsBox.Y)-2), min(bounds.Max.Y-1, int(tsBox.Y+tsBox.H)+2)} {
			c := img.RGBAAt(x, y)
			if c.B > 180 && c.R < 80 {
				saturatedBlueEdge++
			}
		}
	}
	if saturatedBlueEdge > 12 {
		t.Fatalf("detected unexpected blue border/ring pixels around selected market row: count=%d", saturatedBlueEdge)
	}

	// Verify scoped search/tool list ("剪贴板") also uses dark readable text on selected row and keeps focus.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("剪贴板"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.Focused("万能搜索框") {
		t.Fatal("expected search input focused in clipboard view")
	}
	itemBox, ok := tt.Find("beta clipboard item")
	if !ok {
		t.Fatal("missing selected clipboard row")
	}
	img2 := tt.Image()
	darkItemPixels := 0
	for y := int(itemBox.Y); y < int(itemBox.Y+itemBox.H) && y < img2.Bounds().Max.Y; y++ {
		for x := int(itemBox.X); x < int(itemBox.X+itemBox.W) && x < img2.Bounds().Max.X; x++ {
			c := img2.RGBAAt(x, y)
			if c.R < 90 && c.G < 90 && c.B < 90 {
				darkItemPixels++
			}
		}
	}
	checkTitlePixels(t, "clipboardDarkText", darkItemPixels)

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestDarkThemeSelectionReadability(t *testing.T) {
	dir := t.TempDir()
	store, err := history.Open(dir, 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("dark theme entry"); err != nil {
		t.Fatal(err)
	}

	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(clipboardfeature.New(store, nil))
	reg.Register(timestampfeature.New(nil))

	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{"clipboard"},
	})
	tt := ui.NewTesterWith(panel.View, PanelWidth, PanelHeight, ui.TesterOptions{Dark: true})

	// Enter Plugin Market and select 时间戳转换.
	if err := tt.Click("插件市场"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("时间戳转换"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	tsBox, ok := tt.Find("时间戳转换")
	if !ok {
		t.Fatal("missing 时间戳转换 in dark mode")
	}
	img := tt.Image()
	bounds := img.Bounds()
	lightTextPixels := 0
	darkSelectedBgPixels := 0
	innerTop := min(bounds.Max.Y, int(tsBox.Y)+6)
	innerBot := min(bounds.Max.Y, int(tsBox.Y+tsBox.H)-6)
	for y := innerTop; y < innerBot; y++ {
		for x := int(tsBox.X) + 64; x < int(tsBox.X+tsBox.W) && x < bounds.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R > 210 && c.G > 210 && c.B > 210 {
				lightTextPixels++
			}
			if c.R >= 35 && c.R <= 55 && c.G >= 42 && c.G <= 62 && c.B >= 52 && c.B <= 75 {
				darkSelectedBgPixels++
			}
		}
	}
	checkTitlePixels(t, "marketLightText", lightTextPixels)
	if darkSelectedBgPixels == 0 {
		t.Fatalf("expected soft dark neutral selection background in dark theme (lightText=%d)", lightTextPixels)
	}
	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestContextInjectionTextAndImageRecommendations(t *testing.T) {
	hidden := false
	var copiedImages [][]byte
	var savedNames []string

	reg := feature.NewRegistry()
	reg.SetMarketVersion("v26.1227.1")
	reg.Register(timestampfeature.New(nil))
	reg.Register(urlencodefeature.New(nil))
	reg.Register(imgcompressfeature.New(
		func(pngData []byte) error {
			copiedImages = append(copiedImages, bytes.Clone(pngData))
			return nil
		},
		func(defaultName string, _ []byte, done func(string, error)) {
			savedNames = append(savedNames, defaultName)
			done("/tmp/"+defaultName, nil)
		},
	))

	// Start with NO enabled tools to verify disabled tools never produce context suggestions.
	panel := NewPanel(Options{
		Registry:       reg,
		InitialEnabled: []string{},
		OnHide:         func() { hidden = true },
	})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)

	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2026-12-27 10:00:00")
	tt.Frame()
	if tt.HasText("转换为时间戳") {
		t.Fatalf("disabled timestamp tool must not suggest 转换为时间戳: %q", tt.Texts())
	}

	// Paste image while imgcompress is disabled: image chip shows, but no 图片压缩 suggestion.
	panel.PrepareShow()
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	pngBytes := samplePNG(t)
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBytes))))
	tt.Command("paste")
	tt.Frame()
	if !tt.HasText("剪贴板图片.png · 64×32") {
		t.Fatalf("expected attached image chip after paste: %q", tt.Texts())
	}
	if tt.HasText("视觉无损压缩") {
		t.Fatalf("disabled imgcompress must not appear in image suggestions: %q", tt.Texts())
	}
	// Clearing the image via Backspace restores home grid.
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if !tt.HasText("最近使用") {
		t.Fatalf("expected home grid after Backspace clears image: %q", tt.Texts())
	}

	// Enable timestamp + imgcompress + urlencode.
	panel.SetEnabledPlugins([]string{"timestamp", "imgcompress", "urlencode"})
	tt.Frame()

	// 1) Datetime text -> suggests "转换为时间戳" -> Enter prefills timestamp converter.
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("2026-12-27 10:00:00")
	tt.Frame()
	if !tt.HasText("转换为时间戳") || !tt.HasText("1798336800") {
		t.Fatalf("expected datetime suggestion with preview: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("日期 → 时间戳") || !tt.HasText("1798336800") {
		t.Fatalf("expected timestamp panel prefilled with datetime conversion: %q", tt.Texts())
	}

	// 2) 13-digit ms timestamp -> suggests "转换为时间" -> Enter switches to ms and converts.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("1798331400123")
	tt.Frame()
	if !tt.HasText("转换为时间") || !tt.HasText("2026-12-27 08:30:00.123") {
		t.Fatalf("expected ms timestamp suggestion with preview: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !tt.HasText("时间戳 → 日期") || !tt.HasText("2026-12-27 08:30:00.123") {
		t.Fatalf("expected timestamp panel prefilled with ms conversion: %q", tt.Texts())
	}

	// 3) Paste image -> suggests "图片压缩" -> Enter carries image into compressor panel.
	if err := tt.Click("返回首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBytes))))
	tt.Command("paste")
	tt.Frame()
	if !tt.HasText("剪贴板图片.png · 64×32") || !tt.HasText("图片压缩") || !tt.HasText("视觉无损压缩") {
		t.Fatalf("expected image chip and 图片压缩 suggestion: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	waitText(t, tt, "复制图片")
	if !tt.HasText("64×32") || !tt.HasText("图片另存为") || tt.HasText("覆盖原文件") || !tt.HasText("复制图片") {
		t.Fatalf("expected lossless compressor panel with carried image: %q", tt.Texts())
	}
	if err := tt.Click("复制图片"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("另存为"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(copiedImages) != 1 || len(savedNames) != 1 || savedNames[0] != "剪贴板图片-compressed.png" {
		t.Fatalf("compressor actions: copied=%d saved=%v", len(copiedImages), savedNames)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if hidden || !tt.HasText("插件市场") || tt.HasText("图片另存为") {
		t.Fatalf("Esc should return from compressor to home: hidden=%v texts=%v", hidden, tt.Texts())
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Errorf("untracked signal reads: %v", u)
	}
	if st := tt.StaticEffects(); len(st) > 0 {
		t.Errorf("static effects: %v", st)
	}
}

func TestHomeGridResizeNavigation(t *testing.T) {
	reg := feature.NewRegistry()
	enabled := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i"}
	for _, id := range enabled {
		reg.Register(layoutStubFeature{meta: feature.Metadata{ID: id, Name: id}})
	}
	panel := NewPanel(Options{Registry: reg, InitialEnabled: enabled})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()
	for _, size := range []struct {
		width, height float32
		below         string
	}{{680, 460, "g"}, {860, 600, "i"}, {680, 400, "g"}} {
		tt.Resize(size.width, size.height)
		tt.Frame()
		first, _ := tt.Find("插件市场")
		below, ok := tt.Find(size.below)
		if !ok || below.X != first.X || below.Y <= first.Y || below.Y+below.H > size.height {
			t.Fatalf("width %v: first=%v below=%v", size.width, first, below)
		}
		tt.Key(0, ui.KeyDown)
		if got := panel.homeChosen.Peek(); got != size.below {
			t.Fatalf("width %v: Down selected %q, want %q", size.width, got, size.below)
		}
		tt.Key(0, ui.KeyUp)
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("untracked=%v static=%v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestToolHeaderPillAlwaysFullWidth(t *testing.T) {
	reg := feature.NewRegistry()
	reg.Register(randomfeature.New(func(string) error { return nil }))
	reg.Register(timestampfeature.New(nil))
	reg.Register(urlencodefeature.New(nil))
	reg.Register(imgresizefeature.New(imgcompressfeature.Options{}))
	ids := []string{"random", "timestamp", "urlencode", "imgresize"}
	customSet := map[string]bool{"random": true, "timestamp": true, "imgresize": true}
	panel := NewPanel(Options{Registry: reg, InitialEnabled: ids})
	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	var wantW float32
	for _, id := range ids {
		panel.OpenFeature(id)
		tt.Frame()
		pill, ok := tt.Find("顶部输入栏")
		if !ok {
			t.Fatalf("%s: missing header bar", id)
		}
		if pill.W < float32(PanelWidth-theme.Space4XL*2)-1 {
			t.Fatalf("%s: header bar not full width: %+v", id, pill)
		}
		if wantW == 0 {
			wantW = pill.W
		} else if pill.W != wantW {
			t.Fatalf("%s: header width %.1f differs from other tools %.1f", id, pill.W, wantW)
		}
		if customSet[id] {
			if _, ok := tt.Find("万能搜索框"); ok {
				t.Fatalf("%s: custom view must not show host search input", id)
			}
			if _, ok := tt.Find("工具顶栏标签"); !ok {
				t.Fatalf("%s: missing custom tool header tag", id)
			}
		} else {
			input, ok := tt.Find("万能搜索框")
			if !ok {
				t.Fatalf("%s: list tool missing header input", id)
			}
			if input.W < pill.W/2 {
				t.Fatalf("%s: inner input too narrow: input=%.1f pill=%.1f", id, input.W, pill.W)
			}
		}
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("reactive issues: %v %v", tt.Untracked(), tt.StaticEffects())
	}
}
