package imgresizefeature

import (
	"bytes"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/feature"
	compress "atools/internal/feature/imgcompress"
)

func TestContext(t *testing.T) {
	reg := feature.NewRegistry()
	tool := New(compress.Options{})
	reg.Register(tool)
	input := feature.InputPayload{Kind: feature.InputImage, Images: []feature.ImageAttachment{sample(t, false), sample(t, true)}}
	if len(reg.SearchInput("", input, "", nil)) != 0 {
		t.Fatal("disabled suggestion")
	}
	got := reg.SearchInput("", input, "", []string{FeatureID})
	if len(got) != 1 || len(got[0].Payload.Attachments()) != 2 || len(tool.Meta().IconPNG) == 0 {
		t.Fatal(got)
	}
}

func TestResizeView(t *testing.T) {
	dir := t.TempDir()
	att := sample(t, false)
	path := filepath.Join(dir, "test.png")
	if err := os.WriteFile(path, att.Data, 0600); err != nil {
		t.Fatal(err)
	}
	var copied []byte
	tool := New(compress.Options{CopyImage: func(data []byte) error { copied = data; return nil }, PickFiles: func(done func([]string, error)) { done([]string{path}, nil) }, PickDirectory: func(done func(string, error)) { done(dir, nil) }})
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{}) }, 680, 300)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v %v", label, err, tt.Texts())
		}
		tt.Frame()
	}
	wait := func(label string) {
		t.Helper()
		deadline := time.Now().Add(3 * time.Second)
		for !tt.HasText(label) {
			if time.Now().After(deadline) {
				t.Fatal(label, tt.Texts())
			}
			time.Sleep(time.Millisecond)
			tt.Frame()
		}
	}
	click("选择图片")
	wait("20×10 → 20×10")
	edit := func(label, value string) {
		t.Helper()
		if err := tt.Focus(label + "输入"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(value)
		tt.Frame()
	}
	edit("高", "8")
	wait("20×10 → 16×8")
	click("锁定比例")
	edit("宽", "13")
	wait("20×10 → 13×8")
	edit("缩放", "75")
	wait("20×10 → 15×8")
	click("50%")
	wait("20×10 → 10×5")
	click("复制 test.png")
	wait("已复制")
	cfg, err := png.DecodeConfig(bytes.NewReader(copied))
	if err != nil || cfg.Width != 10 || cfg.Height != 5 {
		t.Fatal(cfg, err)
	}
	click("另存到…")
	wait("已保存 1 张")
	if _, err := os.Stat(filepath.Join(dir, "test-resized.png")); err != nil {
		t.Fatal(err)
	}
	click("覆盖原图")
	click("取消")
	if raw, _ := os.ReadFile(path); !bytes.Equal(raw, att.Data) {
		t.Fatal("overwrote without confirmation")
	}
	click("覆盖原图")
	click("确认覆盖")
	wait("已覆盖 1 张")
	if raw, _ := os.ReadFile(path); !bytes.Equal(raw, copied) {
		t.Fatal("incorrect overwrite")
	}
	click("清空")
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, att.Data))))
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Frame()
	wait("剪贴板图片.png")
	tt.DropFiles(ui.Point{X: 300, Y: 162}, path)
	tt.Frame()
	wait("2 张图片")
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("%v %v", tt.Untracked(), tt.StaticEffects())
	}
}

func TestResizeViewConcurrentBatchLoadAndClose(t *testing.T) {
	dir := t.TempDir()
	att := sample(t, false)
	p1 := filepath.Join(dir, "a.png")
	p2 := filepath.Join(dir, "b.png")
	bad := filepath.Join(dir, "broken.png")
	for p, data := range map[string][]byte{p1: att.Data, p2: att.Data, bad: []byte("not-an-image")} {
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	tool := New(compress.Options{})
	initial := feature.InputPayload{
		Kind: feature.InputImage,
		Images: []feature.ImageAttachment{
			{Name: "a.png", SourcePath: p1},
			{Name: "broken.png", SourcePath: bad},
			{Name: "b.png", SourcePath: p2},
		},
	}
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{InitialInput: &initial}) }, 680, 300)
	deadline := time.Now().Add(3 * time.Second)
	for !tt.HasText("2 张图片") {
		if time.Now().After(deadline) {
			t.Fatalf("batch load timed out: %v", tt.Texts())
		}
		time.Sleep(time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("1 张无法读取或尺寸过大") || !tt.HasText("a.png") || !tt.HasText("b.png") {
		t.Fatalf("unexpected texts: %v", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("%v %v", tt.Untracked(), tt.StaticEffects())
	}
	tt.Close()
}
