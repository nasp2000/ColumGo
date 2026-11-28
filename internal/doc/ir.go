// SPDX-License-Identifier: MIT

// Package doc describes printable documents as a layout model and renders
// that model to PDF.
//
// The same model is used by the interface to draw the preview, so what the
// user sees is what comes out of the printer. Coordinates are millimetres
// with the origin at the top-left corner of the page.
package doc

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
)

// A4 is the default page, in millimetres.
var A4 = Page{WidthMM: 210, HeightMM: 297}

// Page is the printed sheet.
type Page struct {
	WidthMM  float64
	HeightMM float64
}

// Color is an opaque RGB colour.
type Color struct{ R, G, B uint8 }

// Hex builds a colour from "#rrggbb" or "#rgb".
func Hex(s string) (Color, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return Color{}, fmt.Errorf("doc: invalid colour %q", s)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return Color{}, fmt.Errorf("doc: invalid colour %q: %w", s, err)
	}
	return Color{R: uint8(v >> 16), G: uint8(v >> 8 & 0xff), B: uint8(v & 0xff)}, nil
}

// MustHex is Hex for constants.
func MustHex(s string) Color {
	c, err := Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// Font selects one of the embedded typefaces.
type Font int

const (
	// Sans is the regular text face.
	Sans Font = iota
	// SansBold is the bold face, used for ring numbers and headings.
	SansBold
	// Serif is the serif face, used for titles.
	Serif
)

// Align is the horizontal alignment of a text block.
type Align int

const (
	// AlignLeft is the default.
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// VAlign is the vertical alignment of a text block.
type VAlign int

const (
	VAlignTop VAlign = iota
	VAlignMiddle
	VAlignBottom
)

// Document is a page and the elements drawn on it.
type Document struct {
	Page     Page
	Elements []Element
}

// Element is anything that can be drawn on a page.
type Element interface{ element() }

// Rect draws a filled and/or stroked rectangle.
type Rect struct {
	X, Y, W, H  float64
	Fill        *Color
	Stroke      *Color
	StrokeWidth float64
}

// Text draws one or more lines inside a box.
type Text struct {
	X, Y, W, H float64
	Align      Align
	VAlign     VAlign
	Padding    float64
	Lines      []TextLine
}

// TextLine is a run of text with a single style.
type TextLine struct {
	Text  string
	Font  Font
	Size  float64
	Color Color
	Space float64 // extra space above the line, in millimetres
	Wrap  bool
}

// Line draws a straight segment, used for the pedigree connectors.
type Line struct {
	X1, Y1, X2, Y2 float64
	Width          float64
	Color          Color
}

// Image places a picture inside a box, scaled to fit.
type Image struct {
	X, Y, W, H float64
	Img        image.Image
}

func (Rect) element()  {}
func (Text) element()  {}
func (Line) element()  {}
func (Image) element() {}

// Add appends elements, ignoring zero-sized boxes.
func (d *Document) Add(elements ...Element) {
	for _, e := range elements {
		if e == nil {
			continue
		}
		switch v := e.(type) {
		case Rect:
			if v.W <= 0 || v.H <= 0 {
				continue
			}
		case Text:
			if v.W <= 0 || v.H <= 0 || len(v.Lines) == 0 {
				continue
			}
		case Image:
			if v.W <= 0 || v.H <= 0 || v.Img == nil {
				continue
			}
		}
		d.Elements = append(d.Elements, e)
	}
}

// textWidth estimates the height of a text block, in millimetres.
func (t Text) height() float64 {
	h := 0.0
	for _, ln := range t.Lines {
		h += ln.Size*0.3528*1.25 + ln.Space
	}
	return h
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
