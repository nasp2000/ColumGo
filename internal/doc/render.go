// SPDX-License-Identifier: MIT

package doc

import (
	"bytes"
	"fmt"
	"math"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/signintech/gopdf"
)

// RenderPDF draws the document on an A4 sheet and returns the PDF bytes.
func RenderPDF(d *Document) ([]byte, error) {
	if d == nil || len(d.Elements) == 0 {
		return nil, fmt.Errorf("doc: empty document")
	}
	pdf := gopdf.GoPdf{}
	pdf.Start(gopdf.Config{PageSize: *gopdf.PageSizeA4, Unit: gopdf.UnitMM})
	pdf.AddPage()
	if err := registerFonts(&pdf); err != nil {
		return nil, err
	}
	for _, el := range d.Elements {
		if err := drawElement(&pdf, el); err != nil {
			return nil, err
		}
	}
	return pdf.GetBytesPdfReturnErr()
}

func registerFonts(pdf *gopdf.GoPdf) error {
	fonts := []struct{ name, file string }{
		{"sans", "DejaVuSans.ttf"},
		{"sans-bold", "DejaVuSans-Bold.ttf"},
		{"serif", "DejaVuSerif.ttf"},
	}
	for _, f := range fonts {
		if err := pdf.AddTTFFontByReader(f.name, bytes.NewReader(assets.MustFont(f.file))); err != nil {
			return fmt.Errorf("doc: loading font %s: %w", f.file, err)
		}
	}
	return nil
}

func fontName(f Font) string {
	switch f {
	case SansBold:
		return "sans-bold"
	case Serif:
		return "serif"
	default:
		return "sans"
	}
}

func drawElement(pdf *gopdf.GoPdf, el Element) error {
	switch e := el.(type) {
	case Rect:
		return drawRect(pdf, e)
	case Text:
		return drawText(pdf, e)
	case Line:
		return drawLine(pdf, e)
	case Image:
		return drawImage(pdf, e)
	default:
		return fmt.Errorf("doc: unsupported element %T", el)
	}
}

func drawRect(pdf *gopdf.GoPdf, r Rect) error {
	style := ""
	if r.Fill != nil {
		pdf.SetFillColor(r.Fill.R, r.Fill.G, r.Fill.B)
		style += "F"
	}
	if r.Stroke != nil {
		pdf.SetStrokeColor(r.Stroke.R, r.Stroke.G, r.Stroke.B)
		pdf.SetLineWidth(math.Max(r.StrokeWidth, 0.1))
		style += "D"
	}
	if style == "" {
		return nil
	}
	pdf.RectFromUpperLeftWithStyle(r.X, r.Y, r.W, r.H, style)
	return nil
}

func drawText(pdf *gopdf.GoPdf, t Text) error {
	inner := t.W - 2*t.Padding
	if inner <= 0 {
		return nil
	}
	y := t.Y + t.Padding
	switch t.VAlign {
	case VAlignMiddle:
		y = t.Y + (t.H-t.height())/2
	case VAlignBottom:
		y = t.Y + t.H - t.Padding - t.height()
	}
	x := t.X + t.Padding
	for _, ln := range t.Lines {
		size := ln.Size
		if size <= 0 {
			size = 7
		}
		if err := pdf.SetFont(fontName(ln.Font), "", size); err != nil {
			return fmt.Errorf("doc: setting font: %w", err)
		}
		pdf.SetTextColor(ln.Color.R, ln.Color.G, ln.Color.B)

		lines := []string{ln.Text}
		if ln.Wrap {
			wrapped, err := pdf.SplitTextWithWordWrap(ln.Text, inner)
			if err != nil {
				return fmt.Errorf("doc: wrapping text: %w", err)
			}
			if len(wrapped) > 0 {
				lines = wrapped
			}
		}
		lineH := size * 0.3528 * 1.22
		y += ln.Space
		for _, s := range lines {
			if s == "" {
				y += lineH
				continue
			}
			pdf.SetXY(x, y)
			if err := pdf.CellWithOption(&gopdf.Rect{W: inner, H: lineH}, s, gopdf.CellOption{Align: alignOf(t.Align)}); err != nil {
				return fmt.Errorf("doc: drawing text: %w", err)
			}
			y += lineH
		}
	}
	return nil
}

func drawLine(pdf *gopdf.GoPdf, l Line) error {
	width := l.Width
	if width <= 0 {
		width = 0.2
	}
	pdf.SetLineWidth(width)
	pdf.SetStrokeColor(l.Color.R, l.Color.G, l.Color.B)
	pdf.Line(l.X1, l.Y1, l.X2, l.Y2)
	return nil
}

// drawImage shrinks each photo to the density needed by its printed box and
// embeds it as JPEG, keeping print quality while keeping flyers and large
// pedigrees compact.
func drawImage(pdf *gopdf.GoPdf, im Image) error {
	if im.Img == nil {
		return nil
	}
	if target, err := photo.PixelsForPrintWidth(maxFloat(im.W, im.H), photo.DefaultDPI); err == nil && target > 0 {
		bounds := im.Img.Bounds()
		if bounds.Dx() > target || bounds.Dy() > target {
			im.Img = photo.Resize(im.Img, target)
		}
	}
	return pdf.ImageFromWithOption(im.Img, gopdf.ImageFromOption{
		Format: "jpeg",
		X:      im.X,
		Y:      im.Y,
		Rect:   &gopdf.Rect{W: im.W, H: im.H},
	})
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func alignOf(a Align) int {
	switch a {
	case AlignCenter:
		return gopdf.Center
	case AlignRight:
		return gopdf.Right
	default:
		return gopdf.Left
	}
}
