// SPDX-License-Identifier: MIT

package service

import (
	"strings"

	"github.com/nasp2000/columgo/internal/store"
)

// BreedingPairRow is one planned pair with the readable names the interface
// shows instead of internal ids.
type BreedingPairRow struct {
	ID        string
	Season    string
	Cock      string
	Hen       string
	Status    string
	Nest      string
	StartDate string
}

// BreedingPairs lists every pair with its season and the two stored labels.
func BreedingPairs(dbPath string) ([]BreedingPairRow, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	pairs, err := s.BreedingPairs("")
	if err != nil {
		return nil, err
	}
	seasons, err := s.Seasons()
	if err != nil {
		return nil, err
	}
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil {
		return nil, err
	}
	seasonNames := make(map[string]string, len(seasons))
	for _, season := range seasons {
		seasonNames[season.ID] = season.Name
	}
	labels := make(map[string]string, len(birds))
	for i := range birds {
		labels[birds[i].ID] = PigeonLabel(birds[i])
	}
	out := make([]BreedingPairRow, 0, len(pairs))
	for _, pair := range pairs {
		out = append(out, BreedingPairRow{
			ID: pair.ID, Season: seasonNames[pair.SeasonID],
			Cock: labels[pair.CockID], Hen: labels[pair.HenID],
			Status: pair.Status, Nest: pair.Nest, StartDate: pair.StartDate,
		})
	}
	return out, nil
}

// PlanBreedingPair resolves or creates the named season and then stores the
// pair through the same rules the CLI uses.
func PlanBreedingPair(dbPath, seasonName, cockID, henID string) (*store.BreedingPair, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	seasonID := ""
	if name := strings.TrimSpace(seasonName); name != "" {
		season, found, err := s.FindSeason(name)
		if err != nil {
			return nil, err
		}
		if !found {
			season, err = s.CreateSeason(store.SeasonInput{Name: name})
			if err != nil {
				return nil, err
			}
		}
		seasonID = season.ID
	}
	return s.PlanPair(store.BreedingPairInput{
		CockID: cockID, HenID: henID, SeasonID: seasonID,
	})
}

// ActivateBreedingPair marks a planned pair as active with its nest and start
// date.
func ActivateBreedingPair(dbPath, pairID, nest, startDate string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	_, err = s.ActivatePair(pairID, store.PairActivation{
		Nest: strings.TrimSpace(nest), StartDate: strings.TrimSpace(startDate),
	})
	return err
}

// Clutches lists the recorded clutches of one pair.
func Clutches(dbPath, pairID string) ([]store.Clutch, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.Clutches(pairID)
}

// RecordClutch registers one clutch for an active pair.
func RecordClutch(dbPath, pairID string, eggs int, layDate, notes string) (*store.Clutch, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.RecordClutch(pairID, store.ClutchInput{
		Eggs: eggs, LayDate: layDate, Notes: notes,
	})
}

// RegisterOffspring creates the hatched birds of a clutch and links them to
// the pair as sire and dam. Their sex stays unknown until it can be observed.
func RegisterOffspring(dbPath, clutchID, hatchDate string, rings []string) ([]store.Pigeon, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.RegisterOffspring(clutchID, hatchDate, "?", rings)
}

// FertilityReport summarises every recorded clutch, or one season when its id
// is given.
func FertilityReport(dbPath, seasonID string) (*store.FertilityReport, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.FertilityReport(seasonID)
}
