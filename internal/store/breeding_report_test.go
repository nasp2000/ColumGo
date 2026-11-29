// SPDX-License-Identifier: MIT

package store

import "testing"

// fertilityFixture makes two seasons and two unrelated active-ready pairs.
func fertilityFixture(t *testing.T) (*Store, string, string, *Pigeon, *Pigeon, *Pigeon, *Pigeon) {
	t.Helper()
	s, seasonA, cockA, henA, _ := pairBreedingFixture(t)
	seasonB, err := s.CreateSeason(SeasonInput{Name: "Temporada 2027"})
	if err != nil {
		t.Fatal(err)
	}
	cockB, err := s.CreatePigeon(PigeonInput{LoftID: cockA.LoftID, Ring: "POR 24 7000204"})
	if err != nil {
		t.Fatal(err)
	}
	henB, err := s.CreatePigeon(PigeonInput{LoftID: cockA.LoftID, Ring: "POR 24 7000205"})
	if err != nil {
		t.Fatal(err)
	}
	return s, seasonA, seasonB.ID, cockA, henA, cockB, henB
}

func fertilityActivePair(t *testing.T, s *Store, cock, hen *Pigeon, seasonID string) *BreedingPair {
	t.Helper()
	planned, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
	})
	if err != nil {
		t.Fatal(err)
	}
	pair, err := s.ActivatePair(planned.ID, PairActivation{Nest: "Ninho " + cock.Ring})
	if err != nil {
		t.Fatal(err)
	}
	return pair
}

func assertCounts(t *testing.T, scope string, got FertilityCounts, pairs, clutches, eggs, hatched, unhatched int, rate float64) {
	t.Helper()
	if got.Pairs != pairs || got.Clutches != clutches || got.Eggs != eggs ||
		got.Hatched != hatched || got.Unhatched != unhatched {
		t.Fatalf("%s counts = %+v, want pairs=%d clutches=%d eggs=%d hatched=%d unhatched=%d",
			scope, got, pairs, clutches, eggs, hatched, unhatched)
	}
	if diff := got.HatchRate - rate; diff > 0.0001 || diff < -0.0001 {
		t.Fatalf("%s HatchRate = %v, want %v", scope, got.HatchRate, rate)
	}
}

// Typical case: totals, per-season and per-pair rows come only from recorded
// clutches and hatched birds. A filter restricts the scope to one season.
func TestFertilityReportAggregatesRecordedData(t *testing.T) {
	s, seasonA, seasonB, cockA, henA, cockB, henB := fertilityFixture(t)
	pairA := fertilityActivePair(t, s, cockA, henA, seasonA)
	pairB := fertilityActivePair(t, s, cockB, henB, seasonB)

	first, err := s.RecordClutch(pairA.ID, ClutchInput{Eggs: 3, LayDate: "2026-03-20"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(first.ID, "2026-04-10", "M", []string{
		"POR 24 7000301", "POR 24 7000302",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordClutch(pairA.ID, ClutchInput{Eggs: 2}); err != nil {
		t.Fatal(err)
	}
	third, err := s.RecordClutch(pairB.ID, ClutchInput{Eggs: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(third.ID, "2027-04-10", "F", []string{
		"POR 24 7000303", "POR 24 7000304", "POR 24 7000305",
	}); err != nil {
		t.Fatal(err)
	}

	report, err := s.FertilityReport("")
	if err != nil {
		t.Fatal(err)
	}
	assertCounts(t, "all seasons", report.Total, 2, 3, 9, 5, 4, 500.0/9.0)
	if len(report.Seasons) != 2 || len(report.Pairs) != 2 {
		t.Fatalf("report rows = %d seasons, %d pairs", len(report.Seasons), len(report.Pairs))
	}
	seasons := map[string]FertilitySeason{}
	for _, season := range report.Seasons {
		seasons[season.ID] = season
	}
	assertCounts(t, "season 2026", seasons[seasonA].FertilityCounts, 1, 2, 5, 2, 3, 40)
	if seasons[seasonA].Name != "Temporada 2026" {
		t.Fatalf("season A name = %q", seasons[seasonA].Name)
	}
	assertCounts(t, "season 2027", seasons[seasonB].FertilityCounts, 1, 1, 4, 3, 1, 75)
	if seasons[seasonB].Name != "Temporada 2027" {
		t.Fatalf("season B name = %q", seasons[seasonB].Name)
	}
	pairs := map[string]FertilityPair{}
	for _, pair := range report.Pairs {
		pairs[pair.ID] = pair
	}
	assertCounts(t, "pair A", pairs[pairA.ID].FertilityCounts, 1, 2, 5, 2, 3, 40)
	assertCounts(t, "pair B", pairs[pairB.ID].FertilityCounts, 1, 1, 4, 3, 1, 75)

	filtered, err := s.FertilityReport(seasonA)
	if err != nil {
		t.Fatal(err)
	}
	if filtered.SeasonID != seasonA {
		t.Fatalf("filtered SeasonID = %q", filtered.SeasonID)
	}
	assertCounts(t, "filtered", filtered.Total, 1, 2, 5, 2, 3, 40)
	if len(filtered.Seasons) != 1 || len(filtered.Pairs) != 1 {
		t.Fatalf("filtered rows = %d seasons, %d pairs", len(filtered.Seasons), len(filtered.Pairs))
	}
}

// Boundary case: an empty database, a season without clutches and a clutch
// whose eggs were not observed all produce zero totals and no division error.
func TestFertilityReportEmptyAndUnobservedEggs(t *testing.T) {
	s, _ := tempDB(t)
	empty, err := s.FertilityReport("")
	if err != nil {
		t.Fatal(err)
	}
	assertCounts(t, "empty database", empty.Total, 0, 0, 0, 0, 0, 0)
	if len(empty.Seasons) != 0 || len(empty.Pairs) != 0 {
		t.Fatalf("empty report has %d seasons and %d pairs", len(empty.Seasons), len(empty.Pairs))
	}

	s2, seasonID, cock, hen, _ := pairBreedingFixture(t)
	if _, err := s2.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
	}); err != nil {
		t.Fatal(err)
	}
	planned, err := s2.FertilityReport(seasonID)
	if err != nil {
		t.Fatal(err)
	}
	assertCounts(t, "only a planned pair", planned.Total, 0, 0, 0, 0, 0, 0)

	pair := fertilityActivePair(t, s2, cock, hen, seasonID)
	clutch, err := s2.RecordClutch(pair.ID, ClutchInput{Eggs: 0})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s2.RegisterOffspring(clutch.ID, "2026-04-10", "?", []string{
		"POR 24 7000310",
	}); err != nil {
		t.Fatal(err)
	}
	observed, err := s2.FertilityReport(seasonID)
	if err != nil {
		t.Fatal(err)
	}
	assertCounts(t, "unobserved clutch", observed.Total, 1, 1, 0, 1, 0, 0)
	stored, _, err := s2.FindClutch(clutch.ID)
	if err != nil || stored.Hatched != 1 {
		t.Fatalf("clutch = %+v, %v", stored, err)
	}
}

// Invalid case: a report can only be filtered by a season that exists.
func TestFertilityReportRejectsUnknownSeason(t *testing.T) {
	s, _, _, _, _, _, _ := fertilityFixture(t)
	if _, err := s.FertilityReport("ausente"); errorKey(t, err) != KeySeasonMissing {
		t.Fatal("an unknown season must be rejected")
	}
}
