// SPDX-License-Identifier: MIT

package doc

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func leaf(ring, name, sex string) *Tree {
	return &Tree{Self: Individual{Ring: ring, Name: name, Sex: sex, Strain: "Linha demo", Breeder: "Pombal Demo"}}
}

func demoTree() *Tree {
	sire := &Tree{
		Self: Individual{Ring: "POR 22 4455667", Name: "Vento", Sex: "M", Strain: "Linha Norte"},
		Sire: leaf("POR 20 1111111", "Raio", "M"),
		Dam:  leaf("POR 20 2222222", "Nuvem", "F"),
	}
	dam := &Tree{
		Self: Individual{Ring: "POR 22 7788990", Name: "Serra", Sex: "F", Strain: "Linha Sul"},
		Sire: leaf("POR 21 3333333", "Escuro", "M"),
		Dam:  leaf("POR 21 4444444", "Branca", "F"),
	}
	return &Tree{
		Self: Individual{Ring: "POR 24 1234567", Name: "Alcance", Sex: "M"},
		Sire: sire,
		Dam:  dam,
	}
}

func TestPedigreeRendersA4(t *testing.T) {
	in := PedigreeInput{
		Title:        "Pedigree",
		Loft:         "Pombal Demo",
		Contacts:     []string{"Pombal Demo", "demo@example.pt"},
		Tree:         demoTree(),
		Style:        DefaultStyle(),
		Generated:    time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC),
		COI:          0.0625,
		Completeness: 0.5,
	}
	d := Pedigree(in)
	if len(d.Elements) == 0 {
		t.Fatal("no elements produced")
	}

	pdf, err := RenderPDF(d)
	if err != nil {
		t.Fatalf("RenderPDF: %v", err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("output is not a PDF: %q", pdf[:min(8, len(pdf))])
	}
	if !strings.Contains(string(pdf), "/MediaBox [ 0 0 595.00 842.00 ]") {
		t.Fatalf("page is not A4 (595x842 pt)")
	}
}

func TestLoadStyle(t *testing.T) {
	s, err := LoadStyle([]byte(`{"generations":3,"colours":{"male":"#102030"},"options":{"mark_unknown":false}}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Generations != 3 {
		t.Fatalf("Generations = %d", s.Generations)
	}
	if s.Male != (Color{R: 0x10, G: 0x20, B: 0x30}) {
		t.Fatalf("Male = %+v", s.Male)
	}
	if s.MarkUnknown {
		t.Fatal("MarkUnknown should be false")
	}
}

func TestEmptyDocumentIsRejected(t *testing.T) {
	if _, err := RenderPDF(&Document{Page: A4}); err == nil {
		t.Fatal("expected an error for an empty document")
	}
}

func TestTextHeightKeepsUnknownPrecision(t *testing.T) {
	if got := (Text{Lines: []TextLine{{Size: 10}}}).height(); got <= 0 {
		t.Fatalf("height = %v", got)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
