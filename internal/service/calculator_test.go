// SPDX-License-Identifier: MIT

package service

import (
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: parents, grandparents and typed external ancestors fill the
// side; the stored sex tells the window which column to pre-select.
func TestPigeonCalculatorSideTypical(t *testing.T) {
	db := filepath.Join(t.TempDir(), "calc.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	sire, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 8300001", SireOrigin: "Avô Externo"})
	if err != nil {
		t.Fatal(err)
	}
	dam, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 8300002", SireOrigin: "Externo A", DamOrigin: "Externa B"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 8300003", Sex: "F",
		SireID: sire.ID, DamID: dam.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	side, sex, err := PigeonCalculatorSide(db, child.Ring)
	if err != nil {
		t.Fatal(err)
	}
	if sex != "F" || side.Self != child.Ring || side.Sire != sire.Ring || side.Dam != dam.Ring {
		t.Fatalf("side = %+v sex=%q", side, sex)
	}
	if side.SireSire != "Avô Externo" || side.DamSire != "Externo A" || side.DamDam != "Externa B" {
		t.Fatalf("grandparents = %+v", side)
	}
}

// Limit case: a founder has only its own ring and empty ancestor fields.
func TestPigeonCalculatorSideFounder(t *testing.T) {
	db := filepath.Join(t.TempDir(), "founder.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Sul"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 8400001", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	side, sex, err := PigeonCalculatorSide(db, bird.Ring)
	if err != nil {
		t.Fatal(err)
	}
	if side.Self != bird.Ring || side.Sire != "" || side.Dam != "" || side.SireSire != "" || sex != "M" {
		t.Fatalf("founder side = %+v sex=%q", side, sex)
	}
}

// Invalid case: an unknown bird is reported as missing.
func TestPigeonCalculatorSideMissing(t *testing.T) {
	db := filepath.Join(t.TempDir(), "empty.sqlite")
	if _, _, err := PigeonCalculatorSide(db, "POR 24 9999999"); err == nil {
		t.Fatal("missing bird accepted")
	}
}
