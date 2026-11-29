// SPDX-License-Identifier: MIT

package store

import (
	"strings"

	"github.com/nasp2000/columgo/internal/core/classification"
)

// RaceClassification ranks the recorded arrivals of one race under the given
// profile. Birds that did not arrive are not part of the classification.
func (s *Store) RaceClassification(raceID string, profile classification.Profile) (*classification.Report, error) {
	raceID = strings.TrimSpace(raceID)
	found, err := s.exists("race", raceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceMissing, raceID)
	}
	entries, err := s.RaceEntries(raceID)
	if err != nil {
		return nil, err
	}
	arrived := make([]classification.Entry, 0, len(entries))
	for _, entry := range entries {
		if entry.Status != "chegou" {
			continue
		}
		arrived = append(arrived, classification.Entry{
			Ring: entry.RingSnapshot, SpeedMMin: entry.SpeedMMin,
			FlightS: entry.FlightS,
		})
	}
	report := classification.Classify(arrived, profile)
	return &report, nil
}
