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

// seedCOIDB builds the three reference matings: parent x offspring (0.25),
// half siblings (0.125) and unrelated parents (0).
func seedCOIDB(t *testing.T, db string) (*store.Pigeon, *store.Pigeon, *store.Pigeon) {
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
			LoftID: loftID, Ring: ring, SireID: sire, DamID: dam,
		})
		if err != nil {
			t.Fatal(err)
		}
		return bird
	}
	p := create("POR 24 7000401", "", "")
	q := create("POR 24 7000402", "", "")
	d := create("POR 24 7000403", p.ID, q.ID)
	x := create("POR 24 7000404", p.ID, d.ID)
	h1 := create("POR 24 7000405", p.ID, "")
	h2 := create("POR 24 7000406", p.ID, "")
	half := create("POR 24 7000407", h1.ID, h2.ID)
	u1 := create("POR 24 7000408", "", "")
	u2 := create("POR 24 7000409", "", "")
	unrelated := create("POR 24 7000410", u1.ID, u2.ID)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return x, half, unrelated
}

// runCOI calls the subcommand with the database already in place.
func runCOI(db string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosCOICommand(append([]string{"--db", db}, args...), cat, &out)
	return err, out.String()
}

// Typical case: the written ring resolves and the three reference values are
// printed with the bird, its id and the generation window.
func TestPombosCOIReferenceValues(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	x, half, unrelated := seedCOIDB(t, db)

	cases := []struct {
		name, ring, wantRing, id, value string
	}{
		{"parent and offspring", "7000404/24", "POR 2024 7000404", x.ID, "0.250000"},
		{"half siblings", "7000407/24", "POR 2024 7000407", half.ID, "0.125000"},
		{"unrelated parents", "POR 24 7000410", "POR 2024 7000410", unrelated.ID, "0.000000"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, out := runCOI(db, []string{"--anilha", tc.ring}, catalog())
			if err != nil {
				t.Fatal(err)
			}
			want := "COI de " + tc.wantRing + " (" + tc.id + ") a 4 gerações: " + tc.value + "\n"
			if out != want {
				t.Fatalf("output = %q, want %q", out, want)
			}
		})
	}
}

// Boundary case: the generation flag reaches the calculation and a six
// generation window still returns the same simple-pedigree value.
func TestPombosCOIGenerations(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	x, _, _ := seedCOIDB(t, db)

	err, out := runCOI(db, []string{
		"--anilha", "7000404/24", "--geracoes", "6",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := "COI de POR 2024 7000404 (" + x.ID + ") a 6 gerações: 0.250000\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
}

// Invalid case: every rejection leaves the output empty.
func TestPombosCOIRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedCOIDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing ring", []string{"coi", "--db", db}, "A anilha é obrigatória"},
		{"invalid ring", []string{"coi", "--db", db, "--anilha", "abc"}, "Anilha inválida"},
		{"unknown ring", []string{"coi", "--db", db, "--anilha", "8888888/24"}, "Pombo não encontrado"},
		{"extra argument", []string{"coi", "--db", db, "--anilha", "7000404/24", "extra"}, "uso: columgo-cli pombos coi"},
		{"few generations", []string{"coi", "--db", db, "--anilha", "7000404/24", "--geracoes", "2"}, "gerações fora do intervalo 3..6"},
		{"many generations", []string{"coi", "--db", db, "--anilha", "7000404/24", "--geracoes", "7"}, "gerações fora do intervalo 3..6"},
		{"missing database", []string{"coi", "--db", missingDB, "--anilha", "7000404/24"}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad coi command must fail")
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

// i18n: both catalogues carry the visible strings and the English command
// renders the reference value from its own catalogue entry.
func TestPombosCOITranslated(t *testing.T) {
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range []string{"cli.args.pombos.coi", "cli.pombos.coi.result"} {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}

	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	x, _, _ := seedCOIDB(t, db)

	err, out := runCOI(db, []string{"--anilha", "7000404/24"}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	want := "Inbreeding coefficient of POR 2024 7000404 (" + x.ID + ") at 4 generations: 0.250000\n"
	if out != want {
		t.Fatalf("English output = %q, want %q", out, want)
	}

	err = pombosCommand([]string{
		"coi", "--db", db, "--anilha", "7000404/24", "--geracoes", "2",
	}, i18n.New("en"), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "generations must be between 3 and 6") {
		t.Fatalf("English generation error = %v", err)
	}
}
