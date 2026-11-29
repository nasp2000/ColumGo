// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// seedFertilityDB records two seasons, two active pairs, three clutches and
// five hatched birds. Nine eggs produced five hatchlings in total.
func seedFertilityDB(t *testing.T, db string) []*store.Pigeon {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	birds := make([]*store.Pigeon, 0, 5)
	for _, ring := range []string{
		"POR 24 7000601", "POR 24 7000602", "POR 24 7000603",
		"POR 24 7000604", "POR 24 7000605",
	} {
		bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loftID, Ring: ring})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	seasonA, err := s.CreateSeason(store.SeasonInput{Name: "Temporada 2026"})
	if err != nil {
		t.Fatal(err)
	}
	seasonB, err := s.CreateSeason(store.SeasonInput{Name: "Temporada 2027"})
	if err != nil {
		t.Fatal(err)
	}
	plan := func(cock, hen *store.Pigeon, seasonID string) *store.BreedingPair {
		pair, err := s.PlanPair(store.BreedingPairInput{
			CockID: cock.ID, HenID: hen.ID, SeasonID: seasonID,
		})
		if err != nil {
			t.Fatal(err)
		}
		pair, err = s.ActivatePair(pair.ID, store.PairActivation{Nest: "Ninho " + cock.ID})
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	pairA := plan(birds[0], birds[1], seasonA.ID)
	pairB := plan(birds[2], birds[3], seasonB.ID)

	first, err := s.RecordClutch(pairA.ID, store.ClutchInput{Eggs: 3})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(first.ID, "2026-04-10", "M", []string{
		"POR 24 7000701", "POR 24 7000702",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordClutch(pairA.ID, store.ClutchInput{Eggs: 2}); err != nil {
		t.Fatal(err)
	}
	third, err := s.RecordClutch(pairB.ID, store.ClutchInput{Eggs: 4})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.RegisterOffspring(third.ID, "2027-04-10", "F", []string{
		"POR 24 7000703", "POR 24 7000704", "POR 24 7000705",
	}); err != nil {
		t.Fatal(err)
	}
	return birds
}

func assertReportContains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, value := range want {
		if !strings.Contains(got, value) {
			t.Errorf("fertility report %q is missing %q", got, value)
		}
	}
}

// Typical case: the report covers every season and shows totals, per-season
// rows and per-pair rows built from recorded data.
func TestReproducaoFertilityReportAllSeasons(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedFertilityDB(t, db)
	cat := catalog()
	var out bytes.Buffer

	if err := reproducaoCommand([]string{
		"relatorio", "fertilidade", "--db", db,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	assertReportContains(t, got,
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.header"), cat.T("cli.reproducao.relatorio.todas")),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.pairs"), 2),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.clutches"), 3),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.eggs"), 9),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.hatched"), 5),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.unhatched"), 4),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.rate"), 500.0/9.0),
		cat.T("cli.reproducao.relatorio.seasons.header"),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.seasons.row"), "Temporada 2026", 1, 2, 5, 2, 40.0),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.seasons.row"), "Temporada 2027", 1, 1, 4, 3, 75.0),
		cat.T("cli.reproducao.relatorio.pairs.header"),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.pairs.row"), birds[0].Ring, birds[1].Ring, 2, 5, 2, 40.0),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.pairs.row"), birds[2].Ring, birds[3].Ring, 1, 4, 3, 75.0),
	)
	if strings.Contains(got, cat.T("cli.reproducao.relatorio.empty")) {
		t.Fatalf("report with data shows the empty message: %q", got)
	}
	if strings.Contains(got, "POR 2024 7000701") {
		t.Fatalf("report lists offspring instead of parents: %q", got)
	}
}

// Typical case: a season filter restricts totals and rows to that season.
func TestReproducaoFertilityReportBySeason(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedFertilityDB(t, db)
	cat := catalog()
	var out bytes.Buffer

	if err := reproducaoCommand([]string{
		"relatorio", "fertilidade", "--db", db, "--epoca", "temporada 2026",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	assertReportContains(t, got,
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.header"), "Temporada 2026"),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.pairs"), 1),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.clutches"), 2),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.eggs"), 5),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.hatched"), 2),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.unhatched"), 3),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.rate"), 40.0),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.pairs.row"), birds[0].Ring, birds[1].Ring, 2, 5, 2, 40.0),
	)
	if strings.Contains(got, cat.T("cli.reproducao.relatorio.seasons.header")) ||
		strings.Contains(got, birds[2].Ring) {
		t.Fatalf("filtered report shows other seasons: %q", got)
	}
}

// Boundary case: a database with no recorded clutches reports zeros and the
// empty message, with no per-season or per-pair section.
func TestReproducaoFertilityReportEmpty(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	createDB(t, db)
	cat := catalog()
	var out bytes.Buffer

	if err := reproducaoCommand([]string{
		"relatorio", "fertilidade", "--db", db,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	assertReportContains(t, got,
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.pairs"), 0),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.eggs"), 0),
		fmt.Sprintf(cat.T("cli.reproducao.relatorio.rate"), 0.0),
		cat.T("cli.reproducao.relatorio.empty"),
	)
	if strings.Contains(got, cat.T("cli.reproducao.relatorio.seasons.header")) ||
		strings.Contains(got, cat.T("cli.reproducao.relatorio.pairs.header")) {
		t.Fatalf("empty report has detail sections: %q", got)
	}
}

// Invalid case: an unknown season is rejected and nothing is printed.
func TestReproducaoFertilityReportUnknownSeason(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	seedFertilityDB(t, db)
	cat := catalog()
	var out bytes.Buffer

	err := reproducaoCommand([]string{
		"relatorio", "fertilidade", "--db", db, "--epoca", "inexistente",
	}, cat, &out)
	if err == nil || !strings.Contains(err.Error(), messagePrefix("cli.reproducao.season.missing")) {
		t.Fatalf("unknown season error = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("failed report wrote %q", out.String())
	}
}

// The report is fully translated in both shipped catalogues.
func TestReproducaoFertilityReportTranslated(t *testing.T) {
	keys := []string{
		"cli.reproducao.relatorio.todas", "cli.reproducao.relatorio.header",
		"cli.reproducao.relatorio.pairs", "cli.reproducao.relatorio.clutches",
		"cli.reproducao.relatorio.eggs", "cli.reproducao.relatorio.hatched",
		"cli.reproducao.relatorio.unhatched", "cli.reproducao.relatorio.rate",
		"cli.reproducao.relatorio.empty", "cli.reproducao.relatorio.seasons.header",
		"cli.reproducao.relatorio.seasons.row", "cli.reproducao.relatorio.sem.epoca",
		"cli.reproducao.relatorio.pairs.header", "cli.reproducao.relatorio.pairs.row",
		store.KeySeasonMissing,
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}

	db := filepath.Join(t.TempDir(), "data.sqlite")
	createDB(t, db)
	var out bytes.Buffer
	if err := reproducaoCommand([]string{
		"relatorio", "fertilidade", "--db", db,
	}, i18n.New("en"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Fertility report:") ||
		!strings.Contains(out.String(), "Recorded eggs: 0") {
		t.Fatalf("English report = %q", out.String())
	}
}
