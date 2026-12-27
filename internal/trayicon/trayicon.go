// Package trayicon renders ATools' menu bar icon from the V3 logo geometry.
//
// The app icon is a squircle badge with a two-leg "A" glyph (see
// design/brand/logo/logo-v3.svg). The menu bar needs a template image instead:
// black ink plus an alpha channel, which macOS tints to match the bar. The
// glyph is therefore cut out of the badge rather than painted in colour, and
// the right leg keeps a half tone so the logo's blue leg still reads.
package trayicon

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// Logo V3 geometry, in the logo's 1024×1024 design space.
const (
	logoSize   = 1024.0
	logoCenter = logoSize / 2

	// Squircle badge behind the glyph in the app icon (superellipse exponent).
	badgeExp = 5.0

	// Glyph: two round-capped legs meeting at the apex, plus a crossbar.
	apexX, apexY = 512.0, 300.0
	leftFootX    = 352.0
	rightFootX   = 672.0
	footY        = 730.0
	legWidth     = 84.0

	barX1, barX2, barY = 432.0, 592.0, 600.0
	barWidth           = 76.0
)

// supersample is the anti-aliasing sample count per axis.
const supersample = 8

// options describes one rendering. Start from defaults and adjust.
type options struct {
	size        int     // output edge in pixels
	badgeRadius float64 // squircle radius in pixels
	glyphScale  float64 // glyph scale relative to the logo proportions
	strokeBoost float64 // stroke width multiplier
	rightCut    float64 // 0..1, share of ink removed where the right leg is
}

func defaults(size int) options {
	return options{
		size:        size,
		badgeRadius: float64(size) * 14 / 32,
		glyphScale:  1.18,
		strokeBoost: 1.3,
		rightCut:    0.5,
	}
}

// PNG renders the menu bar template icon at size×size pixels.
func PNG(size int) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, render(defaults(size))); err != nil {
		return nil
	}
	return buf.Bytes()
}

func render(o options) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, o.size, o.size))
	step := 1.0 / supersample
	for y := 0; y < o.size; y++ {
		for x := 0; x < o.size; x++ {
			sum := 0.0
			for sy := 0; sy < supersample; sy++ {
				for sx := 0; sx < supersample; sx++ {
					sum += o.ink(float64(x)+(float64(sx)+0.5)*step, float64(y)+(float64(sy)+0.5)*step)
				}
			}
			alpha := sum / (supersample * supersample)
			if alpha <= 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{A: uint8(math.Round(alpha * 255))})
		}
	}
	return img
}

// ink reports how much ink covers the point (x, y), 0..1.
func (o options) ink(x, y float64) float64 {
	if !o.inBadge(x, y, o.badgeRadius) {
		return 0
	}
	// The logo paints the crossbar first, then the left leg, then the right
	// leg on top, so the right leg wins where strokes overlap.
	switch {
	case o.hitStroke(x, y, apexX, apexY, rightFootX, footY, legWidth):
		return 1 - o.rightCut
	case o.hitStroke(x, y, apexX, apexY, leftFootX, footY, legWidth),
		o.hitStroke(x, y, barX1, barY, barX2, barY, barWidth):
		return 0
	}
	return 1
}

func (o options) inBadge(x, y, radius float64) bool {
	if radius <= 0 {
		return false
	}
	c := float64(o.size) / 2
	dx := math.Abs(x-c) / radius
	dy := math.Abs(y-c) / radius
	return math.Pow(dx, badgeExp)+math.Pow(dy, badgeExp) <= 1
}

// hitStroke reports whether the point lies inside a round-capped stroke.
func (o options) hitStroke(x, y, x1, y1, x2, y2, width float64) bool {
	ax, ay := o.point(x1, y1)
	bx, by := o.point(x2, y2)
	half := width * o.scale() * o.strokeBoost / 2

	dx, dy := bx-ax, by-ay
	t := ((x-ax)*dx + (y-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(x-(ax+t*dx), y-(ay+t*dy)) <= half
}

func (o options) scale() float64 {
	return float64(o.size) / logoSize * o.glyphScale
}

// point maps a logo coordinate to the output canvas, scaled about the centre.
func (o options) point(logoX, logoY float64) (float64, float64) {
	s := o.scale()
	c := float64(o.size) / 2
	return c + (logoX-logoCenter)*s, c + (logoY-logoCenter)*s
}
