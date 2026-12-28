//go:build darwin

package ocr

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func TestVisionInvalidAndBlankInputsDarwin(t *testing.T) {
	if !loadVision() {
		t.Skip("macOS Vision unavailable")
	}
	if _, err := Recognize(nil); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("nil input err = %v, want %v", err, ErrInvalidImage)
	}
	if _, err := Recognize([]byte("not-an-image")); !errors.Is(err, ErrInvalidImage) {
		t.Fatalf("corrupt input err = %v, want %v", err, ErrInvalidImage)
	}

	blank := image.NewNRGBA(image.Rect(0, 0, 120, 80))
	for y := range 80 {
		for x := range 120 {
			blank.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, blank); err != nil {
		t.Fatal(err)
	}
	if _, err := Recognize(buf.Bytes()); !errors.Is(err, ErrNoText) {
		t.Fatalf("blank image err = %v, want %v", err, ErrNoText)
	}
}

func TestVisionRecognizesEnglishAndChineseDarwin(t *testing.T) {
	if !loadVision() {
		t.Skip("macOS Vision unavailable")
	}

	pngBytes := renderTestTextPNG(t, []string{
		"ATools OCR 2026",
		"你好世界文字识别",
	})
	if len(pngBytes) == 0 {
		t.Skip("unable to render synthetic text image in this environment")
	}

	got, err := Recognize(pngBytes)
	if err != nil {
		t.Fatalf("Recognize failed: %v", err)
	}
	if !strings.Contains(got, "ATools") || !strings.Contains(got, "2026") {
		t.Fatalf("expected English text in OCR result, got %q", got)
	}
	if !strings.Contains(got, "你好世界") || !strings.Contains(got, "文字识别") {
		t.Fatalf("expected Simplified Chinese text in OCR result, got %q", got)
	}
}

// renderTestTextPNG draws high-contrast black text on a white canvas using
// CoreGraphics + CoreText (headless, zero cgo) and encodes it as PNG.
func renderTestTextPNG(t *testing.T, lines []string) []byte {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	cgLib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	ctLib, err := purego.Dlopen("/System/Library/Frameworks/CoreText.framework/CoreText", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}
	cfLib, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return nil
	}

	var (
		cgColorSpaceCreateDeviceRGB func() uintptr
		cgColorSpaceRelease         func(uintptr)
		cgBitmapContextCreate       func(data unsafe.Pointer, width, height, bitsPerComp, bytesPerRow uintptr, space uintptr, bitmapInfo uint32) uintptr
		cgContextRelease            func(uintptr)
		cgContextSetRGBFillColor    func(ctx uintptr, r, g, b, a float64)
		cgContextFillRect           func(ctx uintptr, x, y, w, h float64)
		cgContextSetTextPosition    func(ctx uintptr, x, y float64)
		ctFontCreateWithName        func(name objc.ID, size float64, matrix uintptr) uintptr
		ctLineCreateWithAttrStr     func(attrStr objc.ID) uintptr
		ctLineDraw                  func(line, ctx uintptr)
		cfRelease                   func(uintptr)
	)
	purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cgLib, "CGColorSpaceCreateDeviceRGB")
	purego.RegisterLibFunc(&cgColorSpaceRelease, cgLib, "CGColorSpaceRelease")
	purego.RegisterLibFunc(&cgBitmapContextCreate, cgLib, "CGBitmapContextCreate")
	purego.RegisterLibFunc(&cgContextRelease, cgLib, "CGContextRelease")
	purego.RegisterLibFunc(&cgContextSetRGBFillColor, cgLib, "CGContextSetRGBFillColor")
	purego.RegisterLibFunc(&cgContextFillRect, cgLib, "CGContextFillRect")
	purego.RegisterLibFunc(&cgContextSetTextPosition, cgLib, "CGContextSetTextPosition")
	purego.RegisterLibFunc(&ctFontCreateWithName, ctLib, "CTFontCreateWithName")
	purego.RegisterLibFunc(&ctLineCreateWithAttrStr, ctLib, "CTLineCreateWithAttributedString")
	purego.RegisterLibFunc(&ctLineDraw, ctLib, "CTLineDraw")
	purego.RegisterLibFunc(&cfRelease, cfLib, "CFRelease")

	pool := send(class("NSAutoreleasePool"), "new")
	defer send(pool, "drain")

	const (
		width  = 800
		height = 260
		// kCGImageAlphaPremultipliedLast (1) | kCGBitmapByteOrder32Big (0) -> RGBA bytes
		bitmapInfo = 1
	)
	pix := make([]byte, width*height*4)
	space := cgColorSpaceCreateDeviceRGB()
	if space == 0 {
		return nil
	}
	defer cgColorSpaceRelease(space)

	ctx := cgBitmapContextCreate(unsafe.Pointer(unsafe.SliceData(pix)), width, height, 8, width*4, space, bitmapInfo)
	if ctx == 0 {
		return nil
	}
	defer cgContextRelease(ctx)

	// Fill opaque white background.
	cgContextSetRGBFillColor(ctx, 1, 1, 1, 1)
	cgContextFillRect(ctx, 0, 0, width, height)

	fontName := send(class("NSString"), "stringWithUTF8String:", "PingFangSC-Regular")
	font := ctFontCreateWithName(fontName, 44, 0)
	if font == 0 {
		return nil
	}
	defer cfRelease(font)

	fontAttrKey := send(class("NSString"), "stringWithUTF8String:", "NSFont")
	attrs := send(class("NSDictionary"), "dictionaryWithObject:forKey:", objc.ID(font), fontAttrKey)

	// Draw black text lines from top to bottom (CoreGraphics origin is bottom-left).
	cgContextSetRGBFillColor(ctx, 0, 0, 0, 1)
	for i, lineText := range lines {
		nsText := send(class("NSString"), "stringWithUTF8String:", lineText)
		attrStr := send(send(class("NSAttributedString"), "alloc"), "initWithString:attributes:", nsText, attrs)
		ctLine := ctLineCreateWithAttrStr(attrStr)
		send(attrStr, "release")
		if ctLine == 0 {
			continue
		}
		y := float64(height) - 85.0 - float64(i)*88.0
		cgContextSetTextPosition(ctx, 40, y)
		ctLineDraw(ctLine, ctx)
		cfRelease(ctLine)
	}
	runtime.KeepAlive(pix)

	img := &image.NRGBA{
		Pix:    pix,
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
