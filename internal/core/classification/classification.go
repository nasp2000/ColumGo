// SPDX-License-Identifier: MIT

// Package classification ranks race arrivals under configurable rules.
//
// No federation profile is shipped as official: a caller supplies a Profile
// with the unit, rounding, tie-break and minimum-participant rules it wants.
// The function is pure: it neither reads nor writes a database.
package classification

import (
	"math"
	"sort"
	"strings"

	"github.com/nasp2000/columgo/internal/core/units"
)

// Entry is one recorded arrival. SpeedMMin is metres per minute and FlightS
// is the flight time in seconds, used when the tie-break is "flight".
type Entry struct {
	Ring      string
	SpeedMMin float64
	FlightS   int
}

// Profile holds the configurable classification rules.
//
// Unit is a display unit ("m/min", "km/h" or "mph"); internal speeds stay in
// m/min. RoundingDigits is the number of decimals kept on displayed speeds.
// TieBreak is "flight" (shorter flight first) or "ring" (ring order).
// MinParticipants is the smallest number of ranked arrivals needed to issue a
// classification.
type Profile struct {
	Unit            string
	RoundingDigits  int
	TieBreak        string
	MinParticipants int
	// QualifyTop selects the first N ranked birds as "apurados". Zero keeps
	// every ranked bird; no federation rule is assumed.
	QualifyTop int
}

// DefaultProfile returns neutral built-in rules, not a federation profile.
func DefaultProfile() Profile {
	return Profile{
		Unit: "m/min", RoundingDigits: 1,
		TieBreak: "flight", MinParticipants: 1,
	}
}

func normalise(p Profile) Profile {
	switch strings.ToLower(strings.TrimSpace(p.Unit)) {
	case "kmh", "km/h":
		p.Unit = "km/h"
	case "mph":
		p.Unit = "mph"
	default:
		p.Unit = "m/min"
	}
	if strings.EqualFold(strings.TrimSpace(p.TieBreak), "ring") {
		p.TieBreak = "ring"
	} else {
		p.TieBreak = "flight"
	}
	if p.RoundingDigits < 0 {
		p.RoundingDigits = 0
	}
	if p.RoundingDigits > 6 {
		p.RoundingDigits = 6
	}
	if p.MinParticipants < 1 {
		p.MinParticipants = 1
	}
	if p.QualifyTop < 0 {
		p.QualifyTop = 0
	}
	return p
}

// Rank is one classified arrival. Speed is already converted and rounded
// for display; the ordering uses the original m/min value.
type Rank struct {
	Position int
	Ring     string
	Speed    float64
	Unit     string
	FlightS  int
}

// Report is the outcome of a classification. Arrived counts recorded
// arrivals, Excluded counts those without a usable speed, and Valid says
// whether the minimum number of participants was reached.
type Report struct {
	Ranks    []Rank
	Arrived  int
	Excluded int
	Minimum  int
	Valid    bool
	// Qualified holds the ranked birds selected by QualifyTop. An invalid
	// classification has no qualified birds, even when ranks exist.
	Qualified      []Rank
	QualifiedCount int
}

// Classify ranks arrivals by descending speed, then by the configured
// tie-break and finally by ring so the result is deterministic. Arrivals
// without a positive speed and flight are excluded: a bird inscribed in a
// race with no distance has no speed to rank.
func Classify(entries []Entry, p Profile) Report {
	p = normalise(p)
	candidates := make([]Entry, 0, len(entries))
	excluded := 0
	for _, entry := range entries {
		if entry.SpeedMMin > 0 && entry.FlightS > 0 {
			candidates = append(candidates, entry)
		} else {
			excluded++
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		if a.SpeedMMin != b.SpeedMMin {
			return a.SpeedMMin > b.SpeedMMin
		}
		if p.TieBreak == "ring" && a.Ring != b.Ring {
			return a.Ring < b.Ring
		}
		if a.FlightS != b.FlightS {
			return a.FlightS < b.FlightS
		}
		return a.Ring < b.Ring
	})

	report := Report{
		Ranks:   make([]Rank, 0, len(candidates)),
		Arrived: len(entries), Excluded: excluded,
		Minimum:   p.MinParticipants,
		Valid:     len(candidates) >= p.MinParticipants,
		Qualified: make([]Rank, 0),
	}
	factor := math.Pow(10, float64(p.RoundingDigits))
	for i, entry := range candidates {
		speed := entry.SpeedMMin
		switch p.Unit {
		case "km/h":
			speed = units.KMH(speed)
		case "mph":
			speed = units.MPH(speed)
		}
		report.Ranks = append(report.Ranks, Rank{
			Position: i + 1, Ring: entry.Ring,
			Speed: math.Round(speed*factor) / factor,
			Unit:  p.Unit, FlightS: entry.FlightS,
		})
	}
	// A top-N rule is a display/report choice, not a federation profile.
	// Zero and oversized values keep all ranks.
	if report.Valid {
		limit := p.QualifyTop
		if limit <= 0 || limit > len(report.Ranks) {
			limit = len(report.Ranks)
		}
		report.Qualified = append(report.Qualified, report.Ranks[:limit]...)
		report.QualifiedCount = limit
	}
	return report
}
