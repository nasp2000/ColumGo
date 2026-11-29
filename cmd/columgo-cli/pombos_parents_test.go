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

// seedParentDB creates three unrelated birds with different ring spellings.
func seedParentDB(t *testing.T, db string) (*store.Pigeon, *store.Pigeon, *store.Pigeon) {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	rings := []string{"POR 24 7000101", "POR 24 7000102", "POR 24 7000103"}
	birds := make([]*store.Pigeon, 0, 3)
	for _, r := range rings {
		bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loftID, Ring: r})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return birds[0], birds[1], birds[2]
}

// assertParents reads the links without going through the command under test.
func assertParents(t *testing.T, db, id, sire, dam string) {
	t.Helper()
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.GetPigeon(id)
	if err != nil {
		t.Fatal(err)
	}
	if p.SireID != sire || p.DamID != dam {
		t.Fatalf("parents = %q/%q, want %q/%q", p.SireID, p.DamID, sire, dam)
	}
}

// runParents calls the subcommand with the database already in place.
func runParents(db string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosParentsCommand(append([]string{"--db", db}, args...), cat, &out)
	return err, out.String()
}

// Typical case: both links are assigned by ring, then only one flag changes
// and an empty value clears that link without touching the other one.
func TestPombosParentsAssignAndClear(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	a, b, c := seedParentDB(t, db)

	err, out := runParents(db, []string{
		"--anilha", "7000103/24", "--pai", "7000101/24", "--mae", "POR 24 7000102",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if want := "Pais atualizados: POR 2024 7000103 (" + c.ID + ")"; !strings.Contains(out, want) {
		t.Fatalf("confirmation = %q, want %q", out, want)
	}
	assertParents(t, db, c.ID, a.ID, b.ID)

	err, out = runParents(db, []string{
		"--anilha", "POR 2024 7000103", "--pai", "7000102/24",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	assertParents(t, db, c.ID, b.ID, b.ID)

	err, out = runParents(db, []string{
		"--anilha", "7000103/24", "--mae", "",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	assertParents(t, db, c.ID, b.ID, "")
}

// Invalid case: a direct cycle and a three-step indirect cycle are refused
// before any line is written and before any link changes.
func TestPombosParentsRejectCycles(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	a, _, _ := seedParentDB(t, db)

	err, out := runParents(db, []string{
		"--anilha", "7000101/24", "--pai", "7000101/24",
	}, catalog())
	if err == nil || !strings.Contains(err.Error(), "O pombo não pode ser progenitor de si próprio") {
		t.Fatalf("direct cycle error = %v", err)
	}
	if out != "" {
		t.Fatalf("direct cycle wrote output: %q", out)
	}
	assertParents(t, db, a.ID, "", "")

	if err, _ := runParents(db, []string{
		"--anilha", "7000102/24", "--pai", "7000101/24",
	}, catalog()); err != nil {
		t.Fatal(err)
	}
	if err, _ := runParents(db, []string{
		"--anilha", "7000103/24", "--pai", "7000102/24",
	}, catalog()); err != nil {
		t.Fatal(err)
	}
	err, out = runParents(db, []string{
		"--anilha", "7000101/24", "--pai", "7000103/24",
	}, catalog())
	if err == nil || !strings.Contains(err.Error(),
		"A ligação criaria um ciclo de ascendência: POR 2024 7000103") {
		t.Fatalf("indirect cycle error = %v", err)
	}
	if out != "" {
		t.Fatalf("indirect cycle wrote output: %q", out)
	}
	assertParents(t, db, a.ID, "", "")
}

// Invalid case: every rejection writes nothing and leaves every link intact.
func TestPombosParentsRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	_, _, c := seedParentDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no changed flag", []string{
			"parents", "--db", db, "--anilha", "7000103/24",
		}, "uso: columgo-cli pombos parents"},
		{"extra argument", []string{
			"parents", "--db", db, "--anilha", "7000103/24", "--pai", "7000101/24", "extra",
		}, "uso: columgo-cli pombos parents"},
		{"missing ring", []string{
			"parents", "--db", db, "--pai", "7000101/24",
		}, "A anilha é obrigatória"},
		{"invalid ring", []string{
			"parents", "--db", db, "--anilha", "abc", "--pai", "7000101/24",
		}, "Anilha inválida"},
		{"unknown child", []string{
			"parents", "--db", db, "--anilha", "8888888/24", "--pai", "7000101/24",
		}, "Pombo não encontrado"},
		{"unknown parent", []string{
			"parents", "--db", db, "--anilha", "7000103/24", "--pai", "9999999/24",
		}, "Pombo não encontrado"},
		{"invalid parent ring", []string{
			"parents", "--db", db, "--anilha", "7000103/24", "--pai", "abc",
		}, "Anilha inválida"},
		{"missing database", []string{
			"parents", "--db", missingDB, "--anilha", "7000103/24", "--pai", "7000101/24",
		}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad parents command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out.String() != "" {
				t.Errorf("partial output = %q", out.String())
			}
			assertParents(t, db, c.ID, "", "")
		})
	}
}

// Both catalogues carry every visible string, including the two guard
// messages, and the English command renders its confirmation and errors.
func TestPombosParentsKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.pai", "cli.flag.mae", "cli.args.pombos.parents",
		"cli.pombos.parents.updated", store.KeyPigeonParentSelf,
		store.KeyPigeonParentCycle,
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
	a, _, c := seedParentDB(t, db)

	err, out := runParents(db, []string{
		"--anilha", "7000103/24", "--pai", "7000101/24",
	}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Parents updated: POR 2024 7000103") {
		t.Fatalf("English confirmation = %q", out)
	}

	err, out = runParents(db, []string{
		"--anilha", "7000103/24", "--mae", "7000103/24",
	}, i18n.New("en"))
	if err == nil || !strings.Contains(err.Error(), "A pigeon cannot be its own parent") {
		t.Fatalf("English self error = %v", err)
	}
	if out != "" {
		t.Fatalf("English self error wrote output: %q", out)
	}

	if err, _ := runParents(db, []string{
		"--anilha", "7000102/24", "--pai", "7000103/24",
	}, catalog()); err != nil {
		t.Fatal(err)
	}
	err, out = runParents(db, []string{
		"--anilha", "7000103/24", "--pai", "7000102/24",
	}, i18n.New("en"))
	if err == nil || !strings.Contains(err.Error(),
		"The link would create an ancestry cycle: POR 2024 7000102") {
		t.Fatalf("English cycle error = %v", err)
	}
	if out != "" {
		t.Fatalf("English cycle error wrote output: %q", out)
	}
	assertParents(t, db, c.ID, a.ID, "")
}
