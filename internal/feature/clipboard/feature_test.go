package clipboardfeature

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"atools/internal/feature"
	"atools/internal/history"
)

func makePNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	img.SetNRGBA(0, 0, color.NRGBA{R: 40, G: 120, B: 220, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestClipboardFeatureRootEmptyAndKeywordAndScoped(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("hello golang"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddImage(makePNG(t)); err != nil {
		t.Fatal(err)
	}

	var wrote []history.Item
	feat := New(store, func(it history.Item) error {
		wrote = append(wrote, it)
		return nil
	})

	// Empty query returns nil so home screen stays pure tool navigation.
	if emptyRes := feat.Match(""); len(emptyRes) != 0 {
		t.Fatalf("empty Match len = %d, want 0", len(emptyRes))
	}

	// Keyword query matches feature entry with count badge.
	kwRes := feat.Match("jqb")
	if len(kwRes) != 1 || kwRes[0].Kind != feature.ResultEnter || kwRes[0].Meta != "2 条" {
		t.Fatalf("keyword Match = %+v", kwRes)
	}

	// Content query finds text directly from root and carries the clipboard icon.
	contentRes := feat.Match("golang")
	if len(contentRes) != 1 || contentRes[0].Kind != feature.ResultAction || contentRes[0].Title != "hello golang" {
		t.Fatalf("content Match = %+v", contentRes)
	}
	if !bytes.Equal(contentRes[0].IconPNG, feat.Meta().IconPNG) || len(contentRes[0].IconPNG) == 0 {
		t.Fatalf("root text row should carry clipboard IconPNG, got %d bytes", len(contentRes[0].IconPNG))
	}
	if err := contentRes[0].Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(wrote) != 1 || wrote[0].Text != "hello golang" {
		t.Fatalf("wrote = %+v", wrote)
	}

	// Root image match keeps thumbnail loading without IconPNG.
	imgRoot := feat.Match("图片")
	if len(imgRoot) != 1 || imgRoot[0].LoadImage == nil || len(imgRoot[0].IconPNG) != 0 {
		t.Fatalf("root image Match = %+v", imgRoot)
	}

	// Scoped search returns all matching clipboard items (text + image) and text rows omit leading icon.
	allScoped := feat.MatchScoped("")
	if len(allScoped) != 2 || allScoped[0].Title != "图片 · 32×24" || allScoped[1].Title != "hello golang" {
		t.Fatalf("all scoped = %+v", allScoped)
	}
	if len(allScoped[1].IconPNG) != 0 {
		t.Fatalf("text row should not have a leading IconPNG, got %d bytes", len(allScoped[1].IconPNG))
	}
	imgScoped := feat.MatchScoped("图片")
	if len(imgScoped) != 1 || imgScoped[0].Title != "图片 · 32×24" {
		t.Fatalf("image scoped = %+v", imgScoped)
	}

	// Add files and verify root file match has clipboard icon, while scoped category tabs omit it.
	if _, _, err := store.AddFiles([]string{"/tmp/demo/report.pdf", "/tmp/demo/cover.png"}); err != nil {
		t.Fatal(err)
	}
	fileRoot := feat.Match("report")
	if len(fileRoot) != 1 || fileRoot[0].Title != "report.pdf 等 2 个文件" {
		t.Fatalf("root file Match = %+v", fileRoot)
	}
	if !bytes.Equal(fileRoot[0].IconPNG, feat.Meta().IconPNG) || len(fileRoot[0].IconPNG) == 0 {
		t.Fatalf("root file row should carry clipboard IconPNG, got %d bytes", len(fileRoot[0].IconPNG))
	}
	tabs := feat.ScopedTabs()
	if len(tabs) != 4 || tabs[0].Label != "全部" || tabs[1].Label != "文本" || tabs[2].Label != "图片" || tabs[3].Label != "文件" {
		t.Fatalf("unexpected tabs: %+v", tabs)
	}
	if got := feat.MatchScopedTab(TabAll, ""); len(got) != 3 {
		t.Fatalf("TabAll len = %d, want 3", len(got))
	}
	if got := feat.MatchScopedTab(TabText, ""); len(got) != 1 || got[0].Title != "hello golang" || len(got[0].IconPNG) != 0 {
		t.Fatalf("TabText = %+v", got)
	}
	if got := feat.MatchScopedTab(TabImage, ""); len(got) != 1 || got[0].LoadImage == nil {
		t.Fatalf("TabImage = %+v", got)
	}
	fileRows := feat.MatchScopedTab(TabFiles, "report")
	if len(fileRows) != 1 || fileRows[0].Title != "report.pdf 等 2 个文件" || len(fileRows[0].IconPNG) != 0 {
		t.Fatalf("TabFiles = %+v", fileRows)
	}
	if err := fileRows[0].Execute(); err != nil {
		t.Fatalf("execute file row: %v", err)
	}
	if len(wrote) != 2 || wrote[1].Kind != history.KindFiles || len(wrote[1].Files) != 2 {
		t.Fatalf("expected file writeBack, wrote=%+v", wrote)
	}
}
