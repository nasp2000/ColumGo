// SPDX-License-Identifier: MIT

package store

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/nasp2000/columgo/internal/core/units"
)

// RaceResultColumns is the canonical header for result files. SuggestRaceResultMapping
// recognises every column, so a file written in this shape needs no mapping
// changes. Flight time and speed are derived from the arrival, the race release
// time and the distance used; they are not trusted from the file.
var RaceResultColumns = []string{
	"Anilha", "Hora Chegada", "Distância (m)", "Posição", "Pontos", "Estado", "Notas",
}

// RaceResultMapping links result fields to indexes in CSVSheet.Header. A
// negative index means the field is absent from the file.
type RaceResultMapping struct {
	Ring     int
	Arrival  int
	Distance int
	Placing  int
	Points   int
	Status   int
	Notes    int
}

// NewRaceResultMapping returns a mapping with every field unmapped.
func NewRaceResultMapping() RaceResultMapping {
	return RaceResultMapping{
		Ring: -1, Arrival: -1, Distance: -1,
		Placing: -1, Points: -1, Status: -1, Notes: -1,
	}
}

var raceResultAliases = map[string][]string{
	"ring":     {"anilha", "ring", "numero anilha", "nr anilha", "numero", "nr"},
	"arrival":  {"hora chegada", "chegada", "hora de chegada", "arrival", "arrival time"},
	"distance": {"distancia", "distancia m", "distancia usada", "distance", "distance m"},
	"placing":  {"posicao", "classificacao", "lugar", "placing", "position"},
	"points":   {"pontos", "points"},
	"status":   {"estado", "status"},
	"notes":    {"notas", "notes", "observacoes"},
}

// SuggestRaceResultMapping guesses the mapping from header names, in the same
// way the pigeon importer does. The caller can change it before previewing.
func SuggestRaceResultMapping(header []string) RaceResultMapping {
	m := NewRaceResultMapping()
	for i, h := range header {
		v := normalHeader(h)
		switch {
		case m.Ring < 0 && matchesAlias(v, raceResultAliases["ring"]):
			m.Ring = i
		case m.Arrival < 0 && matchesAlias(v, raceResultAliases["arrival"]):
			m.Arrival = i
		case m.Distance < 0 && matchesAlias(v, raceResultAliases["distance"]):
			m.Distance = i
		case m.Placing < 0 && matchesAlias(v, raceResultAliases["placing"]):
			m.Placing = i
		case m.Points < 0 && matchesAlias(v, raceResultAliases["points"]):
			m.Points = i
		case m.Status < 0 && matchesAlias(v, raceResultAliases["status"]):
			m.Status = i
		case m.Notes < 0 && matchesAlias(v, raceResultAliases["notes"]):
			m.Notes = i
		}
	}
	return m
}

// ParseRaceResultMapping applies "field=column" overrides to a suggested
// mapping. Columns are 1-based to match what a user sees in a spreadsheet; 0
// unmaps a field. Unknown fields or columns outside the header are rejected.
func ParseRaceResultMapping(spec string, suggested RaceResultMapping, columns int) (RaceResultMapping, error) {
	m := suggested
	for _, token := range strings.Split(spec, ",") {
		part := strings.TrimSpace(token)
		if part == "" {
			continue
		}
		name, raw, ok := strings.Cut(part, "=")
		if !ok {
			return m, invalid(KeyRaceImportMappingInvalid, part)
		}
		column, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil || column < 0 || column > columns {
			return m, invalid(KeyRaceImportMappingInvalid, part)
		}
		index := column - 1
		if column == 0 {
			index = -1
		}
		name = normalHeader(name)
		switch name {
		case "anilha", "ring":
			m.Ring = index
		case "chegada", "arrival":
			m.Arrival = index
		case "distancia", "distance":
			m.Distance = index
		case "posicao", "placing":
			m.Placing = index
		case "pontos", "points":
			m.Points = index
		case "estado", "status":
			m.Status = index
		case "notas", "notes":
			m.Notes = index
		default:
			return m, invalid(KeyRaceImportMappingInvalid, part)
		}
	}
	return m, nil
}

// RaceResultRequest is a parsed sheet, its mapping and the race whose entries
// receive the results.
type RaceResultRequest struct {
	RaceID  string
	Sheet   CSVSheet
	Mapping RaceResultMapping
}

// RaceResultRow is one previewed result. The input is retained so the import
// writes exactly what the preview validated.
type RaceResultRow struct {
	Line      int
	Ring      string
	ArrivalAt string
	DistanceM float64
	Placing   int
	Points    float64
	Status    string
	Notes     string
	FlightS   int
	SpeedMMin float64
	Valid     bool
	Issues    []ImportIssue

	entryID string
}

// RaceResultReport counts what was written and keeps every rejected row with
// its reasons.
type RaceResultReport struct {
	Total    int
	Imported int
	Rejected []RaceResultRow
	IDs      []string
}

func resultIssue(row *RaceResultRow, key, value string) {
	row.Issues = append(row.Issues, ImportIssue{Key: key, Value: value})
}

// PreviewRaceResults validates every row without writing anything. A result
// can only land on a bird already inscribed in the race: imports never create
// pigeons or inscriptions.
func (s *Store) PreviewRaceResults(req RaceResultRequest) ([]RaceResultRow, error) {
	if req.Mapping.Ring < 0 {
		return nil, invalid(KeyImportMappingMissing, "ring")
	}
	if len(req.Sheet.Rows) == 0 {
		return nil, invalid(KeyImportEmpty, "")
	}
	race, found, err := s.FindRace(req.RaceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceMissing, req.RaceID)
	}
	release, releaseErr := timeOrZero(race.ReleaseAt)
	releaseOK := releaseErr == nil && strings.TrimSpace(race.ReleaseAt) != ""

	preview := make([]RaceResultRow, 0, len(req.Sheet.Rows))
	seen := make(map[string]int)
	for i, raw := range req.Sheet.Rows {
		row := RaceResultRow{Line: i + 2, Status: "chegou"}
		if len(raw) != len(req.Sheet.Header) {
			resultIssue(&row, KeyImportRowLength, strconv.Itoa(len(raw)))
		}
		ringValue := field(raw, req.Mapping.Ring)
		row.Ring = ringValue
		if ringValue == "" {
			resultIssue(&row, KeyRingRequired, "")
		} else {
			bird, err := s.GetPigeonByRing(ringValue)
			if err != nil {
				issue, ok := issueOf(err)
				if !ok {
					return nil, err
				}
				resultIssue(&row, issue.Key, issue.Value)
			} else {
				entry, found, err := s.FindRaceEntry(race.ID, bird.ID)
				if err != nil {
					return nil, err
				}
				if !found {
					resultIssue(&row, KeyRaceImportEntryMissing, bird.Ring)
				} else {
					row.entryID, row.Ring = entry.ID, entry.RingSnapshot
					row.DistanceM = entry.DistanceM
					// A malformed row must not become the first occurrence of a
					// ring and reject a later, well-formed result.
					if len(raw) == len(req.Sheet.Header) {
						if first, repeated := seen[row.Ring]; repeated {
							resultIssue(&row, KeyImportDuplicateInFile, strconv.Itoa(first))
						} else {
							seen[row.Ring] = row.Line
						}
					}
					previewResultValues(&row, raw, req.Mapping, race, release, releaseOK)
				}
			}
		}
		row.Valid = len(row.Issues) == 0
		preview = append(preview, row)
	}
	return preview, nil
}

// timeOrZero keeps the release parsing of race.go available to the preview
// without exposing the raw time value on the row.
func timeOrZero(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, nil
	}
	return parseRaceTime(value)
}

func previewResultValues(row *RaceResultRow, raw []string, m RaceResultMapping, race *Race, release time.Time, releaseOK bool) {
	if m.Distance >= 0 {
		value := field(raw, m.Distance)
		if value != "" {
			distance, err := units.ParseDistance(value)
			if err != nil || math.IsNaN(distance) || math.IsInf(distance, 0) || distance < 0 {
				resultIssue(row, KeyRaceDistanceInvalid, value)
			} else {
				row.DistanceM = distance
			}
		}
	}
	if m.Arrival >= 0 {
		value := field(raw, m.Arrival)
		if value == "" {
			resultIssue(row, KeyRaceImportArrivalMissing, "")
		} else {
			row.ArrivalAt = value
			if !releaseOK {
				resultIssue(row, KeyRaceReleaseMissing, race.ID)
			} else {
				arrival, err := parseRaceTime(value)
				if err != nil {
					resultIssue(row, KeyRaceArrivalInvalid, value)
				} else if flight := arrival.Sub(release); flight <= 0 {
					resultIssue(row, KeyRaceArrivalInvalid, value)
				} else {
					speed, err := units.SpeedMPerMin(row.DistanceM, flight)
					if err != nil {
						resultIssue(row, KeyRaceArrivalInvalid, value)
					} else {
						row.FlightS, row.SpeedMMin = int(flight.Seconds()), speed
					}
				}
			}
		}
	} else {
		resultIssue(row, KeyRaceImportArrivalMissing, "")
	}
	if m.Placing >= 0 {
		value := field(raw, m.Placing)
		if value != "" {
			placing, err := strconv.Atoi(value)
			if err != nil || placing < 0 {
				resultIssue(row, KeyRaceImportPlacingInvalid, value)
			} else {
				row.Placing = placing
			}
		}
	}
	if m.Points >= 0 {
		value := field(raw, m.Points)
		if value != "" {
			points, err := strconv.ParseFloat(strings.ReplaceAll(value, ",", "."), 64)
			if err != nil || math.IsNaN(points) || math.IsInf(points, 0) || points < 0 {
				resultIssue(row, KeyRaceImportPointsInvalid, value)
			} else {
				row.Points = points
			}
		}
	}
	if m.Status >= 0 {
		value := strings.ToLower(strings.TrimSpace(field(raw, m.Status)))
		if value != "" {
			if !validEntryStatus[value] {
				resultIssue(row, KeyRaceEntryStatusInvalid, value)
			} else {
				row.Status = value
			}
		}
	}
	if m.Notes >= 0 {
		row.Notes = strings.TrimSpace(field(raw, m.Notes))
	}
}

// writeRaceResult checks the previewed values again and writes one result as
// imported, so a change between preview and import cannot store bad data.
func (s *Store) writeRaceResult(raceID string, row RaceResultRow) (*RaceEntry, error) {
	entry, found, err := s.scanRaceEntryByID(row.entryID)
	if err != nil {
		return nil, err
	}
	if !found || entry.RaceID != raceID {
		return nil, invalid(KeyRaceEntryMissing, row.entryID)
	}
	race, found, err := s.FindRace(raceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyRaceMissing, raceID)
	}
	if strings.TrimSpace(race.ReleaseAt) == "" {
		return nil, invalid(KeyRaceReleaseMissing, raceID)
	}
	release, err := parseRaceTime(race.ReleaseAt)
	if err != nil {
		return nil, invalid(KeyRaceReleaseMissing, raceID)
	}
	arrival, err := parseRaceTime(row.ArrivalAt)
	if err != nil {
		return nil, invalid(KeyRaceArrivalInvalid, row.ArrivalAt)
	}
	flight := arrival.Sub(release)
	if flight <= 0 {
		return nil, invalid(KeyRaceArrivalInvalid, row.ArrivalAt)
	}
	speed, err := units.SpeedMPerMin(row.DistanceM, flight)
	if err != nil {
		return nil, invalid(KeyRaceArrivalInvalid, row.ArrivalAt)
	}
	if !validEntryStatus[row.Status] {
		return nil, invalid(KeyRaceEntryStatusInvalid, row.Status)
	}
	stamp := Timestamp(arrival)
	flightS := int(flight.Seconds())
	if _, err := s.db.Exec(`UPDATE race_entry
		SET arrival_at = ?, distance_m = ?, flight_s = ?, speed_m_min = ?,
		    placing = ?, points = ?, status = ?, method = 'importado', notes = ?
		WHERE id = ?`, stamp, row.DistanceM, flightS, speed, row.Placing,
		row.Points, row.Status, row.Notes, entry.ID); err != nil {
		return nil, err
	}
	entry.ArrivalAt, entry.DistanceM, entry.FlightS, entry.SpeedMMin = stamp, row.DistanceM, flightS, speed
	entry.Placing, entry.Points, entry.Status, entry.Method, entry.Notes = row.Placing, row.Points, row.Status, "importado", row.Notes
	return entry, nil
}

// ImportRaceResults writes only the rows that passed the preview. Each write
// is checked again for the same reason as ImportPigeons.
func (s *Store) ImportRaceResults(req RaceResultRequest) (*RaceResultReport, error) {
	preview, err := s.PreviewRaceResults(req)
	if err != nil {
		return nil, err
	}
	report := &RaceResultReport{Total: len(preview)}
	for _, row := range preview {
		if !row.Valid {
			report.Rejected = append(report.Rejected, row)
			continue
		}
		entry, err := s.writeRaceResult(req.RaceID, row)
		if err != nil {
			issue, ok := issueOf(err)
			if !ok {
				return nil, err
			}
			resultIssue(&row, issue.Key, issue.Value)
			row.Valid = false
			report.Rejected = append(report.Rejected, row)
			continue
		}
		report.IDs = append(report.IDs, entry.ID)
	}
	report.Imported = len(report.IDs)
	return report, nil
}
