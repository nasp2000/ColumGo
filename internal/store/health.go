// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"strings"
	"time"
)

type HealthRecord struct {
	ID          string
	PigeonID    string
	Kind        string
	Date        string
	Product     string
	Procedure   string
	Dose        string
	Unit        string
	Vet         string
	BoosterDate string
	Notes       string
}

type HealthRecordInput struct {
	Kind        string
	Date        string
	Product     string
	Procedure   string
	Dose        string
	Unit        string
	Vet         string
	BoosterDate string
	Notes       string
}

const healthColumns = `id, COALESCE(pigeon_id,''), kind, date, COALESCE(product,''),
	COALESCE(procedure,''), COALESCE(dose,''), COALESCE(unit,''), COALESCE(vet,''),
	COALESCE(booster_date,''), COALESCE(notes,'')`

func (s *Store) scanHealth(row interface{ Scan(...any) error }) (*HealthRecord, error) {
	var h HealthRecord
	if err := row.Scan(&h.ID, &h.PigeonID, &h.Kind, &h.Date, &h.Product, &h.Procedure,
		&h.Dose, &h.Unit, &h.Vet, &h.BoosterDate, &h.Notes); err != nil {
		return nil, err
	}
	return &h, nil
}

func (s *Store) AddHealthRecord(pigeonID string, in HealthRecordInput) (*HealthRecord, error) {
	pigeonID = strings.TrimSpace(pigeonID)
	if pigeonID == "" {
		return nil, invalid(KeyHealthPigeonRequired, pigeonID)
	}
	if _, err := s.GetPigeon(pigeonID); err != nil {
		return nil, err
	}
	kind := strings.TrimSpace(in.Kind)
	if kind == "" {
		return nil, invalid(KeyHealthKindRequired, kind)
	}
	date := strings.TrimSpace(in.Date)
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return nil, invalid(KeyHealthDateInvalid, date)
	}
	booster := strings.TrimSpace(in.BoosterDate)
	if booster != "" {
		if _, err := time.Parse("2006-01-02", booster); err != nil {
			return nil, invalid(KeyHealthDateInvalid, booster)
		}
	}
	id := newID()
	_, err := s.db.Exec(`INSERT INTO health_record
		(id, pigeon_id, kind, date, product, procedure, dose, unit, vet, booster_date, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, pigeonID, kind, date, strings.TrimSpace(in.Product), strings.TrimSpace(in.Procedure),
		strings.TrimSpace(in.Dose), strings.TrimSpace(in.Unit), strings.TrimSpace(in.Vet), booster, strings.TrimSpace(in.Notes))
	if err != nil {
		return nil, err
	}
	return s.scanHealth(s.db.QueryRow(`SELECT `+healthColumns+` FROM health_record WHERE id = ?`, id))
}

func (s *Store) HealthRecords(pigeonID string) ([]HealthRecord, error) {
	var rows *sql.Rows
	var err error
	if strings.TrimSpace(pigeonID) == "" {
		rows, err = s.db.Query(`SELECT ` + healthColumns + ` FROM health_record ORDER BY date DESC, id`)
	} else {
		rows, err = s.db.Query(`SELECT `+healthColumns+` FROM health_record WHERE pigeon_id = ? ORDER BY date DESC, id`, pigeonID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HealthRecord{}
	for rows.Next() {
		h, err := s.scanHealth(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *h)
	}
	return out, rows.Err()
}

func (s *Store) DeleteHealthRecord(id string) error {
	result, err := s.db.Exec(`DELETE FROM health_record WHERE id = ?`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	n, _ := result.RowsAffected()
	if n == 0 {
		return invalid(KeyHealthMissing, id)
	}
	return nil
}
