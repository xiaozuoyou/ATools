package removebg

import (
	"bytes"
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
