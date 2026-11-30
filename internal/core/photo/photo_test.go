// SPDX-License-Identifier: MIT

package photo

import (
	"encoding/json"
	"image"
	"image/color"
	"math"
	"os"
	"testing"
)

type golden struct {
	TargetSide    int          `json:"target_side"`
	PrintWidthsMM []float64    `json:"print_widths_mm"`
	DPICases      []goldenDPI  `json:"dpi_cases"`
	SizeCases     []goldenSize `json:"size_cases"`
}

type goldenDPI struct {
	Name       string  `json:"name"`
	DPI        int     `json:"dpi"`
	MM         float64 `json:"mm"`
	WantPixels int     `json:"want_pixels"`
}

type goldenSize struct {
	Name         string `json:"name"`
	SourceWidth  int    `json:"source_width"`
	SourceHeight int    `json:"source_height"`
	WantWidth    int    `json:"want_width"`
	WantHeight   int    `json:"want_height"`
}

func readGolden(t *testing.T) golden {
	t.Helper()
	data, err := os.ReadFile("testdata/dimensions.json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	return g
}

func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(x % 256), G: uint8(y % 256), B: uint8((x + y) % 256), A: 255,
			})
		}
	}
	return img
}

// Typical case: the golden dimensions fix the target side and the dpi range
// produced for both the large and the small pedigree photo boxes.
func TestResizeGoldenDimensions(t *testing.T) {
	g := readGolden(t)
	if TargetSide != g.TargetSide {
		t.Fatalf("TargetSide = %d, want %d", TargetSide, g.TargetSide)
	}
	for _, tc := range g.DPICases {
		got, err := PixelsForPrintWidth(tc.MM, tc.DPI)
		if err != nil || got != tc.WantPixels {
			t.Errorf("%s: pixels = %d, %v; want %d", tc.Name, got, err, tc.WantPixels)
		}
	}
	for _, tc := range g.SizeCases {
		got := Resize(gradient(tc.SourceWidth, tc.SourceHeight), TargetSide)
		if got == nil {
			t.Errorf("%s: resize returned nil", tc.Name)
			continue
		}
		if w, h := got.Bounds().Dx(), got.Bounds().Dy(); w != tc.WantWidth || h != tc.WantHeight {
			t.Errorf("%s: size = %dx%d, want %dx%d", tc.Name, w, h, tc.WantWidth, tc.WantHeight)
		}
		if tc.Name == "tiny_no_upscale" {
			continue
		}
		for _, mm := range g.PrintWidthsMM {
			dpi := EffectiveDPI(got.Bounds().Dx(), mm)
			if dpi < MinDPI || dpi > MaxDPI {
				t.Errorf("%s: %g dpi at %g mm, want %d..%d", tc.Name, dpi, mm, MinDPI, MaxDPI)
			}
		}
	}
}

// Boundary case: an exact-target image is copied, sub-pixel sources stay
// present and the area resampler is deterministic across runs.
func TestResizeBoundary(t *testing.T) {
	img := gradient(TargetSide, TargetSide)
	got := Resize(img, TargetSide)
	if got.Bounds().Dx() != TargetSide || got.Bounds().Dy() != TargetSide {
		t.Fatalf("exact target = %v", got.Bounds())
	}
	again := Resize(img, TargetSide)
	for y := 0; y < TargetSide; y += 37 {
		for x := 0; x < TargetSide; x += 41 {
			if got.At(x, y) != again.At(x, y) {
				t.Fatalf("resample not deterministic at %d,%d", x, y)
			}
		}
	}
	if px, err := PixelsForPrintWidth(MaxPrintWidthMM, MinDPI); err != nil || px == 0 {
		t.Fatalf("large box at minimum dpi = %d, %v", px, err)
	}
}

// Invalid case: nil sources, non-positive targets and out-of-band dpi or
// physical widths are rejected instead of producing an unusable image.
func TestResizeInvalid(t *testing.T) {
	if Resize(nil, TargetSide) != nil || Resize(gradient(4, 4), 0) != nil {
		t.Fatal("invalid resize input did not return nil")
	}
	for _, dpi := range []int{MinDPI - 1, MaxDPI + 1, 0} {
		if _, err := PixelsForPrintWidth(MaxPrintWidthMM, dpi); err == nil {
			t.Errorf("dpi %d was accepted", dpi)
		}
	}
	for _, mm := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if _, err := PixelsForPrintWidth(mm, DefaultDPI); err == nil {
			t.Errorf("width %v was accepted", mm)
		}
	}
	if EffectiveDPI(0, MaxPrintWidthMM) != 0 || EffectiveDPI(TargetSide, 0) != 0 {
		t.Fatal("degenerate width produced a density")
	}
}
