// SPDX-License-Identifier: MIT

package doc

import "testing"

func fullTemplate() []byte {
	return []byte(`{
	  "schema": 1,
	  "id": "pedigree-3",
	  "name": "Pedigree - 3 generations",
	  "page": {"size": "A4", "orientation": "portrait", "margin_mm": 12},
	  "generations": 3,
	  "boxes": {"width_mm": 56, "gap_mm": 5, "padding_mm": 2.5, "line_mm": 0.25},
	  "fonts": {"ring_size": 8.5, "name_size": 7.5, "note_size": 6, "header_size": 15, "footer_size": 6},
	  "colours": {"male": "#102030", "female": "#7a3651", "text": "#1b1b1b", "muted": "#6b6b6b", "line": "#5a5a5a", "rule": "#c9c9c9"},
	  "header": {"show_logo": true, "show_loft": true, "show_honours": false},
	  "footer": {"show_contacts": true, "show_date": true, "show_app": true},
	  "options": {"show_photos": true, "show_breeder": true, "mark_unknown": false}
	}`)
}

// Typical case: a complete three-generation template keeps its identity,
// page metadata and style values.
func TestParseTemplate(t *testing.T) {
	tpl, err := ParseTemplate(fullTemplate())
	if err != nil {
		t.Fatal(err)
	}
	if tpl.ID != "pedigree-3" || tpl.Generations != 3 {
		t.Fatalf("template = %+v", tpl)
	}
	if tpl.PageSize != "A4" || tpl.Orientation != "portrait" {
		t.Fatalf("page = %q %q", tpl.PageSize, tpl.Orientation)
	}
	s := tpl.Style
	if s.Generations != 3 || s.Margin != 12 || s.BoxWidth != 56 || s.RingSize != 8.5 {
		t.Fatalf("style = %+v", s)
	}
	if s.Male != (Color{R: 0x10, G: 0x20, B: 0x30}) {
		t.Fatalf("Male = %+v", s.Male)
	}
	if !s.ShowPhotos || s.MarkUnknown {
		t.Fatalf("feature switches = %+v", s)
	}
}

// Boundary case: a minimal template is valid at six generations; sizes and
// colours fall back to the defaults and omitted switches stay off.
func TestParseTemplateMinimal(t *testing.T) {
	tpl, err := ParseTemplate([]byte(`{
	  "schema": 1, "id": "pedigree-6", "generations": 6,
	  "page": {"size": "A4", "orientation": "portrait"}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if tpl.Generations != 6 || tpl.Style.Generations != 6 {
		t.Fatalf("template = %+v", tpl)
	}
	if tpl.Style.Margin != 10 || tpl.Style.BoxWidth != 44 || tpl.Style.RingSize != 7.5 {
		t.Fatalf("style = %+v", tpl.Style)
	}
	if tpl.Style.Male != MustHex("#1f4e79") {
		t.Fatalf("Male = %+v", tpl.Style.Male)
	}
	if tpl.Style.ShowContacts || tpl.Style.ShowPhotos || tpl.Style.MarkUnknown {
		t.Fatalf("switches should be off: %+v", tpl.Style)
	}
}

// Invalid case: a template outside the supported schema, id, page or
// generation range is rejected, as is a malformed colour.
func TestParseTemplateRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"malformed":   `{"schema":`,
		"schema":      `{"schema":2,"id":"pedigree-3","generations":3,"page":{"size":"A4","orientation":"portrait"}}`,
		"id":          `{"schema":1,"id":"../bad","generations":3,"page":{"size":"A4","orientation":"portrait"}}`,
		"few":         `{"schema":1,"id":"pedigree-2","generations":2,"page":{"size":"A4","orientation":"portrait"}}`,
		"many":        `{"schema":1,"id":"pedigree-7","generations":7,"page":{"size":"A4","orientation":"portrait"}}`,
		"page size":   `{"schema":1,"id":"pedigree-3","generations":3,"page":{"size":"Letter","orientation":"portrait"}}`,
		"orientation": `{"schema":1,"id":"pedigree-3","generations":3,"page":{"size":"A4","orientation":"landscape"}}`,
		"colour":      `{"schema":1,"id":"pedigree-3","generations":3,"page":{"size":"A4","orientation":"portrait"},"colours":{"male":"nope"}}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if tpl, err := ParseTemplate([]byte(raw)); err == nil {
				t.Fatalf("ParseTemplate() = %+v, want an error", tpl)
			}
		})
	}
}
