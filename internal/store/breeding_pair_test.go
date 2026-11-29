// SPDX-License-Identifier: MIT

package store

import "testing"

// pairBreedingFixture makes one season and three unrelated birds.
func pairBreedingFixture(t *testing.T) (*Store, string, *Pigeon, *Pigeon, *Pigeon) {
	t.Helper()
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	season, err := s.CreateSeason(SeasonInput{Name: "Temporada 2026"})
	if err != nil {
		t.Fatal(err)
	}
	birds := make([]*Pigeon, 0, 3)
	for _, ring := range []string{"POR 24 7000201", "POR 24 7000202", "POR 24 7000203"} {
		bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: ring})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	return s, season.ID, birds[0], birds[1], birds[2]
}

func breedingPairCount(t *testing.T, s *Store) int {
	t.Helper()
	var n int
	if err := s.DB().QueryRow(`SELECT count(*) FROM breeding_pair`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Typical case: a planned pair is stored as "planeado" and listed only for
// its season.
func TestPlanPairAndListBySeason(t *testing.T) {
	s, seasonID, cock, hen, _ := pairBreedingFixture(t)
	pair, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if pair.CockID != cock.ID || pair.HenID != hen.ID || pair.SeasonID != seasonID ||
		pair.Status != "planeado" {
		t.Fatalf("planned pair = %+v", pair)
	}

	pairs, err := s.BreedingPairs(seasonID)
	if err != nil || len(pairs) != 1 || pairs[0].ID != pair.ID {
		t.Fatalf("BreedingPairs = %+v, %v", pairs, err)
	}
	all, err := s.BreedingPairs("")
	if err != nil || len(all) != 1 {
		t.Fatalf("BreedingPairs all = %+v, %v", all, err)
	}
	other, err := s.CreateSeason(SeasonInput{Name: "Temporada 2027"})
	if err != nil {
		t.Fatal(err)
	}
	empty, err := s.BreedingPairs(other.ID)
	if err != nil || len(empty) != 0 {
		t.Fatalf("other season pairs = %+v, %v", empty, err)
	}
}

// Boundary case: unknown birds and unknown seasons are rejected before any
// row is written.
func TestPlanPairRequiresExistingBirdsAndSeason(t *testing.T) {
	s, seasonID, cock, hen, _ := pairBreedingFixture(t)
	if _, err := s.PlanPair(BreedingPairInput{
		CockID: "ausente", HenID: hen.ID, SeasonID: seasonID,
	}); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown cock must be rejected")
	}
	if _, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: "ausente", SeasonID: seasonID,
	}); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown hen must be rejected")
	}
	if _, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: hen.ID, SeasonID: "ausente",
	}); errorKey(t, err) != KeySeasonMissing {
		t.Fatal("an unknown season must be rejected")
	}
	if breedingPairCount(t, s) != 0 {
		t.Fatal("a rejected pair was written")
	}
}

// Invalid case: the same bird cannot be both members of a pair.
func TestPlanPairRejectsSamePigeon(t *testing.T) {
	s, seasonID, cock, _, _ := pairBreedingFixture(t)
	_, err := s.PlanPair(BreedingPairInput{
		CockID: cock.ID, HenID: cock.ID, SeasonID: seasonID,
	})
	if errorKey(t, err) != KeyPairSamePigeon {
		t.Fatal("a pair with the same pigeon must be rejected")
	}
	if breedingPairCount(t, s) != 0 {
		t.Fatal("the invalid pair was written")
	}
}

// Invalid case: a parent and its descendant cannot be paired, in either
// direction. The guard also catches an indirect ancestor.
func TestPlanPairRejectsAncestryCycle(t *testing.T) {
	s, seasonID, a, b, c := pairBreedingFixture(t)
	if err := s.SetPigeonParents(b.ID, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonParents(c.ID, b.ID, ""); err != nil {
		t.Fatal(err)
	}
	for _, edge := range [][2]string{{a.ID, b.ID}, {b.ID, a.ID}, {a.ID, c.ID}} {
		_, err := s.PlanPair(BreedingPairInput{
			CockID: edge[0], HenID: edge[1], SeasonID: seasonID,
		})
		if errorKey(t, err) != KeyPairCycle {
			t.Fatalf("pair %q/%q must be rejected as a cycle", edge[0], edge[1])
		}
	}
	if breedingPairCount(t, s) != 0 {
		t.Fatal("an impossible pair was written")
	}
}
