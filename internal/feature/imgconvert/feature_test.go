package imgconvertfeature

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"atools/internal/async"
	"atools/internal/feature"
)

func sample(t *testing.T) feature.ImageAttachment {
	t.Helper()
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	src.SetNRGBA(15, 7, color.NRGBA{R: 255, A: 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	return feature.ImageAttachment{Name: "photo.png", Data: buf.Bytes()}
}

func TestConvertBatch(t *testing.T) {
	for _, target := range []string{"png", "jpeg", "webp"} {
		t.Run(target, func(t *testing.T) {
			input := sample(t)
			items := convertBatch(context.Background(), []feature.ImageAttachment{input, {Name: "bad.jpg", Data: []byte("bad")}, input}, target)
			if len(items) != 3 || items[1].err == nil || len(items[1].output) != 0 || items[2].err != nil {
				t.Fatalf("batch did not isolate invalid input: %+v", items)
			}
			item := items[0]
			decoded, format, err := image.Decode(bytes.NewReader(item.output))
			if err != nil || format != target || item.format != "png" || item.Width != 16 || item.Height != 8 || decoded.Bounds() != image.Rect(0, 0, 16, 8) {
				t.Fatalf("%s: %v, %v", format, err, item.err)
			}
			red, green, blue, alpha := decoded.At(0, 0).RGBA()
			if target == "jpeg" {
				if min(red, green, blue) < 64000 {
					t.Fatal("transparent pixel not white")
				}
			} else if _, _, _, partial := decoded.At(15, 7).RGBA(); alpha != 0 || partial != 128*257 {
				t.Fatalf("alpha: %d, %d", alpha, partial)
			}
			again := convertBatch(context.Background(), []feature.ImageAttachment{{Data: item.output}}, "png")
			if again[0].err != nil || again[0].format != target {
				t.Fatal("round trip failed")
			}
		})
	}
}

func TestMarketContext(t *testing.T) {
	registry := feature.NewRegistry()
	registry.Register(New(Options{}))
	input := feature.InputPayload{Kind: feature.InputImage, Images: []feature.ImageAttachment{sample(t)}}
	if len(registry.Catalog(nil, "convert")) != 1 || len(registry.SearchContext(input, nil)) != 0 {
		t.Fatal("market or disabled state")
	}
	results := registry.SearchInput("", input, "", []string{FeatureID})
	if len(results) != 1 || results[0].Kind != feature.ResultEnter || len(results[0].Payload.Attachments()) != 1 {
		t.Fatalf("missing context result: %+v", results)
	}
}

func TestSaveBatch(t *testing.T) {
	dir := t.TempDir()
	input := sample(t)
	input.SourcePath = filepath.Join(dir, input.Name)
	existing := filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(existing, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	items := convertBatch(context.Background(), []feature.ImageAttachment{input, input}, "jpeg")
	if count, err := saveBatch(items, dir, false); count != 2 || err != nil {
		t.Fatal(count, err)
	}
	if data, _ := os.ReadFile(existing); string(data) != "original" {
		t.Fatal("save replaced existing file")
	}
	if files, _ := os.ReadDir(dir); len(files) != 3 {
		t.Fatal(files)
	}
	if count, err := saveBatch(items[:1], "", true); count != 1 || err != nil {
		t.Fatal(count, err)
	}
	if data, _ := os.ReadFile(existing); !bytes.Equal(data, items[0].output) {
		t.Fatal("overwrite failed")
	}
}

func TestView(t *testing.T) {
	input := sample(t)
	dir := t.TempDir()
	path := filepath.Join(dir, input.Name)
	if err := os.WriteFile(path, input.Data, 0600); err != nil {
		t.Fatal(err)
	}
	var copied, saved []byte
	var name string
	plugin := New(Options{
		CopyImage: func(raw []byte) error { copied = raw; return nil },
		SaveFile: func(filename string, raw []byte, done func(string, error)) {
			name = filename
			saved = raw
			done(filename, nil)
		},
		PickFiles:     func(done func([]string, error)) { done([]string{path}, nil) },
		PickDirectory: func(done func(string, error)) { done(dir, nil) },
	})
	tt := ui.NewTester(func() { plugin.RenderView(feature.ViewHost{}) }, 680, 380)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%v: %v", err, tt.Texts())
		}
		tt.Frame()
	}
	wait := func(label string) {
		t.Helper()
		for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
			tt.Frame()
			if tt.HasText(label) {
				return
			}
			time.Sleep(time.Millisecond * 5)
		}
		t.Fatalf("missing %s: %v", label, tt.Texts())
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, input.Data))))
	tt.Key(ui.Cmd, ui.KeyV)
	wait("已转换 1 张")
	click("WebP")
	wait("已转换 1 张")
	click("复制 剪贴板图片.png")
	click("另存为…")
	if _, err := png.Decode(bytes.NewReader(copied)); err != nil {
		t.Fatal(err)
	}
	if _, format, err := image.Decode(bytes.NewReader(saved)); err != nil || format != "webp" || name != "剪贴板图片.webp" {
		t.Fatalf("%s: %s %v", name, format, err)
	}
	click("清空")
	click("PNG")
	click("选择文件…")
	wait("已转换 1 张")
	click("覆盖同名文件")
	click("取消")
	click("覆盖同名文件")
	click("确认覆盖")
	wait("已保存 1 张")
	if !tt.DropFiles(ui.Point{X: 300, Y: 150}, path) {
		t.Fatal("drop failed")
	}
	wait("已转换 2 张")
	click("另存为…")
	wait("已保存 2 张")
	if issues := tt.Untracked(); len(issues) > 0 {
		t.Error(issues)
	}
	if issues := tt.StaticEffects(); len(issues) > 0 {
		t.Error(issues)
	}
}

func TestHEICInput(t *testing.T) {
	const tool = "/usr/bin/sips"
	if _, err := os.Stat(tool); err != nil {
		t.Skip("sips unavailable")
	}
	dst := filepath.Join(t.TempDir(), "photo.heic")
	if err := exec.Command(tool, "-s", "format", "heic", "../../icons/imgcompress.png", "--out", dst).Run(); err != nil {
		t.Skipf("HEIC fixture unavailable: %v", err)
	}
	items := convertBatch(context.Background(), []feature.ImageAttachment{{Name: "photo.heic", SourcePath: dst}}, "png")
	if items[0].err != nil || items[0].format != "heic" {
		t.Fatalf("HEIC failed: %v", items[0].err)
	}
	if _, err := png.Decode(bytes.NewReader(items[0].output)); err != nil {
		t.Fatal(err)
	}
}

func TestConvertBatchConcurrentOrderAndCancel(t *testing.T) {
	base := sample(t)
	inputs := []feature.ImageAttachment{
		{Name: "one.png", Data: base.Data},
		{Name: "bad.jpg", Data: []byte("corrupt")},
		{Name: "two.png", Data: base.Data},
		{Name: "three.png", Data: base.Data},
	}
	items := convertBatchWithPool(async.NewPool(2), t.Context(), inputs, "webp")
	if len(items) != 4 {
		t.Fatalf("len(items) = %d, want 4", len(items))
	}
	for idx, wantName := range []string{"one.webp", "", "two.webp", "three.webp"} {
		if idx == 1 {
			if items[idx].err == nil {
				t.Fatalf("expected error at index 1")
			}
			continue
		}
		if items[idx].err != nil || items[idx].name != wantName {
			t.Fatalf("item[%d] = (%q, %v), want %q", idx, items[idx].name, items[idx].err, wantName)
		}
	}

	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if got := convertBatchWithPool(async.NewPool(2), canceled, inputs, "png"); got != nil {
		t.Fatalf("canceled batch = %v, want nil", got)
	}
}

func TestImgConvertHelperProcess(t *testing.T) {
	mode := os.Getenv("ATOOLS_TEST_SIPS_HELPER")
	if mode == "" {
		return
	}
	if mode == "fail" {
		os.Exit(1)
	}
	outPath := os.Getenv("ATOOLS_TEST_SIPS_OUT")
	if outPath == "" {
		os.Exit(2)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 12, 10))
	img.SetNRGBA(1, 1, color.NRGBA{R: 10, G: 200, B: 50, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	if err := os.WriteFile(outPath, buf.Bytes(), 0600); err != nil {
		os.Exit(3)
	}
	os.Exit(0)
}

func TestDecodeHEICCrossPlatform(t *testing.T) {
	origPath := sipsPath
	origExec := execCommand
	t.Cleanup(func() {
		sipsPath = origPath
		execCommand = origExec
	})

	// 1) Missing sips binary reports unsupported system.
	sipsPath = filepath.Join(t.TempDir(), "missing-sips")
	items := convertBatch(t.Context(), []feature.ImageAttachment{{Name: "shot.heic", Data: []byte("fake")}}, "png")
	if len(items) != 1 || items[0].err == nil || items[0].err.Error() != "当前系统不支持 HEIC" {
		t.Fatalf("missing sips result = %+v", items)
	}

	// Create stub file so os.Stat(sipsPath) passes cross-platform.
	stub := filepath.Join(t.TempDir(), "sips")
	if err := os.WriteFile(stub, []byte("stub"), 0755); err != nil {
		t.Fatal(err)
	}
	sipsPath = stub
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// 2) Failing sips command returns decode error.
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestImgConvertHelperProcess$")
		cmd.Env = append(os.Environ(), "ATOOLS_TEST_SIPS_HELPER=fail")
		return cmd
	}
	items = convertBatch(t.Context(), []feature.ImageAttachment{{Name: "shot.heic", Data: []byte("fake")}}, "png")
	if len(items) != 1 || items[0].err == nil || items[0].err.Error() != "HEIC 解码失败，请检查文件或系统支持" {
		t.Fatalf("failing sips result = %+v", items)
	}

	// 3) Succeeding sips command converts HEIC to WebP cross-platform.
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		outPath := ""
		for i := range len(args) - 1 {
			if args[i] == "--out" {
				outPath = args[i+1]
			}
		}
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestImgConvertHelperProcess$")
		cmd.Env = append(os.Environ(), "ATOOLS_TEST_SIPS_HELPER=ok", "ATOOLS_TEST_SIPS_OUT="+outPath)
		return cmd
	}
	items = convertBatch(t.Context(), []feature.ImageAttachment{{Name: "shot.heic", Data: []byte("fake")}}, "webp")
	if len(items) != 1 || items[0].err != nil || items[0].format != "heic" || items[0].name != "shot.webp" || items[0].Width != 12 || items[0].Height != 10 {
		t.Fatalf("ok sips result = %+v", items)
	}
}
