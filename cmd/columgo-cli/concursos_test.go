// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// addTestRace records one race through the command under test and returns its
// id from the store, so assertions never parse printed identifiers.
func addTestRace(t *testing.T, db string, args ...string) string {
	t.Helper()
	cat := catalog()
	var out bytes.Buffer
	full := append([]string{"add", "--db", db}, args...)
	if err := concursosCommand(full, cat, &out); err != nil {
		t.Fatalf("add race: %v", err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	races, err := s.Races()
	if err != nil || len(races) != 1 {
		t.Fatalf("races = %+v, %v", races, err)
	}
	return races[0].ID
}

func assertConcursosContains(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, value := range want {
		if !strings.Contains(got, value) {
			t.Errorf("command output %q is missing %q", got, value)
		}
	}
}

// Typical case: add a race in a season, inscribe a bird, register its arrival
// and list the race. Speed is the reference 500000 m / 150 min.
func TestConcursosRoundTrip(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	season, err := s.CreateSeason(store.SeasonInput{Name: "Temporada 2026"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	cat := catalog()
	var out bytes.Buffer
	raceID := addTestRace(t, db, "--nome", "Clássico 2026", "--epoca", season.Name,
		"--organizacao", "Clube", "--categoria", "Anuais",
		"--local-solta", "Lisboa", "--local-chegada", "Porto",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500 km",
		"--tipo", "concurso")
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	race, found, err := s.FindRace(raceID)
	if err != nil || !found {
		t.Fatalf("FindRace(%s) = %v, %v", raceID, found, err)
	}
	if race.SeasonID != season.ID || race.DistanceM != 500000 ||
		race.ReleaseAt != "2026-05-01T08:00:00Z" || race.Kind != "concurso" {
		t.Fatalf("stored race = %+v", race)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := concursosCommand([]string{"list", "--db", db}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		cat.T("cli.concursos.races.header"), "Clássico 2026", raceID,
		fmt.Sprintf(cat.T("cli.concursos.races.count"), 1))

	out.Reset()
	if err := concursosCommand([]string{
		"inscrever", "--db", db, "--concurso", raceID,
		"--anilha", birds[0].Ring, "--numero", "12",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		messagePrefix("cli.concursos.entry.added"), birds[0].Ring,
		"Clássico 2026", "500000 m")

	out.Reset()
	if err := concursosCommand([]string{
		"chegada", "--db", db, "--concurso", raceID,
		"--anilha", birds[0].Ring, "--hora", "2026-05-01T10:30",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.arrival.recorded"),
			birds[0].Ring, 9000, 3333.3, "chegou"))

	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry, found, err := s.FindRaceEntry(raceID, birds[0].ID)
	if err != nil || !found {
		t.Fatalf("FindRaceEntry = %+v, %v, %v", entry, found, err)
	}
	if entry.RingSnapshot != birds[0].Ring || entry.DistanceM != 500000 ||
		entry.FlightS != 9000 || entry.Status != "chegou" ||
		math.Abs(entry.SpeedMMin-3333.333333) > 0.0001 {
		t.Fatalf("stored entry = %+v", entry)
	}
}

// Boundary case: an empty catalogue, a race without inscriptions and a zero
// distance. An arrival without a release time is rejected.
func TestConcursosEmptyAndZeroDistance(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	createDB(t, db)
	cat := catalog()
	var out bytes.Buffer
	if err := concursosCommand([]string{"list", "--db", db}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		cat.T("cli.concursos.races.empty"),
		fmt.Sprintf(cat.T("cli.concursos.races.count"), 0))

	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Sem solta")
	out.Reset()
	err := concursosCommand([]string{
		"chegada", "--db", db, "--concurso", raceID,
		"--anilha", birds[0].Ring, "--hora", "2026-05-01T09:00",
	}, cat, &out)
	if err == nil || !strings.Contains(err.Error(), messagePrefix("cli.concursos.entry.missing")) {
		t.Fatalf("arrival for an uninscribed bird = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("failed arrival wrote %q", out.String())
	}
	if err := concursosCommand([]string{
		"inscrever", "--db", db, "--concurso", raceID, "--anilha", birds[0].Ring,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := concursosCommand([]string{
		"chegada", "--db", db, "--concurso", raceID,
		"--anilha", birds[0].Ring, "--hora", "2026-05-01T09:00",
	}, cat, &out); err == nil || !strings.Contains(err.Error(), messagePrefix(store.KeyRaceReleaseMissing)) {
		t.Fatalf("inscribed arrival without release = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("failed arrival wrote %q", out.String())
	}

	zeroDB := filepath.Join(t.TempDir(), "zero.sqlite")
	zeroBirds := seedReproducaoDB(t, zeroDB)
	zeroID := addTestRace(t, zeroDB, "--nome", "Treino curto",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "0")
	for _, args := range [][]string{
		{"inscrever", "--db", zeroDB, "--concurso", zeroID, "--anilha", zeroBirds[0].Ring},
		{"chegada", "--db", zeroDB, "--concurso", zeroID,
			"--anilha", zeroBirds[0].Ring, "--hora", "2026-05-01T09:00"},
	} {
		out.Reset()
		if err := concursosCommand(args, cat, &out); err != nil {
			t.Fatalf("%v: %v", args[0], err)
		}
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.arrival.recorded"),
			zeroBirds[0].Ring, 3600, 0.0, "chegou"))
}

// Invalid cases: required flags, unknown races and rings, duplicate entries.
func TestConcursosRejectsInvalidInputs(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	cat := catalog()
	var out bytes.Buffer

	if err := concursosCommand([]string{"add", "--db", db}, cat, &out); err == nil ||
		!strings.Contains(err.Error(), messagePrefix(store.KeyRaceNameRequired)) {
		t.Fatalf("race without a name = %v", err)
	}
	if err := concursosCommand([]string{"add", "--db", db, "--nome", "A",
		"--distancia", "x"}, cat, &out); err == nil ||
		!strings.Contains(err.Error(), messagePrefix(store.KeyRaceDistanceInvalid)) {
		t.Fatalf("invalid distance = %v", err)
	}
	raceID := addTestRace(t, db, "--nome", "Clássico")

	for _, tc := range []struct {
		args []string
		key  string
	}{
		{[]string{"inscrever", "--db", db, "--anilha", birds[0].Ring}, "cli.concursos.race.required"},
		{[]string{"inscrever", "--db", db, "--concurso", raceID}, "cli.concursos.ring.required"},
		{[]string{"inscrever", "--db", db, "--concurso", "ausente", "--anilha", birds[0].Ring}, "cli.concursos.race.missing"},
		{[]string{"inscrever", "--db", db, "--concurso", raceID, "--anilha", "POR 99 9999999"}, store.KeyPigeonMissing},
		{[]string{"chegada", "--db", db, "--concurso", raceID, "--anilha", birds[0].Ring}, "cli.concursos.arrival.required"},
	} {
		out.Reset()
		if err := concursosCommand(tc.args, cat, &out); err == nil ||
			!strings.Contains(err.Error(), messagePrefix(tc.key)) {
			t.Errorf("%v: error = %v, want prefix %q", tc.args, err, messagePrefix(tc.key))
		}
		if out.Len() != 0 {
			t.Errorf("%v wrote %q", tc.args, out.String())
		}
	}

	if err := concursosCommand([]string{
		"inscrever", "--db", db, "--concurso", raceID, "--anilha", birds[0].Ring,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := concursosCommand([]string{
		"inscrever", "--db", db, "--concurso", raceID, "--anilha", birds[0].Ring,
	}, cat, &out); err == nil ||
		!strings.Contains(err.Error(), messagePrefix(store.KeyRaceEntryDuplicate)) {
		t.Fatalf("duplicate inscription = %v", err)
	}
}

// Every new visible string is present in both shipped catalogues.
func TestConcursosKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.args.concursos", "cli.flag.concurso", "cli.flag.organizacao",
		"cli.flag.categoria", "cli.flag.local.solta", "cli.flag.local.chegada",
		"cli.flag.hora.solta", "cli.flag.hora.chegada", "cli.flag.distancia",
		"cli.flag.numero", "cli.flag.tipo.concurso",
		"cli.concursos.race.required", "cli.concursos.race.missing",
		"cli.concursos.ring.required", "cli.concursos.entry.missing",
		"cli.concursos.arrival.required", "cli.concursos.race.added",
		"cli.concursos.races.header", "cli.concursos.races.row",
		"cli.concursos.races.empty", "cli.concursos.races.count",
		"cli.concursos.entry.added", "cli.concursos.arrival.recorded",
		store.KeyRaceNameRequired, store.KeyRaceMissing, store.KeyRaceKindInvalid,
		store.KeyRaceDistanceInvalid, store.KeyRaceTimeInvalid,
		store.KeyRaceEntryMissing, store.KeyRaceEntryDuplicate,
		store.KeyRaceEntryStatusInvalid, store.KeyRaceReleaseMissing,
		store.KeyRaceArrivalInvalid,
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
	if err := concursosCommand([]string{"list", "--db", db}, i18n.New("en"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Races:") || !strings.Contains(out.String(), "(no races)") {
		t.Fatalf("English list = %q", out.String())
	}
}
