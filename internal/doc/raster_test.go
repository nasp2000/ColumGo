// SPDX-License-Identifier: MIT

package doc

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func nonWhitePixels(img image.Image) int {
	count := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r < 0xffff || g < 0xffff || bl < 0xffff {
				count++
			}
		}
	}
	return count
}

// Typical case: the flyer layout renders onto an A4-sized RGBA page with the
// same header, photo, tree and text boxes as the PDF.
func TestRenderImageTypical(t *testing.T) {
	img, err := RenderImage(Flyer(demoFlyerInput()), 2)
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Bounds().Dx(); got != 420 {
		t.Fatalf("width = %d, want 420", got)
	}
	if got := img.Bounds().Dy(); got != 594 {
		t.Fatalf("height = %d, want 594", got)
	}
	if nonWhitePixels(img) < 1000 {
		t.Fatal("rendered flyer is blank")
	}
	// The accent rule under the header is 0.6 mm tall at 2 px/mm. Its known
	// blue must reach the raster instead of only the PDF writer.
	found := false
	b := img.Bounds()
	for y := b.Min.Y; y < 64 && !found; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if uint8(r>>8) < 60 && uint8(g>>8) < 110 && uint8(bl>>8) > 80 {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("accent header rule not drawn")
	}
}

// Limit case: a tiny coloured box and wrapped/accented text render without a
// real page size, and the smallest legal preview stays one pixel per side.
func TestRenderImageLimits(t *testing.T) {
	red := Color{R: 255, G: 0, B: 0}
	doc := &Document{Elements: []Element{
		Rect{X: 0, Y: 0, W: 100, H: 100, Fill: &red},
		Text{X: 10, Y: 10, W: 30, H: 60, Lines: []TextLine{{
			Text: "Coração comprido sem espaços", Font: Sans, Size: 6, Color: Color{},
			Wrap: true,
		}}},
	}}
	img, err := RenderImage(doc, 4)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 840 || img.Bounds().Dy() != 1188 {
		t.Fatalf("default A4 bounds = %v", img.Bounds())
	}
	r, g, b, _ := img.At(1, 1).RGBA()
	if uint8(r>>8) != 255 || uint8(g>>8) != 0 || uint8(b>>8) != 0 {
		t.Fatalf("filled box pixel = %d,%d,%d", r>>8, g>>8, b>>8)
	}

	one := &Document{Elements: []Element{Rect{X: 0, Y: 0, W: 1, H: 1, Fill: &Color{}}}}
	small, err := RenderImage(one, 1.0/210.0)
	if err != nil {
		t.Fatal(err)
	}
	if small.Bounds().Dx() != 1 || small.Bounds().Dy() != 1 {
		t.Fatalf("minimum preview bounds = %v", small.Bounds())
	}
}

// Invalid case: nil/empty documents and non-finite or oversized scales are
// rejected before allocating a page.
func TestRenderImageInvalid(t *testing.T) {
	valid := &Document{Elements: []Element{Rect{X: 0, Y: 0, W: 10, H: 10}}}
	cases := []struct {
		name  string
		doc   *Document
		scale float64
	}{
		{"nil", nil, 2},
		{"empty", &Document{}, 2},
		{"zero scale", valid, 0},
		{"negative", valid, -2},
		{"NaN", valid, math.NaN()},
		{"infinite", valid, math.Inf(1)},
		{"too large", valid, 100},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := RenderImage(tc.doc, tc.scale); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestRasterColorIsOpaque(t *testing.T) {
	if got := docColor(colorRGB(12, 34, 56)); got != (color.RGBA{R: 12, G: 34, B: 56, A: 255}) {
		t.Fatalf("colour = %+v", got)
	}
}

func colorRGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b} }
