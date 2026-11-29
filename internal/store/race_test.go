// SPDX-License-Identifier: MIT

package store

import (
	"math"
	"testing"
	"time"

	"github.com/nasp2000/columgo/internal/core/units"
)

// raceFixture makes one loft and two unrelated birds for race entries.
func raceFixture(t *testing.T) (*Store, *Pigeon, *Pigeon) {
	t.Helper()
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte", Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7000401"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7000402"})
	if err != nil {
		t.Fatal(err)
	}
	return s, first, second
}

// Typical case: a race in a season accepts inscriptions, snapshots the ring
// and distance, and an arrival yields the reference speed from core/units.
func TestRaceRoundTripWithArrival(t *testing.T) {
	s, first, second := raceFixture(t)
	season, err := s.CreateSeason(SeasonInput{Name: "Temporada 2026"})
	if err != nil {
		t.Fatal(err)
	}
	race, err := s.CreateRace(RaceInput{
		SeasonID: season.ID, Name: "Clássico 2026", Organisation: "Clube",
		Category: "Anuais", ReleasePlace: "Lisboa", ReleaseLat: 38.7,
		ReleaseLon: -9.1, ArrivalPlace: "Porto", ArrivalLat: 41.1,
		ArrivalLon: -8.6, ReleaseAt: "2026-05-01T08:00", DistanceM: 500000,
		Kind: "concurso", Notes: "notas",
	})
	if err != nil {
		t.Fatal(err)
	}
	if race.SeasonID != season.ID || race.Kind != "concurso" ||
		race.Status != "planeado" || race.ReleaseAt != "2026-05-01T08:00:00Z" {
		t.Fatalf("created race = %+v", race)
	}
	if math.Abs(race.ReleaseLat-38.7) > 0.0001 || math.Abs(race.DistanceM-500000) > 0.0001 {
		t.Fatalf("race coordinates or distance = %+v", race)
	}
	races, err := s.Races()
	if err != nil || len(races) != 1 || races[0].ID != race.ID {
		t.Fatalf("races = %+v, %v", races, err)
	}

	firstEntry, err := s.EnterRace(race.ID, RaceEntryInput{
		PigeonID: first.ID, EntrantNo: "12",
	})
	if err != nil {
		t.Fatal(err)
	}
	if firstEntry.RingSnapshot != first.Ring || firstEntry.DistanceM != 500000 ||
		firstEntry.Status != "enviado" || firstEntry.Method != "manual" ||
		firstEntry.EntrantNo != "12" {
		t.Fatalf("first entry = %+v", firstEntry)
	}
	if _, err := s.EnterRace(race.ID, RaceEntryInput{PigeonID: second.ID}); err != nil {
		t.Fatal(err)
	}

	withdrawn, err := s.SetRaceEntryStatus(firstEntry.ID, "retirado")
	if err != nil || withdrawn.Status != "retirado" {
		t.Fatalf("withdrawn entry = %+v, %v", withdrawn, err)
	}
	if _, err := s.SetRaceEntryStatus(withdrawn.ID, "enviado"); err != nil {
		t.Fatal(err)
	}

	arrived, err := s.RecordArrival(firstEntry.ID, "2026-05-01T10:30")
	if err != nil {
		t.Fatal(err)
	}
	reference, err := units.SpeedMPerMin(500000, 150*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if arrived.FlightS != 9000 || arrived.Status != "chegou" ||
		arrived.ArrivalAt != "2026-05-01T10:30:00Z" {
		t.Fatalf("arrival = %+v", arrived)
	}
	if math.Abs(arrived.SpeedMMin-reference) > 0.0001 {
		t.Fatalf("speed = %v, want reference %v", arrived.SpeedMMin, reference)
	}

	entries, err := s.RaceEntries(race.ID)
	if err != nil || len(entries) != 2 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
	statuses := map[string]string{}
	for _, entry := range entries {
		statuses[entry.PigeonID] = entry.Status
	}
	if statuses[first.ID] != "chegou" || statuses[second.ID] != "enviado" {
		t.Fatalf("entry statuses = %+v", statuses)
	}
	found, ok, err := s.FindRaceEntry(race.ID, first.ID)
	if err != nil || !ok || found.ID != firstEntry.ID {
		t.Fatalf("FindRaceEntry = %+v, %v, %v", found, ok, err)
	}
}

// Boundary case: a race with no inscriptions lists no entries, a zero
// distance gives zero speed, and an arrival at the release time is invalid.
func TestRaceEmptyAndZeroDistance(t *testing.T) {
	s, first, _ := raceFixture(t)
	empty, err := s.CreateRace(RaceInput{Name: "Sem inscrições"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := s.RaceEntries(empty.ID)
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries of empty race = %+v, %v", entries, err)
	}
	if _, err := s.RecordArrival("ausente", "2026-05-01T09:00"); errorKey(t, err) != KeyRaceEntryMissing {
		t.Fatal("an unknown entry must be rejected")
	}

	zero, err := s.CreateRace(RaceInput{
		Name: "Treino curto", ReleaseAt: "2026-05-01T08:00", Kind: "treino",
	})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s.EnterRace(zero.ID, RaceEntryInput{PigeonID: first.ID})
	if err != nil {
		t.Fatal(err)
	}
	arrived, err := s.RecordArrival(entry.ID, "2026-05-01T09:00")
	if err != nil || arrived.FlightS != 3600 || arrived.SpeedMMin != 0 {
		t.Fatalf("zero-distance arrival = %+v, %v", arrived, err)
	}
	if _, err := s.RecordArrival(entry.ID, "2026-05-01T08:00"); errorKey(t, err) != KeyRaceArrivalInvalid {
		t.Fatal("an arrival at the release time must be rejected")
	}
}

// Invalid cases: race fields, inscriptions and arrivals all validate their
// inputs before touching stored data.
func TestRaceRejectsInvalidInputs(t *testing.T) {
	s, first, _ := raceFixture(t)
	if _, err := s.CreateRace(RaceInput{}); errorKey(t, err) != KeyRaceNameRequired {
		t.Fatal("a race without a name must be rejected")
	}
	if _, err := s.CreateRace(RaceInput{Name: "A", SeasonID: "ausente"}); errorKey(t, err) != KeySeasonMissing {
		t.Fatal("an unknown season must be rejected")
	}
	if _, err := s.CreateRace(RaceInput{Name: "A", DistanceM: -1}); errorKey(t, err) != KeyRaceDistanceInvalid {
		t.Fatal("a negative distance must be rejected")
	}
	if _, err := s.CreateRace(RaceInput{Name: "A", Kind: "inventado"}); errorKey(t, err) != KeyRaceKindInvalid {
		t.Fatal("an unknown race kind must be rejected")
	}
	if _, err := s.CreateRace(RaceInput{Name: "A", ReleaseAt: "ontem"}); errorKey(t, err) != KeyRaceTimeInvalid {
		t.Fatal("an invalid release time must be rejected")
	}

	race, err := s.CreateRace(RaceInput{Name: "Clássico"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnterRace("ausente", RaceEntryInput{PigeonID: first.ID}); errorKey(t, err) != KeyRaceMissing {
		t.Fatal("an unknown race must be rejected")
	}
	if _, err := s.EnterRace(race.ID, RaceEntryInput{PigeonID: "ausente"}); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown pigeon must be rejected")
	}
	entry, err := s.EnterRace(race.ID, RaceEntryInput{PigeonID: first.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnterRace(race.ID, RaceEntryInput{PigeonID: first.ID}); errorKey(t, err) != KeyRaceEntryDuplicate {
		t.Fatal("a duplicate inscription must be rejected")
	}
	if _, err := s.SetRaceEntryStatus(entry.ID, "inventado"); errorKey(t, err) != KeyRaceEntryStatusInvalid {
		t.Fatal("an unknown entry status must be rejected")
	}
	if _, err := s.RecordArrival(entry.ID, "2026-05-01T09:00"); errorKey(t, err) != KeyRaceReleaseMissing {
		t.Fatal("an arrival without a release time must be rejected")
	}
	if _, err := s.RecordArrival(entry.ID, "agora"); errorKey(t, err) != KeyRaceReleaseMissing {
		t.Fatal("release validation must come before arrival parsing")
	}
}
