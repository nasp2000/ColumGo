// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nasp2000/columgo/internal/core/units"
)

// Race is one competition or training flight. Times are kept as RFC3339 text
// so flight durations are computed the same way on every machine.
type Race struct {
	ID           string
	SeasonID     string
	Name         string
	Organisation string
	Category     string
	ReleasePlace string
	ReleaseLat   float64
	ReleaseLon   float64
	ArrivalPlace string
	ArrivalLat   float64
	ArrivalLon   float64
	ReleaseAt    string
	DistanceM    float64
	Kind         string
	Status       string
	Source       string
	Notes        string
}

// RaceInput describes a race to create. Only the name is required; an empty
// kind means "concurso" and an empty status means "planeado".
type RaceInput struct {
	SeasonID     string
	Name         string
	Organisation string
	Category     string
	ReleasePlace string
	ReleaseLat   float64
	ReleaseLon   float64
	ArrivalPlace string
	ArrivalLat   float64
	ArrivalLon   float64
	ReleaseAt    string
	DistanceM    float64
	Kind         string
	Status       string
	Source       string
	Notes        string
}

const raceColumns = `id, COALESCE(season_id,''), name, COALESCE(organisation,''),
	COALESCE(category,''), COALESCE(release_place,''), COALESCE(release_lat,0),
	COALESCE(release_lon,0), COALESCE(arrival_place,''), COALESCE(arrival_lat,0),
	COALESCE(arrival_lon,0), COALESCE(release_at,''), COALESCE(distance_m,0),
	kind, status, COALESCE(source,''), COALESCE(notes,'')`

var validRaceKind = map[string]bool{
	"concurso": true, "treino": true, "solta": true, "one loft": true,
}

func (s *Store) scanRace(row interface{ Scan(...any) error }) (*Race, error) {
	var r Race
	if err := row.Scan(&r.ID, &r.SeasonID, &r.Name, &r.Organisation, &r.Category,
		&r.ReleasePlace, &r.ReleaseLat, &r.ReleaseLon, &r.ArrivalPlace,
		&r.ArrivalLat, &r.ArrivalLon, &r.ReleaseAt, &r.DistanceM, &r.Kind,
		&r.Status, &r.Source, &r.Notes); err != nil {
		return nil, err
	}
	return &r, nil
}

// parseRaceTime accepts an RFC3339 instant or an ISO minute written as
// "2006-01-02T15:04"; the latter is read as UTC. Stored values are always
// RFC3339 in UTC.
func parseRaceTime(value string) (time.Time, error) {
	v := strings.TrimSpace(value)
	if v == "" {
		return time.Time{}, errors.New("store: empty race time")
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	return time.Parse("2006-01-02T15:04", v)
}

// CreateRace registers a race after checking its optional season, kind,
// distance and release time. Distances are metres and cannot be negative.
func (s *Store) CreateRace(in RaceInput) (*Race, error) {
	name, err := required(in.Name, KeyRaceNameRequired)
	if err != nil {
		return nil, err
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
	if math.IsNaN(in.DistanceM) || math.IsInf(in.DistanceM, 0) || in.DistanceM < 0 {
		return nil, invalid(KeyRaceDistanceInvalid, fmt.Sprintf("%g", in.DistanceM))
	}
	releaseAt := ""
	if strings.TrimSpace(in.ReleaseAt) != "" {
		t, err := parseRaceTime(in.ReleaseAt)
		if err != nil {
			return nil, invalid(KeyRaceTimeInvalid, in.ReleaseAt)
		}
		releaseAt = Timestamp(t)
	}
	kind := strings.ToLower(strings.TrimSpace(in.Kind))
	if kind == "" {
		kind = "concurso"
	}
	if !validRaceKind[kind] {
		return nil, invalid(KeyRaceKindInvalid, in.Kind)
	}
	status := strings.ToLower(strings.TrimSpace(in.Status))
	if status == "" {
		status = "planeado"
	}

	r := &Race{
		ID: newID(), SeasonID: seasonID, Name: name,
		Organisation: strings.TrimSpace(in.Organisation),
		Category:     strings.TrimSpace(in.Category),
		ReleasePlace: strings.TrimSpace(in.ReleasePlace),
		ReleaseLat:   in.ReleaseLat, ReleaseLon: in.ReleaseLon,
		ArrivalPlace: strings.TrimSpace(in.ArrivalPlace),
		ArrivalLat:   in.ArrivalLat, ArrivalLon: in.ArrivalLon,
		ReleaseAt: releaseAt, DistanceM: in.DistanceM,
		Kind: kind, Status: status,
		Source: strings.TrimSpace(in.Source), Notes: strings.TrimSpace(in.Notes),
	}
	_, err = s.db.Exec(`INSERT INTO race
		(id, season_id, name, organisation, category, release_place,
		 release_lat, release_lon, arrival_place, arrival_lat, arrival_lon,
		 release_at, distance_m, kind, status, source, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, nullableText(r.SeasonID), r.Name, nullableText(r.Organisation),
		nullableText(r.Category), nullableText(r.ReleasePlace), r.ReleaseLat,
		r.ReleaseLon, nullableText(r.ArrivalPlace), r.ArrivalLat, r.ArrivalLon,
		nullableText(r.ReleaseAt), r.DistanceM, r.Kind, r.Status,
		nullableText(r.Source), nullableText(r.Notes))
	if err != nil {
		return nil, err
	}
	return r, nil
}

// Races lists every race in release order, then by name and id.
func (s *Store) Races() ([]Race, error) {
	rows, err := s.db.Query(`SELECT ` + raceColumns + ` FROM race
		ORDER BY COALESCE(release_at,''), name COLLATE NOCASE, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	races := make([]Race, 0)
	for rows.Next() {
		race, err := s.scanRace(rows)
		if err != nil {
			return nil, err
		}
		races = append(races, *race)
	}
	return races, rows.Err()
}

// FindRace resolves a race by id. An unknown id is a lookup miss, not an
// error, so callers can show a translated "not found" message.
func (s *Store) FindRace(id string) (*Race, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, false, nil
	}
	race, err := s.scanRace(s.db.QueryRow(`SELECT `+raceColumns+` FROM race WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return race, true, nil
}

// RaceEntry is one bird's participation. Ring and distance are snapshots: a
// later correction to the bird or to the race cannot rewrite this result.
type RaceEntry struct {
	ID           string
	RaceID       string
	PigeonID     string
	TeamID       string
	EntrantNo    string
	RingSnapshot string
	ArrivalAt    string
	DistanceM    float64
	FlightS      int
	SpeedMMin    float64
	Placing      int
	Points       float64
	Status       string
	Method       string
	Notes        string
}

// RaceEntryInput describes an entry. The ring and the distance used are
// taken from the stored bird and race, not from this input.
type RaceEntryInput struct {
	PigeonID  string
	EntrantNo string
	Notes     string
}

const raceEntryColumns = `id, race_id, pigeon_id, COALESCE(team_id,''),
	COALESCE(entrant_no,''), COALESCE(ring_snapshot,''), COALESCE(arrival_at,''),
	distance_m, flight_s, speed_m_min, COALESCE(placing,0), COALESCE(points,0),
	status, method, COALESCE(notes,'')`

var validEntryStatus = map[string]bool{
	"enviado": true, "chegou": true, "nao chegou": true,
	"desclassificado": true, "retirado": true,
}

func (s *Store) scanRaceEntry(row interface{ Scan(...any) error }) (*RaceEntry, error) {
	var e RaceEntry
	if err := row.Scan(&e.ID, &e.RaceID, &e.PigeonID, &e.TeamID, &e.EntrantNo,
		&e.RingSnapshot, &e.ArrivalAt, &e.DistanceM, &e.FlightS, &e.SpeedMMin,
		&e.Placing, &e.Points, &e.Status, &e.Method, &e.Notes); err != nil {
		return nil, err
	}
	return &e, nil
}

// EnterRace inscribes an existing bird in an existing race. The entry starts
// as "enviado" and snapshots the bird's ring and the race's official distance.
func (s *Store) EnterRace(raceID string, in RaceEntryInput) (*RaceEntry, error) {
	race, found, err := s.FindRace(raceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceMissing, raceID)
	}
	pigeon, err := s.GetPigeon(strings.TrimSpace(in.PigeonID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, invalid(KeyPigeonMissing, in.PigeonID)
	}
	if err != nil {
		return nil, err
	}
	entry := &RaceEntry{
		ID: newID(), RaceID: race.ID, PigeonID: pigeon.ID,
		EntrantNo: strings.TrimSpace(in.EntrantNo), RingSnapshot: pigeon.Ring,
		DistanceM: race.DistanceM, Status: "enviado", Method: "manual",
		Notes: strings.TrimSpace(in.Notes),
	}
	_, err = s.db.Exec(`INSERT INTO race_entry
		(id, race_id, pigeon_id, team_id, entrant_no, ring_snapshot, arrival_at,
		 distance_m, flight_s, speed_m_min, placing, points, status, method, notes)
		VALUES (?, ?, ?, NULL, ?, ?, NULL, ?, 0, 0, NULL, NULL, ?, ?, ?)`,
		entry.ID, entry.RaceID, entry.PigeonID, entry.EntrantNo,
		entry.RingSnapshot, entry.DistanceM, entry.Status, entry.Method,
		entry.Notes)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique constraint") {
			return nil, invalid(KeyRaceEntryDuplicate, pigeon.Ring)
		}
		return nil, err
	}
	return entry, nil
}

func (s *Store) scanRaceEntryByID(id string) (*RaceEntry, bool, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, false, nil
	}
	entry, err := s.scanRaceEntry(s.db.QueryRow(`SELECT `+raceEntryColumns+`
		FROM race_entry WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return entry, true, nil
}

// FindRaceEntry resolves a bird's entry in one race. It reports false when
// the bird was not inscribed.
func (s *Store) FindRaceEntry(raceID, pigeonID string) (*RaceEntry, bool, error) {
	entry, err := s.scanRaceEntry(s.db.QueryRow(`SELECT `+raceEntryColumns+`
		FROM race_entry WHERE race_id = ? AND pigeon_id = ?`,
		strings.TrimSpace(raceID), strings.TrimSpace(pigeonID)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return entry, true, nil
}

// RaceEntries lists the entries of one race in entry number order, then by
// ring snapshot and id. An empty slice means the race has no inscriptions.
func (s *Store) RaceEntries(raceID string) ([]RaceEntry, error) {
	rows, err := s.db.Query(`SELECT `+raceEntryColumns+` FROM race_entry
		WHERE race_id = ? ORDER BY entrant_no, ring_snapshot, id`,
		strings.TrimSpace(raceID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := make([]RaceEntry, 0)
	for rows.Next() {
		entry, err := s.scanRaceEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, *entry)
	}
	return entries, rows.Err()
}

// SetRaceEntryStatus moves an entry to one of the documented states. The
// method does not fabricate an arrival time for "chegou".
func (s *Store) SetRaceEntryStatus(id, status string) (*RaceEntry, error) {
	entry, found, err := s.scanRaceEntryByID(id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceEntryMissing, id)
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if !validEntryStatus[status] {
		return nil, invalid(KeyRaceEntryStatusInvalid, status)
	}
	if _, err := s.db.Exec(`UPDATE race_entry SET status = ? WHERE id = ?`,
		status, entry.ID); err != nil {
		return nil, err
	}
	entry.Status = status
	return entry, nil
}

// RecordArrival stores an arrival and derives the flight time and speed from
// the race's release time and the distance snapshotted on the entry. A zero
// distance gives a zero speed; a race without a release time is rejected.
func (s *Store) RecordArrival(id, arrivalAt string) (*RaceEntry, error) {
	entry, found, err := s.scanRaceEntryByID(id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceEntryMissing, id)
	}
	race, found, err := s.FindRace(entry.RaceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceMissing, entry.RaceID)
	}
	if strings.TrimSpace(race.ReleaseAt) == "" {
		return nil, invalid(KeyRaceReleaseMissing, entry.ID)
	}
	release, err := parseRaceTime(race.ReleaseAt)
	if err != nil {
		return nil, invalid(KeyRaceReleaseMissing, entry.ID)
	}
	arrival, err := parseRaceTime(arrivalAt)
	if err != nil {
		return nil, invalid(KeyRaceArrivalInvalid, arrivalAt)
	}
	flight := arrival.Sub(release)
	if flight <= 0 {
		return nil, invalid(KeyRaceArrivalInvalid, arrivalAt)
	}
	speed, err := units.SpeedMPerMin(entry.DistanceM, flight)
	if err != nil {
		return nil, invalid(KeyRaceArrivalInvalid, arrivalAt)
	}
	stamp := Timestamp(arrival)
	flightS := int(flight.Seconds())
	if _, err := s.db.Exec(`UPDATE race_entry
		SET arrival_at = ?, flight_s = ?, speed_m_min = ?, status = 'chegou'
		WHERE id = ?`, stamp, flightS, speed, entry.ID); err != nil {
		return nil, err
	}
	entry.ArrivalAt, entry.FlightS, entry.SpeedMMin = stamp, flightS, speed
	entry.Status = "chegou"
	return entry, nil
}
