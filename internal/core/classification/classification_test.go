// SPDX-License-Identifier: MIT

package classification

import (
	"math"
	"testing"

	"github.com/nasp2000/columgo/internal/core/units"
)

func rings(report Report) []string {
	result := make([]string, 0, len(report.Ranks))
	for _, rank := range report.Ranks {
		result = append(result, rank.Ring)
	}
	return result
}

// Typical case: three arrivals are ranked by descending speed and the
// displayed value agrees with the core unit conversion.
func TestClassifyOrdersBySpeed(t *testing.T) {
	entries := []Entry{
		{Ring: "POR 2024 7000401", SpeedMMin: 1200, FlightS: 500},
		{Ring: "POR 2024 7000402", SpeedMMin: 1500, FlightS: 600},
		{Ring: "POR 2024 7000403", SpeedMMin: 1350, FlightS: 550},
	}
	report := Classify(entries, DefaultProfile())
	want := []string{"POR 2024 7000402", "POR 2024 7000403", "POR 2024 7000401"}
	got := rings(report)
	if len(got) != len(want) {
		t.Fatalf("rings = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rings = %v, want %v", got, want)
		}
		if report.Ranks[i].Position != i+1 {
			t.Fatalf("rank %d position = %d", i, report.Ranks[i].Position)
		}
	}
	if report.Arrived != 3 || report.Excluded != 0 || !report.Valid || report.Minimum != 1 {
		t.Fatalf("report = %+v", report)
	}
	reference := units.KMH(1500)
	if math.Abs(report.Ranks[0].Speed-1500) > 0.0001 || math.Abs(reference-90) > 0.0001 {
		t.Fatalf("speed = %v, km/h reference = %v", report.Ranks[0].Speed, reference)
	}

	kmh := Classify(entries, Profile{Unit: "km/h", RoundingDigits: 0, MinParticipants: 2})
	if kmh.Ranks[0].Speed != 90 || kmh.Ranks[1].Speed != 81 || kmh.Ranks[2].Speed != 72 ||
		kmh.Ranks[0].Unit != "km/h" {
		t.Fatalf("km/h ranks = %+v", kmh.Ranks)
	}
	mph := Classify(entries, Profile{Unit: "mph", RoundingDigits: 1})
	if math.Abs(mph.Ranks[0].Speed-55.9) > 0.0001 || mph.Ranks[0].Unit != "mph" {
		t.Fatalf("mph ranks = %+v", mph.Ranks)
	}
}

// Typical case: the configurable top-N rule selects the apurados without
// changing the ranking or discarding the other classified birds.
func TestClassifyQualifiedTop(t *testing.T) {
	entries := []Entry{
		{Ring: "A", SpeedMMin: 1000, FlightS: 100},
		{Ring: "B", SpeedMMin: 900, FlightS: 110},
		{Ring: "C", SpeedMMin: 800, FlightS: 120},
	}
	report := Classify(entries, Profile{QualifyTop: 2})
	if report.QualifiedCount != 2 || len(report.Qualified) != 2 ||
		report.Qualified[0].Ring != "A" || report.Qualified[1].Ring != "B" ||
		len(report.Ranks) != 3 {
		t.Fatalf("top-2 report = %+v", report)
	}
	all := Classify(entries, Profile{QualifyTop: 99})
	if all.QualifiedCount != 3 || len(all.Qualified) != 3 {
		t.Fatalf("oversized top = %+v", all)
	}
}

// Limit case: equal speeds are separated by flight time unless the profile
// asks for ring order; the participant minimum controls Valid.
func TestClassifyTieBreakAndMinimum(t *testing.T) {
	entries := []Entry{
		{Ring: "B", SpeedMMin: 1000, FlightS: 100},
		{Ring: "A", SpeedMMin: 1000, FlightS: 90},
	}
	byFlight := Classify(entries, DefaultProfile())
	if got := rings(byFlight); got[0] != "A" || got[1] != "B" {
		t.Fatalf("flight tie-break = %v", got)
	}
	byRing := Classify([]Entry{
		{Ring: "B", SpeedMMin: 1000, FlightS: 90},
		{Ring: "A", SpeedMMin: 1000, FlightS: 100},
	}, Profile{TieBreak: "ring"})
	if got := rings(byRing); got[0] != "A" || got[1] != "B" {
		t.Fatalf("ring tie-break = %v", got)
	}
	short := Classify(entries, Profile{MinParticipants: 3, QualifyTop: 1})
	if short.Valid || short.Minimum != 3 || len(short.Ranks) != 2 ||
		short.QualifiedCount != 0 || len(short.Qualified) != 0 {
		t.Fatalf("minimum report = %+v", short)
	}
}

// Degenerate cases: no arrivals, no usable speed and out-of-range profile
// values never produce a rank or a division error.
func TestClassifyDegenerateInputs(t *testing.T) {
	empty := Classify(nil, DefaultProfile())
	if len(empty.Ranks) != 0 || empty.Arrived != 0 || empty.Excluded != 0 || empty.Valid {
		t.Fatalf("empty report = %+v", empty)
	}
	unusable := Classify([]Entry{
		{Ring: "A", SpeedMMin: 0, FlightS: 100},
		{Ring: "B", SpeedMMin: 500, FlightS: 0},
		{Ring: "C", SpeedMMin: 600, FlightS: 60},
	}, DefaultProfile())
	if len(unusable.Ranks) != 1 || unusable.Excluded != 2 || unusable.Ranks[0].Ring != "C" {
		t.Fatalf("unusable report = %+v", unusable)
	}
	odd := Classify([]Entry{{Ring: "A", SpeedMMin: 1234.56789, FlightS: 10}},
		Profile{Unit: "inventada", RoundingDigits: -2, QualifyTop: -5})
	if odd.Ranks[0].Unit != "m/min" || math.Abs(odd.Ranks[0].Speed-1235) > 0.0001 ||
		odd.QualifiedCount != 1 {
		t.Fatalf("normalised rank = %+v, qualified = %+v", odd.Ranks[0], odd.Qualified)
	}
	wide := Classify([]Entry{{Ring: "A", SpeedMMin: 1234.5678901, FlightS: 10}},
		Profile{RoundingDigits: 99})
	if math.Abs(wide.Ranks[0].Speed-1234.567890) > 0.000001 {
		t.Fatalf("six-digit rank = %+v", wide.Ranks[0])
	}
}
