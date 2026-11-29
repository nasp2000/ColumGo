// SPDX-License-Identifier: MIT

package store

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
)

func hasRaceResultIssue(row RaceResultRow, key string) bool {
	for _, issue := range row.Issues {
		if issue.Key == key {
			return true
		}
	}
	return false
}

func resultCSV(header []string, rows ...[]string) string {
	lines := []string{strings.Join(header, ";")}
	for _, row := range rows {
		lines = append(lines, strings.Join(row, ";"))
	}
	return strings.Join(lines, "\n") + "\n"
}

// Typical case: a BOM and semicolons, Portuguese headers and three arrivals.
// Flight time and speed are derived from the race release and the distance
// snapped on each entry, not from the file.
func TestRaceResultCSVImportTypical(t *testing.T) {
	s, race, birds := classificationFixture(t)
	raw := "\xef\xbb\xbf" + resultCSV(RaceResultColumns,
		[]string{birds[0].Ring, "2026-05-01T09:00", "500000", "3", "1", "chegou", "nota A"},
		[]string{birds[1].Ring, "2026-05-01T08:50", "500 km", "2", "2", "chegou", "nota B"},
		[]string{birds[2].Ring, "2026-05-01T08:40", "500000", "1", "3", "", "nota C"})
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	mapping := SuggestRaceResultMapping(sheet.Header)
	if mapping != (RaceResultMapping{Ring: 0, Arrival: 1, Distance: 2,
		Placing: 3, Points: 4, Status: 5, Notes: 6}) {
		t.Fatalf("suggested mapping = %+v", mapping)
	}
	req := RaceResultRequest{RaceID: race.ID, Sheet: *sheet, Mapping: mapping}
	preview, err := s.PreviewRaceResults(req)
	if err != nil {
		t.Fatal(err)
	}
	wantFlight := []int{3600, 3000, 2400}
	wantSpeed := []float64{8333.333333, 10000, 12500}
	wantArrival := []string{
		"2026-05-01T09:00:00Z", "2026-05-01T08:50:00Z", "2026-05-01T08:40:00Z",
	}
	for i, row := range preview {
		if row.Line != i+2 || !row.Valid || len(row.Issues) != 0 ||
			row.Ring != birds[i].Ring || row.Status != "chegou" ||
			row.DistanceM != 500000 || row.FlightS != wantFlight[i] ||
			math.Abs(row.SpeedMMin-wantSpeed[i]) > 0.0001 ||
			row.Placing != 3-i || row.Points != float64(i+1) {
			t.Fatalf("preview row %d = %+v", i, row)
		}
	}

	report, err := s.ImportRaceResults(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 3 || report.Imported != 3 || len(report.IDs) != 3 ||
		len(report.Rejected) != 0 {
		t.Fatalf("report = %+v", report)
	}
	for i, bird := range birds {
		entry, found, err := s.FindRaceEntry(race.ID, bird.ID)
		if err != nil || !found {
			t.Fatalf("FindRaceEntry = %+v, %v, %v", entry, found, err)
		}
		if entry.Method != "importado" || entry.Status != "chegou" ||
			entry.ArrivalAt != wantArrival[i] ||
			entry.FlightS != wantFlight[i] || math.Abs(entry.SpeedMMin-wantSpeed[i]) > 0.0001 ||
			entry.DistanceM != 500000 || entry.Placing != 3-i ||
			entry.Points != float64(i+1) || entry.Notes != fmt.Sprintf("nota %c", 'A'+i) {
			t.Fatalf("imported entry %d = %+v", i, entry)
		}
	}
}

// User mapping: unusual headers and a distance from the file override the
// suggestion. Column numbers are 1-based and zero unmaps a field.
func TestRaceResultCSVImportMapping(t *testing.T) {
	s, race, birds := classificationFixture(t)
	raw := resultCSV([]string{"Anilha", "Hora Chegada", "Dist", "Lugar", "Pontos"},
		[]string{birds[0].Ring, "2026-05-01T09:00", "400 km", "1", "7,5"})
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	mapping := SuggestRaceResultMapping(sheet.Header)
	mapping, err = ParseRaceResultMapping("distancia=3,posicao=4,pontos=5", mapping, len(sheet.Header))
	if err != nil {
		t.Fatal(err)
	}
	if mapping.Distance != 2 || mapping.Placing != 3 || mapping.Points != 4 {
		t.Fatalf("mapped fields = %+v", mapping)
	}
	req := RaceResultRequest{RaceID: race.ID, Sheet: *sheet, Mapping: mapping}
	preview, err := s.PreviewRaceResults(req)
	if err != nil || len(preview) != 1 || !preview[0].Valid ||
		preview[0].DistanceM != 400000 || math.Abs(preview[0].SpeedMMin-6666.666667) > 0.0001 ||
		preview[0].Placing != 1 || math.Abs(preview[0].Points-7.5) > 0.0001 {
		t.Fatalf("mapped preview = %+v, %v", preview, err)
	}
	report, err := s.ImportRaceResults(req)
	if err != nil || report.Imported != 1 {
		t.Fatalf("mapped import = %+v, %v", report, err)
	}
	entry, found, err := s.FindRaceEntry(race.ID, birds[0].ID)
	if err != nil || !found || entry.DistanceM != 400000 || math.Abs(entry.Points-7.5) > 0.0001 {
		t.Fatalf("mapped entry = %+v, %v, %v", entry, found, err)
	}

	unmapped, err := ParseRaceResultMapping("anilha=0", mapping, len(sheet.Header))
	if err != nil || unmapped.Ring != -1 {
		t.Fatalf("unmapped ring = %+v, %v", unmapped, err)
	}
	if _, err := s.PreviewRaceResults(RaceResultRequest{
		RaceID: race.ID, Sheet: *sheet, Mapping: unmapped,
	}); errorKey(t, err) != KeyImportMappingMissing {
		t.Fatal("a missing ring mapping must be rejected")
	}
	for _, spec := range []string{"anilha=9", "desconhecido=1", "anilha?"} {
		if _, err := ParseRaceResultMapping(spec, mapping, len(sheet.Header)); errorKey(t, err) != KeyRaceImportMappingInvalid {
			t.Errorf("mapping %q = %v", spec, err)
		}
	}
}

// Invalid case: every bad row has its own reason, valid rows still go through,
// and all reasons render in both catalogues.
func TestRaceResultCSVImportRejectsInvalidRows(t *testing.T) {
	s, race, birds := classificationFixture(t)
	outsider, err := s.CreatePigeon(PigeonInput{LoftID: birds[0].LoftID, Ring: "POR 24 7000499"})
	if err != nil {
		t.Fatal(err)
	}
	row := func(ring, arrival string) []string {
		return []string{ring, arrival, "500000", "1", "1", "chegou", ""}
	}
	badDistance := row(birds[2].Ring, "2026-05-01T09:00")
	badDistance[2] = "x"
	badPlacing := row(birds[2].Ring, "2026-05-01T09:00")
	badPlacing[3] = "x"
	badPoints := row(birds[2].Ring, "2026-05-01T09:00")
	badPoints[4] = "x"
	badStatus := row(birds[2].Ring, "2026-05-01T09:00")
	badStatus[5] = "errado"
	raw := resultCSV(RaceResultColumns,
		row("", "2026-05-01T09:00"),
		row("ABC", "2026-05-01T09:00"),
		row("POR 24 9999999", "2026-05-01T09:00"),
		row(outsider.Ring, "2026-05-01T09:00"),
		row(birds[0].Ring, "2026-05-01T09:00"),
		row(birds[0].Ring, "2026-05-01T09:00"),
		row(birds[2].Ring, "2026-05-01T07:00"),
		row(birds[2].Ring, "agora"),
		badDistance, badPlacing, badPoints, badStatus,
		[]string{birds[1].Ring, "2026-05-01T09:00", "500000"},
		row(birds[1].Ring, "2026-05-01T09:00"))
	sheet, err := ParseCSV(strings.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	req := RaceResultRequest{RaceID: race.ID, Sheet: *sheet, Mapping: SuggestRaceResultMapping(sheet.Header)}
	preview, err := s.PreviewRaceResults(req)
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{
		2: KeyRingRequired, 3: KeyRingInvalid, 4: KeyPigeonMissing,
		5: KeyRaceImportEntryMissing, 7: KeyImportDuplicateInFile,
		8: KeyRaceArrivalInvalid, 9: KeyRaceArrivalInvalid,
		10: KeyRaceDistanceInvalid, 11: KeyRaceImportPlacingInvalid,
		12: KeyRaceImportPointsInvalid, 13: KeyRaceEntryStatusInvalid,
		14: KeyImportRowLength,
	}
	for i, result := range preview {
		line := i + 2
		if result.Line != line {
			t.Fatalf("preview line %d = %+v", line, result)
		}
		if key, bad := want[line]; bad {
			if !hasRaceResultIssue(result, key) {
				t.Errorf("line %d issues = %+v, want %s", line, result.Issues, key)
			}
		} else if !result.Valid || len(result.Issues) != 0 {
			t.Errorf("line %d should be valid: %+v", line, result)
		}
	}
	report, err := s.ImportRaceResults(req)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 14 || report.Imported != 2 || len(report.Rejected) != 12 ||
		len(report.IDs) != 2 {
		t.Fatalf("report = %+v", report)
	}
	pt, en := i18n.New("pt-PT"), i18n.New("en")
	seen := make(map[string]bool)
	for _, rejected := range report.Rejected {
		for _, issue := range rejected.Issues {
			if got := issue.Text(pt); got == issue.Key {
				t.Errorf("line %d: no Portuguese text for %s", rejected.Line, issue.Key)
			}
			if got := issue.Text(en); got == issue.Key {
				t.Errorf("line %d: no English text for %s", rejected.Line, issue.Key)
			}
			seen[issue.Key] = true
		}
	}
	for _, key := range want {
		if !seen[key] {
			t.Errorf("missing rejection reason %s", key)
		}
	}
	entries, err := s.RaceEntries(race.ID)
	if err != nil {
		t.Fatal(err)
	}
	arrived := 0
	for _, entry := range entries {
		if entry.Status == "chegou" && entry.Method == "importado" {
			arrived++
		}
	}
	if arrived != 2 {
		t.Fatalf("imported entries = %d, want 2", arrived)
	}
}

// Limit cases: no release, zero distance, a header-only file and an unknown
// race never write a result.
func TestRaceResultCSVImportLimits(t *testing.T) {
	s, _, birds := classificationFixture(t)
	noRelease, err := s.CreateRace(RaceInput{Name: "Sem solta", DistanceM: 500000})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnterRace(noRelease.ID, RaceEntryInput{PigeonID: birds[0].ID}); err != nil {
		t.Fatal(err)
	}
	sheet, err := ParseCSV(strings.NewReader(resultCSV(RaceResultColumns,
		[]string{birds[0].Ring, "2026-05-01T09:00", "500000", "1", "1", "chegou", ""})))
	if err != nil {
		t.Fatal(err)
	}
	req := RaceResultRequest{RaceID: noRelease.ID, Sheet: *sheet, Mapping: SuggestRaceResultMapping(sheet.Header)}
	preview, err := s.PreviewRaceResults(req)
	if err != nil || len(preview) != 1 || preview[0].Valid ||
		!hasRaceResultIssue(preview[0], KeyRaceReleaseMissing) {
		t.Fatalf("release missing = %+v, %v", preview, err)
	}
	report, err := s.ImportRaceResults(req)
	if err != nil || report.Imported != 0 || len(report.Rejected) != 1 {
		t.Fatalf("release missing report = %+v, %v", report, err)
	}

	zeroRace, err := s.CreateRace(RaceInput{Name: "Sem distância", ReleaseAt: "2026-05-01T08:00"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.EnterRace(zeroRace.ID, RaceEntryInput{PigeonID: birds[0].ID}); err != nil {
		t.Fatal(err)
	}
	zeroSheet, err := ParseCSV(strings.NewReader(resultCSV(RaceResultColumns,
		[]string{birds[0].Ring, "2026-05-01T09:00", "", "", "", "", ""})))
	if err != nil {
		t.Fatal(err)
	}
	zeroReq := RaceResultRequest{RaceID: zeroRace.ID, Sheet: *zeroSheet, Mapping: SuggestRaceResultMapping(zeroSheet.Header)}
	zeroPreview, err := s.PreviewRaceResults(zeroReq)
	if err != nil || len(zeroPreview) != 1 || !zeroPreview[0].Valid ||
		zeroPreview[0].DistanceM != 0 || zeroPreview[0].FlightS != 3600 ||
		zeroPreview[0].SpeedMMin != 0 {
		t.Fatalf("zero distance = %+v, %v", zeroPreview, err)
	}
	zeroReport, err := s.ImportRaceResults(zeroReq)
	if err != nil || zeroReport.Imported != 1 {
		t.Fatalf("zero distance report = %+v, %v", zeroReport, err)
	}

	headerOnly := CSVSheet{Header: RaceResultColumns}
	if _, err := s.PreviewRaceResults(RaceResultRequest{
		RaceID: noRelease.ID, Sheet: headerOnly,
		Mapping: SuggestRaceResultMapping(RaceResultColumns),
	}); errorKey(t, err) != KeyImportEmpty {
		t.Fatal("a header-only file must be rejected")
	}
	if _, err := s.PreviewRaceResults(RaceResultRequest{
		RaceID: "ausente", Sheet: *sheet,
		Mapping: SuggestRaceResultMapping(sheet.Header),
	}); errorKey(t, err) != KeyRaceMissing {
		t.Fatal("an unknown race must be rejected")
	}
}
