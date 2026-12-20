// SPDX-License-Identifier: MIT

package doc

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The flyer golden is a second, independent fixture: it never touches the
// pedigree golden and records image geometry without recording pixels. Run
// with COLUMGO_UPDATE_GOLDEN=1 to regenerate it.
const flyerGoldenIRPath = "testdata/flyer-ir.json"

// demoFlyerInput is fixed so both the IR golden and the PDF text are stable.
func demoFlyerInput() FlyerInput {
	return FlyerInput{
		Title:    "Pombal Demo — Panfleto",
		Name:     "Alcance",
		Ring:     "POR 24 1234567",
		Details:  []string{"Voo de fundo — 500 km", "Campeão regional 2025"},
		Contacts: []string{"Pombal Demo", "demo@example.pt", "+351 910 000 000"},
		Footer:   "Contactos",
		Photo:    flyerPhoto(),
		Style:    DefaultFlyerStyle(),
	}
}

// flyerPhoto is an 8×8 RGBA image: eight-bit pixels render through gopdf and
// give the golden a stable pixel size without shipping a real pigeon photo.
func flyerPhoto() *image.RGBA {
	return image.NewRGBA(image.Rect(0, 0, 8, 8))
}

// flyerGoldenElement extends the shared encoder with a stable image record.
// Pixels are deliberately omitted so the golden stays platform-independent.
func flyerGoldenElement(el Element) (map[string]any, error) {
	if im, ok := el.(Image); ok {
		bounds := im.Img.Bounds()
		return map[string]any{
			"kind": "image", "x": im.X, "y": im.Y, "w": im.W, "h": im.H,
			"pixel_w": bounds.Dx(), "pixel_h": bounds.Dy(),
		}, nil
	}
	return goldenElement(el)
}

// Typical case: the declarative layout produces a stable IR and an A4 PDF
// whose extracted text carries the ring, the name and the contacts.
func TestFlyerIRGolden(t *testing.T) {
	in := demoFlyerInput()
	d := Flyer(in)
	if len(d.Elements) == 0 {
		t.Fatal("flyer produced no elements")
	}
	got, err := goldenIRWith(d, flyerGoldenElement)
	if err != nil {
		t.Fatal(err)
	}

	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatalf("RenderPDF: %v", err)
	}
	text := pdfPageText(t, pdf)
	for _, want := range []string{"Pombal Demo", "POR 24 1234567", "Contactos", "demo@example.pt", "Alcance"} {
		if !strings.Contains(text, want) {
			t.Errorf("PDF text is missing %q; decoded text: %q", want, text)
		}
	}

	if os.Getenv("COLUMGO_UPDATE_GOLDEN") != "" {
		if err := os.MkdirAll(filepath.Dir(flyerGoldenIRPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(flyerGoldenIRPath, append(got, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(flyerGoldenIRPath)
	if errors.Is(err, os.ErrNotExist) {
		encoded := base64.StdEncoding.EncodeToString(got)
		const chunk = 4096
		for i := 0; i < len(encoded); i += chunk {
			end := i + chunk
			if end > len(encoded) {
				end = len(encoded)
			}
			t.Logf("FLYER_GOLDEN_BASE64 %d %s", i/chunk, encoded[i:end])
		}
		t.Fatalf("golden file %s is missing; commit it from the FLYER_GOLDEN_BASE64 log", flyerGoldenIRPath)
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, bytes.TrimSuffix(want, []byte("\n"))) {
		t.Fatalf("flyer IR changed:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

// Boundary case: the photo is in the top-left box, the contacts in the
// bottom-right box, and the contact lines are visibly smaller than the detail
// lines. These are the layout rules of the A4 flyer, checked on the IR itself.
func TestFlyerReadableTextSizes(t *testing.T) {
	s := DefaultFlyerStyle()
	if s.DetailSize < 10 || s.RingSize < 10 || s.ContactSize < 9 || s.FooterSize < 9 {
		t.Fatalf("flyer text too small: ring=%.1f detail=%.1f contact=%.1f footer=%.1f",
			s.RingSize, s.DetailSize, s.ContactSize, s.FooterSize)
	}
	if s.ContactSize >= s.DetailSize {
		t.Fatalf("contact size %.1f must stay below detail size %.1f", s.ContactSize, s.DetailSize)
	}
	if s.ContactW < 80 || s.ContactH < 60 {
		t.Fatalf("contact box %.1fx%.1f is too small for 9 pt lines", s.ContactW, s.ContactH)
	}
}

func TestFlyerLayoutCorners(t *testing.T) {
	d := Flyer(demoFlyerInput())
	s := DefaultFlyerStyle()

	var imageBox, contactBox Image
	var contactCount int
	foundImage := false
	for _, el := range d.Elements {
		switch e := el.(type) {
		case Image:
			imageBox, foundImage = e, true
		case Text:
			for _, ln := range e.Lines {
				if ln.Text == "demo@example.pt" {
					contactBox = Image{X: e.X, Y: e.Y, W: e.W, H: e.H, Img: nil}
					contactCount++
					if ln.Size >= s.DetailSize {
						t.Errorf("contact size %g is not smaller than detail size %g", ln.Size, s.DetailSize)
					}
				}
			}
		}
	}
	if !foundImage {
		t.Fatal("flyer has no photo")
	}
	if contactCount != 1 {
		t.Fatalf("found %d contact text elements, want 1", contactCount)
	}
	if imageBox.X >= A4.WidthMM/2 || imageBox.Y >= A4.HeightMM/2 {
		t.Errorf("photo at (%g,%g) is not in the top-left quadrant", imageBox.X, imageBox.Y)
	}
	if contactBox.X < A4.WidthMM/2 || contactBox.Y < A4.HeightMM/2 {
		t.Errorf("contacts at (%g,%g) are not in the bottom-right quadrant", contactBox.X, contactBox.Y)
	}
}

// Degenerate case: without a photo the box is outlined, not dropped, and the
// page still renders as one A4 sheet with the text intact.
func TestFlyerWithoutPhoto(t *testing.T) {
	in := demoFlyerInput()
	in.Photo = nil
	d := Flyer(in)
	got, err := goldenIRWith(d, flyerGoldenElement)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(got, []byte(`"kind": "image"`)) {
		t.Fatal("flyer without a photo must not embed an image")
	}
	outlined := false
	for _, el := range d.Elements {
		if r, ok := el.(Rect); ok && r.X == in.Style.PhotoX && r.Y == in.Style.PhotoY && r.Stroke != nil {
			outlined = true
		}
	}
	if !outlined {
		t.Fatal("missing photo box was not outlined")
	}
	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatal(err)
	}
	if text := pdfPageText(t, pdf); !strings.Contains(text, "POR 24 1234567") {
		t.Fatalf("photo-less PDF lost the ring: %q", text)
	}
}

// Typical and invalid template cases: the declarative flyer template parses
// as its own kind, while bad JSON, colours, geometry, generations and kinds
// are rejected before they can reach a composer.
func TestFlyerTemplateVariations(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "assets", "templates", "flyer-a4.json"))
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := ParseTemplate(raw)
	if err != nil {
		t.Fatalf("ParseTemplate(flyer): %v", err)
	}
	if tpl.Kind != KindFlyer || tpl.Generations != 0 || tpl.PageSize != "A4" {
		t.Fatalf("flyer template = %+v", tpl)
	}
	if tpl.Flyer.ContactSize >= tpl.Flyer.DetailSize {
		t.Fatal("flyer template does not make contacts smaller than details")
	}

	bad := []struct {
		name  string
		patch func(string) string
	}{
		{"invalid JSON", func(string) string { return "{" }},
		{"unknown kind", func(s string) string { return strings.Replace(s, `"kind": "flyer"`, `"kind": "poster"`, 1) }},
		{"bad colour", func(s string) string { return strings.Replace(s, `"#1f4e79"`, `"not-a-colour"`, 1) }},
		{"generations declared", func(s string) string { return strings.Replace(s, `"schema": 1,`, `"schema": 1, "generations": 4,`, 1) }},
		{"photo outside page", func(s string) string { return strings.Replace(s, `"x_mm": 12,`, `"x_mm": 190,`, 1) }},
		{"contacts not smaller", func(s string) string { return strings.Replace(s, `"contact_size": 9`, `"contact_size": 20`, 1) }},
	}
	base := string(raw)
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseTemplate([]byte(tc.patch(base))); err == nil {
				t.Fatalf("%s was accepted as a flyer template", tc.name)
			}
		})
	}
}
