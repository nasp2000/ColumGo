// SPDX-License-Identifier: MIT

// Package photo holds the pure image geometry used by photo imports. It has no
// filesystem, database or window dependencies: callers decode bytes, ask this
// package for the target size and re-encode the result.
package photo

import (
	"errors"
	"image"
	"image/color"
	"math"
)

// The pedigree draws a square photo in the box left by each ancestor slot.
// The smallest box that still draws a photo is 18.625 mm (generation 3 of a
// four-generation A4 tree); the largest is 26 mm. One stored side therefore
// lands inside the required 200-300 dpi band for every box that uses it.
const (
	MinDPI          = 200
	MaxDPI          = 300
	DefaultDPI      = MaxDPI
	MinPrintWidthMM = 18.625
	MaxPrintWidthMM = 26.0

	// TargetSide is floor(76 * DefaultDPI / 25.4) = 897 px: the 76 mm flyer
	// box at 300 dpi. Documents shrink only the copy they print at their own
	// box size, so the stored master keeps print quality without weighing
	// down the PDF or decoding every photo at once in the gallery.
	TargetSide = 897

	// JPEGQuality is fixed so a stored photo stays deterministic and compact
	// while keeping enough detail for A4 printing and on-screen inspection.
	JPEGQuality = 85

	// Import caps stop a tiny compressed file from expanding into a huge
	// decoded bitmap on the heap. 40 MP still accepts current phone and
	// camera photos while keeping decoding bounded.
	MaxImportSide   = 12000
	MaxImportPixels = int64(40_000_000)
)

// ErrInvalid is returned when a print width or DPI value cannot describe a
// target size. It carries no language: callers map it to a catalogue key.
var ErrInvalid = errors.New("photo: invalid target")

// ValidImportDimensions reports whether a decoded image header is small enough
// to allocate safely. It is checked before image.Decode reads pixel data.
func ValidImportDimensions(width, height int) bool {
	if width <= 0 || height <= 0 || width > MaxImportSide || height > MaxImportSide {
		return false
	}
	return int64(width)*int64(height) <= MaxImportPixels
}

// ValidDPI reports whether dpi is inside the documented 200-300 dpi band.
func ValidDPI(dpi int) bool { return dpi >= MinDPI && dpi <= MaxDPI }

// PixelsForPrintWidth converts a physical print width to pixels at dpi. The
// result is rounded up so the image never prints below the requested density.
func PixelsForPrintWidth(mm float64, dpi int) (int, error) {
	if mm <= 0 || math.IsNaN(mm) || math.IsInf(mm, 0) || !ValidDPI(dpi) {
		return 0, ErrInvalid
	}
	return int(math.Ceil(mm * float64(dpi) / 25.4)), nil
}

// EffectiveDPI is the density obtained when pixels are printed at mm width.
// A non-positive width has no density and yields zero.
func EffectiveDPI(pixels int, mm float64) float64 {
	if pixels <= 0 || mm <= 0 || math.IsNaN(mm) || math.IsInf(mm, 0) {
		return 0
	}
	return float64(pixels) * 25.4 / mm
}

// Resize covers a square of side target with src, centre-cropping when the
// aspect ratio differs. The pedigree draws every photo in a square box, so a
// square result keeps both printed axes inside the same dpi band. Small images
// are copied without upscaling. A nil source or non-positive target returns nil.
// Each destination pixel is the area average of the source pixels it covers,
// which is deterministic and keeps fine detail better than nearest neighbour.
func Resize(src image.Image, target int) *image.RGBA {
	if src == nil || target <= 0 {
		return nil
	}
	bounds := src.Bounds()
	sw, sh := bounds.Dx(), bounds.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}
	scale := 1.0
	if sw >= target || sh >= target {
		scale = math.Max(float64(target)/float64(sw), float64(target)/float64(sh))
	}
	dw, dh := sw, sh
	if scale != 1 {
		dw, dh = target, target
	}
	offsetX := (float64(sw)*scale - float64(dw)) / 2
	offsetY := (float64(sh)*scale - float64(dh)) / 2
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		y0 := int(math.Floor((offsetY + float64(y)) / scale))
		y1 := int(math.Ceil((offsetY + float64(y+1)) / scale))
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < dw; x++ {
			x0 := int(math.Floor((offsetX + float64(x)) / scale))
			x1 := int(math.Ceil((offsetX + float64(x+1)) / scale))
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, count uint64
			for sy := y0; sy < y1 && sy < sh; sy++ {
				if sy < 0 {
					continue
				}
				for sx := x0; sx < x1 && sx < sw; sx++ {
					if sx < 0 {
						continue
					}
					pr, pg, pb, pa := src.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					r += uint64(pr)
					g += uint64(pg)
					b += uint64(pb)
					a += uint64(pa)
					count++
				}
			}
			if count == 0 {
				continue
			}
			dst.Set(x, y, color.RGBA64{
				R: uint16(r / count), G: uint16(g / count),
				B: uint16(b / count), A: uint16(a / count),
			})
		}
	}
	return dst
}
