package imgcompressfeature

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestExtractToolsFromFS(t *testing.T) {
	mockFS := fstest.MapFS{
		"tools/darwin-arm64/pngquant":        {Data: []byte("fake-pngquant-bin")},
		"tools/darwin-arm64/cjpeg":           {Data: []byte("fake-cjpeg-bin")},
		"tools/darwin-arm64/libpng16.16.lib": {Data: []byte("fake-lib")},
	}
	primary := t.TempDir()
	fallback := t.TempDir()

	tp, err := extractToolsFromFS(mockFS, "tools/darwin-arm64", primary, fallback)
	if err != nil {
		t.Fatalf("extractToolsFromFS failed: %v", err)
	}
	if !strings.HasPrefix(tp.pngquant, primary) || !strings.HasPrefix(tp.cjpeg, primary) {
		t.Fatalf("expected tools in primary cache dir, got %+v", tp)
	}
	for _, p := range []string{tp.pngquant, tp.cjpeg} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("expected executable permission on %s, mode=%v", p, info.Mode())
		}
	}

	// Second extraction reuses existing files without error.
	tp2, err := extractToolsFromFS(mockFS, "tools/darwin-arm64", primary, fallback)
	if err != nil || tp2 != tp {
		t.Fatalf("second extract = (%+v, %v), want %+v", tp2, err, tp)
	}

	// Unwritable primary path (regular file instead of dir) falls back to fallbackBase.
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tpFallback, err := extractToolsFromFS(mockFS, "tools/darwin-arm64", blocker, fallback)
	if err != nil {
		t.Fatalf("fallback extract failed: %v", err)
	}
	if !strings.HasPrefix(tpFallback.pngquant, fallback) {
		t.Fatalf("expected fallback dir %s, got %s", fallback, tpFallback.pngquant)
	}
}

func TestImgCompressHelperProcess(t *testing.T) {
	mode := os.Getenv("ATOOLS_TEST_IMGCOMPRESS_HELPER")
	if mode == "" {
		return
	}
	stdin, err := io.ReadAll(os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read stdin: %v", err)
		os.Exit(2)
	}
	switch mode {
	case "pngquant-shrink":
		img := image.NewNRGBA(image.Rect(0, 0, 12, 8))
		var out bytes.Buffer
		_ = png.Encode(&out, img)
		_, _ = os.Stdout.Write(out.Bytes())
		os.Exit(0)
	case "pngquant-larger":
		_, _ = os.Stdout.Write(stdin)
		_, _ = os.Stdout.Write(bytes.Repeat([]byte{0}, 128))
		os.Exit(0)
	case "pngquant-98":
		os.Exit(98)
	case "pngquant-99":
		os.Exit(99)
	case "pngquant-err":
		fmt.Fprint(os.Stderr, "corrupt png stream")
		os.Exit(1)
	case "cjpeg-shrink":
		// Verify EXIF-6 rotated JPEG arrived as decoded PNG with swapped dimensions.
		img, format, err := image.Decode(bytes.NewReader(stdin))
		if err != nil {
			fmt.Fprintf(os.Stderr, "decode stdin: %v", err)
			os.Exit(3)
		}
		if format != "png" {
			fmt.Fprintf(os.Stderr, "expected rotated PNG stdin, got %s", format)
			os.Exit(4)
		}
		var out bytes.Buffer
		if err := jpeg.Encode(&out, img, &jpeg.Options{Quality: 40}); err != nil {
			fmt.Fprintf(os.Stderr, "encode jpeg: %v", err)
			os.Exit(5)
		}
		_, _ = os.Stdout.Write(out.Bytes())
		os.Exit(0)
	case "cjpeg-err":
		fmt.Fprint(os.Stderr, "cjpeg boom")
		os.Exit(1)
	default:
		os.Exit(2)
	}
}

func TestOptimizeImageWithStubToolsCrossPlatform(t *testing.T) {
	origResolve := resolveToolsFunc
	origExec := execCommand
	t.Cleanup(func() {
		resolveToolsFunc = origResolve
		execCommand = origExec
	})

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	helperMode := ""
	resolveToolsFunc = func() (toolPaths, error) {
		return toolPaths{pngquant: "stub-pngquant", cjpeg: "stub-cjpeg"}, nil
	}
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestImgCompressHelperProcess$")
		cmd.Env = append(os.Environ(), "ATOOLS_TEST_IMGCOMPRESS_HELPER="+helperMode)
		return cmd
	}

	rawPNG := makeRichColorPNG(t, 120, 80, true)

	// 1) pngquant returns smaller PNG -> StatusCompressed.
	helperMode = "pngquant-shrink"
	res, err := OptimizeImage(rawPNG)
	if err != nil || res.Status != StatusCompressed || res.Engine != "pngquant" || res.OutBytes >= res.OrigBytes || res.Width != 12 || res.Height != 8 {
		t.Fatalf("pngquant-shrink: res=%+v err=%v", res, err)
	}

	// 2) pngquant exit 98 & 99 -> graceful StatusUnchanged, original bytes preserved.
	for _, mode := range []string{"pngquant-98", "pngquant-99"} {
		helperMode = mode
		res, err := OptimizeImage(rawPNG)
		if err != nil || res.Status != StatusUnchanged || !bytes.Equal(res.Data, rawPNG) {
			t.Fatalf("%s: res=%+v err=%v", mode, res, err)
		}
	}

	// 3) pngquant output larger than input -> StatusUnchanged.
	helperMode = "pngquant-larger"
	res, err = OptimizeImage(rawPNG)
	if err != nil || res.Status != StatusUnchanged || !bytes.Equal(res.Data, rawPNG) {
		t.Fatalf("pngquant-larger: res=%+v err=%v", res, err)
	}

	// 4) pngquant error -> StatusFailed with stderr message.
	helperMode = "pngquant-err"
	res, err = OptimizeImage(rawPNG)
	if err == nil || res.Status != StatusFailed || !strings.Contains(err.Error(), "corrupt png stream") {
		t.Fatalf("pngquant-err: res=%+v err=%v", res, err)
	}

	// 5) mozjpeg with EXIF Orientation=6 rotates into PNG before invoking cjpeg and returns swapped bounds.
	rawJPG := makeRichColorJPEGWithExif(t, 120, 80, 96, 6, 2048)
	helperMode = "cjpeg-shrink"
	res, err = OptimizeImage(rawJPG)
	if err != nil || res.Status != StatusCompressed || res.Engine != "mozjpeg" || res.Width != 80 || res.Height != 120 || res.OutBytes >= res.OrigBytes {
		t.Fatalf("cjpeg-shrink: res=%+v err=%v", res, err)
	}

	// 6) mozjpeg error -> StatusFailed with stderr message.
	helperMode = "cjpeg-err"
	res, err = OptimizeImage(rawJPG)
	if err == nil || res.Status != StatusFailed || !strings.Contains(err.Error(), "cjpeg boom") {
		t.Fatalf("cjpeg-err: res=%+v err=%v", res, err)
	}

	// 7) Pre-canceled context cancels external execution cleanly.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	helperMode = "pngquant-shrink"
	if res, err := optimizeImage(ctx, rawPNG); err == nil || res.Status != StatusFailed {
		t.Fatalf("canceled optimizeImage: res=%+v err=%v", res, err)
	}
}
