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

	// Scoped search returns all matching clipboard items (text + image).
	allScoped := feat.MatchScoped("")
	if len(allScoped) != 2 || allScoped[0].Title != "图片 · 32×24" || allScoped[1].Title != "hello golang" {
		t.Fatalf("all scoped = %+v", allScoped)
	}
	imgScoped := feat.MatchScoped("图片")
	if len(imgScoped) != 1 || imgScoped[0].Title != "图片 · 32×24" {
		t.Fatalf("image scoped = %+v", imgScoped)
	}
}
