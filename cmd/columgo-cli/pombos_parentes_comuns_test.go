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

// seedCommonDB builds two birds sharing ancient -> root -> shared, and one
// isolated bird, so the first two have three common ancestors.
func seedCommonDB(t *testing.T, db string) (*store.Pigeon, *store.Pigeon) {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	create := func(ring, name, sire, dam string) *store.Pigeon {
		t.Helper()
		bird, err := s.CreatePigeon(store.PigeonInput{
			LoftID: loftID, Ring: ring, Name: name, SireID: sire, DamID: dam,
		})
		if err != nil {
			t.Fatal(err)
		}
		return bird
	}
	oldest := create("POR 24 7000311", "Mais Antigo", "", "")
	ancient := create("POR 24 7000300", "Antigo", oldest.ID, "")
	root := create("POR 24 7000301", "Raiz", ancient.ID, "")
	shared := create("POR 24 7000302", "Pai Comum", root.ID, "")
	dam := create("POR 24 7000303", "", "", "")
	a := create("POR 24 7000305", "A", shared.ID, dam.ID)
	b := create("POR 24 7000306", "B", shared.ID, "")
	create("POR 24 7000310", "", "", "")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return a, b
}

// runCommon calls the subcommand with the database already in place.
func runCommon(db string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosParentesComunsCommand(append([]string{"--db", db}, args...), cat, &out)
	return err, out.String()
}

// Typical case: both birds' rings are accepted in written form and every
// shared ancestor is printed nearest first with both distances and its name.
func TestPombosCommonAncestorsTypical(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedCommonDB(t, db)

	err, out := runCommon(db, []string{
		"--a", "7000305/24", "--b", "7000306/24",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Ancestrais comuns de POR 2024 7000305 e POR 2024 7000306 (até 4 gerações):",
		"G1/1: POR 2024 7000302 - Pai Comum",
		"G2/2: POR 2024 7000301 - Raiz",
		"G3/3: POR 2024 7000300 - Antigo",
		"G4/4: POR 2024 7000311 - Mais Antigo",
	}
	previous := -1
	for _, part := range want {
		at := strings.Index(out, part)
		if at < 0 {
			t.Errorf("output %q is missing %q", out, part)
			continue
		}
		if at <= previous {
			t.Errorf("output %q is out of order at %q", out, part)
		}
		previous = at
	}
}

// Boundary case: the generation limit drops deeper ancestors, and an isolated
// bird has no common ancestor at all.
func TestPombosCommonAncestorsLimitsAndNone(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedCommonDB(t, db)

	err, out := runCommon(db, []string{
		"--a", "7000305/24", "--b", "7000306/24", "--geracoes", "3",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "G3/3: POR 2024 7000300") || strings.Contains(out, "G4/") {
		t.Errorf("three-generation output = %q", out)
	}

	err, out = runCommon(db, []string{
		"--a", "7000305/24", "--b", "7000310/24",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Ancestrais comuns de POR 2024 7000305 e POR 2024 7000310 (até 4 gerações):\n  (sem ancestrais comuns)\n") {
		t.Errorf("empty output = %q", out)
	}
}

// Invalid case: every rejection leaves the output empty.
func TestPombosCommonAncestorsRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedCommonDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing a", []string{"parentes-comuns", "--db", db, "--b", "7000306/24"}, "A anilha é obrigatória"},
		{"missing b", []string{"parentes-comuns", "--db", db, "--a", "7000305/24"}, "A anilha é obrigatória"},
		{"invalid a", []string{"parentes-comuns", "--db", db, "--a", "abc", "--b", "7000306/24"}, "Anilha inválida"},
		{"invalid b", []string{"parentes-comuns", "--db", db, "--a", "7000305/24", "--b", "abc"}, "Anilha inválida"},
		{"unknown a", []string{"parentes-comuns", "--db", db, "--a", "8888888/24", "--b", "7000306/24"}, "Pombo não encontrado"},
		{"unknown b", []string{"parentes-comuns", "--db", db, "--a", "7000305/24", "--b", "8888888/24"}, "Pombo não encontrado"},
		{"extra argument", []string{"parentes-comuns", "--db", db, "--a", "7000305/24", "--b", "7000306/24", "extra"}, "uso: columgo-cli pombos parentes-comuns"},
		{"few generations", []string{"parentes-comuns", "--db", db, "--a", "7000305/24", "--b", "7000306/24", "--geracoes", "2"}, "gerações fora do intervalo 3..6"},
		{"many generations", []string{"parentes-comuns", "--db", db, "--a", "7000305/24", "--b", "7000306/24", "--geracoes", "7"}, "gerações fora do intervalo 3..6"},
		{"missing database", []string{"parentes-comuns", "--db", missingDB, "--a", "7000305/24", "--b", "7000306/24"}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad common-ancestors command must fail")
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
// renders its heading, entries and empty section from the catalogue.
func TestPombosCommonAncestorsTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.a", "cli.flag.b", "cli.args.pombos.parentes-comuns",
		"cli.pombos.parentes-comuns.header", "cli.pombos.parentes-comuns.entry",
		"cli.pombos.parentes-comuns.empty",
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
	seedCommonDB(t, db)

	err, out := runCommon(db, []string{
		"--a", "7000305/24", "--b", "7000306/24", "--geracoes", "3",
	}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"Common ancestors of POR 2024 7000305 and POR 2024 7000306 (up to 3 generations):",
		"G1/1: POR 2024 7000302 - Pai Comum",
		"G3/3: POR 2024 7000300 - Antigo",
	} {
		if !strings.Contains(out, part) {
			t.Errorf("English output %q is missing %q", out, part)
		}
	}
	if strings.Contains(out, "G4/") {
		t.Errorf("English output ignored the limit: %q", out)
	}

	err, out = runCommon(db, []string{
		"--a", "7000305/24", "--b", "7000310/24",
	}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "(no common ancestors)") {
		t.Errorf("English empty output = %q", out)
	}

	err = pombosCommand([]string{
		"parentes-comuns", "--db", db, "--a", "7000305/24", "--b", "7000306/24",
		"--geracoes", "2",
	}, i18n.New("en"), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "generations must be between 3 and 6") {
		t.Fatalf("English generation error = %v", err)
	}
}
