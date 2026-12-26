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

	// Empty query shows feature entry first + recent items.
	emptyRes := feat.Match("")
	if len(emptyRes) != 3 {
		t.Fatalf("empty Match len = %d, want 3", len(emptyRes))
	}
	if emptyRes[0].Kind != feature.ResultEnter || emptyRes[0].Title != "剪贴板历史" || emptyRes[0].Meta != "2 条" {
		t.Fatalf("entry = %+v", emptyRes[0])
	}
	if emptyRes[1].Kind != feature.ResultAction || emptyRes[1].Title != "图片 · 32×24" || emptyRes[1].LoadImage == nil {
		t.Fatalf("recent image = %+v", emptyRes[1])
	}

	// Keyword query matches feature entry.
	kwRes := feat.Match("jqb")
	if len(kwRes) != 1 || kwRes[0].Kind != feature.ResultEnter {
		t.Fatalf("keyword Match = %+v", kwRes)
	}

	// Content query finds text directly from root.
	contentRes := feat.Match("golang")
	if len(contentRes) != 1 || contentRes[0].Kind != feature.ResultAction || contentRes[0].Title != "hello golang" {
		t.Fatalf("content Match = %+v", contentRes)
	}
	if err := contentRes[0].Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(wrote) != 1 || wrote[0].Text != "hello golang" {
		t.Fatalf("wrote = %+v", wrote)
	}

	// Scoped search returns matching items without the feature entry row.
	scoped := feat.MatchScoped("图片")
	if len(scoped) != 1 || scoped[0].Title != "图片 · 32×24" {
		t.Fatalf("scoped = %+v", scoped)
	}
}
