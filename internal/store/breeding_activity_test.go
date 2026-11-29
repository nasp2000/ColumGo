// SPDX-License-Identifier: MIT

package store

import "testing"

// activeBreedingFixture plans a pair and moves it into a nest.
func activeBreedingFixture(t *testing.T) (*Store, string, *BreedingPair, *Pigeon, *Pigeon) {
	t.Helper()
	s, seasonID, cock, hen, _ := pairBreedingFixture(t)
	planned, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
	})
	if err != nil {
		t.Fatal(err)
	}
	pair, err := s.ActivatePair(planned.ID, PairActivation{
		Nest: "Ninho A", StartDate: "2026-03-01",
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, seasonID, pair, cock, hen
}

func countRows(t *testing.T, s *Store, table string) int {
	t.Helper()
	var n int
	if err := s.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Typical case: activation stores the nest and start date, and only active
// pairs appear in the active list for their season.
func TestActivatePairAndListActive(t *testing.T) {
	s, seasonID, pair, cock, hen := activeBreedingFixture(t)
	if pair.Status != "ativo" || pair.Nest != "Ninho A" || pair.StartDate != "2026-03-01" {
		t.Fatalf("activated pair = %+v", pair)
	}

	active, err := s.ActiveBreedingPairs(seasonID)
	if err != nil || len(active) != 1 || active[0].ID != pair.ID {
		t.Fatalf("ActiveBreedingPairs = %+v, %v", active, err)
	}
	other, err := s.CreateSeason(SeasonInput{Name: "Temporada 2027"})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := s.ActiveBreedingPairs(other.ID)
	if err != nil || len(empty) != 0 {
		t.Fatalf("other season active pairs = %+v, %v", empty, err)
	}

	if _, err := s.ActivatePair(pair.ID, PairActivation{Nest: "Outro"}); errorKey(t, err) != KeyPairNotPlanned {
		t.Fatal("an active pair must not be activated twice")
	}
	if _, err := s.ActivatePair("ausente", PairActivation{Nest: "Ninho B"}); errorKey(t, err) != KeyPairMissing {
		t.Fatal("an unknown pair must be rejected")
	}

	planned, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ActivatePair(planned.ID, PairActivation{Nest: "  "}); errorKey(t, err) != KeyPairNestRequired {
		t.Fatal("activation without a nest must be rejected")
	}
	if _, err := s.ActivatePair(planned.ID, PairActivation{
		Nest: "Ninho B", StartDate: "2026-99-99",
	}); errorKey(t, err) != KeyPairDateInvalid {
		t.Fatal("an invalid start date must be rejected")
	}
	stored, _, err := s.FindBreedingPair(planned.ID)
	if err != nil || stored.Status != "planeado" || stored.Nest != "" {
		t.Fatalf("rejected activation changed the pair: %+v, %v", stored, err)
	}
}

// Boundary case: only active pairs can have clutches; invalid counts and
// dates are rejected without writing a row.
func TestRecordClutchRequiresActivePair(t *testing.T) {
	s, seasonID, cock, hen, _ := pairBreedingFixture(t)
	planned, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordClutch(planned.ID, ClutchInput{Eggs: 2}); errorKey(t, err) != KeyPairNotActive {
		t.Fatal("a planned pair cannot have a clutch")
	}
	pair, err := s.ActivatePair(planned.ID, PairActivation{Nest: "Ninho A"})
	if err != nil {
		t.Fatal(err)
	}

	clutch, err := s.RecordClutch(pair.ID, ClutchInput{
		Eggs: 2, LayDate: "2026-03-20", Notes: "primeira postura",
	})
	if err != nil {
		t.Fatal(err)
	}
	if clutch.PairID != pair.ID || clutch.Eggs != 2 || clutch.LayDate != "2026-03-20" ||
		clutch.Hatched != 0 || clutch.Notes != "primeira postura" {
		t.Fatalf("recorded clutch = %+v", clutch)
	}
	clutches, err := s.Clutches(pair.ID)
	if err != nil || len(clutches) != 1 || clutches[0].ID != clutch.ID {
		t.Fatalf("Clutches = %+v, %v", clutches, err)
	}

	if _, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: -1}); errorKey(t, err) != KeyClutchEggsInvalid {
		t.Fatal("a negative egg count must be rejected")
	}
	if _, err := s.RecordClutch(pair.ID, ClutchInput{
		Eggs: 1, LayDate: "2026-13-01",
	}); errorKey(t, err) != KeyClutchDateInvalid {
		t.Fatal("an invalid laying date must be rejected")
	}
	if n := countRows(t, s, "clutch"); n != 1 {
		t.Fatalf("clutch rows after rejections = %d", n)
	}
}

// Typical case: registering hatched birds links them to the pair, fills in
// the clutch and lists them as descendants.
func TestRegisterOffspringAndList(t *testing.T) {
	s, _, pair, _, _ := activeBreedingFixture(t)
	clutch, err := s.RecordClutch(pair.ID, ClutchInput{
		Eggs: 3, LayDate: "2026-03-20",
	})
	if err != nil {
		t.Fatal(err)
	}
	young, err := s.RegisterOffspring(clutch.ID, "2026-04-10", "M", []string{
		"POR 24 7000401", "POR 24 7000402",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(young) != 2 {
		t.Fatalf("offspring count = %d", len(young))
	}
	for _, bird := range young {
		if bird.SireID != pair.CockID || bird.DamID != pair.HenID ||
			bird.BirthDate != "2026-04-10" || bird.BirthPrecision != "dia" || bird.Sex != "M" {
			t.Fatalf("offspring = %+v", bird)
		}
	}
	stored, found, err := s.FindClutch(clutch.ID)
	if err != nil || !found || stored.Hatched != 2 || stored.HatchDate != "2026-04-10" {
		t.Fatalf("clutch after hatch = %+v, %v, %v", stored, found, err)
	}
	offspring, err := s.Offspring(pair.ID)
	if err != nil || len(offspring) != 2 {
		t.Fatalf("Offspring = %+v, %v", offspring, err)
	}
}

// Invalid case: too many chicks, a repeated ring, a bad date and an unknown
// clutch are all rejected without partial writes.
func TestRegisterOffspringRejectsInvalidInput(t *testing.T) {
	s, _, pair, _, _ := activeBreedingFixture(t)
	large, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: 1})
	if err != nil {
		t.Fatal(err)
	}
	small, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: 3})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.RegisterOffspring(large.ID, "2026-04-10", "?", []string{
		"POR 24 7000410", "POR 24 7000411",
	}); errorKey(t, err) != KeyOffspringTooMany {
		t.Fatal("more chicks than eggs must be rejected")
	}
	if _, err := s.RegisterOffspring(small.ID, "2026-13-01", "?", []string{
		"POR 24 7000412",
	}); errorKey(t, err) != KeyClutchDateInvalid {
		t.Fatal("an invalid hatch date must be rejected")
	}
	if _, err := s.RegisterOffspring(small.ID, "2026-04-10", "?", []string{
		"POR 24 7000413", "POR 24 7000413",
	}); errorKey(t, err) != KeyRingDuplicate {
		t.Fatal("a repeated ring must be rejected")
	}
	if _, err := s.RegisterOffspring("ausente", "2026-04-10", "?", []string{
		"POR 24 7000414",
	}); errorKey(t, err) != KeyClutchMissing {
		t.Fatal("an unknown clutch must be rejected")
	}
	if n := countRows(t, s, "pigeon"); n != 3 {
		t.Fatalf("pigeon rows after rejections = %d, want the three parents", n)
	}
	stored, _, err := s.FindClutch(small.ID)
	if err != nil || stored.Hatched != 0 || stored.HatchDate != "" {
		t.Fatalf("rejected hatch changed the clutch: %+v, %v", stored, err)
	}
}

// Regression: two written forms of the same ring number in one clutch are a
// duplicate even though their formatted ring text differs.
func TestRegisterOffspringRejectsSameNumberDifferentForm(t *testing.T) {
	s, _, pair, _, _ := activeBreedingFixture(t)
	clutch, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(clutch.ID, "2026-04-10", "?", []string{
		"POR 24 7000420", "7000420/24",
	}); errorKey(t, err) != KeyRingDuplicate {
		t.Fatal("two forms of the same ring number must be rejected")
	}
	if n := countRows(t, s, "pigeon"); n != 3 {
		t.Fatalf("pigeon rows after rejection = %d, want the three parents", n)
	}
}

// Boundary: a clutch whose egg count was not observed (0) can still register
// the hatched birds.
func TestRegisterOffspringZeroEggsBoundary(t *testing.T) {
	s, _, pair, _, _ := activeBreedingFixture(t)
	clutch, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: 0})
	if err != nil {
		t.Fatal(err)
	}
	young, err := s.RegisterOffspring(clutch.ID, "2026-04-10", "F", []string{
		"POR 24 7000430",
	})
	if err != nil || len(young) != 1 {
		t.Fatalf("offspring for unobserved clutch = %+v, %v", young, err)
	}
}

// Regression: a clutch that already hatched cannot be registered a second
// time, so the hatch count is not silently overwritten.
func TestRegisterOffspringRejectsAlreadyHatchedClutch(t *testing.T) {
	s, _, pair, _, _ := activeBreedingFixture(t)
	clutch, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(clutch.ID, "2026-04-10", "M", []string{
		"POR 24 7000440",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(clutch.ID, "2026-04-10", "M", []string{
		"POR 24 7000441",
	}); errorKey(t, err) != KeyClutchAlreadyHatched {
		t.Fatal("a hatched clutch must not be registered twice")
	}
	if n := countRows(t, s, "pigeon"); n != 4 {
		t.Fatalf("pigeon rows after second registration = %d, want four", n)
	}
}

// Invalid case: a clutch belonging to a pair that is no longer active cannot
// register offspring.
func TestRegisterOffspringRejectsInactivePair(t *testing.T) {
	s, _, pair, _, _ := activeBreedingFixture(t)
	clutch, err := s.RecordClutch(pair.ID, ClutchInput{Eggs: 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE breeding_pair SET status='terminado' WHERE id=?`,
		pair.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(clutch.ID, "2026-04-10", "M", []string{
		"POR 24 7000450",
	}); errorKey(t, err) != KeyPairNotActive {
		t.Fatal("a clutch of a terminated pair must not register offspring")
	}
}
