//go:build darwin && arm64

package imgcompressfeature

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBundledToolsExtractedDarwinArm64(t *testing.T) {
	tp, err := resolveTools()
	if err != nil {
		t.Fatalf("resolveTools failed: %v", err)
	}
	if tp.pngquant == "" || tp.cjpeg == "" {
		t.Fatalf("missing bundled tool paths: %+v", tp)
	}
	for _, bin := range []string{tp.pngquant, tp.cjpeg} {
		info, err := os.Stat(bin)
		if err != nil {
			t.Fatalf("stat %s: %v", bin, err)
		}
		if info.Mode().Perm()&0o111 == 0 {
			t.Fatalf("bundled tool %s is not executable: mode=%v", bin, info.Mode())
		}
	}
	dir := filepath.Dir(tp.pngquant)
	for _, lib := range []string{"libjpeg.62.dylib", "libpng16.16.dylib", "liblcms2.2.dylib"} {
		if _, err := os.Stat(filepath.Join(dir, lib)); err != nil {
			t.Fatalf("missing bundled dylib %s: %v", lib, err)
		}
	}
}
