// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

// seedReproducaoDB creates an empty database with one loft and three birds.
func seedReproducaoDB(t *testing.T, db string) []*store.Pigeon {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	birds := make([]*store.Pigeon, 0, 3)
	sexes := []string{"M", "F", "F"}
	for i, ring := range []string{"POR 24 7000301", "POR 24 7000302", "POR 24 7000303"} {
		bird, err := s.CreatePigeon(store.PigeonInput{
			LoftID: loftID, Ring: ring, Name: "Pombo " + ring, Sex: sexes[i],
		})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	return birds
}

func messagePrefix(catKey string) string {
	full := catalog().T(catKey)
	if i := strings.Index(full, "%s"); i >= 0 {
		return full[:i]
	}
	return full
}

// Typical case: create a season, plan a pair from two existing ring numbers
// and list the pairs of that season through the headless command.
func TestReproducaoSeasonAndPairRoundTrip(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	cat := catalog()
	var out bytes.Buffer

	if err := reproducaoCommand([]string{
		"epoca", "add", "--db", db, "--nome", "  Temporada 2026  ",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Temporada 2026") {
		t.Fatalf("season creation output = %q", out.String())
	}

	out.Reset()
	if err := reproducaoCommand([]string{
		"epoca", "list", "--db", db,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Temporada 2026") ||
		!strings.Contains(out.String(), fmt.Sprintf(cat.T("cli.reproducao.seasons.count"), 1)) {
		t.Fatalf("season list output = %q", out.String())
	}

	out.Reset()
	if err := reproducaoCommand([]string{
		"casal", "planear", "--db", db, "--macho", birds[0].Ring,
		"--femea", birds[1].Ring, "--epoca", "TEMPORADA 2026",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), birds[0].Ring) ||
		!strings.Contains(out.String(), birds[1].Ring) {
		t.Fatalf("pair creation output = %q", out.String())
	}

	out.Reset()
	if err := reproducaoCommand([]string{
		"casal", "list", "--db", db, "--epoca", "Temporada 2026",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		birds[0].Ring, birds[1].Ring, "planeado",
		fmt.Sprintf(cat.T("cli.reproducao.pairs.count"), 1),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("pair list output %q is missing %q", got, want)
		}
	}
	if strings.Contains(got, birds[2].Ring) {
		t.Fatalf("pair list shows an unplanned bird: %q", got)
	}
}

// Invalid case: the same ring cannot fill both places in a planned pair.
func TestReproducaoRejectsSamePigeon(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	cat := catalog()
	err := reproducaoCommand([]string{
		"epoca", "add", "--db", db, "--nome", "Temporada 2026",
	}, cat, &bytes.Buffer{})
	if err != nil {
		t.Fatal(err)
	}

	err = reproducaoCommand([]string{
		"casal", "planear", "--db", db, "--macho", birds[0].Ring,
		"--femea", birds[0].Ring, "--epoca", "Temporada 2026",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyPairSamePigeon)) {
		t.Fatalf("same-pigeon error = %v", err)
	}
	if n := rowCount(t, db, "breeding_pair"); n != 0 {
		t.Fatalf("invalid pair rows = %d", n)
	}
}

// Invalid case: a bird and its ancestor cannot be planned as a pair.
func TestReproducaoRejectsAncestryCycle(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	cat := catalog()
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateSeason(store.SeasonInput{Name: "Temporada 2026"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonParents(birds[1].ID, birds[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	err = reproducaoCommand([]string{
		"casal", "planear", "--db", db, "--macho", birds[0].Ring,
		"--femea", birds[1].Ring, "--epoca", "Temporada 2026",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyPairCycle)) {
		t.Fatalf("cycle error = %v", err)
	}
	if n := rowCount(t, db, "breeding_pair"); n != 0 {
		t.Fatalf("impossible pair rows = %d", n)
	}
}

// Boundary case: an unknown season is rejected without writing a pair.
func TestReproducaoRejectsUnknownSeason(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	cat := catalog()
	err := reproducaoCommand([]string{
		"casal", "planear", "--db", db, "--macho", birds[0].Ring,
		"--femea", birds[1].Ring, "--epoca", "inexistente",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix("cli.reproducao.season.missing")) {
		t.Fatalf("unknown season error = %v", err)
	}
	if n := rowCount(t, db, "breeding_pair"); n != 0 {
		t.Fatalf("pair written for an unknown season: %d", n)
	}
}
