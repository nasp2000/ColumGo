// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// PairActivation moves a planned pair into the active state and assigns its
// nest. The start date is optional and kept as an ISO date when supplied.
type PairActivation struct {
	Nest      string
	StartDate string
	Notes     string
}

// FindBreedingPair resolves a pair by id. An unknown id is a lookup miss.
func (s *Store) FindBreedingPair(id string) (*BreedingPair, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, false, nil
	}
	pair, err := s.scanBreedingPair(s.db.QueryRow(`SELECT `+breedingPairColumns+`
		FROM breeding_pair WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return pair, true, nil
}

// ActivatePair assigns a nest and marks a planned pair as active. A pair can
// only be activated once; use the status fields for later lifecycle changes.
func (s *Store) ActivatePair(id string, in PairActivation) (*BreedingPair, error) {
	pair, found, err := s.FindBreedingPair(id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyPairMissing, id)
	}
	if pair.Status != "planeado" {
		return nil, invalid(KeyPairNotPlanned, pair.Status)
	}
	nest := strings.TrimSpace(in.Nest)
	if nest == "" {
		return nil, invalid(KeyPairNestRequired, nest)
	}
	start := strings.TrimSpace(in.StartDate)
	if !validISODate(start) {
		return nil, invalid(KeyPairDateInvalid, start)
	}
	notes := strings.TrimSpace(in.Notes)
	if notes == "" {
		notes = pair.Notes
	}
	if _, err := s.db.Exec(`UPDATE breeding_pair
		SET status='ativo', nest=?, start_date=?, notes=? WHERE id=?`,
		nest, nullableText(start), nullableText(notes), pair.ID); err != nil {
		return nil, err
	}
	pair.Status, pair.Nest, pair.StartDate, pair.Notes = "ativo", nest, start, notes
	return pair, nil
}

// ActiveBreedingPairs lists active pairs in one season, or in every season
// when seasonID is empty.
func (s *Store) ActiveBreedingPairs(seasonID string) ([]BreedingPair, error) {
	query := `SELECT ` + breedingPairColumns + ` FROM breeding_pair WHERE status='ativo'`
	args := []any{}
	if seasonID = strings.TrimSpace(seasonID); seasonID != "" {
		query += ` AND season_id = ?`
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

func validISODate(value string) bool {
	if strings.TrimSpace(value) == "" {
		return true
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

// Clutch is one recorded nest of eggs. Hatched is filled in when the hatched
// youngsters are registered as descendants.
type Clutch struct {
	ID        string
	PairID    string
	LayDate   string
	Eggs      int
	HatchDate string
	Hatched   int
	Notes     string
}

// ClutchInput records the number of eggs and, optionally, the laying date.
type ClutchInput struct {
	Eggs    int
	LayDate string
	Notes   string
}

const clutchColumns = `id, pair_id, COALESCE(lay_date,''), eggs,
	COALESCE(hatch_date,''), hatched, COALESCE(notes,'')`

func (s *Store) scanClutch(row interface{ Scan(...any) error }) (*Clutch, error) {
	var clutch Clutch
	if err := row.Scan(&clutch.ID, &clutch.PairID, &clutch.LayDate, &clutch.Eggs,
		&clutch.HatchDate, &clutch.Hatched, &clutch.Notes); err != nil {
		return nil, err
	}
	return &clutch, nil
}

// RecordClutch registers a clutch for an active pair. Only the eggs count is
// required; a zero can be used when it was not observed.
func (s *Store) RecordClutch(pairID string, in ClutchInput) (*Clutch, error) {
	pair, found, err := s.FindBreedingPair(pairID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyPairMissing, pairID)
	}
	if pair.Status != "ativo" {
		return nil, invalid(KeyPairNotActive, pair.Status)
	}
	if in.Eggs < 0 {
		return nil, invalid(KeyClutchEggsInvalid, fmt.Sprint(in.Eggs))
	}
	layDate := strings.TrimSpace(in.LayDate)
	if !validISODate(layDate) {
		return nil, invalid(KeyClutchDateInvalid, layDate)
	}
	clutch := &Clutch{
		ID: newID(), PairID: pair.ID, LayDate: layDate, Eggs: in.Eggs,
		Notes: strings.TrimSpace(in.Notes),
	}
	_, err = s.db.Exec(`INSERT INTO clutch
		(id, pair_id, lay_date, eggs, hatch_date, hatched, notes)
		VALUES (?, ?, ?, ?, NULL, 0, ?)`,
		clutch.ID, clutch.PairID, nullableText(clutch.LayDate), clutch.Eggs,
		nullableText(clutch.Notes))
	if err != nil {
		return nil, err
	}
	return clutch, nil
}

// FindClutch resolves a clutch by id. An unknown id is a lookup miss.
func (s *Store) FindClutch(id string) (*Clutch, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, false, nil
	}
	clutch, err := s.scanClutch(s.db.QueryRow(`SELECT `+clutchColumns+`
		FROM clutch WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return clutch, true, nil
}

// Clutches lists the recorded clutches of one pair.
func (s *Store) Clutches(pairID string) ([]Clutch, error) {
	pair, found, err := s.FindBreedingPair(pairID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyPairMissing, pairID)
	}
	rows, err := s.db.Query(`SELECT `+clutchColumns+` FROM clutch
		WHERE pair_id = ? ORDER BY COALESCE(lay_date,''), id`, pair.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	clutches := make([]Clutch, 0)
	for rows.Next() {
		clutch, err := s.scanClutch(rows)
		if err != nil {
			return nil, err
		}
		clutches = append(clutches, *clutch)
	}
	return clutches, rows.Err()
}

// RegisterOffspring creates the hatched birds of a clutch, links them to the
// pair as sire and dam and fills in the clutch hatch date and count. All the
// birds and the clutch update are written in one transaction.
func (s *Store) RegisterOffspring(clutchID, hatchDate, sex string, rings []string) ([]Pigeon, error) {
	clutch, found, err := s.FindClutch(clutchID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyClutchMissing, clutchID)
	}
	if clutch.HatchDate != "" {
		return nil, invalid(KeyClutchAlreadyHatched, clutch.ID)
	}
	pair, found, err := s.FindBreedingPair(clutch.PairID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyPairMissing, clutch.PairID)
	}
	if pair.Status != "ativo" {
		return nil, invalid(KeyPairNotActive, pair.Status)
	}
	clean := make([]string, 0, len(rings))
	for _, raw := range rings {
		if value := strings.TrimSpace(raw); value != "" {
			clean = append(clean, value)
		}
	}
	if len(clean) == 0 {
		return nil, invalid(KeyRingRequired, "")
	}
	if clutch.Eggs > 0 && len(clean) > clutch.Eggs {
		return nil, invalid(KeyOffspringTooMany, fmt.Sprintf("%d/%d", len(clean), clutch.Eggs))
	}
	hatchDate = strings.TrimSpace(hatchDate)
	if hatchDate == "" {
		hatchDate = clutch.HatchDate
	}
	if !validISODate(hatchDate) || hatchDate == "" ||
		(clutch.HatchDate != "" && clutch.HatchDate != hatchDate) {
		return nil, invalid(KeyClutchDateInvalid, hatchDate)
	}
	cock, err := s.GetPigeon(pair.CockID)
	if err != nil {
		return nil, err
	}

	values := make([]*pigeonValues, 0, len(clean))
	seenRing := map[string]bool{}
	seenNumber := map[string]bool{}
	for _, raw := range clean {
		v, err := s.preparePigeon(PigeonInput{
			LoftID: cock.LoftID, Ring: raw, Sex: sex,
			BirthDate: hatchDate, BirthPrecision: "dia",
			SireID: pair.CockID, DamID: pair.HenID,
		}, "ativo", "")
		if err != nil {
			return nil, err
		}
		keyRing, keyNumber := strings.ToUpper(v.ringText), strings.ToUpper(v.number)
		if seenRing[keyRing] || (keyNumber != "" && seenNumber[keyNumber]) {
			return nil, invalid(KeyRingDuplicate, raw)
		}
		seenRing[keyRing] = true
		if keyNumber != "" {
			seenNumber[keyNumber] = true
		}
		values = append(values, v)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ids := make([]string, 0, len(values))
	now := nowStamp()
	for _, v := range values {
		id := newID()
		if err := insertPigeon(tx, v, id, now); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	if _, err := tx.Exec(`UPDATE clutch SET hatch_date=?, hatched=? WHERE id=?`,
		hatchDate, len(ids), clutch.ID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	offspring := make([]Pigeon, 0, len(ids))
	for _, id := range ids {
		bird, err := s.GetPigeon(id)
		if err != nil {
			return nil, err
		}
		offspring = append(offspring, *bird)
	}
	return offspring, nil
}

// Offspring lists the recorded birds of a pair, with the earliest hatch first.
func (s *Store) Offspring(pairID string) ([]Pigeon, error) {
	pair, found, err := s.FindBreedingPair(pairID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyPairMissing, pairID)
	}
	rows, err := s.db.Query(`SELECT `+pigeonColumns+` FROM pigeon
		WHERE sire_id = ? AND dam_id = ? ORDER BY COALESCE(birth_date,''), id`,
		pair.CockID, pair.HenID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	birds := make([]Pigeon, 0)
	for rows.Next() {
		bird, err := s.scanPigeon(rows)
		if err != nil {
			return nil, err
		}
		birds = append(birds, *bird)
	}
	return birds, rows.Err()
}
