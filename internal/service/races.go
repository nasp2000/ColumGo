// SPDX-License-Identifier: MIT

// Package service holds the application operations shared by the window and
// the headless command line. It knows the store and the document engine but
// never imports the graphical toolkit.
package service

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nasp2000/columgo/internal/core/classification"
	"github.com/nasp2000/columgo/internal/core/units"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/platform"
	"github.com/nasp2000/columgo/internal/store"
)

// maxRaceCSV follows the project rule of limiting imported files by size.
// Content, not the file extension, decides whether the file can be parsed.
const maxRaceCSV = 4 << 20

// RaceReport is a read-only view of one race: the classification under the
// chosen profile, the apurados and the entries that produced them.
type RaceReport struct {
	Race           *store.Race
	Classification *classification.Report
	Entries        []store.RaceEntry
	Profile        classification.Profile
}

// DatabasePath is the default database beside the portable or system data
// directory, the same path the headless command line uses.
func DatabasePath() (string, error) {
	dir, err := platform.DataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "database", "columgo.sqlite"), nil
}

// Races lists every race in release order.
func Races(dbPath string) ([]store.Race, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.Races()
}

// FilterRaces keeps only the races of one kind. An empty kind means all
// races; a legacy race with an empty kind counts as a concurso.
func FilterRaces(races []store.Race, kind string) []store.Race {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		return races
	}
	filtered := make([]store.Race, 0, len(races))
	for _, race := range races {
		entryKind := strings.ToLower(strings.TrimSpace(race.Kind))
		if kind == "concurso" && entryKind == "" {
			entryKind = "concurso"
		}
		if entryKind == kind {
			filtered = append(filtered, race)
		}
	}
	return filtered
}

// RaceEntries lists the inscriptions of one race.
func RaceEntries(dbPath, raceID string) ([]store.RaceEntry, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.RaceEntries(raceID)
}

// CreateRace adds a race with a neutral, configurable profile left to the
// caller. An empty kind becomes "concurso" in the store.
func CreateRace(dbPath string, in store.RaceInput) (*store.Race, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.CreateRace(in)
}

// ParseRaceDistance converts a distance written by the user into metres.
func ParseRaceDistance(value string) (float64, error) {
	distance, err := units.ParseDistance(value)
	if err != nil {
		return 0, invalid(store.KeyRaceDistanceInvalid, value)
	}
	return distance, nil
}

// ParseQualifyTop builds the neutral profile used by the window. An empty
// field keeps every ranked bird; a negative or non-numeric value is rejected.
func ParseQualifyTop(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	top, err := strconv.Atoi(value)
	if err != nil || top < 0 {
		return 0, invalid(store.KeyRaceReportQualifyInvalid, value)
	}
	return top, nil
}

// ParseClassificationProfile builds the rules from user input. Empty fields
// keep the neutral defaults; unknown or out-of-range values are rejected so
// the CLI and the window fail with a translated message instead of silently
// classifying under different rules.
func ParseClassificationProfile(unit, rounding, tieBreak, minimum, qualify string) (classification.Profile, error) {
	profile := classification.DefaultProfile()

	switch strings.ToLower(strings.TrimSpace(unit)) {
	case "":
	case "km/h", "kmh":
		profile.Unit = "km/h"
	case "mph":
		profile.Unit = "mph"
	case "m/min":
	default:
		return classification.Profile{}, invalid(store.KeyRaceProfileUnitInvalid, unit)
	}

	if value := strings.TrimSpace(rounding); value != "" {
		digits, err := strconv.Atoi(value)
		if err != nil || digits < 0 || digits > 6 {
			return classification.Profile{}, invalid(store.KeyRaceProfileRoundingInvalid, rounding)
		}
		profile.RoundingDigits = digits
	}

	switch strings.ToLower(strings.TrimSpace(tieBreak)) {
	case "":
	case "flight":
	case "ring":
		profile.TieBreak = "ring"
	default:
		return classification.Profile{}, invalid(store.KeyRaceProfileTieInvalid, tieBreak)
	}

	if value := strings.TrimSpace(minimum); value != "" {
		count, err := strconv.Atoi(value)
		if err != nil || count < 1 {
			return classification.Profile{}, invalid(store.KeyRaceProfileMinimumInvalid, minimum)
		}
		profile.MinParticipants = count
	}

	top, err := ParseQualifyTop(qualify)
	if err != nil {
		return classification.Profile{}, err
	}
	if top > 0 {
		profile.QualifyTop = top
	}
	return profile, nil
}

// displayDigits keeps the number of decimals used by the PDF and the table
// aligned with the core's normalisation, even for direct API callers that
// supply a profile without using ParseClassificationProfile.
func displayDigits(profile classification.Profile) int {
	if profile.RoundingDigits < 0 {
		return 0
	}
	if profile.RoundingDigits > 6 {
		return 6
	}
	return profile.RoundingDigits
}

// Inscribe registers a known ring in a race. Imports and this operation never
// create pigeons: the ring must already exist in the loft.
func Inscribe(dbPath, raceID, ring string) (*store.RaceEntry, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	return s.EnterRace(raceID, store.RaceEntryInput{PigeonID: bird.ID})
}

// RecordArrival registers an arrival for a ring already inscribed in the race.
func RecordArrival(dbPath, raceID, ring, arrival string) (*store.RaceEntry, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	entry, found, err := s.FindRaceEntry(raceID, bird.ID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(store.KeyRaceImportEntryMissing, bird.Ring)
	}
	return s.RecordArrival(entry.ID, arrival)
}

// RaceReportFor builds the classification and the apurados without writing.
func RaceReportFor(dbPath, raceID string, profile classification.Profile) (*RaceReport, error) {
	profile.RoundingDigits = displayDigits(profile)
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	race, found, err := s.FindRace(raceID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(store.KeyRaceMissing, raceID)
	}
	report, err := s.RaceClassification(raceID, profile)
	if err != nil {
		return nil, err
	}
	entries, err := s.RaceEntries(raceID)
	if err != nil {
		return nil, err
	}
	return &RaceReport{Race: race, Classification: report, Entries: entries, Profile: profile}, nil
}

// PreviewRaceCSV parses a file and validates every result row without writing.
func PreviewRaceCSV(dbPath, raceID, path, mappingSpec string) ([]store.RaceResultRow, error) {
	req, err := raceResultRequest(dbPath, raceID, path, mappingSpec)
	if err != nil {
		return nil, err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.PreviewRaceResults(*req)
}

// ImportRaceCSV writes only the rows that passed the preview, with method
// "importado" and flight and speed derived from the race release and distance.
func ImportRaceCSV(dbPath, raceID, path, mappingSpec string) (*store.RaceResultReport, error) {
	req, err := raceResultRequest(dbPath, raceID, path, mappingSpec)
	if err != nil {
		return nil, err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.ImportRaceResults(*req)
}

// RaceReportPDF renders one A4 sheet. Labels are supplied translated by the
// caller, so the document engine stays language-agnostic.
func RaceReportPDF(dbPath, raceID string, profile classification.Profile, labels doc.RaceReportLabels) ([]byte, error) {
	view, err := RaceReportFor(dbPath, raceID, profile)
	if err != nil {
		return nil, err
	}
	qualified := make(map[string]bool, len(view.Classification.Qualified))
	for _, rank := range view.Classification.Qualified {
		qualified[rank.Ring] = true
	}
	rows := make([]doc.RaceReportRow, 0, len(view.Classification.Ranks))
	for _, rank := range view.Classification.Ranks {
		rows = append(rows, doc.RaceReportRow{
			Position: rank.Position, Ring: rank.Ring, Speed: rank.Speed,
			Unit: rank.Unit, Digits: displayDigits(view.Profile),
			FlightS: rank.FlightS, Qualified: qualified[rank.Ring],
		})
	}
	d, err := doc.RaceReport(doc.RaceReportInput{
		RaceName: view.Race.Name, Organisation: view.Race.Organisation,
		ReleaseAt: view.Race.ReleaseAt, DistanceM: view.Race.DistanceM,
		Generated: time.Now(), Labels: labels, Rows: rows,
		Arrived: view.Classification.Arrived, Excluded: view.Classification.Excluded,
		Minimum: view.Classification.Minimum, Valid: view.Classification.Valid,
		Qualified: view.Classification.QualifiedCount,
	})
	if err != nil {
		return nil, err
	}
	return doc.RenderPDF(d)
}

func raceResultRequest(dbPath, raceID, path, mappingSpec string) (*store.RaceResultRequest, error) {
	data, err := readRaceCSV(path)
	if err != nil {
		return nil, err
	}
	sheet, err := store.ParseCSV(bytes.NewReader(data))
	if err != nil {
		return nil, invalid(store.KeyImportParseFailed, path)
	}
	mapping := store.SuggestRaceResultMapping(sheet.Header)
	if strings.TrimSpace(mappingSpec) != "" {
		mapping, err = store.ParseRaceResultMapping(mappingSpec, mapping, len(sheet.Header))
		if err != nil {
			return nil, err
		}
	}
	return &store.RaceResultRequest{RaceID: raceID, Sheet: *sheet, Mapping: mapping}, nil
}

func invalid(key, value string) error {
	return &store.Error{Key: key, Value: value}
}

func readRaceCSV(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, invalid(store.KeyImportFileUnreadable, path)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxRaceCSV+1))
	if err != nil {
		return nil, invalid(store.KeyImportFileUnreadable, path)
	}
	if len(data) > maxRaceCSV {
		return nil, invalid(store.KeyImportFileLarge, "")
	}
	if !utf8.Valid(data) {
		return nil, invalid(store.KeyImportFileInvalid, "")
	}
	return data, nil
}

// ErrorText renders a store rejection with the chosen catalogue. All visible
// error strings come from the catalogue, never from Go source.
func ErrorText(cat interface{ T(string) string }, err error) string {
	var rejection *store.Error
	if errors.As(err, &rejection) {
		msg := cat.T(rejection.Key)
		if rejection.Value != "" && strings.Contains(msg, "%s") {
			return strings.Replace(msg, "%s", rejection.Value, 1)
		}
		return msg
	}
	return cat.T(store.KeyErrorUnexpected)
}
