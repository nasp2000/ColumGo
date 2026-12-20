// SPDX-License-Identifier: MIT

package main

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
)

func TestCOICalculatorExampleAndClear(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	c := newCOICalculator(cat, seededDB(t))
	if !strings.Contains(c.result.Text, "Preencha") {
		t.Fatalf("initial result = %q", c.result.Text)
	}
	c.example()
	if !strings.Contains(c.result.Text, "6.25%") {
		t.Fatalf("example result = %q, want 6.25%%", c.result.Text)
	}
	if !strings.Contains(c.result.Text, "Antepassados comuns") {
		t.Fatalf("example result = %q, want shared ancestors", c.result.Text)
	}
	c.clear()
	if c.male[0].Text != "" || c.female[0].Text != "" || !strings.Contains(c.result.Text, "Preencha") {
		t.Fatalf("after clear male=%q female=%q result=%q", c.male[0].Text, c.female[0].Text, c.result.Text)
	}
}

func TestCOICalculatorInvalidInputs(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	c := newCOICalculator(cat, seededDB(t))
	c.calculate()
	if c.result.Text != cat.T("tools.coi.error.parents") {
		t.Fatalf("empty result = %q", c.result.Text)
	}
	c.male[0].SetText("Raio")
	c.female[0].SetText(" raio ")
	c.calculate()
	if c.result.Text != cat.T("tools.coi.error.same") {
		t.Fatalf("same result = %q", c.result.Text)
	}
	c.female[0].SetText("Nuvem")
	c.male[1].SetText("Pai")
	c.male[3].SetText("Avô A")
	c.female[1].SetText("PAI")
	c.female[3].SetText("Avô B")
	c.calculate()
	if c.result.Text != cat.T("tools.coi.error.conflict") {
		t.Fatalf("conflict result = %q", c.result.Text)
	}
}

func TestCOICalculatorFillsFromStoredPigeon(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := seededDB(t)
	c := newCOICalculator(cat, db)
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) == 0 {
		t.Fatalf("pigeons = %v, %v", len(rows), err)
	}
	if len(c.malePick.Options) == 0 {
		t.Fatal("registered pigeon picker has no options")
	}
	// Pick a bird that has a stored parent and check the side is filled.
	filled := false
	for _, bird := range rows {
		side, _, err := service.PigeonCalculatorSide(db, bird.Ring)
		if err == nil && (side.Sire != "" || side.Dam != "") {
			c.fillFromDB(0, bird.Ring)
			if c.male[0].Text != side.Self || c.male[1].Text != side.Sire || c.male[2].Text != side.Dam {
				t.Fatalf("filled = %q,%q,%q want %+v", c.male[0].Text, c.male[1].Text, c.male[2].Text, side)
			}
			filled = true
			break
		}
	}
	if !filled {
		t.Fatal("seeded database has no pigeon with parents")
	}
	c.female[0].SetText("Outra Ave")
	c.calculate()
	if !strings.Contains(c.result.Text, "Consanguinidade prevista") {
		t.Fatalf("result = %q", c.result.Text)
	}
}
