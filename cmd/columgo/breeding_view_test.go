// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func breedingViewFixture(t *testing.T) (*BreedingView, *store.Pigeon, *store.Pigeon) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "breeding.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	cock, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7600001", Name: "Macho", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	hen, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7600002", Name: "Fêmea", Sex: "F"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	v := breedingTab(test.NewWindow(nil), i18n.New("pt-PT"), db)
	waitDone(t, v.boot)
	return v, cock, hen
}

func (v *BreedingView) indexOf(id string) int {
	for i, birdID := range v.birdIDs {
		if birdID == id {
			return i
		}
	}
	return -1
}

// Typical case: a pair is planned, selected and activated with a nest.
func TestBreedingViewTypical(t *testing.T) {
	v, cock, hen := breedingViewFixture(t)
	cat := i18n.New("pt-PT")
	if len(v.rows) != 0 || v.Message.Text != cat.T("breeding.empty") {
		t.Fatalf("initial rows = %+v, message = %q", v.rows, v.Message.Text)
	}
	v.Season.SetText("Temporada 2026")
	v.Cock.SetSelectedIndex(v.indexOf(cock.ID))
	v.Hen.SetSelectedIndex(v.indexOf(hen.ID))
	waitDone(t, v.plan())
	if len(v.rows) != 1 || v.rows[0].Status != "planeado" || v.rows[0].Season != "Temporada 2026" {
		t.Fatalf("planned rows = %+v", v.rows)
	}
	v.selectedID = v.rows[0].ID
	v.Nest.SetText("Ninho A")
	v.Start.SetText("2026-03-01")
	waitDone(t, v.activate())
	if len(v.rows) != 1 || v.rows[0].Status != "ativo" || v.rows[0].Nest != "Ninho A" {
		t.Fatalf("active rows = %+v", v.rows)
	}
}

// Limit case: planning without both birds explains the missing choice, and
// activating without a selected pair explains the selection.
func TestBreedingViewLimits(t *testing.T) {
	v, _, _ := breedingViewFixture(t)
	cat := i18n.New("pt-PT")
	waitDone(t, v.plan())
	if v.Message.Text != cat.T("breeding.pair.required") {
		t.Fatalf("plan message = %q", v.Message.Text)
	}
	waitDone(t, v.activate())
	if v.Message.Text != cat.T("breeding.select.required") {
		t.Fatalf("activate message = %q", v.Message.Text)
	}
}

// Invalid case: swapped sexes are refused by the store and no pair is stored;
// an invalid start date keeps the pair planned.
func TestBreedingViewInvalid(t *testing.T) {
	v, cock, hen := breedingViewFixture(t)
	v.Cock.SetSelectedIndex(v.indexOf(hen.ID))
	v.Hen.SetSelectedIndex(v.indexOf(cock.ID))
	waitDone(t, v.plan())
	if !strings.Contains(v.Message.Text, hen.Ring) || len(v.rows) != 0 {
		t.Fatalf("invalid pair stored: %+v, message = %q", v.rows, v.Message.Text)
	}

	v.Cock.SetSelectedIndex(v.indexOf(cock.ID))
	v.Hen.SetSelectedIndex(v.indexOf(hen.ID))
	waitDone(t, v.plan())
	v.selectedID = v.rows[0].ID
	v.Nest.SetText("Ninho A")
	v.Start.SetText("not-a-date")
	waitDone(t, v.activate())
	if v.rows[0].Status != "planeado" {
		t.Fatalf("invalid date activated the pair: %+v", v.rows[0])
	}
}

// Typical case: a clutch is recorded for the selected pair and its rings
// produce offspring; the fertility line follows the stored counts.
func TestBreedingViewClutches(t *testing.T) {
	v, cock, hen := breedingViewFixture(t)
	v.Season.SetText("2026")
	v.Cock.SetSelectedIndex(v.indexOf(cock.ID))
	v.Hen.SetSelectedIndex(v.indexOf(hen.ID))
	waitDone(t, v.plan())
	v.selectedID = v.rows[0].ID
	v.Nest.SetText("Ninho A")
	v.Start.SetText("2026-03-01")
	waitDone(t, v.activate())
	waitDone(t, v.loadDetails(v.selectedID))

	v.Eggs.SetText("2")
	v.Lay.SetText("2026-03-05")
	waitDone(t, v.recordClutch())
	if len(v.clutches) != 1 || v.clutches[0].Eggs != 2 {
		t.Fatalf("clutches = %+v", v.clutches)
	}
	if !strings.Contains(v.Fertility.Text, "2") {
		t.Fatalf("fertility = %q", v.Fertility.Text)
	}
	v.selectedClutch = v.clutches[0].ID
	v.Hatch.SetText("2026-03-20")
	v.Rings.SetText("POR 24 7700001, POR 24 7700002")
	waitDone(t, v.registerOffspring())
	if len(v.clutches) != 1 || v.clutches[0].Hatched != 2 {
		t.Fatalf("hatched clutches = %+v", v.clutches)
	}
	if !strings.Contains(v.Fertility.Text, "100") {
		t.Fatalf("fertility after hatch = %q", v.Fertility.Text)
	}
	rows, err := service.Pigeons(v.dbPath, "7700001")
	if err != nil || len(rows) != 1 || rows[0].SireID != cock.ID || rows[0].DamID != hen.ID {
		t.Fatalf("offspring = %+v, %v", rows, err)
	}
}

// Limit case: recording without a selected pair or clutch explains what to
// choose; a non-numeric egg count is refused before the store.
func TestBreedingViewClutchLimits(t *testing.T) {
	v, _, _ := breedingViewFixture(t)
	cat := i18n.New("pt-PT")
	waitDone(t, v.recordClutch())
	if v.Message.Text != cat.T("breeding.select.required") {
		t.Fatalf("pair message = %q", v.Message.Text)
	}
	waitDone(t, v.registerOffspring())
	if v.Message.Text != cat.T("breeding.clutch.required") {
		t.Fatalf("clutch message = %q", v.Message.Text)
	}
	v.selectedID = "pair"
	v.Eggs.SetText("dois")
	waitDone(t, v.recordClutch())
	if v.Message.Text != cat.T("breeding.eggs.invalid") {
		t.Fatalf("eggs message = %q", v.Message.Text)
	}
}

// Invalid case: an invalid hatch date leaves the clutch open and stores no
// offspring.
func TestBreedingViewClutchInvalid(t *testing.T) {
	v, cock, hen := breedingViewFixture(t)
	v.Cock.SetSelectedIndex(v.indexOf(cock.ID))
	v.Hen.SetSelectedIndex(v.indexOf(hen.ID))
	waitDone(t, v.plan())
	v.selectedID = v.rows[0].ID
	v.Nest.SetText("Ninho A")
	v.Start.SetText("2026-03-01")
	waitDone(t, v.activate())
	waitDone(t, v.loadDetails(v.selectedID))
	v.Eggs.SetText("1")
	waitDone(t, v.recordClutch())
	v.selectedClutch = v.clutches[0].ID
	v.Hatch.SetText("data-errada")
	v.Rings.SetText("POR 24 7700003")
	waitDone(t, v.registerOffspring())
	if v.clutches[0].Hatched != 0 || v.clutches[0].HatchDate != "" {
		t.Fatalf("invalid hatch updated the clutch: %+v", v.clutches[0])
	}
	rows, err := service.Pigeons(v.dbPath, "7700003")
	if err != nil || len(rows) != 0 {
		t.Fatalf("invalid offspring stored: %+v, %v", rows, err)
	}
}
