// Command prep_icons normalizes generated icon images for internal/icons.
//
// Each source PNG is expected to have a transparent background. The tool finds the
// opaque content (alpha above a small threshold, so soft shadows are ignored), crops
// it, centers it on a square transparent canvas, and box-filter downscales it to the
// target size. Output file names are kept, so the result can be copied straight into
// internal/icons (see design/brand/README.md).
//
// Usage:
//
//	go run ./design/brand/prep_icons <srcDir> <outDir> [size=256] [ink=0.86]
package main

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// alphaFloor ignores faint shadow pixels when measuring the content box.
const alphaFloor = 24

func main() {
	if len(os.Args) < 3 {
		fmt.Println("usage: prep_icons <srcDir> <outDir> [size=256] [ink=0.86]")
		os.Exit(2)
	}
	srcDir, outDir := os.Args[1], os.Args[2]
	size := 256
	if len(os.Args) > 3 {
		size, _ = strconv.Atoi(os.Args[3])
	}
	ink := 0.86
	if len(os.Args) > 4 {
		ink, _ = strconv.ParseFloat(os.Args[4], 64)
	}
	if size <= 0 || ink <= 0 || ink > 1 {
		fmt.Println("size must be > 0 and ink must be in (0,1]")
		os.Exit(2)
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	entries, err := os.ReadDir(srcDir)
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".png") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	failed := 0
	for _, name := range names {
		src, err := loadNRGBA(filepath.Join(srcDir, name))
		if err != nil {
			fmt.Printf("%-14s 跳过：%v\n", name, err)
			failed++
			continue
		}
		box, ok := contentBox(src)
		if !ok {
			fmt.Printf("%-14s 跳过：没有透明背景（整张不透明），需先抠图\n", name)
			failed++
			continue
		}
		square := padSquare(src, box, ink)
		out := resize(square, size)
		dst := filepath.Join(outDir, name)
		if err := writePNG(dst, out); err != nil {
			fmt.Printf("%-14s 跳过：%v\n", name, err)
			failed++
			continue
		}
		fmt.Printf("%-14s 内容 %dx%d → %dx%d 透明方图\n", name,
			box.Dx(), box.Dy(), size, size)
	}
	if failed > 0 {
		fmt.Printf("有 %d 张未处理\n", failed)
		os.Exit(1)
	}
}

func loadNRGBA(path string) (*image.NRGBA, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return nil, err
	}
	b := img.Bounds()
	out := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(out, out.Bounds(), img, b.Min, draw.Src)
	return out, nil
}

// contentBox returns the bounding box of pixels that are visibly opaque.
func contentBox(img *image.NRGBA) (image.Rectangle, bool) {
	b := img.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[(y-b.Min.Y)*img.Stride:]
		for x := b.Min.X; x < b.Max.X; x++ {
			if row[(x-b.Min.X)*4+3] > alphaFloor {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return image.Rectangle{}, false
	}
	// A fully opaque image is not a transparent icon: refuse instead of boxing it.
	if minX == b.Min.X && minY == b.Min.Y && maxX == b.Max.X-1 && maxY == b.Max.Y-1 {
		if img.Pix[3] > alphaFloor && img.Pix[len(img.Pix)-1] > alphaFloor {
			return image.Rectangle{}, false
		}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}

// padSquare centers the content box on a transparent square canvas whose side makes
// the content's longer side occupy ink of the canvas.
func padSquare(img *image.NRGBA, box image.Rectangle, ink float64) *image.NRGBA {
	long := float64(max(box.Dx(), box.Dy()))
	side := int(math.Round(long / ink))
	if side < 1 {
		side = 1
	}
	out := image.NewNRGBA(image.Rect(0, 0, side, side))
	off := image.Pt((side-box.Dx())/2, (side-box.Dy())/2)
	dst := image.Rectangle{Min: off, Max: off.Add(box.Size())}
	draw.Draw(out, dst, img, box.Min, draw.Src)
	return out
}

// resize box-filters src down to size×size, averaging in premultiplied alpha so
// transparent edges do not pick up dark fringes.
func resize(src *image.NRGBA, size int) *image.NRGBA {
	sb := src.Bounds()
	if sb.Dx() == size && sb.Dy() == size {
		return src
	}
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	scaleX := float64(sb.Dx()) / float64(size)
	scaleY := float64(sb.Dy()) / float64(size)
	for y := 0; y < size; y++ {
		y0 := sb.Min.Y + int(float64(y)*scaleY)
		y1 := sb.Min.Y + int(math.Ceil(float64(y+1)*scaleY))
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > sb.Max.Y {
			y1 = sb.Max.Y
		}
		for x := 0; x < size; x++ {
			x0 := sb.Min.X + int(float64(x)*scaleX)
			x1 := sb.Min.X + int(math.Ceil(float64(x+1)*scaleX))
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > sb.Max.X {
				x1 = sb.Max.X
			}
			var r, g, b, a, n float64
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[(sy-sb.Min.Y)*src.Stride:]
				for sx := x0; sx < x1; sx++ {
					p := row[(sx-sb.Min.X)*4:]
					af := float64(p[3])
					r += float64(p[0]) * af
					g += float64(p[1]) * af
					b += float64(p[2]) * af
					a += af
					n++
				}
			}
			if n == 0 || a == 0 {
				continue
			}
			i := out.PixOffset(x, y)
			out.Pix[i] = clamp8(r / a)
			out.Pix[i+1] = clamp8(g / a)
			out.Pix[i+2] = clamp8(b / a)
			out.Pix[i+3] = clamp8(a / n)
		}
	}
	return out
}

func clamp8(v float64) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	default:
		return uint8(v + 0.5)
	}
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	return enc.Encode(f, img)
}
