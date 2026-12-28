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
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{}) }, 680, 460)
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
				t.Fatalf("missing %q, got %v", label, tt.Texts())
			}
			time.Sleep(10 * time.Millisecond)
			tt.Frame()
		}
	}
	edit := func(a11y, value string) {
		t.Helper()
		if err := tt.Focus(a11y); err != nil {
			t.Fatalf("focus %s: %v", a11y, err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(value)
		tt.Frame()
	}

	click("选择图片")
	wait("test.png")
	if !tt.HasText("20×10") || tt.HasText("10×5") { // default fixed pixel size
		t.Fatalf("badges missing: %v", tt.Texts())
	}

	// Fixed-pixel mode with ratio lock and no-upscale switch (default mode).
	edit("宽度输入", "16")
	wait("16×8")
	edit("高度输入", "4")
	wait("8×4")
	click("保持宽高比")
	edit("宽度输入", "12")
	wait("12×4")
	click("保持宽高比")
	wait("12×6")
	click("小图不放大")
	edit("宽度输入", "100")
	tt.Frame()
	click("小图不放大")
	edit("宽度输入", "10")
	wait("10×5")

	// Percent mode: preset radios and custom percentage share one signal.
	click("按百分比")
	wait("10×5")
	click("缩放至 75%")
	wait("15×8")
	edit("百分比输入", "60")
	wait("12×6")
	click("按像素")
	wait("10×5")
	click("按百分比")
	wait("12×6")

	click("缩放至 50%")
	wait("10×5")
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
	tt.DropFiles(ui.Point{X: 150, Y: 150}, path)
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
	tt := ui.NewTester(func() { tool.RenderView(feature.ViewHost{InitialInput: &initial}) }, 680, 460)
	defer tt.Close()
	deadline := time.Now().Add(3 * time.Second)
	for !tt.HasText("2 张图片") {
		if time.Now().After(deadline) {
			t.Fatalf("batch load timed out: %v", tt.Texts())
		}
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("1 张无法读取") || !tt.HasText("a.png") || !tt.HasText("b.png") {
		t.Fatalf("unexpected texts: %v", tt.Texts())
	}
	if len(tt.Untracked()) != 0 || len(tt.StaticEffects()) != 0 {
		t.Fatalf("%v %v", tt.Untracked(), tt.StaticEffects())
	}
}
