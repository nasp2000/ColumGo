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

func seedLoftsForAdd(t *testing.T, path string) (northID string) {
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
	if _, err := s.CreateLoft(store.LoftInput{Name: "Sul", Country: "PT"}); err != nil {
		t.Fatal(err)
	}
	return north.ID
}

func pigeonCount(t *testing.T, path string) int {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Typical case: a full registration writes the bird in the chosen loft and
// the new pigeon is immediately visible to pombos list.
func TestPombosAddRegistersPigeon(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedLoftsForAdd(t, db)

	var out bytes.Buffer
	err := pombosCommand([]string{
		"add", "--db", db, "--anilha", "POR 24 1234567", "--nome", "Alcance",
		"--pombal", "Norte", "--sexo", "M", "--nascimento", "2024-03-01",
	}, catalog(), &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "POR 2024 1234567") ||
		!strings.Contains(out.String(), "Alcance") {
		t.Fatalf("confirmation = %q", out.String())
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil || len(birds) != 1 {
		t.Fatalf("birds = %+v, %v", birds, err)
	}
	p := birds[0]
	if p.Ring != "POR 2024 1234567" || p.RingNumber != "1234567" ||
		p.Name != "Alcance" || p.Sex != "M" ||
		p.BirthDate != "2024-03-01" || p.BirthPrecision != "dia" ||
		p.Status != "ativo" {
		t.Fatalf("registered bird = %+v", p)
	}
	loft, err := s.GetLoft(p.LoftID)
	if err != nil || loft.Name != "Norte" {
		t.Fatalf("loft = %+v, %v", loft, err)
	}

	var listed bytes.Buffer
	if err := pombosCommand([]string{"list", "--db", db, "--query", "ALCANCE"}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.String(), "Alcance") ||
		!strings.Contains(listed.String(), "Pombos: 1\n") {
		t.Fatalf("list after add = %q", listed.String())
	}
}

// Boundary case: omitted optional fields get the store defaults, a loft id is
// accepted instead of a name, and a lowercase sex is normalised.
func TestPombosAddDefaultsAndLoftID(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	north := seedLoftsForAdd(t, db)

	if err := pombosCommand([]string{
		"add", "--db", db, "--anilha", "1234", "--pombal", north,
	}, catalog(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := pombosCommand([]string{
		"add", "--db", db, "--anilha", "POR 24 5555555", "--pombal", "Sul", "--sexo", "f",
	}, catalog(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil || len(birds) != 2 {
		t.Fatalf("birds = %+v, %v", birds, err)
	}
	first := birds[0]
	if first.Ring != "1234" || first.Name != "" || first.Sex != "?" ||
		first.BirthDate != "" || first.BirthPrecision != "desconhecida" ||
		first.LoftID != north {
		t.Fatalf("defaulted bird = %+v", first)
	}
	if birds[1].Sex != "F" {
		t.Fatalf("lowercase sex = %q", birds[1].Sex)
	}
}

// Invalid case: every rejection happens before a row is written, and a
// duplicate ring is reported with the translated catalogue message.
func TestPombosAddRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedLoftsForAdd(t, db)
	if err := pombosCommand([]string{
		"add", "--db", db, "--anilha", "POR 24 1111111", "--pombal", "Norte",
	}, catalog(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"duplicate ring", []string{"add", "--db", db, "--anilha", "por-24-1111111", "--pombal", "Norte"}, "Anilha já registada"},
		{"invalid sex", []string{"add", "--db", db, "--anilha", "POR 24 2222222", "--pombal", "Norte", "--sexo", "X"}, "Sexo inválido"},
		{"missing ring", []string{"add", "--db", db, "--pombal", "Norte"}, "A anilha é obrigatória"},
		{"missing loft", []string{"add", "--db", db, "--anilha", "POR 24 3333333"}, "É necessário indicar o pombal"},
		{"unknown loft", []string{"add", "--db", db, "--anilha", "POR 24 4444444", "--pombal", "ausente"}, "Pombal não encontrado"},
		{"bad birth date", []string{"add", "--db", db, "--anilha", "POR 24 5555555", "--pombal", "Norte", "--nascimento", "2024-13-99"}, "Data de nascimento inválida"},
		{"missing database", []string{"add", "--db", missingDB, "--anilha", "POR 24 6666666", "--pombal", "Norte"}, "base de dados não encontrada"},
		{"extra argument", []string{"add", "--db", db, "--anilha", "POR 24 7777777", "--pombal", "Norte", "extra"}, "uso: columgo-cli pombos add"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad registration must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("partial output = %q", out.String())
			}
			if got := pigeonCount(t, db); got != 1 {
				t.Fatalf("pigeon rows = %d, want 1", got)
			}
		})
	}
}

// Every new visible string comes from both catalogues.
func TestPombosAddKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.anilha", "cli.flag.nome", "cli.flag.nascimento",
		"cli.args.pombos.add", "cli.pombal.required",
		"cli.pigeon.birth.invalid", "cli.pombos.added",
		store.KeyRingRequired, store.KeyRingDuplicate, store.KeySexInvalid,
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
