// SPDX-License-Identifier: MIT

package doc

import (
	"fmt"
	"image"
	"image/color"
	stddraw "image/draw"
	"math"
	"strings"
	"sync"

	"github.com/nasp2000/columgo/assets"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// RenderImage draws the same layout model used by RenderPDF onto an in-memory
// RGBA page. scale is pixels per millimetre. It lets the interface show what
// the printed flyer or pedigree looks like without parsing the PDF back.
func RenderImage(d *Document, scale float64) (*image.RGBA, error) {
	if d == nil || len(d.Elements) == 0 {
		return nil, fmt.Errorf("doc: empty document")
	}
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return nil, fmt.Errorf("doc: invalid preview scale %g", scale)
	}
	page := d.Page
	if page.WidthMM <= 0 || page.HeightMM <= 0 {
		page = A4
	}
	width := int(math.Round(page.WidthMM * scale))
	height := int(math.Round(page.HeightMM * scale))
	if width < 1 || height < 1 || width > 4000 || height > 4000 {
		return nil, fmt.Errorf("doc: preview page size outside limits")
	}
	rawFonts, err := loadRasterFonts()
	if err != nil {
		return nil, err
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	stddraw.Draw(img, img.Bounds(), image.NewUniform(color.White), image.Point{}, stddraw.Src)
	faces := map[rasterFaceKey]font.Face{}
	defer func() {
		for _, face := range faces {
			_ = face.Close()
		}
	}()
	faceFor := func(name Font, size float64) (font.Face, error) {
		px := size * 0.3528 * scale
		if px < 1 {
			px = 1
		}
		key := rasterFaceKey{name: name, px: math.Round(px*100) / 100}
		if face, ok := faces[key]; ok {
			return face, nil
		}
		parsed := rawFonts.sans
		switch name {
		case SansBold:
			parsed = rawFonts.bold
		case Serif:
			parsed = rawFonts.serif
		}
		face, err := opentype.NewFace(parsed, &opentype.FaceOptions{
			Size: key.px, DPI: 72, Hinting: font.HintingNone,
		})
		if err != nil {
			return nil, err
		}
		faces[key] = face
		return face, nil
	}
	for _, el := range d.Elements {
		switch e := el.(type) {
		case Rect:
			drawRasterRect(img, e, scale)
		case Line:
			drawRasterLine(img, e, scale)
		case Image:
			if e.Img != nil {
				r := image.Rect(
					int(math.Round(e.X*scale)), int(math.Round(e.Y*scale)),
					int(math.Round((e.X+e.W)*scale)), int(math.Round((e.Y+e.H)*scale)),
				)
				if !r.Empty() {
					xdraw.CatmullRom.Scale(img, r, e.Img, e.Img.Bounds(), stddraw.Over, nil)
				}
			}
		case Text:
			if err := drawRasterText(img, e, scale, faceFor); err != nil {
				return nil, err
			}
		}
	}
	return img, nil
}

type rasterFaceKey struct {
	name Font
	px   float64
}

type rasterFonts struct {
	sans  *opentype.Font
	bold  *opentype.Font
	serif *opentype.Font
}

var (
	rasterFontOnce sync.Once
	rasterFontsVal *rasterFonts
	rasterFontErr  error
)

func loadRasterFonts() (*rasterFonts, error) {
	rasterFontOnce.Do(func() {
		parse := func(name string) (*opentype.Font, error) {
			return opentype.Parse(assets.MustFont(name))
		}
		sans, err := parse("DejaVuSans.ttf")
		if err != nil {
			rasterFontErr = err
			return
		}
		bold, err := parse("DejaVuSans-Bold.ttf")
		if err != nil {
			rasterFontErr = err
			return
		}
		serif, err := parse("DejaVuSerif.ttf")
		if err != nil {
			rasterFontErr = err
			return
		}
		rasterFontsVal = &rasterFonts{sans: sans, bold: bold, serif: serif}
	})
	return rasterFontsVal, rasterFontErr
}

func docColor(c Color) color.RGBA {
	return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
}

func fillRasterRect(img *image.RGBA, x, y, w, h float64, c Color) {
	r := image.Rect(
		int(math.Round(x)), int(math.Round(y)),
		int(math.Round(x+w)), int(math.Round(y+h)),
	).Intersect(img.Bounds())
	if r.Empty() {
		return
	}
	stddraw.Draw(img, r, image.NewUniform(docColor(c)), image.Point{}, stddraw.Over)
}

func drawRasterRect(img *image.RGBA, e Rect, scale float64) {
	if e.Fill != nil {
		fillRasterRect(img, e.X*scale, e.Y*scale, e.W*scale, e.H*scale, *e.Fill)
	}
	if e.Stroke != nil {
		width := math.Max(e.StrokeWidth, 0.1) * scale
		x := e.X * scale
		y := e.Y * scale
		w := e.W * scale
		h := e.H * scale
		drawRasterStroke(img, x, y, x+w, y, width, *e.Stroke)
		drawRasterStroke(img, x, y+h, x+w, y+h, width, *e.Stroke)
		drawRasterStroke(img, x, y, x, y+h, width, *e.Stroke)
		drawRasterStroke(img, x+w, y, x+w, y+h, width, *e.Stroke)
	}
}

func drawRasterLine(img *image.RGBA, e Line, scale float64) {
	width := math.Max(e.Width, 0.1) * scale
	color := e.Color
	if e.Width <= 0 {
		color = Color{R: 0, G: 0, B: 0}
	}
	drawRasterStroke(img, e.X1*scale, e.Y1*scale, e.X2*scale, e.Y2*scale, width, color)
}

func drawRasterStroke(img *image.RGBA, x1, y1, x2, y2, width float64, c Color) {
	if width < 1 {
		width = 1
	}
	color := docColor(c)
	radius := int(math.Floor(width / 2))
	if radius < 1 {
		radius = 1
	}
	dx, dy := x2-x1, y2-y1
	steps := int(math.Ceil(math.Hypot(dx, dy)))
	if steps < 1 {
		steps = 1
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		cx := int(math.Round(x1 + dx*t))
		cy := int(math.Round(y1 + dy*t))
		for yy := cy - radius; yy <= cy+radius; yy++ {
			if yy < 0 || yy >= img.Bounds().Dy() {
				continue
			}
			for xx := cx - radius; xx <= cx+radius; xx++ {
				if xx < 0 || xx >= img.Bounds().Dx() {
					continue
				}
				img.SetRGBA(xx, yy, color)
			}
		}
	}
}

func drawRasterText(img *image.RGBA, t Text, scale float64, faceFor func(Font, float64) (font.Face, error)) error {
	inner := t.W - 2*t.Padding
	if inner <= 0 {
		return nil
	}
	type preparedLine struct {
		text    string
		font    Font
		size    float64
		color   Color
		spaceMM float64
		lineH   float64
		innerPx float64
	}
	var prepared []preparedLine
	for _, ln := range t.Lines {
		size := ln.Size
		if size <= 0 {
			size = 7
		}
		face, err := faceFor(ln.Font, size)
		if err != nil {
			return err
		}
		lines := []string{ln.Text}
		if ln.Wrap {
			lines = wrapRasterText(face, ln.Text, inner*scale)
		}
		lineH := size * 0.3528 * 1.22
		for i, line := range lines {
			space := 0.0
			if i == 0 {
				space = ln.Space
			}
			prepared = append(prepared, preparedLine{
				text: line, font: ln.Font, size: size, color: ln.Color,
				spaceMM: space, lineH: lineH, innerPx: inner * scale,
			})
		}
	}
	yMM := t.Y + t.Padding
	switch t.VAlign {
	case VAlignMiddle:
		yMM = t.Y + (t.H-t.height())/2
	case VAlignBottom:
		yMM = t.Y + t.H - t.Padding - t.height()
	}
	xMM := t.X + t.Padding
	for _, pl := range prepared {
		yMM += pl.spaceMM
		if pl.text == "" {
			yMM += pl.lineH
			continue
		}
		face, err := faceFor(pl.font, pl.size)
		if err != nil {
			return err
		}
		widthPx := float64(font.MeasureString(face, pl.text).Ceil())
		offset := 0.0
		switch t.Align {
		case AlignCenter:
			offset = (pl.innerPx - widthPx) / 2
		case AlignRight:
			offset = pl.innerPx - widthPx
		}
		if offset < 0 {
			offset = 0
		}
		metrics := face.Metrics()
		ascent := float64(metrics.Ascent.Ceil())
		baseline := yMM*scale + ascent
		drawer := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(docColor(pl.color)),
			Face: face,
			Dot:  fixed.P(int(math.Round(xMM*scale+offset)), int(math.Round(baseline))),
		}
		drawer.DrawString(pl.text)
		yMM += pl.lineH
	}
	return nil
}

func wrapRasterText(face font.Face, text string, maxWidth float64) []string {
	if maxWidth <= 0 || text == "" {
		return []string{text}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{text}
	}
	var lines []string
	current := ""
	flush := func() {
		if current != "" {
			lines = append(lines, current)
			current = ""
		}
	}
	appendLong := func(word string) {
		parts := splitRasterWord(face, word, maxWidth)
		if len(parts) == 0 {
			return
		}
		lines = append(lines, parts[:len(parts)-1]...)
		current = parts[len(parts)-1]
	}
	for _, word := range words {
		candidate := word
		if current != "" {
			candidate = current + " " + word
		}
		if float64(font.MeasureString(face, candidate).Ceil()) <= maxWidth {
			current = candidate
			continue
		}
		if current != "" {
			flush()
		}
		if float64(font.MeasureString(face, word).Ceil()) <= maxWidth {
			current = word
		} else {
			appendLong(word)
		}
	}
	if current != "" || len(lines) == 0 {
		lines = append(lines, current)
	}
	return lines
}

func splitRasterWord(face font.Face, word string, maxWidth float64) []string {
	runes := []rune(word)
	if len(runes) == 0 {
		return []string{""}
	}
	var parts []string
	current := ""
	for _, r := range runes {
		candidate := current + string(r)
		if current != "" && float64(font.MeasureString(face, candidate).Ceil()) > maxWidth {
			parts = append(parts, current)
			current = string(r)
		} else {
			current = candidate
		}
	}
	if current != "" {
		parts = append(parts, current)
	}
	return parts
}
