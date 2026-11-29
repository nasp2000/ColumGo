// SPDX-License-Identifier: MIT

package store

import "testing"

// Typical case: a season is created with a trimmed name, default kind and
// readable notes, then found by name and listed.
func TestCreateSeasonAndList(t *testing.T) {
	s, _ := tempDB(t)
	season, err := s.CreateSeason(SeasonInput{
		Name: "  Temporada 2026  ", Notes: "  seleção  ",
	})
	if err != nil {
		t.Fatal(err)
	}
	if season.Name != "Temporada 2026" || season.Kind != "geral" || season.Notes != "seleção" {
		t.Fatalf("created season = %+v", season)
	}

	found, ok, err := s.FindSeason("TEMPORADA 2026")
	if err != nil || !ok || found.ID != season.ID {
		t.Fatalf("FindSeason by name = %+v, %v, %v", found, ok, err)
	}
	found, ok, err = s.FindSeason(season.ID)
	if err != nil || !ok || found.Name != season.Name {
		t.Fatalf("FindSeason by id = %+v, %v, %v", found, ok, err)
	}

	seasons, err := s.Seasons()
	if err != nil || len(seasons) != 1 || seasons[0].ID != season.ID {
		t.Fatalf("Seasons = %+v, %v", seasons, err)
	}
}

// Boundary case: a missing name is rejected; an unknown id or name is a
// lookup miss, not an error.
func TestSeasonRequiresNameAndFindReportsMissing(t *testing.T) {
	s, _ := tempDB(t)
	if _, err := s.CreateSeason(SeasonInput{Name: "   "}); errorKey(t, err) != KeySeasonNameRequired {
		t.Fatal("an empty season name must be rejected")
	}
	if _, ok, err := s.FindSeason("inexistente"); err != nil || ok {
		t.Fatalf("FindSeason unknown = %v, %v", ok, err)
	}
	seasons, err := s.Seasons()
	if err != nil || len(seasons) != 0 {
		t.Fatalf("Seasons after rejection = %+v, %v", seasons, err)
	}
}
