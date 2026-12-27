package clipboard

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"

	"atools/internal/history"
)

type fakeSystem struct {
	formats   []transfer.Format
	available []string
	files     []string
	text      string
	img       []byte
	flushed   int
}

func (f *fakeSystem) Formats() []transfer.Format    { return f.formats }
func (f *fakeSystem) AvailableFormats() []string    { return f.available }
func (f *fakeSystem) ReadFiles() ([]string, error)  { return slices.Clone(f.files), nil }
func (f *fakeSystem) ReadImage() []byte             { return f.img }
func (f *fakeSystem) ReadText() string              { return f.text }
func (f *fakeSystem) WriteText(text string) {
	f.text = text
	f.img = nil
	f.files = nil
	f.formats = []transfer.Format{transfer.Text}
	f.available = []string{"public.utf8-plain-text"}
}
func (f *fakeSystem) WriteImage(pngData []byte) error {
	f.img = bytes.Clone(pngData)
	f.text = ""
	f.files = nil
	f.formats = []transfer.Format{transfer.PNG}
	f.available = []string{"public.png"}
	return nil
}
func (f *fakeSystem) WriteFiles(paths ...string) error {
	f.files = slices.Clone(paths)
	f.img = nil
	f.text = ""
	f.formats = []transfer.Format{transfer.FileList}
	f.available = []string{"public.file-url"}
	return nil
}
func (f *fakeSystem) Flush() error {
	f.flushed++
	return nil
}

func testPNG(t *testing.T, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	img.SetNRGBA(0, 0, c)
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestWriteBackSuppressesSelfWriteLoopForTextAndImage(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	itemText, _, err := store.AddText("older-text")
	if err != nil {
		t.Fatal(err)
	}
	pngData := testPNG(t, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	itemImg, _, err := store.AddImage(pngData)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.AddText("newest-text"); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	sys := &fakeSystem{}
	updates := 0
	coord := NewCoordinator(sys, store, func([]history.Item) { updates++ })
	coord.now = func() time.Time { return now }

	// Write back older text; repeated change notifications within window must be ignored.
	if err := coord.WriteBack(itemText); err != nil {
		t.Fatalf("WriteBack text: %v", err)
	}
	if sys.text != "older-text" || sys.flushed != 1 {
		t.Fatalf("clipboard state = (%q, flushed=%d)", sys.text, sys.flushed)
	}
	if changed, err := coord.HandleChange(); err != nil || changed {
		t.Fatalf("first self-write HandleChange = (%v, %v), want (false, nil)", changed, err)
	}
	if changed, err := coord.HandleChange(); err != nil || changed {
		t.Fatalf("second self-write HandleChange = (%v, %v), want (false, nil)", changed, err)
	}
	if updates != 0 {
		t.Fatalf("updates = %d, want 0", updates)
	}
	// Order must stay unchanged because self-write was ignored.
	if got := store.Items()[0].Text; got != "newest-text" {
		t.Fatalf("top item = %q, want newest-text", got)
	}

	// Copying a DIFFERENT text right away must still be recorded.
	sys.WriteText("fresh-external-copy")
	if changed, err := coord.HandleChange(); err != nil || !changed {
		t.Fatalf("external copy HandleChange = (%v, %v), want (true, nil)", changed, err)
	}
	if got := store.Items()[0].Text; got != "fresh-external-copy" || updates != 1 {
		t.Fatalf("top item = %q, updates = %d", got, updates)
	}

	// Write back image; self-write must be ignored.
	if err := coord.WriteBack(itemImg); err != nil {
		t.Fatalf("WriteBack image: %v", err)
	}
	if changed, err := coord.HandleChange(); err != nil || changed {
		t.Fatalf("image self-write HandleChange = (%v, %v), want (false, nil)", changed, err)
	}

	// After the suppression window expires, explicitly copying the same image records/promotes it.
	now = now.Add(3 * time.Second)
	if changed, err := coord.HandleChange(); err != nil || !changed {
		t.Fatalf("post-window copy HandleChange = (%v, %v), want (true, nil)", changed, err)
	}
	if got := store.Items()[0].ID; got != itemImg.ID {
		t.Fatalf("top item ID = %q, want %q", got, itemImg.ID)
	}
}

func TestHandleChangeSkipsConcealedAndFileListIcons(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	sys := &fakeSystem{}
	coord := NewCoordinator(sys, store, nil)

	// Password manager concealed text should be ignored.
	sys.text = "super-secret-password"
	sys.formats = []transfer.Format{transfer.Text}
	sys.available = []string{"public.utf8-plain-text", "org.nspasteboard.ConcealedType"}
	if changed, err := coord.HandleChange(); err != nil || changed {
		t.Fatalf("concealed entry should be ignored: changed=%v err=%v", changed, err)
	}

	// File list with icon PNG + filename text should record text, not the file icon PNG.
	sys.img = testPNG(t, color.NRGBA{B: 255, A: 255})
	sys.text = "report.pdf"
	sys.formats = []transfer.Format{transfer.FileList, transfer.PNG, transfer.Text}
	sys.available = []string{"public.file-url", "public.tiff", "public.utf8-plain-text"}
	if changed, err := coord.HandleChange(); err != nil || !changed {
		t.Fatalf("file list text fallback failed: changed=%v err=%v", changed, err)
	}
	items := store.Items()
	if len(items) != 1 || items[0].Kind != history.KindText || items[0].Text != "report.pdf" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestHandleChangeAndWriteBackFilesWithSelfWriteSuppression(t *testing.T) {
	store, err := history.Open(t.TempDir(), 200)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	sys := &fakeSystem{}
	updates := 0
	coord := NewCoordinator(sys, store, func([]history.Item) { updates++ })
	coord.now = func() time.Time { return now }

	// Finder copies an image file + pdf (macOS also supplies icon PNG and filename text).
	// It must be classified as KindFiles, not KindImage or KindText.
	sys.files = []string{"/Users/demo/Desktop/photo.png", "/Users/demo/Desktop/spec.pdf"}
	sys.img = testPNG(t, color.NRGBA{R: 255, A: 255})
	sys.text = "photo.png\nspec.pdf"
	sys.formats = []transfer.Format{transfer.FileList, transfer.PNG, transfer.Text}
	sys.available = []string{"public.file-url", "public.tiff", "public.utf8-plain-text"}

	if changed, err := coord.HandleChange(); err != nil || !changed {
		t.Fatalf("file copy HandleChange = (%v, %v), want (true, nil)", changed, err)
	}
	items := store.Items()
	if len(items) != 1 || items[0].Kind != history.KindFiles || len(items[0].Files) != 2 {
		t.Fatalf("expected 1 file-list item, got %+v", items)
	}
	fileItem := items[0]

	// Add a newer text entry so we can verify WriteBack does not reorder history.
	if _, _, err := store.AddText("newer"); err != nil {
		t.Fatal(err)
	}

	if err := coord.WriteBack(fileItem); err != nil {
		t.Fatalf("WriteBack files: %v", err)
	}
	if !slices.Equal(sys.files, fileItem.Files) {
		t.Fatalf("written files = %v, want %v", sys.files, fileItem.Files)
	}
	if changed, err := coord.HandleChange(); err != nil || changed {
		t.Fatalf("self-write files should be suppressed: changed=%v err=%v", changed, err)
	}
	if store.Items()[0].Text != "newer" || updates != 1 {
		t.Fatalf("order or updates mutated by self-write: top=%+v updates=%d", store.Items()[0], updates)
	}
}
