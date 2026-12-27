package removebg

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"atools/internal/feature"
)

func TestMarketAndContext(t *testing.T) {
	registry := feature.NewRegistry()
	registry.Register(New(Options{}))
	photo, err := os.ReadFile("../../icons/imgcompress.png")
	if err != nil {
		t.Fatal(err)
	}
	input := feature.InputPayload{Kind: feature.InputImage, ImageData: photo}
	if len(registry.SearchContext(input, nil)) != 0 {
		t.Fatal("disabled tool suggested")
	}
	enabled := []string{"removebg"}
	for _, keyword := range []string{"去除背景", "抠图", "removebg", "bg"} {
		if len(registry.Search("", keyword, enabled)) != 1 {
			t.Errorf("missing %s", keyword)
		}
	}
	results := registry.SearchContext(input, enabled)
	if len(results) != 1 || results[0].Kind != feature.ResultEnter || results[0].Payload == nil || !bytes.Equal(results[0].Payload.ImageData, input.ImageData) {
		t.Fatalf("missing photo: %+v", results)
	}
	input.Images = make([]feature.ImageAttachment, 2)
	if len(registry.SearchContext(input, enabled)) != 0 {
		t.Fatal("unexpected batch suggestion")
	}
}

func TestSaveDoesNotOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo-cutout.png")
	if err := saveCopy(path, []byte("first")); err != nil {
		t.Fatal(err)
	}
	if err := saveCopy(path, []byte("second")); err == nil {
		t.Fatal("overwrite")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "first" {
		t.Fatal(err, string(data))
	}
}

func TestPrepareErrorPathsAndDefaultName(t *testing.T) {
	raw, err := os.ReadFile("../../icons/imgcompress.png")
	if err != nil {
		t.Fatal(err)
	}
	tool := New(Options{})

	// Missing source path.
	if _, err := tool.prepare(feature.ImageAttachment{SourcePath: filepath.Join(t.TempDir(), "missing.png")}); err == nil || err.Error() != "读取图片失败" {
		t.Fatalf("missing path err = %v", err)
	}
	// Unsupported/corrupt image data.
	if _, err := tool.prepare(feature.ImageAttachment{Data: []byte("GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;")}); err == nil || err.Error() != "请选择 PNG 或 JPEG 图片" {
		t.Fatalf("gif err = %v", err)
	}
	// Cutout engine error propagates.
	tool.process = func([]byte) ([]byte, []byte, error) {
		return nil, nil, errors.New("未识别到主体")
	}
	if _, err := tool.prepare(feature.ImageAttachment{Data: raw}); err == nil || err.Error() != "未识别到主体" {
		t.Fatalf("process err = %v", err)
	}
	// Corrupt preview outputs surface distinct errors.
	tool.process = func([]byte) ([]byte, []byte, error) { return []byte("bad"), raw, nil }
	if _, err := tool.prepare(feature.ImageAttachment{Data: raw}); err == nil || err.Error() != "原图预览失败" {
		t.Fatalf("bad original preview err = %v", err)
	}
	tool.process = func(in []byte) ([]byte, []byte, error) { return in, []byte("bad"), nil }
	if _, err := tool.prepare(feature.ImageAttachment{Data: raw}); err == nil || err.Error() != "结果预览失败" {
		t.Fatalf("bad result preview err = %v", err)
	}
	// Unnamed clipboard image gets default output name.
	tool.process = func(in []byte) ([]byte, []byte, error) { return in, raw, nil }
	out, err := tool.prepare(feature.ImageAttachment{Data: raw})
	if err != nil || out.name != "image-cutout.png" || out.dir != "" {
		t.Fatalf("unnamed clipboard prepare = (%+v, %v)", out, err)
	}
}
