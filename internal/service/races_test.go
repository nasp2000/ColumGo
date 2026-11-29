// SPDX-License-Identifier: MIT

package service

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/core/classification"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// raceFixture creates one loft, three inscribed birds and a 500 km race.
func raceFixture(t *testing.T) (string, string, []*store.Pigeon) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte", Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	birds := make([]*store.Pigeon, 0, 3)
	for _, ring := range []string{"POR 24 7000401", "POR 24 7000402", "POR 24 7000403"} {
		bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: ring})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	race, err := s.CreateRace(store.RaceInput{
		Name: "Clássico", Organisation: "Norte", ReleaseAt: "2026-05-01T08:00:00Z",
		DistanceM: 500000, Kind: "concurso",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, bird := range birds {
		if _, err := s.EnterRace(race.ID, store.RaceEntryInput{PigeonID: bird.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return db, race.ID, birds
}

func errorKey(err error) string {
	var rejection *store.Error
	if errors.As(err, &rejection) {
		return rejection.Key
	}
	return ""
}

func writeCSV(t *testing.T, path string, rows ...string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(rows, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Typical case: arrivals are classified with reference speeds, the top-N rule
// selects apurados and the A4 PDF is rendered from the same view.
func TestRaceReportAndPDFFromService(t *testing.T) {
	db, raceID, birds := raceFixture(t)
	for i, arrival := range []string{
		"2026-05-01T09:00:00Z", "2026-05-01T08:50:00Z", "2026-05-01T08:40:00Z",
	} {
		if _, err := RecordArrival(db, raceID, birds[i].Ring, arrival); err != nil {
			t.Fatal(err)
		}
	}
	profile := classification.Profile{Unit: "m/min", RoundingDigits: 1, QualifyTop: 2, MinParticipants: 1}
	view, err := RaceReportFor(db, raceID, profile)
	if err != nil {
		t.Fatal(err)
	}
	if view.Race.ID != raceID || len(view.Entries) != 3 || view.Classification.Arrived != 3 ||
		len(view.Classification.Ranks) != 3 {
		t.Fatalf("report = %+v", view)
	}
	want := []float64{12500, 10000, 8333.3}
	for i, rank := range view.Classification.Ranks {
		if math.Abs(rank.Speed-want[i]) > 0.1 {
			t.Fatalf("rank %d speed = %v, want %v", i, rank.Speed, want[i])
		}
	}
	if view.Classification.QualifiedCount != 2 || len(view.Classification.Qualified) != 2 ||
		view.Classification.Qualified[0].Ring != birds[2].Ring {
		t.Fatalf("qualified = %+v", view.Classification.Qualified)
	}

	labels := doc.RaceReportLabels{
		Title: "Classificação", Race: "Concurso", Organisation: "Organização",
		Distance: "Distância", DistanceUnit: "m", Date: "Solta", Position: "Pos", Ring: "Anilha",
		Speed: "Velocidade", Flight: "Voo", FlightUnit: "s", Qualified: "Apurados", Yes: "Sim",
		Arrived: "Chegados", Excluded: "Excluídos", Minimum: "Mínimo", Invalid: "Classificação inválida",
		Chart: "Velocidades", Footer: "Gerado em", Empty: "Sem chegadas registadas",
	}
	pdf, err := RaceReportPDF(db, raceID, profile, labels)
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF-") || len(pdf) < 1000 {
		t.Fatalf("PDF = %d bytes, err = %v", len(pdf), err)
	}
}

// Limit cases: no arrival, an oversized top-N rule and a single arrival all
// produce a stable view and a printable report.
func TestRaceReportServiceLimits(t *testing.T) {
	db, raceID, birds := raceFixture(t)
	empty, err := RaceReportFor(db, raceID, classification.Profile{MinParticipants: 2, QualifyTop: 1})
	if err != nil || empty.Classification.Valid || empty.Classification.QualifiedCount != 0 ||
		len(empty.Classification.Ranks) != 0 {
		t.Fatalf("empty view = %+v, %v", empty, err)
	}
	if _, err := RecordArrival(db, raceID, birds[0].Ring, "2026-05-01T09:00:00Z"); err != nil {
		t.Fatal(err)
	}
	one, err := RaceReportFor(db, raceID, classification.Profile{QualifyTop: 99})
	if err != nil || one.Classification.QualifiedCount != 1 || len(one.Classification.Ranks) != 1 {
		t.Fatalf("single view = %+v, %v", one, err)
	}
	races, err := Races(db)
	if err != nil || len(races) != 1 || races[0].ID != raceID {
		t.Fatalf("races = %+v, %v", races, err)
	}
	entries, err := RaceEntries(db, raceID)
	if err != nil || len(entries) != 3 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
}

// CSV import through the service previews without writing and applies only
// valid rows, using the same store rules as the headless command.
func TestRaceCSVImportThroughService(t *testing.T) {
	db, raceID, birds := raceFixture(t)
	path := writeCSV(t, filepath.Join(t.TempDir(), "results.csv"),
		strings.Join(store.RaceResultColumns, ";"),
		strings.Join([]string{birds[0].Ring, "2026-05-01T09:00", "400 km", "1", "7,5", "chegou", "nota"}, ";"),
		strings.Join([]string{birds[1].Ring, "agora", "500000", "2", "1", "chegou", ""}, ";"))
	preview, err := PreviewRaceCSV(db, raceID, path, "distancia=3,posicao=4,pontos=5")
	if err != nil || len(preview) != 2 || !preview[0].Valid || preview[1].Valid {
		t.Fatalf("preview = %+v, %v", preview, err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	entry, found, err := s.FindRaceEntry(raceID, birds[0].ID)
	if err != nil || !found || entry.Status != "enviado" {
		t.Fatalf("preview wrote entry = %+v, %v, %v", entry, found, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	report, err := ImportRaceCSV(db, raceID, path, "distancia=3,posicao=4,pontos=5")
	if err != nil || report.Imported != 1 || len(report.Rejected) != 1 {
		t.Fatalf("import report = %+v, %v", report, err)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry, found, err = s.FindRaceEntry(raceID, birds[0].ID)
	if err != nil || !found || entry.Method != "importado" || entry.DistanceM != 400000 ||
		entry.FlightS != 3600 || math.Abs(entry.SpeedMMin-6666.666667) > 0.0001 ||
		math.Abs(entry.Points-7.5) > 0.0001 {
		t.Fatalf("imported entry = %+v, %v, %v", entry, found, err)
	}
}

// Invalid inputs keep their store keys so the interface can translate them.
func TestRaceServiceRejectsInvalidInputs(t *testing.T) {
	db, raceID, birds := raceFixture(t)
	if _, err := RaceReportFor(db, "ausente", classification.DefaultProfile()); errorKey(err) != store.KeyRaceMissing {
		t.Fatalf("missing race = %v", err)
	}
	if _, err := Inscribe(db, raceID, "POR 24 9999999"); errorKey(err) != store.KeyPigeonMissing {
		t.Fatalf("unknown ring = %v", err)
	}
	other, err := CreateRace(db, store.RaceInput{Name: "Outro"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := RecordArrival(db, other.ID, birds[2].Ring, "2026-05-01T09:00"); errorKey(err) != store.KeyRaceImportEntryMissing {
		t.Fatalf("arrival without inscription = %v", err)
	}
	if _, err := CreateRace(db, store.RaceInput{Name: ""}); errorKey(err) != store.KeyRaceNameRequired {
		t.Fatalf("empty race = %v", err)
	}

	path := filepath.Join(t.TempDir(), "bad.csv")
	if err := os.WriteFile(path, []byte{0xff, 0xfe, 0x00}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PreviewRaceCSV(db, raceID, path, ""); errorKey(err) != store.KeyImportFileInvalid {
		t.Fatalf("binary file = %v", err)
	}
	if _, err := PreviewRaceCSV(db, raceID, path+".ausente", ""); errorKey(err) != store.KeyImportFileUnreadable {
		t.Fatalf("missing file = %v", err)
	}
	broken := writeCSV(t, filepath.Join(t.TempDir(), "broken.csv"), "Anilha;Hora Chegada", "\"aberto")
	if _, err := PreviewRaceCSV(db, raceID, broken, ""); errorKey(err) != store.KeyImportParseFailed {
		t.Fatalf("broken file = %v", err)
	}
	valid := writeCSV(t, filepath.Join(t.TempDir(), "valid.csv"),
		strings.Join(store.RaceResultColumns, ";"),
		strings.Join([]string{birds[0].Ring, "2026-05-01T09:00", "500000", "1", "1", "chegou", ""}, ";"))
	if _, err := PreviewRaceCSV(db, raceID, valid, "anilha=9"); errorKey(err) != store.KeyRaceImportMappingInvalid {
		t.Fatalf("bad mapping = %v", err)
	}

	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range []string{
			store.KeyImportFileUnreadable, store.KeyImportFileLarge,
			store.KeyImportFileInvalid, store.KeyImportParseFailed,
			store.KeyRaceReportQualifyInvalid, store.KeyErrorUnexpected,
		} {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %s", lang, key)
			}
		}
	}
	if got := ErrorText(i18n.New("en"), invalid(store.KeyImportFileInvalid, "")); got == store.KeyImportFileInvalid {
		t.Fatalf("untranslated error = %q", got)
	}
	if got := ErrorText(i18n.New("pt-PT"), errors.New("internal")); got != i18n.New("pt-PT").T(store.KeyErrorUnexpected) {
		t.Fatalf("unexpected error text = %q", got)
	}
	if top, err := ParseQualifyTop("2"); err != nil || top != 2 {
		t.Fatalf("qualify top = %d, %v", top, err)
	}
	if _, err := ParseQualifyTop("x"); errorKey(err) != store.KeyRaceReportQualifyInvalid {
		t.Fatalf("invalid qualify top = %v", err)
	}
}
