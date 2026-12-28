package removebg

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"atools/internal/feature"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestPreviewAndExport(t *testing.T) {
	raw, err := os.ReadFile("../../icons/imgcompress.png")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "photo.png")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	var copied, saved []byte
	var filename string
	tool := New(Options{
		PickFile:  func(done func([]string, error)) { done([]string{path}, nil) },
		CopyImage: func(data []byte) error { copied = data; return nil },
		SaveFile: func(name string, data []byte, done func(string, error)) {
			filename, saved = name, data
			done(name, nil)
		},
	})
	tool.process = func(data []byte) ([]byte, []byte, error) { return data, raw, nil }
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{}) }, 660, 300)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
	}
	wait := func() {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) {
			tt.Frame()
			if tt.HasText("原图") && tt.HasText("透明 PNG") {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatal(tt.Texts())
	}
	click("选择图片…")
	wait()
	click("复制")
	click("另存为…")
	click("保存副本")
	if !bytes.Equal(raw, copied) || !bytes.Equal(raw, saved) || filename != "photo-cutout.png" {
		t.Fatal("incorrect PNG export")
	}
	file, err := os.ReadFile(filepath.Join(filepath.Dir(path), filename))
	if err != nil || !bytes.Equal(file, raw) {
		t.Fatal("incorrect copy")
	}
	tt.DropFiles(ui.Point{X: 100, Y: 100}, path, path)
	tt.Frame()
	if !tt.HasText("请一次选择一张图片") {
		t.Fatal(tt.Texts())
	}
	tt.DropFiles(ui.Point{X: 100, Y: 100}, path)
	wait()
	data, err := transfer.FileData(path)
	if err != nil {
		t.Fatal(err)
	}
	tt.SetClipboardData(data)
	click("粘贴")
	wait()
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatal(tt.Untracked(), tt.StaticEffects())
	}
}

func TestCloseDropsLateCutoutCallback(t *testing.T) {
	raw, err := os.ReadFile("../../icons/imgcompress.png")
	if err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	done := make(chan struct{})
	tool := New(Options{})
	tool.process = func(data []byte) ([]byte, []byte, error) {
		defer close(done)
		started <- struct{}{}
		<-release
		return data, raw, nil
	}
	input := feature.InputPayload{Kind: feature.InputImage, ImageData: raw}
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{InitialInput: &input}) }, 660, 300)
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("process did not start")
	}
	tt.Close()
	close(release)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("process did not finish")
	}
}
