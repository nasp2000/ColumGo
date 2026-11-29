// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
)

func classifyInscrever(t *testing.T, db, raceID, ring string) {
	t.Helper()
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"inscrever", "--db", db, "--concurso", raceID, "--anilha", ring,
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
}

func classifyChegada(t *testing.T, db, raceID, ring, hora string) {
	t.Helper()
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"chegada", "--db", db, "--concurso", raceID,
		"--anilha", ring, "--hora", hora,
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
}

// Typical case: three arrivals are listed by descending speed, with ring and
// position from the neutral built-in profile.
func TestConcursosClassificaBySpeed(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Clássico",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	arrivals := []string{"2026-05-01T09:00", "2026-05-01T08:50", "2026-05-01T08:40"}
	for i, bird := range birds {
		classifyInscrever(t, db, raceID, bird.Ring)
		classifyChegada(t, db, raceID, bird.Ring, arrivals[i])
	}

	cat := catalog()
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"classifica", "--db", db, "--concurso", raceID,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	assertConcursosContains(t, got,
		fmt.Sprintf(cat.T("cli.concursos.classification.header"), "Clássico", "m/min"),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 1, birds[2].Ring, "12500.0 m/min", 2400),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 2, birds[1].Ring, "10000.0 m/min", 3000),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 3, birds[0].Ring, "8333.3 m/min", 3600),
		fmt.Sprintf(cat.T("cli.concursos.classification.count"), 3))
	if strings.Index(got, birds[2].Ring) > strings.Index(got, birds[1].Ring) ||
		strings.Index(got, birds[1].Ring) > strings.Index(got, birds[0].Ring) {
		t.Fatalf("classification order = %q", got)
	}
	if strings.Contains(got, cat.T("cli.concursos.classification.empty")) ||
		strings.Contains(got, cat.T("cli.concursos.classification.below.minimum")) {
		t.Fatalf("complete classification shows a limit message: %q", got)
	}
}

// Limit cases: no arrivals, equal speeds and an entry without usable speed.
func TestConcursosClassificaLimits(t *testing.T) {
	cat := catalog()
	emptyDB := filepath.Join(t.TempDir(), "empty.sqlite")
	createDB(t, emptyDB)
	emptyRace := addTestRace(t, emptyDB, "--nome", "Sem chegadas")
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"classifica", "--db", emptyDB, "--concurso", emptyRace,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(), cat.T("cli.concursos.classification.empty"))
	if strings.Contains(out.String(), cat.T("cli.concursos.classification.ranks.header")) ||
		strings.Contains(out.String(), cat.T("cli.concursos.classification.count")) {
		t.Fatalf("empty classification has rows: %q", out.String())
	}

	tieDB := filepath.Join(t.TempDir(), "tie.sqlite")
	tieBirds := seedReproducaoDB(t, tieDB)
	tieRace := addTestRace(t, tieDB, "--nome", "Empate",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	for _, bird := range tieBirds[:2] {
		classifyInscrever(t, tieDB, tieRace, bird.Ring)
		classifyChegada(t, tieDB, tieRace, bird.Ring, "2026-05-01T09:00")
	}
	out.Reset()
	if err := concursosCommand([]string{
		"classifica", "--db", tieDB, "--concurso", tieRace,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 1, tieBirds[0].Ring, "8333.3 m/min", 3600),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 2, tieBirds[1].Ring, "8333.3 m/min", 3600))

	zeroDB := filepath.Join(t.TempDir(), "zero.sqlite")
	zeroBirds := seedReproducaoDB(t, zeroDB)
	zeroRace := addTestRace(t, zeroDB, "--nome", "Sem distância",
		"--hora-solta", "2026-05-01T08:00")
	classifyInscrever(t, zeroDB, zeroRace, zeroBirds[0].Ring)
	classifyChegada(t, zeroDB, zeroRace, zeroBirds[0].Ring, "2026-05-01T09:00")
	out.Reset()
	if err := concursosCommand([]string{
		"classifica", "--db", zeroDB, "--concurso", zeroRace,
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.classification.excluded"), 1),
		fmt.Sprintf(cat.T("cli.concursos.classification.below.minimum"), 1))
	if strings.Contains(out.String(), zeroBirds[0].Ring) ||
		strings.Contains(out.String(), cat.T("cli.concursos.classification.count")) {
		t.Fatalf("zero-distance bird was classified: %q", out.String())
	}
}

// Invalid cases: a race is required and must exist.
func TestConcursosClassificaRejectsInvalidInputs(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	createDB(t, db)
	cat := catalog()
	var out bytes.Buffer
	for _, tc := range []struct {
		args []string
		key  string
	}{
		{[]string{"classifica", "--db", db}, "cli.concursos.race.required"},
		{[]string{"classifica", "--db", db, "--concurso", "ausente"}, "cli.concursos.race.missing"},
		{[]string{"classifica", "--db", db, "--concurso", "ausente", "--unidade", "inventada"}, "store.race.profile.unit.invalid"},
		{[]string{"classifica", "--db", db, "--concurso", "ausente", "--arredondamento", "7"}, "store.race.profile.rounding.invalid"},
		{[]string{"classifica", "--db", db, "--concurso", "ausente", "--desempate", "outro"}, "store.race.profile.tie.invalid"},
		{[]string{"classifica", "--db", db, "--concurso", "ausente", "--minimo", "0"}, "store.race.profile.minimum.invalid"},
		{[]string{"classifica", "--db", db, "--concurso", "ausente", "--apurados", "-1"}, "store.race.report.qualify.invalid"},
	} {
		out.Reset()
		if err := concursosCommand(tc.args, cat, &out); err == nil ||
			!strings.Contains(err.Error(), messagePrefix(tc.key)) {
			t.Errorf("%v: error = %v, want prefix %q", tc.args, err, messagePrefix(tc.key))
		}
		if out.Len() != 0 {
			t.Errorf("%v wrote %q", tc.args, out.String())
		}
	}
}

// Every new visible string comes from both catalogues.
func TestConcursosClassificaKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.concursos.classification.header", "cli.concursos.classification.empty",
		"cli.concursos.classification.excluded", "cli.concursos.classification.below.minimum",
		"cli.concursos.classification.ranks.header", "cli.concursos.classification.row",
		"cli.concursos.classification.count", "cli.concursos.classification.qualified",
		"cli.flag.unidade", "cli.flag.arredondamento", "cli.flag.desempate",
		"cli.flag.minimo", "cli.flag.apurados",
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
	createDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Clássico")
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"classifica", "--db", db, "--concurso", raceID,
	}, i18n.New("en"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Classification of Clássico (m/min):") ||
		!strings.Contains(out.String(), "(no recorded arrivals)") {
		t.Fatalf("English classification = %q", out.String())
	}
}

// Typical case: the rule flags change unit, rounding, tie-break, minimum and
// apurados on the same recorded arrivals.
func TestConcursosClassificaWithProfileFlags(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	birds := seedReproducaoDB(t, db)
	raceID := addTestRace(t, db, "--nome", "Clássico",
		"--hora-solta", "2026-05-01T08:00", "--distancia", "500000")
	arrivals := []string{"2026-05-01T09:00", "2026-05-01T08:50", "2026-05-01T08:40"}
	for i, bird := range birds {
		classifyInscrever(t, db, raceID, bird.Ring)
		classifyChegada(t, db, raceID, bird.Ring, arrivals[i])
	}

	cat := catalog()
	var out bytes.Buffer
	if err := concursosCommand([]string{
		"classifica", "--db", db, "--concurso", raceID,
		"--unidade", "km/h", "--arredondamento", "0", "--desempate", "ring",
		"--minimo", "2", "--apurados", "1",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.classification.header"), "Clássico", "km/h"),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 1, birds[2].Ring, "750 km/h", 2400),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 2, birds[1].Ring, "600 km/h", 3000),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 3, birds[0].Ring, "500 km/h", 3600),
		fmt.Sprintf(cat.T("cli.concursos.classification.count"), 3),
		fmt.Sprintf(cat.T("cli.concursos.classification.qualified"), 1))

	// Limit cases: a higher minimum suppresses the ranking, and mph with one
	// decimal uses the reference conversion.
	out.Reset()
	if err := concursosCommand([]string{
		"classifica", "--db", db, "--concurso", raceID, "--minimo", "4",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.classification.below.minimum"), 4))
	if strings.Contains(out.String(), cat.T("cli.concursos.classification.ranks.header")) ||
		strings.Contains(out.String(), cat.T("cli.concursos.classification.count")) {
		t.Fatalf("classification below minimum has ranks: %q", out.String())
	}

	out.Reset()
	if err := concursosCommand([]string{
		"classifica", "--db", db, "--concurso", raceID,
		"--unidade", "mph", "--arredondamento", "1",
	}, cat, &out); err != nil {
		t.Fatal(err)
	}
	assertConcursosContains(t, out.String(),
		fmt.Sprintf(cat.T("cli.concursos.classification.header"), "Clássico", "mph"),
		fmt.Sprintf(cat.T("cli.concursos.classification.row"), 1, birds[2].Ring, "466.0 mph", 2400))
	if strings.Contains(out.String(), cat.T("cli.concursos.classification.qualified")) {
		t.Fatalf("default profile printed an apurados line: %q", out.String())
	}
}
