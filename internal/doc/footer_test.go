// SPDX-License-Identifier: MIT

package doc

import "testing"

func textElement(d *Document, want string) bool {
	for _, el := range d.Elements {
		text, ok := el.(Text)
		if !ok {
			continue
		}
		for _, line := range text.Lines {
			if line.Text == want {
				return true
			}
		}
	}
	return false
}

// Typical case: the flyer and the pedigree both carry the owner/loft lines in
// their bottom area. Limit case: missing footer info adds no empty text block.
func TestFooterOwnerLoftLines(t *testing.T) {
	in := demoFlyerInput()
	in.FooterInfo = []string{"Proprietário: Ana", "Pombal: Norte"}
	if d := Flyer(in); !textElement(d, "Proprietário: Ana") || !textElement(d, "Pombal: Norte") {
		t.Fatal("flyer footer info missing from layout")
	}
	ped := demoPedigreeInput()
	ped.FooterInfo = []string{"Proprietário: Ana", "Pombal: Norte"}
	if d := Pedigree(ped); !textElement(d, "Proprietário: Ana") || !textElement(d, "Pombal: Norte") {
		t.Fatal("pedigree footer info missing from layout")
	}
	in.FooterInfo = nil
	before := len(Flyer(in).Elements)
	in.FooterInfo = []string{"Proprietário: Ana"}
	if got := len(Flyer(in).Elements); got != before+1 {
		t.Fatalf("flyer footer block count changed by %d, want 1", got-before)
	}
}
