// SPDX-License-Identifier: MIT

package store

import "strings"

// BreedingPair is a planned cock/hen combination in one season. Status is
// "planeado" until a later step activates it.
type BreedingPair struct {
	ID        string
	CockID    string
	HenID     string
	SeasonID  string
	StartDate string
	EndDate   string
	Nest      string
	Status    string
	Notes     string
}

// BreedingPairInput identifies the two existing birds and, optionally, the
// season. Dates and notes can be filled in when the pair becomes active.
type BreedingPairInput struct {
	CockID   string
	HenID    string
	SeasonID string
	Notes    string
}

const breedingPairColumns = `id, cock_id, hen_id, COALESCE(season_id,''),
	COALESCE(start_date,''), COALESCE(end_date,''), COALESCE(nest,''),
	status, COALESCE(notes,'')`

func (s *Store) scanBreedingPair(row interface{ Scan(...any) error }) (*BreedingPair, error) {
	var pair BreedingPair
	if err := row.Scan(&pair.ID, &pair.CockID, &pair.HenID, &pair.SeasonID,
		&pair.StartDate, &pair.EndDate, &pair.Nest, &pair.Status, &pair.Notes); err != nil {
		return nil, err
	}
	return &pair, nil
}

// PlanPair records a planned pair after checking that both birds exist, are
// different and are not ancestor and descendant: such a pairing would close a
// pedigree cycle in any future clutch.
func (s *Store) PlanPair(in BreedingPairInput) (*BreedingPair, error) {
	cockID := strings.TrimSpace(in.CockID)
	henID := strings.TrimSpace(in.HenID)
	for _, id := range []string{cockID, henID} {
		found, err := s.exists("pigeon", id)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, invalid(KeyPigeonMissing, id)
		}
	}
	if cockID == henID {
		label, _, err := s.parentLabel(cockID)
		if err != nil {
			return nil, err
		}
		return nil, invalid(KeyPairSamePigeon, label)
	}
	for _, edge := range [][2]string{{cockID, henID}, {henID, cockID}} {
		cycle, err := s.parentsReach(edge[0], edge[1])
		if err != nil {
			return nil, err
		}
		if cycle {
			label, _, err := s.parentLabel(edge[0])
			if err != nil {
				return nil, err
			}
			return nil, invalid(KeyPairCycle, label)
		}
	}

	for _, role := range []struct {
		id  string
		sex string
		key string
	}{
		{id: cockID, sex: "F", key: KeyPairCockFemale},
		{id: henID, sex: "M", key: KeyPairHenMale},
	} {
		// Unknown sex stays accepted for imported records; a known
		// contradiction would make the pair impossible.
		sex, err := s.pigeonSex(role.id)
		if err != nil {
			return nil, err
		}
		if sex == role.sex {
			label, _, err := s.parentLabel(role.id)
			if err != nil {
				return nil, err
			}
			return nil, invalid(role.key, label)
		}
	}

	seasonID := strings.TrimSpace(in.SeasonID)
	if seasonID != "" {
		found, err := s.exists("season", seasonID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, invalid(KeySeasonMissing, seasonID)
		}
	}

	pair := &BreedingPair{
		ID: newID(), CockID: cockID, HenID: henID, SeasonID: seasonID,
		Status: "planeado", Notes: strings.TrimSpace(in.Notes),
	}
	_, err := s.db.Exec(`INSERT INTO breeding_pair
		(id, cock_id, hen_id, season_id, start_date, end_date, nest, status, notes)
		VALUES (?, ?, ?, ?, NULL, NULL, NULL, ?, ?)`,
		pair.ID, pair.CockID, pair.HenID, nullableText(pair.SeasonID), pair.Status,
		nullableText(pair.Notes))
	if err != nil {
		return nil, err
	}
	return pair, nil
}

// BreedingPairs lists the planned pairs of one season in stable id order. An
// empty season id lists pairs from every season.
func (s *Store) BreedingPairs(seasonID string) ([]BreedingPair, error) {
	query := `SELECT ` + breedingPairColumns + ` FROM breeding_pair`
	args := []any{}
	if seasonID = strings.TrimSpace(seasonID); seasonID != "" {
		query += ` WHERE season_id = ?`
		args = append(args, seasonID)
	}
	query += ` ORDER BY id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	pairs := make([]BreedingPair, 0)
	for rows.Next() {
		pair, err := s.scanBreedingPair(rows)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, *pair)
	}
	return pairs, rows.Err()
}
