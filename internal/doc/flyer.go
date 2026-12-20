// SPDX-License-Identifier: MIT

package doc

import (
	"encoding/json"
	"fmt"
	"image"
	"strings"
)

// FlyerStyle is the declarative geometry of the A4 pigeon flyer. All lengths
// are millimetres and all sizes are points, in the same units as the rest of
// the document engine. The photo sits in the top-left box; the contacts sit in
// a smaller box in the bottom-right corner.
type FlyerStyle struct {
	Margin float64

	HeaderH float64
	FooterY float64

	PhotoX float64
	PhotoY float64
	PhotoW float64
	PhotoH float64

	DetailX float64
	DetailY float64
	DetailW float64

	ContactX float64
	ContactY float64
	ContactW float64
	ContactH float64

	TitleSize   float64
	NameSize    float64
	RingSize    float64
	DetailSize  float64
	ContactSize float64
	FooterSize  float64

	Ink    Color
	Muted  Color
	Accent Color
	Rule   Color

	MaxDetails  int
	MaxContacts int
}

// DefaultFlyerStyle mirrors assets/templates/flyer-a4.json so a caller that
// omits values still produces the same A4 layout.
func DefaultFlyerStyle() FlyerStyle {
	return FlyerStyle{
		Margin: 12, HeaderH: 30, FooterY: 282,
		PhotoX: 12, PhotoY: 42, PhotoW: 76, PhotoH: 76,
		DetailX: 96, DetailY: 44, DetailW: 102,
		ContactX: 110, ContactY: 240, ContactW: 88, ContactH: 34,
		TitleSize: 22, NameSize: 14, RingSize: 9, DetailSize: 8.5,
		ContactSize: 5.5, FooterSize: 5.5,
		Ink:        MustHex("#1b1b1b"),
		Muted:      MustHex("#6b6b6b"),
		Accent:     MustHex("#1f4e79"),
		Rule:       MustHex("#c9c9c9"),
		MaxDetails: 24, MaxContacts: 8,
	}
}

type flyerTemplateFile struct {
	Page struct {
		MarginMM float64 `json:"margin_mm"`
	} `json:"page"`
	Layout struct {
		HeaderMM  float64 `json:"header_mm"`
		FooterYMM float64 `json:"footer_y_mm"`
		Photo     struct {
			XMM float64 `json:"x_mm"`
			YMM float64 `json:"y_mm"`
			WMM float64 `json:"w_mm"`
			HMM float64 `json:"h_mm"`
		} `json:"photo"`
		Detail struct {
			XMM float64 `json:"x_mm"`
			YMM float64 `json:"y_mm"`
			WMM float64 `json:"w_mm"`
		} `json:"detail"`
		Contact struct {
			XMM float64 `json:"x_mm"`
			YMM float64 `json:"y_mm"`
			WMM float64 `json:"w_mm"`
			HMM float64 `json:"h_mm"`
		} `json:"contact"`
	} `json:"layout"`
	Fonts struct {
		TitleSize   float64 `json:"title_size"`
		NameSize    float64 `json:"name_size"`
		RingSize    float64 `json:"ring_size"`
		DetailSize  float64 `json:"detail_size"`
		ContactSize float64 `json:"contact_size"`
		FooterSize  float64 `json:"footer_size"`
	} `json:"fonts"`
	Colours struct {
		Ink    string `json:"ink"`
		Muted  string `json:"muted"`
		Accent string `json:"accent"`
		Rule   string `json:"rule"`
	} `json:"colours"`
	Options struct {
		MaxDetails  int `json:"max_details"`
		MaxContacts int `json:"max_contacts"`
	} `json:"options"`
}

// LoadFlyerStyle reads a declarative flyer template over the defaults. Only
// positive numbers and non-empty colours override a default, matching the
// pedigree loader. Every box is checked against the A4 page.
func LoadFlyerStyle(raw []byte) (FlyerStyle, error) {
	var file flyerTemplateFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return FlyerStyle{}, fmt.Errorf("doc: flyer template is not valid JSON: %w", err)
	}
	s := DefaultFlyerStyle()
	if file.Page.MarginMM > 0 {
		s.Margin = file.Page.MarginMM
	}
	if file.Layout.HeaderMM > 0 {
		s.HeaderH = file.Layout.HeaderMM
	}
	if file.Layout.FooterYMM > 0 {
		s.FooterY = file.Layout.FooterYMM
	}
	setPositive(&s.PhotoX, file.Layout.Photo.XMM)
	setPositive(&s.PhotoY, file.Layout.Photo.YMM)
	setPositive(&s.PhotoW, file.Layout.Photo.WMM)
	setPositive(&s.PhotoH, file.Layout.Photo.HMM)
	setPositive(&s.DetailX, file.Layout.Detail.XMM)
	setPositive(&s.DetailY, file.Layout.Detail.YMM)
	setPositive(&s.DetailW, file.Layout.Detail.WMM)
	setPositive(&s.ContactX, file.Layout.Contact.XMM)
	setPositive(&s.ContactY, file.Layout.Contact.YMM)
	setPositive(&s.ContactW, file.Layout.Contact.WMM)
	setPositive(&s.ContactH, file.Layout.Contact.HMM)
	setPositive(&s.TitleSize, file.Fonts.TitleSize)
	setPositive(&s.NameSize, file.Fonts.NameSize)
	setPositive(&s.RingSize, file.Fonts.RingSize)
	setPositive(&s.DetailSize, file.Fonts.DetailSize)
	setPositive(&s.ContactSize, file.Fonts.ContactSize)
	setPositive(&s.FooterSize, file.Fonts.FooterSize)
	for _, colour := range []struct {
		value  string
		target *Color
	}{
		{file.Colours.Ink, &s.Ink}, {file.Colours.Muted, &s.Muted},
		{file.Colours.Accent, &s.Accent}, {file.Colours.Rule, &s.Rule},
	} {
		if colour.value == "" {
			continue
		}
		parsed, err := Hex(colour.value)
		if err != nil {
			return FlyerStyle{}, fmt.Errorf("doc: invalid flyer colour %q", colour.value)
		}
		*colour.target = parsed
	}
	if file.Options.MaxDetails > 0 {
		s.MaxDetails = file.Options.MaxDetails
	}
	if file.Options.MaxContacts > 0 {
		s.MaxContacts = file.Options.MaxContacts
	}
	if err := s.validate(); err != nil {
		return FlyerStyle{}, err
	}
	return s, nil
}

func setPositive(target *float64, value float64) {
	if value > 0 {
		*target = value
	}
}

// validate keeps every declared box on the sheet and keeps the contact block
// visibly smaller than the main text, as the A4 flyer layout requires.
func (s FlyerStyle) validate() error {
	if s.Margin < 0 || s.Margin >= A4.WidthMM/2 {
		return fmt.Errorf("doc: flyer margin %g outside page", s.Margin)
	}
	boxes := []struct {
		name       string
		x, y, w, h float64
	}{
		{"photo", s.PhotoX, s.PhotoY, s.PhotoW, s.PhotoH},
		{"detail", s.DetailX, s.DetailY, s.DetailW, s.HeaderH},
		{"contact", s.ContactX, s.ContactY, s.ContactW, s.ContactH},
	}
	for _, box := range boxes {
		if box.x < s.Margin || box.y < 0 || box.w <= 0 || box.h <= 0 ||
			box.x+box.w > A4.WidthMM-s.Margin || box.y+box.h > A4.HeightMM-s.Margin {
			return fmt.Errorf("doc: flyer %s box outside page", box.name)
		}
	}
	if s.FooterY <= s.ContactY+s.ContactH || s.FooterY >= A4.HeightMM-s.Margin {
		return fmt.Errorf("doc: flyer footer outside page")
	}
	if s.ContactSize <= 0 || s.ContactSize >= s.DetailSize {
		return fmt.Errorf("doc: flyer contacts must be smaller than details")
	}
	if s.MaxDetails < 1 || s.MaxContacts < 1 {
		return fmt.Errorf("doc: flyer line limits must be positive")
	}
	return nil
}

// FlyerInput is the data a caller supplies to the flyer composer. All visible
// strings come from the i18n catalogues; this package only places them.
type FlyerInput struct {
	Title       string
	Name        string
	Ring        string
	Details     []string
	Contacts    []string
	Footer      string
	FooterInfo  []string
	Photo       image.Image
	Style       FlyerStyle
	Tree        *Tree
	Generations int
	COI         float64
}

// Flyer composes the A4 flyer. The photo is drawn in the top-left box and the
// contacts in the bottom-right box, at ContactSize rather than DetailSize.
// A missing photo leaves an empty outlined box instead of stopping the page.
// When a pedigree tree is provided, a genealogical tree is drawn in the lower
// part of the sheet (ancestors left-to-right, subject at left).
func Flyer(in FlyerInput) *Document {
	s := in.Style
	if err := s.validate(); err != nil {
		s = DefaultFlyerStyle()
	}
	d := &Document{Page: A4}
	contentW := A4.WidthMM - 2*s.Margin
	accent := s.Accent
	rule := s.Rule
	muted := s.Muted

	d.Add(Rect{X: s.Margin, Y: s.HeaderH - 2, W: contentW, H: 0.6, Fill: &accent})
	d.Add(Text{
		X: s.Margin, Y: 8, W: contentW, H: s.HeaderH - 14,
		Lines: []TextLine{{Text: in.Title, Font: SansBold, Size: s.TitleSize, Color: s.Ink}},
	})

	if in.Photo != nil {
		d.Add(Image{X: s.PhotoX, Y: s.PhotoY, W: s.PhotoW, H: s.PhotoH, Img: in.Photo})
	} else {
		d.Add(Rect{X: s.PhotoX, Y: s.PhotoY, W: s.PhotoW, H: s.PhotoH, Stroke: &rule, StrokeWidth: 0.3})
	}

	nameLines := make([]TextLine, 0, 2)
	if in.Name != "" {
		nameLines = append(nameLines, TextLine{Text: in.Name, Font: SansBold, Size: s.NameSize, Color: s.Ink})
	}
	if in.Ring != "" {
		nameLines = append(nameLines, TextLine{Text: in.Ring, Font: Sans, Size: s.RingSize, Color: muted, Space: 1})
	}
	if len(nameLines) > 0 {
		d.Add(Text{X: s.DetailX, Y: s.DetailY, W: s.DetailW, H: s.PhotoH / 3, Lines: nameLines})
	}

	details := make([]TextLine, 0, s.MaxDetails)
	for _, line := range boundedLines(in.Details, s.MaxDetails) {
		details = append(details, TextLine{Text: line, Font: Sans, Size: s.DetailSize, Color: s.Ink, Wrap: true, Space: 1})
	}
	if len(details) > 0 {
		d.Add(Text{
			X: s.DetailX, Y: s.PhotoY + s.PhotoH - float64(len(details))*s.DetailSize*0.6,
			W: s.DetailW, H: s.PhotoH, Lines: details,
		})
	}

	// Genealogical tree area (between photo/details and contacts/footer).
	if in.Tree != nil && in.Generations > 1 {
		areaTop := s.PhotoY + s.PhotoH + 6
		areaBottom := s.ContactY - 4
		if areaBottom > areaTop+20 {
			ts := flyerTreeStyle(in.Generations)
			d.Add(Rect{X: s.Margin, Y: areaTop - 2, W: contentW, H: 0.3, Fill: &rule})
			area := Rect{X: s.Margin, Y: areaTop, W: contentW, H: areaBottom - areaTop}
			placeTree(d, in.Tree, 0, 0, ts, area, ts.Line)
		}
	}

	contacts := make([]TextLine, 0, s.MaxContacts+1)
	contacts = append(contacts, TextLine{Text: in.Footer, Font: SansBold, Size: s.ContactSize, Color: muted})
	for _, line := range boundedLines(in.Contacts, s.MaxContacts) {
		contacts = append(contacts, TextLine{
			Text: line, Font: Sans, Size: s.ContactSize, Color: s.Ink,
			Wrap: true, Space: 0.6,
		})
	}
	d.Add(Text{
		X: s.ContactX, Y: s.ContactY, W: s.ContactW, H: s.ContactH,
		Align: AlignLeft, Lines: contacts[:1],
	})
	if len(contacts) > 1 {
		d.Add(Text{
			X: s.ContactX, Y: s.ContactY + s.ContactSize*0.6 + 1,
			W: s.ContactW, H: s.ContactH - s.ContactSize*0.6 - 1,
			Align: AlignRight, Lines: contacts[1:],
		})
	}

	info := boundedLines(in.FooterInfo, 3)
	if len(info) > 0 {
		lines := make([]TextLine, 0, len(info))
		for _, line := range info {
			lines = append(lines, TextLine{
				Text: line, Font: Sans, Size: s.ContactSize, Color: s.Ink,
				Wrap: true, Space: 0.6,
			})
		}
		d.Add(Text{
			X: s.Margin, Y: s.FooterY - 16, W: s.ContactX - s.Margin - 4, H: 14,
			Align: AlignLeft, VAlign: VAlignBottom, Lines: lines,
		})
	}

	d.Add(Line{X1: s.Margin, Y1: s.FooterY - 2, X2: A4.WidthMM - s.Margin, Y2: s.FooterY - 2, Width: 0.2, Color: rule})
	return d
}

// flyerTreeStyle builds a compact pedigree style that fits the flyer tree area.
func flyerTreeStyle(generations int) Style {
	s := DefaultStyle()
	s.Generations = generations
	s.Margin = 0
	s.Gap = 2
	s.Padding = 1.2
	s.Rule = 0.2
	s.RingSize = 5.5
	s.NameSize = 4.8
	s.NoteSize = 4.2
	s.HeaderSize = 8
	s.FooterSize = 5
	s.ShowPhotos = true
	s.ShowBreeder = false
	s.MarkUnknown = true
	s.ShowContacts = false
	s.ShowDate = false
	s.ShowApp = false
	return s
}

// boundedLines drops empty values, caps the count and shortens each string so
// untrusted input cannot push the fixed A4 boxes off the sheet.
func boundedLines(lines []string, max int) []string {
	if max < 1 {
		max = DefaultFlyerStyle().MaxDetails
	}
	out := make([]string, 0, max)
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		runes := []rune(line)
		if len(runes) > 120 {
			runes = runes[:120]
		}
		out = append(out, string(runes))
		if len(out) == max {
			break
		}
	}
	return out
}
