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

func seedPigeons(t *testing.T, path string) (northID string) {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	north, err := s.CreateLoft(store.LoftInput{Name: "Norte", Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	south, err := s.CreateLoft(store.LoftInput{Name: "Sul", Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []store.PigeonInput{
		{LoftID: north.ID, Ring: "POR 24 1234567", Name: "Alcance", Sex: "M", Strain: "Linha A"},
		{LoftID: north.ID, Ring: "POR 24 7654321", Name: "Vento", Sex: "F", Strain: "Linha B"},
		{LoftID: south.ID, Ring: "POR 24 9999999", Name: "Nuvem", Strain: ""},
	} {
		if _, err := s.CreatePigeon(in); err != nil {
			t.Fatal(err)
		}
	}
	return north.ID
}

// Typical case: query matches name, ring number and full ring; pombal accepts
// an id or a name; sex and combined filters narrow the same list.
func TestPombosListFilters(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	north := seedPigeons(t, db)
	cat := catalog()

	cases := []struct {
		name   string
		args   []string
		want   []string
		absent []string
		count  string
	}{
		{"query by name", []string{"list", "--db", db, "--query", "alcance"},
			[]string{"Alcance", "Norte"}, []string{"Vento", "Nuvem"}, "Pombos: 1\n"},
		{"query by ring number", []string{"list", "--db", db, "--query", "7654321"},
			[]string{"Vento"}, []string{"Alcance", "Nuvem"}, "Pombos: 1\n"},
		{"query by full ring", []string{"list", "--db", db, "--query", "POR 2024 1234567"},
			[]string{"Alcance"}, []string{"Vento", "Nuvem"}, "Pombos: 1\n"},
		{"loft by id", []string{"list", "--db", db, "--pombal", north},
			[]string{"Alcance", "Vento"}, []string{"Nuvem"}, "Pombos: 2\n"},
		{"loft by name", []string{"list", "--db", db, "--pombal", "Norte"},
			[]string{"Alcance", "Vento"}, []string{"Nuvem"}, "Pombos: 2\n"},
		{"other loft", []string{"list", "--db", db, "--pombal", "Sul"},
			[]string{"Nuvem"}, []string{"Alcance", "Vento"}, "Pombos: 1\n"},
		{"sex", []string{"list", "--db", db, "--sexo", "F"},
			[]string{"Vento"}, []string{"Alcance", "Nuvem"}, "Pombos: 1\n"},
		{"combined filters", []string{"list", "--db", db, "--pombal", "Norte", "--sexo", "m", "--query", "ALCANCE"},
			[]string{"Alcance"}, []string{"Vento", "Nuvem"}, "Pombos: 1\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if err := pombosCommand(tc.args, cat, &out); err != nil {
				t.Fatal(err)
			}
			got := out.String()
			if !strings.Contains(got, cat.T("cli.pombos.header")) {
				t.Fatalf("missing header:\n%s", got)
			}
			for _, want := range append(tc.want, tc.count) {
				if !strings.Contains(got, want) {
					t.Errorf("output missing %q:\n%s", want, got)
				}
			}
			for _, absent := range tc.absent {
				if strings.Contains(got, absent) {
					t.Errorf("output should not contain %q:\n%s", absent, got)
				}
			}
		})
	}
}

// Boundary case: an empty database and a query with no matches print a header
// and a zero count; an unknown sex is a valid filter with its own row.
func TestPombosListEmptyAndNoMatch(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "empty.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var empty bytes.Buffer
	if err := pombosCommand([]string{"list", "--db", db}, catalog(), &empty); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(empty.String(), "Pombos: 0\n") ||
		strings.Count(empty.String(), "\n") != 2 {
		t.Fatalf("empty list = %q", empty.String())
	}

	seedPigeons(t, db)
	var none bytes.Buffer
	if err := pombosCommand([]string{"list", "--db", db, "--query", "sem-resultado"}, catalog(), &none); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(none.String(), "Pombos: 0\n") ||
		strings.Count(none.String(), "\n") != 2 {
		t.Fatalf("unmatched query = %q", none.String())
	}

	var unknown bytes.Buffer
	if err := pombosCommand([]string{"list", "--db", db, "--sexo", "?"}, catalog(), &unknown); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unknown.String(), "Nuvem") ||
		!strings.Contains(unknown.String(), "Pombos: 1\n") {
		t.Fatalf("unknown-sex list = %q", unknown.String())
	}
}

// Invalid case: missing or unknown subcommand, extra argument, unknown loft,
// bad sex, missing database and an unknown flag all fail before any output.
func TestPombosListRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPigeons(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		args []string
		want string
	}{
		{nil, "uso: columgo-cli pombos list"},
		{[]string{"voar"}, "subcomando desconhecido"},
		{[]string{"list", "--db", db, "extra"}, "uso: columgo-cli pombos list"},
		{[]string{"list", "--db", db, "--pombal", "ausente"}, "Pombal não encontrado"},
		{[]string{"list", "--db", db, "--sexo", "X"}, "Sexo inválido"},
		{[]string{"list", "--db", missingDB}, "base de dados não encontrada"},
		{[]string{"list", "--db", db, "--desconhecido"}, ""},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := pombosCommand(tc.args, catalog(), &out)
		if err == nil {
			t.Fatalf("args %v must fail", tc.args)
		}
		if tc.want != "" && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("args %v error = %q, want %q", tc.args, err, tc.want)
		}
		if strings.Contains(out.String(), "Anilha") {
			t.Errorf("args %v wrote a partial list: %q", tc.args, out.String())
		}
	}
}

// Every new visible string comes from both catalogues.
func TestPombosKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.query", "cli.flag.pombal", "cli.flag.sexo",
		"cli.args.pombos", "cli.pombos.subcommand", "cli.pombal.missing",
		"cli.pombos.header", "cli.pombos.row", "cli.pombos.count",
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}
}
