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

// seedPlannedBreedingPair creates the database, season, birds and planned
// pair used by the active-pair and clutch commands.
func seedPlannedBreedingPair(t *testing.T, db string) (string, []*store.Pigeon) {
	t.Helper()
	birds := seedReproducaoDB(t, db)
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	season, err := s.CreateSeason(store.SeasonInput{Name: "Temporada 2026"})
	if err != nil {
		t.Fatal(err)
	}
	pair, err := s.PlanPair(store.BreedingPairInput{
		CockID: birds[0].ID, HenID: birds[1].ID, SeasonID: season.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	return pair.ID, birds
}

// Typical case: activating a pair stores its nest and the active list shows
// it with the two rings.
func TestReproducaoActivatePairAndListActive(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	pairID, birds := seedPlannedBreedingPair(t, db)
	cat := catalog()
	var out bytes.Buffer

	if err := reproducaoCommand([]string{
		"casal", "ativar", "--db", db, "--id", pairID,
		"--ninho", "Ninho A", "--inicio", "2026-03-01",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), birds[0].Ring) ||
		!strings.Contains(out.String(), "Ninho A") {
		t.Fatalf("activation output = %q", out.String())
	}

	out.Reset()
	if err := reproducaoCommand([]string{
		"casal", "ativos", "--db", db, "--epoca", "Temporada 2026",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		birds[0].Ring, birds[1].Ring, "Ninho A", "2026-03-01",
		fmt.Sprintf(cat.T("cli.reproducao.pairs.active.count"), 1),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("active pair list %q is missing %q", got, want)
		}
	}

	err := reproducaoCommand([]string{
		"casal", "ativar", "--db", db, "--id", pairID, "--ninho", "Ninho B",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyPairNotPlanned)) {
		t.Fatalf("reactivation error = %v", err)
	}
	// A fresh planned pair is needed because the first one is now active.
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	fresh, err := s.PlanPair(store.BreedingPairInput{
		CockID: birds[0].ID, HenID: birds[2].ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	err = reproducaoCommand([]string{
		"casal", "ativar", "--db", db, "--id", fresh.ID, "--ninho", "  ",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyPairNestRequired)) {
		t.Fatalf("missing nest error = %v", err)
	}
}

// Typical case: record a clutch, then register and list its hatched birds.
func TestReproducaoClutchAndOffspring(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	pairID, birds := seedPlannedBreedingPair(t, db)
	cat := catalog()
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ActivatePair(pairID, store.PairActivation{Nest: "Ninho A"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := reproducaoCommand([]string{
		"ninhada", "registar", "--db", db, "--casal", pairID,
		"--ovos", "2", "--postura", "2026-03-20",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), messagePrefix("cli.reproducao.clutch.added")) {
		t.Fatalf("clutch output = %q", out.String())
	}

	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	clutches, err := s.Clutches(pairID)
	if err != nil || len(clutches) != 1 {
		t.Fatalf("Clutches = %+v, %v", clutches, err)
	}
	clutchID := clutches[0].ID
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := reproducaoCommand([]string{
		"ninhada", "list", "--db", db, "--casal", pairID,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), clutchID) ||
		!strings.Contains(out.String(), fmt.Sprintf(cat.T("cli.reproducao.clutches.count"), 1)) {
		t.Fatalf("clutch list output = %q", out.String())
	}

	rings := []string{"POR 2024 7000501", "POR 2024 7000502"}
	out.Reset()
	if err := reproducaoCommand([]string{
		"descendencia", "registar", "--db", db, "--ninhada", clutchID,
		"--anilhas", strings.Join(rings, ","), "--nascimento", "2026-04-10", "--sexo", "M",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), fmt.Sprintf(cat.T("cli.reproducao.offspring.added"), 2, clutchID)) {
		t.Fatalf("offspring registration output = %q", out.String())
	}

	out.Reset()
	if err := reproducaoCommand([]string{
		"descendencia", "list", "--db", db, "--casal", pairID,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		rings[0], rings[1], "2026-04-10",
		fmt.Sprintf(cat.T("cli.reproducao.offspring.count"), 2),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("offspring list %q is missing %q", got, want)
		}
	}
	if strings.Contains(got, birds[0].Ring) {
		t.Fatalf("offspring list shows a parent: %q", got)
	}

	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stored, _, err := s.FindClutch(clutchID)
	if err != nil || stored.Hatched != 2 || stored.HatchDate != "2026-04-10" {
		t.Fatalf("clutch after registration = %+v, %v", stored, err)
	}
	offspring, err := s.Offspring(pairID)
	if err != nil || len(offspring) != 2 {
		t.Fatalf("Offspring = %+v, %v", offspring, err)
	}
	for _, bird := range offspring {
		if bird.SireID != birds[0].ID || bird.DamID != birds[1].ID {
			t.Fatalf("offspring parents = %q/%q", bird.SireID, bird.DamID)
		}
	}
}

// Invalid case: a planned pair cannot have a clutch and a repeated ring is
// rejected without registering either bird.
func TestReproducaoBreedingRejectsInvalidInput(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	pairID, _ := seedPlannedBreedingPair(t, db)
	cat := catalog()

	err := reproducaoCommand([]string{
		"ninhada", "registar", "--db", db, "--casal", pairID, "--ovos", "2",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyPairNotActive)) {
		t.Fatalf("clutch on planned pair error = %v", err)
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ActivatePair(pairID, store.PairActivation{Nest: "Ninho A"}); err != nil {
		t.Fatal(err)
	}
	clutch, err := s.RecordClutch(pairID, store.ClutchInput{Eggs: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	err = reproducaoCommand([]string{
		"descendencia", "registar", "--db", db, "--ninhada", clutch.ID,
		"--anilhas", "POR 24 7000510,POR 24 7000510", "--nascimento", "2026-04-10",
	}, cat, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyRingDuplicate)) {
		t.Fatalf("repeated ring error = %v", err)
	}
	if n := rowCount(t, db, "pigeon"); n != 3 {
		t.Fatalf("pigeon rows after rejection = %d", n)
	}
}
