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

// runRelatives calls a named subcommand with the database already in place.
func runRelatives(db, kind string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosCommand(append([]string{kind, "--db", db}, args...), cat, &out)
	return err, out.String()
}

// Typical case: the ancestry is listed by generation, with both first-degree
// parents on the same line depth and the chain deepening one slot at a time.
func TestPombosAscendentesByGeneration(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedTreeDB(t, db)

	err, out := runRelatives(db, "ascendentes", []string{"--anilha", "7000204/24"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := "Ascendentes de POR 2024 7000204 (até 4 gerações):\n" +
		"G1: POR 2024 7000203 - Veterano\n" +
		"G1: POR 2024 7000205 - Veterano\n" +
		"  G2: POR 2024 7000202 - Veterano\n" +
		"    G3: POR 2024 7000201 - Veterano\n" +
		"      G4: POR 2024 7000200 - Veterano\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

// Typical case: descendants walk children, then grandchildren, and so on.
func TestPombosDescendentesByGeneration(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedTreeDB(t, db)

	err, out := runRelatives(db, "descendentes", []string{"--anilha", "7000200/24"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := "Descendentes de POR 2024 7000200 (até 4 gerações):\n" +
		"G1: POR 2024 7000201 - Veterano\n" +
		"  G2: POR 2024 7000202 - Veterano\n" +
		"    G3: POR 2024 7000203 - Veterano\n" +
		"      G4: POR 2024 7000204 - Veterano\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

// Boundary case: a bird at the end of a branch has an empty list in that
// direction, and a smaller generation limit truncates the walk.
func TestPombosRelativesEmptyAndLimit(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedTreeDB(t, db)

	err, out := runRelatives(db, "ascendentes", []string{"--anilha", "7000200/24"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := "Ascendentes de POR 2024 7000200 (até 4 gerações):\n  (sem registos)\n"
	if out != want {
		t.Fatalf("empty ancestry = %q, want %q", out, want)
	}

	err, out = runRelatives(db, "descendentes", []string{"--anilha", "7000204/24"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want = "Descendentes de POR 2024 7000204 (até 4 gerações):\n  (sem registos)\n"
	if out != want {
		t.Fatalf("empty descendants = %q, want %q", out, want)
	}

	err, out = runRelatives(db, "ascendentes", []string{
		"--anilha", "7000204/24", "--geracoes", "3",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "G4:") || !strings.Contains(out, "    G3: POR 2024 7000201") {
		t.Fatalf("three-generation output = %q", out)
	}
	if !strings.Contains(out, "até 3 gerações") {
		t.Fatalf("header ignored the generation limit: %q", out)
	}
}

// Invalid case: every rejection leaves the output empty.
func TestPombosRelativesRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedTreeDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no ring", []string{"ascendentes", "--db", db}, "A anilha é obrigatória"},
		{"invalid ring", []string{"descendentes", "--db", db, "--anilha", "abc"}, "Anilha inválida"},
		{"extra argument", []string{"ascendentes", "--db", db, "--anilha", "7000204/24", "extra"}, "uso: columgo-cli pombos ascendentes"},
		{"few generations", []string{"descendentes", "--db", db, "--anilha", "7000200/24", "--geracoes", "2"}, "gerações fora do intervalo 3..6"},
		{"many generations", []string{"ascendentes", "--db", db, "--anilha", "7000204/24", "--geracoes", "7"}, "gerações fora do intervalo 3..6"},
		{"unknown bird", []string{"descendentes", "--db", db, "--anilha", "8888888/24"}, "Pombo não encontrado"},
		{"missing database", []string{"ascendentes", "--db", missingDB, "--anilha", "7000204/24"}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad relatives command must fail")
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

// i18n: both catalogues carry the visible strings and English uses its own
// headings, kind names and empty marker.
func TestPombosRelativesTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.anilha", "cli.flag.db", "cli.flag.geracoes",
		"cli.args.pombos.ascendentes", "cli.args.pombos.descendentes",
		"cli.pombos.relatives.kind.ascendentes",
		"cli.pombos.relatives.kind.descendentes",
		"cli.pombos.relatives.header",
		"cli.pombos.arvore.indent", "cli.pombos.arvore.entry",
		"cli.pombos.arvore.name", "cli.pombos.arvore.empty",
		"cli.pombos.subcommand", store.KeyGenerationsInvalid,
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
	err, out := runRelatives(db, "descendentes", []string{
		"--anilha", "7000200/24", "--geracoes", "3",
	}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{
		"Descendants of POR 2024 7000200 (up to 3 generations):\n",
		"G1: POR 2024 7000201 - Veterano\n",
		"    G3: POR 2024 7000203 - Veterano\n",
	} {
		if !strings.Contains(out, part) {
			t.Errorf("English output %q is missing %q", out, part)
		}
	}
	if strings.Contains(out, "G4:") {
		t.Errorf("English output ignored the limit: %q", out)
	}

	err, out = runRelatives(db, "ascendentes", []string{"--anilha", "7000200/24"}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out, "  (none)\n") {
		t.Fatalf("English empty marker = %q", out)
	}
}
