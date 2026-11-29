// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"strings"
)

// Season is one breeding season. Dates are optional ISO dates stored as text,
// like the rest of the schema.
type Season struct {
	ID        string
	Name      string
	Kind      string
	StartDate string
	EndDate   string
	Notes     string
}

// SeasonInput describes a season to create. An empty kind means "geral".
type SeasonInput struct {
	Name      string
	Kind      string
	StartDate string
	EndDate   string
	Notes     string
}

const seasonColumns = `id, name, kind, COALESCE(start_date,''),
	COALESCE(end_date,''), COALESCE(notes,'')`

func (s *Store) scanSeason(row interface{ Scan(...any) error }) (*Season, error) {
	var season Season
	if err := row.Scan(&season.ID, &season.Name, &season.Kind,
		&season.StartDate, &season.EndDate, &season.Notes); err != nil {
		return nil, err
	}
	return &season, nil
}

// CreateSeason registers a breeding season. Only the name is required.
func (s *Store) CreateSeason(in SeasonInput) (*Season, error) {
	name, err := required(in.Name, KeySeasonNameRequired)
	if err != nil {
		return nil, err
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "geral"
	}
	season := &Season{
		ID: newID(), Name: name, Kind: kind,
		StartDate: strings.TrimSpace(in.StartDate),
		EndDate:   strings.TrimSpace(in.EndDate),
		Notes:     strings.TrimSpace(in.Notes),
	}
	_, err = s.db.Exec(`INSERT INTO season
		(id, name, kind, start_date, end_date, notes) VALUES (?, ?, ?, ?, ?, ?)`,
		season.ID, season.Name, season.Kind,
		nullableText(season.StartDate), nullableText(season.EndDate), nullableText(season.Notes))
	if err != nil {
		return nil, err
	}
	return season, nil
}

// Seasons lists every season by name, then by start date.
func (s *Store) Seasons() ([]Season, error) {
	rows, err := s.db.Query(`SELECT ` + seasonColumns + ` FROM season
		ORDER BY name COLLATE NOCASE, COALESCE(start_date,''), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seasons := make([]Season, 0)
	for rows.Next() {
		season, err := s.scanSeason(rows)
		if err != nil {
			return nil, err
		}
		seasons = append(seasons, *season)
	}
	return seasons, rows.Err()
}

// FindSeason resolves an id or a name, ignoring case. It reports false for an
// unknown value so callers can show a translated "not found" message.
func (s *Store) FindSeason(value string) (*Season, bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, false, nil
	}
	row := s.db.QueryRow(`SELECT `+seasonColumns+` FROM season
		WHERE id = ? OR name = ? COLLATE NOCASE ORDER BY id = ? DESC LIMIT 1`,
		value, value, value)
	season, err := s.scanSeason(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return season, true, nil
}
