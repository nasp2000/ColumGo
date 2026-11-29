// SPDX-License-Identifier: MIT

package store

import (
	"math"
	"testing"
	"time"

	"github.com/nasp2000/columgo/internal/core/classification"
	"github.com/nasp2000/columgo/internal/core/units"
)

// classificationFixture makes one race with distance and three inscribed
// birds. Birds are returned in inscription order.
func classificationFixture(t *testing.T) (*Store, *Race, []*Pigeon) {
	t.Helper()
	s, first, second := raceFixture(t)
	third, err := s.CreatePigeon(PigeonInput{LoftID: first.LoftID, Ring: "POR 24 7000403"})
	if err != nil {
		t.Fatal(err)
	}
	race, err := s.CreateRace(RaceInput{
		Name: "Clássico", ReleaseAt: "2026-05-01T08:00", DistanceM: 500000,
	})
	if err != nil {
		t.Fatal(err)
	}
	birds := []*Pigeon{first, second, third}
	for _, bird := range birds {
		if _, err := s.EnterRace(race.ID, RaceEntryInput{PigeonID: bird.ID}); err != nil {
			t.Fatal(err)
		}
	}
	return s, race, birds
}

// Typical case: three arrivals are ranked by speed and the leading value
// matches the reference conversion from core/units.
func TestRaceClassificationBySpeed(t *testing.T) {
	s, race, birds := classificationFixture(t)
	arrivals := []string{"2026-05-01T09:00", "2026-05-01T08:50", "2026-05-01T08:40"}
	for i, bird := range birds {
		entry, found, err := s.FindRaceEntry(race.ID, bird.ID)
		if err != nil || !found {
			t.Fatalf("FindRaceEntry = %+v, %v, %v", entry, found, err)
		}
		if _, err := s.RecordArrival(entry.ID, arrivals[i]); err != nil {
			t.Fatal(err)
		}
	}
	report, err := s.RaceClassification(race.ID, classification.DefaultProfile())
	if err != nil {
		t.Fatal(err)
	}
	if report.Arrived != 3 || report.Excluded != 0 || !report.Valid {
		t.Fatalf("report = %+v", report)
	}
	want := []string{birds[2].Ring, birds[1].Ring, birds[0].Ring}
	if len(report.Ranks) != len(want) {
		t.Fatalf("ranks = %+v", report.Ranks)
	}
	for i, ring := range want {
		if report.Ranks[i].Ring != ring || report.Ranks[i].Position != i+1 {
			t.Fatalf("ranks = %+v, want %s at position %d", report.Ranks, ring, i+1)
		}
	}
	reference, err := units.SpeedMPerMin(500000, 2400*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(report.Ranks[0].Speed-math.Round(reference*10)/10) > 0.0001 {
		t.Fatalf("leading speed = %v, want reference %v", report.Ranks[0].Speed, reference)
	}
}

// Limit cases: equal speeds follow the tie-break, a race with no arrivals
// has an empty classification and a zero distance has no usable speed.
func TestRaceClassificationLimits(t *testing.T) {
	s, race, birds := classificationFixture(t)
	for _, bird := range birds[:2] {
		entry, _, err := s.FindRaceEntry(race.ID, bird.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.RecordArrival(entry.ID, "2026-05-01T09:00"); err != nil {
			t.Fatal(err)
		}
	}
	tied, err := s.RaceClassification(race.ID, classification.DefaultProfile())
	if err != nil {
		t.Fatal(err)
	}
	if len(tied.Ranks) != 2 || tied.Ranks[0].Ring != birds[0].Ring ||
		tied.Ranks[1].Ring != birds[1].Ring {
		t.Fatalf("tied ranks = %+v", tied.Ranks)
	}
	byRing, err := s.RaceClassification(race.ID,
		classification.Profile{TieBreak: "ring", MinParticipants: 3})
	if err != nil {
		t.Fatal(err)
	}
	if byRing.Valid || byRing.Minimum != 3 {
		t.Fatalf("minimum report = %+v", byRing)
	}

	s2, emptyRace, _ := classificationFixture(t)
	empty, err := s2.RaceClassification(emptyRace.ID, classification.DefaultProfile())
	if err != nil {
		t.Fatal(err)
	}
	if len(empty.Ranks) != 0 || empty.Arrived != 0 || empty.Valid {
		t.Fatalf("empty classification = %+v", empty)
	}

	s3, _, zeroBirds := classificationFixture(t)
	zeroRace, err := s3.CreateRace(RaceInput{
		Name: "Sem distância", ReleaseAt: "2026-05-01T08:00",
	})
	if err != nil {
		t.Fatal(err)
	}
	entry, err := s3.EnterRace(zeroRace.ID, RaceEntryInput{PigeonID: zeroBirds[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s3.RecordArrival(entry.ID, "2026-05-01T09:00"); err != nil {
		t.Fatal(err)
	}
	zero, err := s3.RaceClassification(zeroRace.ID, classification.DefaultProfile())
	if err != nil {
		t.Fatal(err)
	}
	if zero.Arrived != 1 || zero.Excluded != 1 || len(zero.Ranks) != 0 || zero.Valid {
		t.Fatalf("zero-distance classification = %+v", zero)
	}
}

// Invalid case: an unknown race has no classification.
func TestRaceClassificationRejectsUnknownRace(t *testing.T) {
	s, _, _ := classificationFixture(t)
	if _, err := s.RaceClassification("ausente", classification.DefaultProfile()); errorKey(t, err) != KeyRaceMissing {
		t.Fatal("an unknown race must be rejected")
	}
}
