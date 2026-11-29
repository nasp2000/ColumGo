// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// seedTreeDB builds oldest -> first -> second -> third -> fourth, plus an
// unrelated dam for fourth, so the fourth bird has four known ancestors.
func seedTreeDB(t *testing.T, db string) (*store.Pigeon, *store.Pigeon, *store.Pigeon) {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	create := func(ring, sire, dam string) *store.Pigeon {
		t.Helper()
		bird, err := s.CreatePigeon(store.PigeonInput{
			LoftID: loftID, Ring: ring, Name: "Veterano", SireID: sire, DamID: dam,
		})
		if err != nil {
			t.Fatal(err)
		}
		return bird
	}
	oldest := create("POR 24 7000200", "", "")
	first := create("POR 24 7000201", oldest.ID, "")
	second := create("POR 24 7000202", first.ID, "")
	third := create("POR 24 7000203", second.ID, "")
	other := create("POR 24 7000205", "", "")
	fourth := create("POR 24 7000204", third.ID, other.ID)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return oldest, third, fourth
}

// runArvore calls the subcommand with the database already in place.
func runArvore(db string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosArvoreCommand(append([]string{"--db", db}, args...), cat, &out)
	return err, out.String()
}

// Typical case: the default command shows the subject, both parent slots at
// generation one and the whole four-generation chain, with a clear empty
// descendants section.
func TestPombosArvoreDefaultBothDirections(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	_, _, fourth := seedTreeDB(t, db)

	err, out := runArvore(db, []string{"--anilha", "7000204/24"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Pombo: POR 2024 7000204 (" + fourth.ID + ")",
		"Ascendentes (até 4 gerações):",
		"G1: POR 2024 7000203 - Veterano",
		"G1: POR 2024 7000205 - Veterano",
		"G2: POR 2024 7000202 - Veterano",
		"G3: POR 2024 7000201 - Veterano",
		"G4: POR 2024 7000200 - Veterano",
		"Descendentes (até 4 gerações):",
		"  (sem registos)",
	}
	for _, part := range want {
		if !strings.Contains(out, part) {
			t.Errorf("output %q is missing %q", out, part)
		}
	}
	if strings.Index(out, "Ascendentes") > strings.Index(out, "Descendentes") {
		t.Errorf("sections are in the wrong order: %q", out)
	}
}

// Boundary case: a generation limit truncates the walk and a single
// direction omits the other section entirely.
func TestPombosArvoreLimitAndDirection(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	oldest, _, _ := seedTreeDB(t, db)

	err, out := runArvore(db, []string{
		"--anilha", "POR 2024 7000204", "--geracoes", "3", "--direcao", "asc",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "G4:") || !strings.Contains(out, "G3: POR 2024 7000201") {
		t.Errorf("three-generation output = %q", out)
	}
	if strings.Contains(out, "Descendentes") {
		t.Errorf("asc direction included descendants: %q", out)
	}

	err, out = runArvore(db, []string{
		"--anilha", "7000200/24", "--direcao", "desc", "--geracoes", "3",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"Descendentes (até 3 gerações):",
		"G1: POR 2024 7000201",
		"G2: POR 2024 7000202",
		"G3: POR 2024 7000203",
	} {
		if !strings.Contains(out, part) {
			t.Errorf("output %q is missing %q", out, part)
		}
	}
	if strings.Contains(out, "Ascendentes") {
		t.Errorf("desc direction included ancestors: %q", out)
	}
	if !strings.Contains(out, "Pombo: POR 2024 7000200 ("+oldest.ID+")") {
		t.Errorf("subject line missing: %q", out)
	}
}

// Boundary case: a bird without parents has an empty ancestry and an unknown
// ring is rejected without writing any output.
func TestPombosArvoreWithoutRelativesAndMissingBird(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	_, _, _ = seedTreeDB(t, db)

	err, out := runArvore(db, []string{
		"--anilha", "7000200/24", "--direcao", "asc",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Ascendentes (até 4 gerações):\n  (sem registos)\n") {
		t.Errorf("empty ancestry output = %q", out)
	}

	err, out = runArvore(db, []string{"--anilha", "8888888/24"}, catalog())
	if err == nil || !strings.Contains(err.Error(), "Pombo não encontrado") {
		t.Fatalf("unknown ring error = %v", err)
	}
	if out != "" {
		t.Errorf("unknown ring wrote output: %q", out)
	}
}

// Invalid case: every rejection leaves the output empty.
func TestPombosArvoreRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedTreeDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no ring", []string{"arvore", "--db", db, "--direcao", "asc"}, "A anilha é obrigatória"},
		{"invalid ring", []string{"arvore", "--db", db, "--anilha", "abc"}, "Anilha inválida"},
		{"extra argument", []string{"arvore", "--db", db, "--anilha", "7000204/24", "extra"}, "uso: columgo-cli pombos arvore"},
		{"few generations", []string{"arvore", "--db", db, "--anilha", "7000204/24", "--geracoes", "2"}, "gerações fora do intervalo 3..6"},
		{"many generations", []string{"arvore", "--db", db, "--anilha", "7000204/24", "--geracoes", "7"}, "gerações fora do intervalo 3..6"},
		{"bad direction", []string{"arvore", "--db", db, "--anilha", "7000204/24", "--direcao", "lado"}, "direção inválida: lado"},
		{"missing database", []string{"arvore", "--db", missingDB, "--anilha", "7000204/24"}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad tree command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out.String() != "" {
				t.Errorf("partial output = %q", out.String())
			}
		})
	}
}

// i18n: both catalogues carry every visible string and the English command
// renders its headings and empty sections from the catalogue.
func TestPombosArvoreKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.geracoes", "cli.flag.direcao", "cli.args.pombos.arvore",
		"cli.pombos.arvore.direction.invalid", "cli.pombos.arvore.subject",
		"cli.pombos.arvore.ancestors", "cli.pombos.arvore.descendants",
		"cli.pombos.arvore.indent", "cli.pombos.arvore.entry",
		"cli.pombos.arvore.name", "cli.pombos.arvore.empty",
		store.KeyGenerationsInvalid,
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}

	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedTreeDB(t, db)

	err, out := runArvore(db, []string{
		"--anilha", "7000204/24", "--direcao", "asc", "--geracoes", "3",
	}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"Pigeon: POR 2024 7000204",
		"Ancestors (up to 3 generations):",
		"G1: POR 2024 7000203 - Veterano",
	} {
		if !strings.Contains(out, part) {
			t.Errorf("English output %q is missing %q", out, part)
		}
	}
	if strings.Contains(out, "Descendants") || strings.Contains(out, "G4:") {
		t.Errorf("English output ignored flags: %q", out)
	}

	err = pombosCommand([]string{
		"arvore", "--db", db, "--anilha", "7000204/24", "--direcao", "lado",
	}, i18n.New("en"), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "invalid direction: lado") {
		t.Fatalf("English direction error = %v", err)
	}
}
