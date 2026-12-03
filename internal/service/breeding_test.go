// SPDX-License-Identifier: MIT

package service

import (
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func breedingFixture(t *testing.T) (string, string, string) {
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
	cock, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7400001", Name: "Macho", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	hen, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7400002", Name: "Fêmea", Sex: "F"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return db, cock.ID, hen.ID
}

// Typical case: a pair is planned with a new season, listed with readable
// labels and then activated with its nest and start date.
func TestBreedingPairRoundTrip(t *testing.T) {
	db, cock, hen := breedingFixture(t)
	pair, err := PlanBreedingPair(db, "Temporada 2026", cock, hen)
	if err != nil {
		t.Fatal(err)
	}
	if pair.Status != "planeado" {
		t.Fatalf("planned status = %q", pair.Status)
	}
	rows, err := BreedingPairs(db)
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
	if rows[0].Season != "Temporada 2026" || rows[0].Cock == "" || rows[0].Hen == "" {
		t.Fatalf("row = %+v", rows[0])
	}
	if err := ActivateBreedingPair(db, pair.ID, "Ninho A", "2026-03-01"); err != nil {
		t.Fatal(err)
	}
	rows, err = BreedingPairs(db)
	if err != nil || rows[0].Status != "ativo" || rows[0].Nest != "Ninho A" {
		t.Fatalf("activated rows = %+v, %v", rows, err)
	}
}

// Limit case: an empty season name is allowed and the list starts empty.
func TestBreedingPairsEmptySeason(t *testing.T) {
	db, cock, hen := breedingFixture(t)
	rows, err := BreedingPairs(db)
	if err != nil || len(rows) != 0 {
		t.Fatalf("initial rows = %+v, %v", rows, err)
	}
	pair, err := PlanBreedingPair(db, "  ", cock, hen)
	if err != nil {
		t.Fatal(err)
	}
	if pair.SeasonID != "" {
		t.Fatalf("season = %q, want empty", pair.SeasonID)
	}
	rows, err = BreedingPairs(db)
	if err != nil || len(rows) != 1 || rows[0].Season != "" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
}

// Invalid case: swapped sexes and a missing bird are refused with the store
// keys, and activation needs an existing planned pair.
func TestBreedingPairInvalid(t *testing.T) {
	db, cock, hen := breedingFixture(t)
	if _, err := PlanBreedingPair(db, "2026", hen, cock); errorKey(err) != store.KeyPairCockFemale {
		t.Fatalf("swapped sexes error = %v", err)
	}
	if _, err := PlanBreedingPair(db, "2026", cock, "ausente"); errorKey(err) != store.KeyPigeonMissing {
		t.Fatalf("missing bird error = %v", err)
	}
	if err := ActivateBreedingPair(db, "ausente", "Ninho", "2026-03-01"); errorKey(err) != store.KeyPairMissing {
		t.Fatalf("missing pair error = %v", err)
	}
}

// Typical case: a clutch on an active pair produces offspring already linked
// to both parents and the fertility report counts the eggs and hatchlings.
func TestBreedingClutchAndOffspring(t *testing.T) {
	db, cock, hen := breedingFixture(t)
	pair, err := PlanBreedingPair(db, "2026", cock, hen)
	if err != nil {
		t.Fatal(err)
	}
	if err := ActivateBreedingPair(db, pair.ID, "Ninho A", "2026-03-01"); err != nil {
		t.Fatal(err)
	}
	clutch, err := RecordClutch(db, pair.ID, 2, "2026-03-05", "primeira")
	if err != nil {
		t.Fatal(err)
	}
	if clutch.Eggs != 2 {
		t.Fatalf("clutch = %+v", clutch)
	}
	rows, err := Clutches(db, pair.ID)
	if err != nil || len(rows) != 1 {
		t.Fatalf("clutches = %+v, %v", rows, err)
	}
	chicks, err := RegisterOffspring(db, clutch.ID, "2026-03-20", []string{"POR 24 7500001", "POR 24 7500002"})
	if err != nil || len(chicks) != 2 {
		t.Fatalf("offspring = %+v, %v", chicks, err)
	}
	for _, chick := range chicks {
		if chick.SireID != cock || chick.DamID != hen {
			t.Fatalf("chick parents = %q, %q", chick.SireID, chick.DamID)
		}
	}
	report, err := FertilityReport(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Total.Eggs != 2 || report.Total.Hatched != 2 || report.Total.HatchRate != 100 {
		t.Fatalf("report = %+v", report.Total)
	}
}

// Limit case: an unobserved egg count is accepted; hatching still counts the
// birds and the rate stays undefined until eggs are known.
func TestBreedingClutchWithoutEggCount(t *testing.T) {
	db, cock, hen := breedingFixture(t)
	pair, err := PlanBreedingPair(db, "", cock, hen)
	if err != nil {
		t.Fatal(err)
	}
	if err := ActivateBreedingPair(db, pair.ID, "Ninho", "2026-03-01"); err != nil {
		t.Fatal(err)
	}
	clutch, err := RecordClutch(db, pair.ID, 0, "", "")
	if err != nil {
		t.Fatal(err)
	}
	chicks, err := RegisterOffspring(db, clutch.ID, "2026-03-20", []string{"POR 24 7500003"})
	if err != nil || len(chicks) != 1 {
		t.Fatalf("offspring = %+v, %v", chicks, err)
	}
	report, err := FertilityReport(db, "")
	if err != nil {
		t.Fatal(err)
	}
	if report.Total.Hatched != 1 || report.Total.HatchRate != 0 {
		t.Fatalf("report = %+v", report.Total)
	}
}

// Invalid case: a planned pair has no clutch, more chicks than eggs are
// refused, and an unknown clutch cannot hatch.
func TestBreedingClutchInvalid(t *testing.T) {
	db, cock, hen := breedingFixture(t)
	pair, err := PlanBreedingPair(db, "2026", cock, hen)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordClutch(db, pair.ID, 1, "", ""); errorKey(err) != store.KeyPairNotActive {
		t.Fatalf("planned pair clutch error = %v", err)
	}
	if err := ActivateBreedingPair(db, pair.ID, "Ninho", "2026-03-01"); err != nil {
		t.Fatal(err)
	}
	clutch, err := RecordClutch(db, pair.ID, 1, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RegisterOffspring(db, clutch.ID, "2026-03-20", []string{"POR 24 7500004", "POR 24 7500005"}); errorKey(err) != store.KeyOffspringTooMany {
		t.Fatalf("too many chicks error = %v", err)
	}
	if _, err := RegisterOffspring(db, "ausente", "2026-03-20", []string{"POR 24 7500006"}); errorKey(err) != store.KeyClutchMissing {
		t.Fatalf("unknown clutch error = %v", err)
	}
}
