// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

func writeRaceCSV(t *testing.T, path string, header []string, rows ...[]string) string {
	t.Helper()
	lines := []string{strings.Join(header, ";")}
	for _, row := range rows {
		lines = append(lines, strings.Join(row, ";"))
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func inscreverParaImportacao(t *testing.T, db, raceID, ring string) {
	t.Helper()
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"inscrever", "--db", db, "--concurso", raceID, "--anilha", ring,
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
}

// Typical case: preview writes nothing, --gravar writes only valid rows, and
// speed comes from the race release and the distance snapped on each entry.
func TestConcursosImportarPreviewAndApply(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Clássico",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	csvPath := writeRaceCSV(t, filepath.Join(t.TempDir(), "results.csv"), store.RaceResultColumns,
		[]string{birds[0].Ring, "2026-05-01T09:00", "500000", "2", "2", "chegou", "nota A"},
		[]string{birds[2].Ring, "2026-05-01T08:40", "500000", "1", "3", "", "nota B"})
	for _, bird := range []store.Pigeon{*birds[0], *birds[2]} {
		inscreverParaImportacao(t, db, raceID, bird.Ring)
	}

	cat := catalog()
	var out bytes.Buffer
	args := []string{"importar", "--db", db, "--concurso", raceID, "--ficheiro", csvPath}
	if err := concursosCommand(args, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.import.preview.header"), "Clássico", 2),
		fmt.Sprintf(cat.T("cli.concursos.import.preview.row"), 2, birds[0].Ring,
			"2026-05-01T09:00", 3600, 8333.3, "chegou"),
		fmt.Sprintf(cat.T("cli.concursos.import.preview.row"), 3, birds[2].Ring,
			"2026-05-01T08:40", 2400, 12500.0, "chegou"),
		fmt.Sprintf(cat.T("cli.concursos.import.preview.count"), 2, 0),
		cat.T("cli.concursos.import.preview.hint"))
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	entry, found, err := s.FindRaceEntry(raceID, birds[0].ID)
	if err != nil || !found || entry.Status != "enviado" || entry.FlightS != 0 {
		t.Fatalf("preview wrote entry = %+v, %v, %v", entry, found, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	out.Reset()
	if err := concursosCommand(append(append([]string{}, args...), "--gravar"), cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.import.report.count"), 2, 0, 2))
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, bird := range []store.Pigeon{*birds[0], *birds[2]} {
		entry, found, err := s.FindRaceEntry(raceID, bird.ID)
		if err != nil || !found {
			t.Fatalf("FindRaceEntry = %+v, %v, %v", entry, found, err)
		}
		wantFlight, wantSpeed := 3600, 8333.333333
		if i == 1 {
			wantFlight, wantSpeed = 2400, 12500
		}
		if entry.Status != "chegou" || entry.Method != "importado" ||
			entry.FlightS != wantFlight || entry.Placing != 2-i ||
			math.Abs(entry.SpeedMMin-wantSpeed) > 0.0001 {
			t.Fatalf("imported entry %d = %+v", i, entry)
		}
	}
}

// User mapping: column numbers override the suggestion and a distance in the
// file replaces the race distance on the imported entry.
func TestConcursosImportarMapping(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Distância própria",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	inscreverParaImportacao(t, db, raceID, birds[0].Ring)
	csvPath := writeRaceCSV(t, filepath.Join(t.TempDir(), "map.csv"),
		[]string{"Anilha", "Hora Chegada", "Dist", "Lugar", "Pontos"},
		[]string{birds[0].Ring, "2026-05-01T09:00", "400 km", "1", "7,5"})
	var out bytes.Buffer
	err := concursosCommand([]string{
		"importar", "--db", db, "--concurso", raceID, "--ficheiro", csvPath,
		"--mapa", "distancia=3,posicao=4,pontos=5", "--gravar",
	}, catalog(), &out)
	if err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(catalog().T("cli.concursos.import.report.count"), 1, 0, 1))
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry, found, err := s.FindRaceEntry(raceID, birds[0].ID)
	if err != nil || !found || entry.DistanceM != 400000 ||
		entry.Placing != 1 || math.Abs(entry.Points-7.5) > 0.0001 {
		t.Fatalf("mapped entry = %+v, %v, %v", entry, found, err)
	}
}

// Invalid case: bad files and bad rows are rejected without writing.
func TestConcursosImportarRejectsInvalidInputs(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Clássico",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	cat := catalog()
	var out bytes.Buffer
	for _, tc := range []struct {
		args []string
		key  string
	}{
		{[]string{"importar", "--db", db}, "cli.concursos.race.required"},
		{[]string{"importar", "--db", db, "--concurso", raceID}, "cli.concursos.import.file.required"},
		{[]string{"importar", "--db", db, "--concurso", "ausente", "--ficheiro", "x"}, "cli.concursos.race.missing"},
		{[]string{"importar", "--db", db, "--concurso", raceID, "--ficheiro", "ausente.csv"}, "cli.concursos.import.file.unreadable"},
	} {
		out.Reset()
		if err := concursosCommand(tc.args, cat, &out); err == nil ||
			!strings.Contains(err.Error(), messagePrefix(tc.key)) {
			t.Errorf("%v: error = %v, want prefix %q", tc.args, err, messagePrefix(tc.key))
		}
	}

	dir := t.TempDir()
	binaryPath := filepath.Join(dir, "binary.csv")
	if err := os.WriteFile(binaryPath, []byte{0xff, 0xfe, 0x00, 0x01}, 0o600); err != nil {
		t.Fatal(err)
	}
	brokenPath := writeRaceCSV(t, filepath.Join(dir, "broken.csv"), []string{"Anilha", "Hora Chegada"})
	if err := os.WriteFile(brokenPath, []byte("Anilha;Hora Chegada\n\"aberto\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	largePath := filepath.Join(dir, "large.csv")
	if err := os.WriteFile(largePath, []byte(strings.Repeat("x", maxRaceResultCSV+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	validPath := writeRaceCSV(t, filepath.Join(dir, "valid.csv"), store.RaceResultColumns,
		[]string{birds[0].Ring, "2026-05-01T09:00", "500000", "1", "1", "chegou", ""})
	for _, tc := range []struct {
		file string
		key  string
	}{
		{binaryPath, "cli.concursos.import.file.invalid"},
		{brokenPath, "cli.concursos.import.parse.failed"},
		{largePath, "cli.concursos.import.file.large"},
		{validPath, store.KeyRaceImportMappingInvalid},
	} {
		args := []string{"importar", "--db", db, "--concurso", raceID, "--ficheiro", tc.file}
		if tc.key == store.KeyRaceImportMappingInvalid {
			args = append(args, "--mapa", "anilha=9")
		}
		out.Reset()
		if err := concursosCommand(args, cat, &out); err == nil ||
			!strings.Contains(err.Error(), messagePrefix(tc.key)) {
			t.Errorf("%v: error = %v, want prefix %q", args, err, messagePrefix(tc.key))
		}
	}

	inscreverParaImportacao(t, db, raceID, birds[0].Ring)
	inscreverParaImportacao(t, db, raceID, birds[1].Ring)
	badRows := writeRaceCSV(t, filepath.Join(dir, "rows.csv"), store.RaceResultColumns,
		[]string{"ABC", "2026-05-01T09:00", "500000", "1", "1", "chegou", ""},
		[]string{birds[0].Ring, "2026-05-01T07:00", "500000", "1", "1", "chegou", ""},
		[]string{birds[0].Ring, "2026-05-01T09:00", "500000", "1", "1", "chegou", ""},
		[]string{birds[1].Ring, "2026-05-01T07:00", "500000", "1", "1", "chegou", ""})
	out.Reset()
	if err := concursosCommand([]string{
		"importar", "--db", db, "--concurso", raceID, "--ficheiro", badRows,
		"--gravar",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.import.report.count"), 0, 4, 4),
		messagePrefix(store.KeyRingInvalid), messagePrefix(store.KeyImportDuplicateInFile),
		messagePrefix(store.KeyRaceArrivalInvalid))
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	entry, found, err := s.FindRaceEntry(raceID, birds[0].ID)
	if err != nil || !found || entry.Status != "enviado" {
		t.Fatalf("invalid import wrote entry = %+v, %v, %v", entry, found, err)
	}
}

// Boundary case: a race with no inscriptions still previews cleanly, and all
// new visible strings exist in both catalogues, including English output.
func TestConcursosImportarKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.ficheiro", "cli.flag.mapa", "cli.flag.gravar",
		"cli.concursos.import.file.required", "cli.concursos.import.file.unreadable",
		"cli.concursos.import.file.large", "cli.concursos.import.file.invalid",
		"cli.concursos.import.parse.failed", "cli.concursos.import.preview.header",
		"cli.concursos.import.preview.row", "cli.concursos.import.issue",
		"cli.concursos.import.preview.count", "cli.concursos.import.preview.hint",
		"cli.concursos.import.report.count",
		store.KeyRaceImportEntryMissing, store.KeyRaceImportArrivalMissing,
		store.KeyRaceImportPlacingInvalid, store.KeyRaceImportPointsInvalid,
		store.KeyRaceImportMappingInvalid,
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}

	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Clássico",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	inscreverParaImportacao(t, db, raceID, birds[0].Ring)
	csvPath := writeRaceCSV(t, filepath.Join(t.TempDir(), "results.csv"), store.RaceResultColumns,
		[]string{birds[0].Ring, "2026-05-01T09:00", "500000", "1", "1", "chegou", ""})
	var out bytes.Buffer
	en := i18n.New("en")
	if err := concursosCommand([]string{
		"importar", "--db", db, "--concurso", raceID, "--ficheiro", csvPath,
	}, en, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Preview of Clássico (1 rows):") ||
		!strings.Contains(out.String(), "Nothing written; use --gravar to apply.") {
		t.Fatalf("English preview = %q", out.String())
	}
}
