// SPDX-License-Identifier: MIT

package doc

import (
	"encoding/json"
	"fmt"
	"image"
	"strings"
	"time"
)

// Individual is the data printed for one pigeon on a pedigree.
type Individual struct {
	Ring    string
	Name    string
	Strain  string
	Breeder string
	Note    string
	Sex     string // "M", "F" or ""
	Photo   image.Image
}

// Tree is a pigeon with its known ancestry.
type Tree struct {
	Self Individual
	Sire *Tree
	Dam  *Tree
}

// PedigreeInput is everything the pedigree document needs.
type PedigreeInput struct {
	Title         string
	Loft          string
	Contacts      []string
	Tree          *Tree
	Style         Style
	Generated     time.Time
	COI           float64 // 0..1, zero when not computed
	Completeness  float64 // 0..1, zero when not computed
	FooterInfo    []string
	BrandName     string
	BrandContacts string
	Logo          image.Image
}

// Style is the printable configuration loaded from a template.
type Style struct {
	Generations int
	Margin      float64
	BoxWidth    float64
	Gap         float64
	Padding     float64
	Rule        float64

	RingSize   float64
	NameSize   float64
	NoteSize   float64
	HeaderSize float64
	FooterSize float64

	Male   Color
	Female Color
	Text   Color
	Muted  Color
	Line   Color
	RuleC  Color

	ShowPhotos   bool
	ShowBreeder  bool
	MarkUnknown  bool
	ShowContacts bool
	ShowDate     bool
	ShowApp      bool
}

type templateFile struct {
	Generations int `json:"generations"`
	Page        struct {
		MarginMM float64 `json:"margin_mm"`
	} `json:"page"`
	Boxes struct {
		WidthMM   float64 `json:"width_mm"`
		GapMM     float64 `json:"gap_mm"`
		PaddingMM float64 `json:"padding_mm"`
		LineMM    float64 `json:"line_mm"`
	} `json:"boxes"`
	Fonts struct {
		RingSize   float64 `json:"ring_size"`
		NameSize   float64 `json:"name_size"`
		NoteSize   float64 `json:"note_size"`
		HeaderSize float64 `json:"header_size"`
		FooterSize float64 `json:"footer_size"`
	} `json:"fonts"`
	Colours struct {
		Male   string `json:"male"`
		Female string `json:"female"`
		Text   string `json:"text"`
		Muted  string `json:"muted"`
		Line   string `json:"line"`
		Rule   string `json:"rule"`
	} `json:"colours"`
	Footer struct {
		ShowContacts bool `json:"show_contacts"`
		ShowDate     bool `json:"show_date"`
		ShowApp      bool `json:"show_app"`
	} `json:"footer"`
	Options struct {
		ShowPhotos  bool `json:"show_photos"`
		ShowBreeder bool `json:"show_breeder"`
		MarkUnknown bool `json:"mark_unknown"`
	} `json:"options"`
}

// DefaultStyle is the style used when no template is available.
func DefaultStyle() Style {
	return Style{
		Generations:  4,
		Margin:       10,
		BoxWidth:     44,
		Gap:          4,
		Padding:      2,
		Rule:         0.25,
		RingSize:     7.5,
		NameSize:     6.5,
		NoteSize:     5.5,
		HeaderSize:   15,
		FooterSize:   6,
		Male:         MustHex("#1f4e79"),
		Female:       MustHex("#7a3651"),
		Text:         MustHex("#1b1b1b"),
		Muted:        MustHex("#6b6b6b"),
		Line:         MustHex("#5a5a5a"),
		RuleC:        MustHex("#c9c9c9"),
		ShowPhotos:   true,
		ShowBreeder:  true,
		MarkUnknown:  true,
		ShowContacts: true,
		ShowDate:     true,
		ShowApp:      true,
	}
}

// LoadStyle reads a template document.
func LoadStyle(raw []byte) (Style, error) {
	var f templateFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return Style{}, fmt.Errorf("doc: template is not valid JSON: %w", err)
	}
	s := DefaultStyle()
	if f.Generations > 0 {
		s.Generations = f.Generations
	}
	if f.Page.MarginMM > 0 {
		s.Margin = f.Page.MarginMM
	}
	if f.Boxes.WidthMM > 0 {
		s.BoxWidth = f.Boxes.WidthMM
	}
	if f.Boxes.GapMM > 0 {
		s.Gap = f.Boxes.GapMM
	}
	if f.Boxes.PaddingMM > 0 {
		s.Padding = f.Boxes.PaddingMM
	}
	if f.Boxes.LineMM > 0 {
		s.Rule = f.Boxes.LineMM
	}
	if f.Fonts.RingSize > 0 {
		s.RingSize = f.Fonts.RingSize
	}
	if f.Fonts.NameSize > 0 {
		s.NameSize = f.Fonts.NameSize
	}
	if f.Fonts.NoteSize > 0 {
		s.NoteSize = f.Fonts.NoteSize
	}
	if f.Fonts.HeaderSize > 0 {
		s.HeaderSize = f.Fonts.HeaderSize
	}
	if f.Fonts.FooterSize > 0 {
		s.FooterSize = f.Fonts.FooterSize
	}
	for _, c := range []struct {
		v   string
		dst *Color
	}{
		{f.Colours.Male, &s.Male},
		{f.Colours.Female, &s.Female},
		{f.Colours.Text, &s.Text},
		{f.Colours.Muted, &s.Muted},
		{f.Colours.Line, &s.Line},
		{f.Colours.Rule, &s.RuleC},
	} {
		if c.v == "" {
			continue
		}
		col, err := Hex(c.v)
		if err != nil {
			return Style{}, err
		}
		*c.dst = col
	}
	s.ShowContacts = f.Footer.ShowContacts
	s.ShowDate = f.Footer.ShowDate
	s.ShowApp = f.Footer.ShowApp
	s.ShowPhotos = f.Options.ShowPhotos
	s.ShowBreeder = f.Options.ShowBreeder
	s.MarkUnknown = f.Options.MarkUnknown
	return s, nil
}

// Rectangle returns the box of one ancestor slot.
//
// Generation g (0 = the subject) has 2^g slots, laid out in its own column.
func (s Style) Rectangle(g, slot int, area Rect) (x, y, w, h float64) {
	cols := s.Generations
	colW := (area.W - s.Gap*float64(cols-1)) / float64(cols)
	slots := 1 << g
	slotH := area.H / float64(slots)
	h = slotH - s.Gap
	if h > 30 {
		h = 30
	}
	x = area.X + float64(g)*(colW+s.Gap)
	y = area.Y + float64(slot)*slotH + (slotH-h)/2
	return x, y, colW, h
}

// Pedigree builds the printable document for a tree.
func Pedigree(in PedigreeInput) *Document {
	s := in.Style
	if s.Generations <= 0 {
		s.Generations = 4
	}
	if s.Margin <= 0 {
		s.Margin = 10
	}
	if s.Gap <= 0 {
		s.Gap = 4
	}
	if s.Padding <= 0 {
		s.Padding = 2
	}
	if s.RingSize <= 0 {
		s.RingSize = 7.5
	}
	if s.NameSize <= 0 {
		s.NameSize = 6.5
	}
	if s.NoteSize <= 0 {
		s.NoteSize = 5.5
	}
	if s.HeaderSize <= 0 {
		s.HeaderSize = 15
	}
	if s.FooterSize <= 0 {
		s.FooterSize = 6
	}

	d := &Document{Page: A4}
	m := s.Margin
	sheet := Rect{X: m, Y: m, W: d.Page.WidthMM - 2*m, H: d.Page.HeightMM - 2*m}

	headerH := 30.0
	footerH := 34.0
	area := Rect{X: sheet.X, Y: sheet.Y + headerH, W: sheet.W, H: sheet.H - headerH - footerH}

	line := s.Line
	if line == (Color{}) {
		line = s.Text
	}

	d.Add(Rect{X: sheet.X, Y: area.Y - 3, W: sheet.W, H: 0.4, Fill: &s.RuleC})
	d.Add(Rect{X: sheet.X, Y: area.Y + area.H + 2, W: sheet.W, H: 0.4, Fill: &s.RuleC})

	// Header: title at the top-left, subject at the top-right.
	title := in.Title
	if title == "" {
		title = "Pedigree"
	}
	headX, headW := sheet.X, sheet.W*0.62
	if in.Logo != nil {
		d.Add(Image{X: sheet.X, Y: sheet.Y + 2, W: 16, H: 16, Img: in.Logo})
		headX += 20
		headW -= 20
	}
	headLines := []TextLine{{Text: title, Font: SansBold, Size: s.HeaderSize, Color: s.Text}}
	sub := in.Loft
	if in.BrandName != "" {
		sub = in.BrandName
	}
	headLines = append(headLines, TextLine{Text: sub, Font: Sans, Size: s.NameSize + 1, Color: s.Muted, Space: 1})
	if in.BrandContacts != "" {
		headLines = append(headLines, TextLine{Text: in.BrandContacts, Font: Sans, Size: s.NoteSize + 1, Color: s.Muted})
	}
	d.Add(Text{
		X: headX, Y: sheet.Y, W: headW, H: headerH - 6,
		Align: AlignLeft, VAlign: VAlignMiddle, Lines: headLines,
	})

	if in.Tree != nil {
		subject := in.Tree.Self
		lines := []TextLine{
			{Text: subject.Ring, Font: SansBold, Size: s.RingSize + 1, Color: s.Text},
			{Text: subject.Name, Font: Sans, Size: s.NameSize + 1, Color: s.Muted, Space: 0.5},
		}
		d.Add(Text{
			X: sheet.X + sheet.W*0.62, Y: sheet.Y, W: sheet.W * 0.38, H: headerH - 6,
			Align: AlignRight, VAlign: VAlignMiddle,
			Lines: lines,
		})
	}

	if in.Tree != nil {
		placeTree(d, in.Tree, 0, 0, s, area, line)
	}

	// Footer: owner/loft, contacts, date, coefficient.
	fy := area.Y + area.H + 4
	var contactLines []TextLine
	for _, line := range in.FooterInfo {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		contactLines = append(contactLines, TextLine{
			Text: line, Font: SansBold, Size: s.FooterSize, Color: s.Text,
			Space: 0.4,
		})
	}
	if s.ShowContacts {
		for _, c := range in.Contacts {
			contactLines = append(contactLines, TextLine{
				Text: c, Font: Sans, Size: s.FooterSize, Color: s.Muted,
			})
		}
	}
	if len(contactLines) > 0 {
		d.Add(Text{X: sheet.X, Y: fy, W: sheet.W * 0.6, H: footerH - 4, Lines: contactLines})
	}

	var meta []TextLine
	if s.ShowApp {
		meta = append(meta, TextLine{Text: "ColumGo", Font: SansBold, Size: s.FooterSize, Color: s.Text})
	}
	if s.ShowDate {
		when := in.Generated
		if when.IsZero() {
			when = time.Now()
		}
		meta = append(meta, TextLine{
			Text: fmt.Sprintf("%02d/%02d/%d", when.Day(), int(when.Month()), when.Year()),
			Font: Sans, Size: s.FooterSize, Color: s.Muted,
		})
	}
	if in.COI > 0 {
		meta = append(meta, TextLine{
			Text: fmt.Sprintf("COI %.2f%%", in.COI*100),
			Font: Sans, Size: s.FooterSize, Color: s.Muted,
		})
	}
	if in.Completeness > 0 {
		meta = append(meta, TextLine{
			Text: fmt.Sprintf("completude %.0f%%", in.Completeness*100),
			Font: Sans, Size: s.FooterSize, Color: s.Muted,
		})
	}
	if len(meta) > 0 {
		d.Add(Text{
			X: sheet.X + sheet.W*0.6, Y: fy, W: sheet.W * 0.4, H: footerH - 4,
			Align: AlignRight, Lines: meta,
		})
	}

	return d
}

func placeTree(d *Document, t *Tree, gen, slot int, s Style, area Rect, line Color) {
	placeTreeSeen(d, t, gen, slot, s, area, line, map[string]bool{})
}

func placeTreeSeen(d *Document, t *Tree, gen, slot int, s Style, area Rect, line Color, seen map[string]bool) {
	if gen >= s.Generations {
		return
	}
	x, y, w, h := s.Rectangle(gen, slot, area)

	if t == nil {
		if s.MarkUnknown {
			d.Add(Rect{X: x, Y: y, W: w, H: h, Stroke: &s.RuleC, StrokeWidth: s.Rule})
			d.Add(Text{
				X: x, Y: y, W: w, H: h, Align: AlignCenter, VAlign: VAlignMiddle,
				Lines: []TextLine{{Text: "—", Font: Sans, Size: s.NoteSize, Color: s.Muted}},
			})
		}
		return
	}

	accent := s.Text
	switch t.Self.Sex {
	case "M":
		accent = s.Male
	case "F":
		accent = s.Female
	}

	key := strings.ToUpper(strings.TrimSpace(t.Self.Ring))
	if key == "" {
		key = strings.ToUpper(strings.TrimSpace(t.Self.Name))
	}
	repeated := key != "" && seen[key]
	if key != "" {
		seen[key] = true
	}
	if repeated {
		// Shade repeated ancestors so linebreeding is visible at a glance.
		d.Add(Rect{X: x, Y: y, W: w, H: h, Fill: &s.RuleC})
	}
	d.Add(Rect{X: x, Y: y, W: w, H: h, Stroke: &accent, StrokeWidth: s.Rule + 0.15})

	inner := Rect{X: x + s.Padding, Y: y + s.Padding, W: w - 2*s.Padding, H: h - 2*s.Padding}
	textW := inner.W
	photoW := 0.0
	if s.ShowPhotos && t.Self.Photo != nil && inner.H >= 12 {
		photoW = inner.H
		d.Add(Image{X: inner.X, Y: inner.Y, W: photoW, H: inner.H, Img: t.Self.Photo})
		textW = inner.W - photoW - 1
	}

	lines := []TextLine{{Text: t.Self.Ring, Font: SansBold, Size: s.RingSize, Color: accent}}
	if t.Self.Name != "" {
		lines = append(lines, TextLine{Text: t.Self.Name, Font: Sans, Size: s.NameSize, Color: s.Text})
	}
	if t.Self.Strain != "" {
		lines = append(lines, TextLine{Text: t.Self.Strain, Font: Sans, Size: s.NoteSize, Color: s.Muted})
	}
	if s.ShowBreeder && t.Self.Breeder != "" {
		lines = append(lines, TextLine{Text: t.Self.Breeder, Font: Sans, Size: s.NoteSize, Color: s.Muted})
	}
	if t.Self.Note != "" {
		lines = append(lines, TextLine{Text: t.Self.Note, Font: Sans, Size: s.NoteSize, Color: s.Muted, Wrap: true})
	}

	d.Add(Text{
		X: inner.X + photoW, Y: inner.Y, W: textW, H: inner.H,
		Align: AlignLeft, VAlign: VAlignTop, Lines: lines,
	})

	// Connectors to the parents, drawn as elbows between columns.
	connect(d, gen, slot, s, area, line)

	placeTreeSeen(d, t.Sire, gen+1, slot*2, s, area, line, seen)
	placeTreeSeen(d, t.Dam, gen+1, slot*2+1, s, area, line, seen)
}

// connect draws the elbow between the parent box and its two children.
func connect(d *Document, gen, slot int, s Style, area Rect, line Color) {
	if gen+1 >= s.Generations {
		return
	}
	parentX, parentY, parentW, parentH := s.Rectangle(gen, slot, area)
	midX := parentX + parentW + s.Gap/2
	for _, childSlot := range []int{slot * 2, slot*2 + 1} {
		cx, cy, _, ch := s.Rectangle(gen+1, childSlot, area)
		fromY := parentY + parentH/2
		toY := cy + ch/2
		d.Add(Line{X1: parentX + parentW, Y1: fromY, X2: midX, Y2: fromY, Width: 0.25, Color: line})
		d.Add(Line{X1: midX, Y1: fromY, X2: midX, Y2: toY, Width: 0.25, Color: line})
		d.Add(Line{X1: midX, Y1: toY, X2: cx, Y2: toY, Width: 0.25, Color: line})
	}
}
