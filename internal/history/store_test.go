package history

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"testing"
	"time"
)

func makeTestPNG(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestAddTextDeduplicatesAndPromotesToTop(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 200)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	now := time.Date(2026, 12, 27, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time {
		now = now.Add(time.Second)
		return now
	}

	if _, added, err := store.AddText("   \n\t "); err != nil || added {
		t.Fatalf("whitespace should be ignored: added=%v err=%v", added, err)
	}

	first, added, err := store.AddText("alpha")
	if err != nil || !added {
		t.Fatalf("AddText alpha: added=%v err=%v", added, err)
	}
	if _, added, err := store.AddText("beta"); err != nil || !added {
		t.Fatalf("AddText beta: added=%v err=%v", added, err)
	}
	promoted, added, err := store.AddText("alpha")
	if err != nil || !added {
		t.Fatalf("AddText alpha again: added=%v err=%v", added, err)
	}

	items := store.Items()
	if len(items) != 2 {
		t.Fatalf("len(items) = %d, want 2", len(items))
	}
	if items[0].Text != "alpha" || items[1].Text != "beta" {
		t.Fatalf("unexpected order: %q, %q", items[0].Text, items[1].Text)
	}
	if promoted.ID != first.ID {
		t.Fatalf("promoted ID changed: got %q, want %q", promoted.ID, first.ID)
	}
	if !promoted.UpdatedAt.After(first.UpdatedAt) {
		t.Fatalf("UpdatedAt did not advance: %v <= %v", promoted.UpdatedAt, first.UpdatedAt)
	}
}

func TestAddImagePersistsPNGDeduplicatesAndReloads(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 200)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if _, _, err := store.AddImage([]byte("not a png")); err == nil {
		t.Fatal("expected error for invalid PNG bytes")
	}

	pngBytes := makeTestPNG(t, 16, 10, color.NRGBA{R: 12, G: 120, B: 240, A: 255})
	item1, added, err := store.AddImage(pngBytes)
	if err != nil || !added {
		t.Fatalf("AddImage: added=%v err=%v", added, err)
	}
	if item1.Width != 16 || item1.Height != 10 {
		t.Fatalf("dimensions = %dx%d, want 16x10", item1.Width, item1.Height)
	}
	if _, err := os.Stat(store.ImagePath(item1)); err != nil {
		t.Fatalf("PNG file not written to disk: %v", err)
	}

	if _, _, err := store.AddText("between"); err != nil {
		t.Fatal(err)
	}
	item2, added, err := store.AddImage(pngBytes)
	if err != nil || !added {
		t.Fatalf("AddImage duplicate: added=%v err=%v", added, err)
	}
	if item2.ID != item1.ID || item2.ImageFile != item1.ImageFile {
		t.Fatalf("duplicate image created new entry: %+v vs %+v", item2, item1)
	}

	// Simulate app restart by reopening from the same directory.
	reopened, err := Open(dir, 200)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	items := reopened.Items()
	if len(items) != 2 {
		t.Fatalf("reopened len = %d, want 2", len(items))
	}
	if items[0].Kind != KindImage || items[1].Text != "between" {
		t.Fatalf("unexpected reopened items: %+v", items)
	}
	gotBytes, err := reopened.ReadImage(items[0])
	if err != nil {
		t.Fatalf("ReadImage: %v", err)
	}
	if !bytes.Equal(gotBytes, pngBytes) {
		t.Fatal("persisted PNG bytes do not match original")
	}
}

func TestMaxItemsLimitTrimsOldestAndDeletesEvictedImages(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 200)
	if err != nil {
		t.Fatal(err)
	}

	oldPNG := makeTestPNG(t, 4, 4, color.NRGBA{R: 255, A: 255})
	imgItem, _, err := store.AddImage(oldPNG)
	if err != nil {
		t.Fatal(err)
	}
	imgPath := store.ImagePath(imgItem)

	for i := range 205 {
		if _, _, err := store.AddText(fmt.Sprintf("entry-%03d", i)); err != nil {
			t.Fatal(err)
		}
	}

	items := store.Items()
	if len(items) != 200 {
		t.Fatalf("len(items) = %d, want 200", len(items))
	}
	if items[0].Text != "entry-204" || items[199].Text != "entry-005" {
		t.Fatalf("unexpected boundaries: first=%q last=%q", items[0].Text, items[199].Text)
	}
	if _, err := os.Stat(imgPath); !os.IsNotExist(err) {
		t.Fatalf("expected evicted PNG %s to be deleted, stat err=%v", imgPath, err)
	}
}

func TestFilterMatchesTextAndImages(t *testing.T) {
	items := []Item{
		{ID: "1", Kind: KindText, Text: "Hello Go World"},
		{ID: "2", Kind: KindImage, Width: 1920, Height: 1080},
		{ID: "3", Kind: KindText, Text: "剪贴板历史测试"},
	}

	if got := Filter(items, ""); len(got) != 3 {
		t.Fatalf("empty query returned %d items, want 3", len(got))
	}
	if got := Filter(items, "go hello"); len(got) != 1 || got[0].ID != "1" {
		t.Fatalf("multi-token query = %+v", got)
	}
	if got := Filter(items, "图片 1920"); len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("image query = %+v", got)
	}
	if got := Filter(items, "历史"); len(got) != 1 || got[0].ID != "3" {
		t.Fatalf("chinese query = %+v", got)
	}
}

func TestClearRemovesItemsAndImageFiles(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 10)
	if err != nil {
		t.Fatal(err)
	}
	imgItem, _, err := store.AddImage(makeTestPNG(t, 8, 8, color.NRGBA{G: 200, A: 255}))
	if err != nil {
		t.Fatal(err)
	}
	imgPath := store.ImagePath(imgItem)

	if err := store.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	if len(store.Items()) != 0 {
		t.Fatalf("expected empty store after Clear")
	}
	if _, err := os.Stat(imgPath); !os.IsNotExist(err) {
		t.Fatalf("expected image removed after Clear, stat err=%v", err)
	}
}

func TestAddFilesDeduplicatesPersistsAndFiltersByKind(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir, 200)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 11, 0, 0, 0, time.UTC)
	store.now = func() time.Time {
		now = now.Add(time.Second)
		return now
	}

	if _, added, err := store.AddFiles(nil); err != nil || added {
		t.Fatalf("empty files should be ignored: added=%v err=%v", added, err)
	}

	first, added, err := store.AddFiles([]string{"/Users/demo/Downloads/a.pdf", "/Users/demo/Downloads/b.png"})
	if err != nil || !added || first.Kind != KindFiles || len(first.Files) != 2 {
		t.Fatalf("AddFiles first = (%+v, %v, %v)", first, added, err)
	}
	if _, _, err := store.AddText("middle note"); err != nil {
		t.Fatal(err)
	}
	// Copying the same batch of files (even in reversed order) deduplicates and promotes to top.
	promoted, added, err := store.AddFiles([]string{"/Users/demo/Downloads/b.png", "/Users/demo/Downloads/a.pdf"})
	if err != nil || !added || promoted.ID != first.ID {
		t.Fatalf("expected dedup promotion: promoted=%+v first=%+v err=%v", promoted, first, err)
	}

	// Reload from disk to verify persistence across restarts.
	reopened, err := Open(dir, 200)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	items := reopened.Items()
	if len(items) != 2 || items[0].Kind != KindFiles || len(items[0].Files) != 2 {
		t.Fatalf("reopened items = %+v", items)
	}

	// Category filtering and filename/path search.
	if got := FilterByKind(items, KindFiles, "a.pdf"); len(got) != 1 || got[0].ID != first.ID {
		t.Fatalf("FilterByKind files by name = %+v", got)
	}
	if got := FilterByKind(items, KindFiles, "downloads"); len(got) != 1 {
		t.Fatalf("FilterByKind files by path = %+v", got)
	}
	if got := FilterByKind(items, KindText, "a.pdf"); len(got) != 0 {
		t.Fatalf("FilterByKind text should exclude file items: %+v", got)
	}
	if got := FilterByKind(items, KindText, "middle"); len(got) != 1 || got[0].Text != "middle note" {
		t.Fatalf("FilterByKind text = %+v", got)
	}
}
