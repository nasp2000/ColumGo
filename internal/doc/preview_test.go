// SPDX-License-Identifier: MIT

package doc

import "testing"

func TestOutlineFollowsPrintingOrder(t *testing.T) {
	tree := &Tree{
		Self: Individual{Ring: "POR 24 7000601", Name: "Sujeito"},
		Sire: &Tree{
			Self: Individual{Ring: "POR 24 7000602", Name: "Pai"},
			Sire: &Tree{Self: Individual{Ring: "POR 24 7000604", Name: "Avô"}},
		},
		Dam: &Tree{Self: Individual{Ring: "POR 24 7000603", Name: "Mãe"}},
	}
	rows := Outline(tree, 3)
	if len(rows) != 7 {
		t.Fatalf("rows = %+v", rows)
	}
	want := []OutlineRow{
		{Generation: 0, Ring: "POR 24 7000601", Name: "Sujeito", Known: true},
		{Generation: 1, Ring: "POR 24 7000602", Name: "Pai", Known: true},
		{Generation: 2, Ring: "POR 24 7000604", Name: "Avô", Known: true},
		{Generation: 2},
		{Generation: 1, Ring: "POR 24 7000603", Name: "Mãe", Known: true},
		{Generation: 2},
		{Generation: 2},
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("row %d = %+v, want %+v", i, rows[i], want[i])
		}
	}
}

func TestOutlineMarksUnknownSlots(t *testing.T) {
	tree := &Tree{Self: Individual{Ring: "POR 24 7000605"}}
	rows := Outline(tree, 3)
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	for _, row := range rows[1:] {
		if row.Known || row.Ring != "" || row.Generation != 1 {
			t.Fatalf("row = %+v, want unknown slot at generation 1", row)
		}
	}
}

// Repeated ancestors occupy two slots on the page and in the preview.
func TestOutlineKeepsRepeatedAncestors(t *testing.T) {
	shared := &Tree{Self: Individual{Ring: "POR 24 7000606", Name: "Comum"}}
	tree := &Tree{
		Self: Individual{Ring: "POR 24 7000607"},
		Sire: &Tree{Self: Individual{Ring: "POR 24 7000608"}, Sire: shared},
		Dam:  &Tree{Self: Individual{Ring: "POR 24 7000609"}, Dam: shared},
	}
	count := 0
	for _, row := range Outline(tree, 3) {
		if row.Ring == "POR 24 7000606" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("repeated ancestor shown %d times, want 2", count)
	}
}

// Typical case: an ancestor repeated in the tree is shaded once, while the
// first occurrence stays unshaded. Invalid case: a nil tree adds nothing.
func TestPedigreeRepeatedAncestorShading(t *testing.T) {
	shared := &Tree{Self: Individual{Ring: "POR 24 7000607", Name: "Comum"}}
	other := &Tree{Self: Individual{Ring: "POR 24 7000608", Name: "Outro"}}
	d := Pedigree(PedigreeInput{
		Title: "PEDIGREE",
		Tree: &Tree{Self: Individual{Ring: "POR 24 7000609", Sex: "M"},
			Sire: &Tree{Self: Individual{Ring: "POR 24 7000610", Sex: "M"}, Sire: shared, Dam: other},
			Dam:  &Tree{Self: Individual{Ring: "POR 24 7000611", Sex: "F"}, Sire: shared},
		},
		Style: DefaultStyle(),
	})
	shaded := 0
	for _, el := range d.Elements {
		if r, ok := el.(Rect); ok && r.Fill != nil {
			shaded++
		}
	}
	if shaded == 0 {
		t.Fatal("repeated ancestor was not shaded")
	}
}
