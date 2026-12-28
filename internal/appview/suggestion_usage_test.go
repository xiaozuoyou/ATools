package appview

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	cropfeature "atools/internal/feature/crop"
	imgcompressfeature "atools/internal/feature/imgcompress"
	imgconvertfeature "atools/internal/feature/imgconvert"
	imgresizefeature "atools/internal/feature/imgresize"
	qrcodefeature "atools/internal/feature/qrcode"
	"atools/internal/feature/removebg"
	"atools/internal/quickaction"
	"atools/internal/suggestusage"
)

func buildImageSuggestionPanel(t *testing.T, usage *suggestusage.Store, snap **ClipboardSnapshot, onCopy func(string)) (*feature.Registry, *Panel) {
	t.Helper()
	reg := feature.NewRegistry()
	if usage != nil {
		reg.SetSuggestionUsage(usage.Count)
	}
	reg.AddContextActionProvider(quickaction.New(quickaction.Options{
		CopyText: func(s string) error {
			if onCopy != nil {
				onCopy(s)
			}
			return nil
		},
		RecognizeText: func([]byte) (string, error) {
			return "recognized text", nil
		},
	}))
	reg.Register(imgcompressfeature.New(nil, nil))
	reg.Register(imgconvertfeature.New(imgconvertfeature.Options{}))
	reg.Register(cropfeature.New(cropfeature.Options{}))
	reg.Register(imgresizefeature.New(imgcompressfeature.Options{}))
	reg.Register(removebg.New(removebg.Options{}))
	reg.Register(qrcodefeature.New(qrcodefeature.Options{}))

	enabled := []string{
		imgcompressfeature.FeatureID,
		imgconvertfeature.FeatureID,
		cropfeature.FeatureID,
		imgresizefeature.FeatureID,
		"removebg",
		qrcodefeature.FeatureID,
	}

	panel := NewPanel(Options{
		Registry:       reg,
		TriggerHint:    "双击 Ctrl",
		InitialEnabled: enabled,
		OnReadClipboard: func() *ClipboardSnapshot {
			if snap == nil {
				return nil
			}
			return *snap
		},
		OnRecordSuggestion: func(key string) {
			if usage != nil {
				if err := usage.Record(key); err != nil {
					t.Errorf("Record(%q): %v", key, err)
				}
			}
		},
	})
	return reg, panel
}

func suggestionKeys(res []feature.Result) []string {
	out := make([]string, len(res))
	for i, r := range res {
		out[i] = feature.SuggestionKey(r)
	}
	return out
}

func TestImageSuggestionUsageOrderingAndPersistence(t *testing.T) {
	dir := t.TempDir()
	usage, err := suggestusage.Open(dir)
	if err != nil {
		t.Fatalf("suggestusage.Open: %v", err)
	}

	var snap *ClipboardSnapshot
	var copied string
	_, panel := buildImageSuggestionPanel(t, usage, &snap, func(s string) { copied = s })

	tt := ui.NewTester(panel.View, PanelWidth, PanelHeight)
	defer tt.Close()

	pngBytes := samplePNG(t)
	wantDefault := []string{
		imgcompressfeature.FeatureID,
		imgconvertfeature.FeatureID,
		"quick:image:ocr",
		imgresizefeature.FeatureID,
		"removebg",
		cropfeature.FeatureID,
		qrcodefeature.FeatureID,
	}

	// 1. Default order with zero usage: imgcompress is first.
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, pngBytes))))
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if got := suggestionKeys(panel.results.Peek()); !slices.Equal(got, wantDefault) {
		t.Fatalf("default image suggestion order = %v, want %v", got, wantDefault)
	}

	// 2. Dismissing without execution (Esc, clear button, Backspace) must NOT increment counts.
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if len(usage.Counts()) != 0 {
		t.Fatalf("Esc without execution should not record usage, got %v", usage.Counts())
	}

	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if err := tt.Click("清除图片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(usage.Counts()) != 0 {
		t.Fatalf("clear button should not record usage, got %v", usage.Counts())
	}

	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyBackspace)
	tt.Frame()
	if len(usage.Counts()) != 0 {
		t.Fatalf("Backspace clear should not record usage, got %v", usage.Counts())
	}

	// 3. Execute a plugin suggestion ("去除背景") by clicking -> count becomes 1,
	// and on next image wake it ranks first while untouched items keep their Score order.
	snap = &ClipboardSnapshot{Image: pngBytes}
	panel.PrepareShow()
	tt.Frame()
	if got := suggestionKeys(panel.results.Peek()); !slices.Equal(got, wantDefault) {
		t.Fatalf("order before any execution = %v, want %v", got, wantDefault)
	}
	if err := tt.Click("去除背景"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if panel.activeFeature.Peek() != "removebg" {
		t.Fatalf("expected to enter removebg, active=%q", panel.activeFeature.Peek())
	}
	if got := usage.Count("removebg"); got != 1 {
		t.Fatalf("removebg usage = %d, want 1", got)
	}

	panel.PrepareShow()
	tt.Frame()
	wantAfterRemoveBG := []string{
		"removebg",
		imgcompressfeature.FeatureID,
		imgconvertfeature.FeatureID,
		"quick:image:ocr",
		imgresizefeature.FeatureID,
		cropfeature.FeatureID,
		qrcodefeature.FeatureID,
	}
	if got := suggestionKeys(panel.results.Peek()); !slices.Equal(got, wantAfterRemoveBG) {
		t.Fatalf("order after removebg = %v, want %v", got, wantAfterRemoveBG)
	}

	// 4. Execute system quickaction OCR twice (click, then keyboard Enter on next wake) ->
	// count becomes 2 and OCR ranks above removebg (1) and untouched plugins (0).
	if err := tt.Click("识别图片中的文字"); err != nil {
		t.Fatal(err)
	}
	waitForPanel(t, tt, func() bool {
		return tt.HasText("已复制文字") && panel.busyActionID.Peek() == ""
	}, "first OCR execution")
	if copied != "recognized text" || panel.activeFeature.Peek() != "" {
		t.Fatalf("OCR state: copied=%q active=%q", copied, panel.activeFeature.Peek())
	}
	if got := usage.Count("quick:image:ocr"); got != 1 {
		t.Fatalf("OCR usage after first run = %d, want 1", got)
	}

	// Next wake: OCR and removebg are tied at 1, so OCR (Score 158) precedes removebg (Score 155).
	panel.PrepareShow()
	tt.Frame()
	wantTied := []string{
		"quick:image:ocr",
		"removebg",
		imgcompressfeature.FeatureID,
		imgconvertfeature.FeatureID,
		imgresizefeature.FeatureID,
		cropfeature.FeatureID,
		qrcodefeature.FeatureID,
	}
	if got := suggestionKeys(panel.results.Peek()); !slices.Equal(got, wantTied) {
		t.Fatalf("order with OCR=1 removebg=1 = %v, want %v", got, wantTied)
	}

	// Press Enter on the selected first row (OCR) -> OCR count becomes 2.
	tt.Key(0, ui.KeyEnter)
	waitForPanel(t, tt, func() bool {
		return panel.busyActionID.Peek() == "" && usage.Count("quick:image:ocr") == 2
	}, "second OCR execution")

	// Plain text search for "图片" must remain unaffected by suggestion counts.
	tt.Key(0, ui.KeyEscape) // leave image preview
	tt.Frame()
	if err := tt.Focus("万能搜索框"); err != nil {
		t.Fatal(err)
	}
	tt.Type("图片")
	tt.Frame()
	textRes := panel.results.Peek()
	if len(textRes) < 2 || textRes[0].FeatureID != imgcompressfeature.FeatureID {
		t.Fatalf("plain text search should not be reordered by suggestion counts, got %+v", textRes)
	}

	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("untracked reactive reads: %v", u)
	}
	if se := tt.StaticEffects(); len(se) > 0 {
		t.Fatalf("static effects: %v", se)
	}

	// 5. Simulate app restart by reopening store from disk and creating a fresh Registry + Panel.
	reopened, err := suggestusage.Open(dir)
	if err != nil {
		t.Fatalf("reopen suggestusage: %v", err)
	}
	var snap2 *ClipboardSnapshot
	_, panel2 := buildImageSuggestionPanel(t, reopened, &snap2, nil)
	tt2 := ui.NewTester(panel2.View, PanelWidth, PanelHeight)
	defer tt2.Close()

	snap2 = &ClipboardSnapshot{Image: pngBytes}
	panel2.PrepareShow()
	tt2.Frame()
	if got := suggestionKeys(panel2.results.Peek()); !slices.Equal(got, wantTied) {
		t.Fatalf("order after restart = %v, want %v", got, wantTied)
	}
	if reopened.Count("quick:image:ocr") != 2 || reopened.Count("removebg") != 1 {
		t.Fatalf("persisted counts = %v, want ocr=2 removebg=1", reopened.Counts())
	}

	if u := tt2.Untracked(); len(u) > 0 {
		t.Fatalf("restarted panel untracked reads: %v", u)
	}
	if se := tt2.StaticEffects(); len(se) > 0 {
		t.Fatalf("restarted panel static effects: %v", se)
	}
}
