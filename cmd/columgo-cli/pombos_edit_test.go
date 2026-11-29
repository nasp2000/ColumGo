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

// seedEditablePigeon creates one active bird in Norte with a known ring and
// leaves a second loft ready for the edit tests.
func seedEditablePigeon(t *testing.T, path string) string {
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
	p, err := s.CreatePigeon(store.PigeonInput{
		LoftID: north.ID, Ring: "POR 24 1234567", Name: "Alcance",
		Sex: "M", BirthDate: "2024-03-01", BirthPrecision: "dia",
	})
	if err != nil {
		t.Fatal(err)
	}
	return p.ID
}

func birdByID(t *testing.T, path, id string) *store.Pigeon {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.GetPigeon(id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Typical case: every named field is written, the ring stays canonical and
// the new values are visible straight away in pombos list.
func TestPombosEditChangesNamedFields(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	id := seedEditablePigeon(t, db)

	var out bytes.Buffer
	err := pombosCommand([]string{
		"edit", "--db", db, "--anilha", "por-24-1234567",
		"--nome", "Vento", "--sexo", "f", "--nascimento", "2024-05-02",
		"--pombal", "Sul", "--codigo", "C-42", "--estado", "voador",
	}, catalog(), &out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "POR 2024 1234567") {
		t.Fatalf("confirmation = %q", out.String())
	}

	p := birdByID(t, db, id)
	if p.Ring != "POR 2024 1234567" || p.RingNumber != "1234567" ||
		p.Name != "Vento" || p.Sex != "F" || p.BirthDate != "2024-05-02" ||
		p.BirthPrecision != "dia" || p.Code != "C-42" || p.Status != "voador" {
		t.Fatalf("edited bird = %+v", p)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	loft, err := s.GetLoft(p.LoftID)
	if err != nil || loft.Name != "Sul" {
		t.Fatalf("loft = %+v, %v", loft, err)
	}

	var listed bytes.Buffer
	if err := pombosCommand([]string{
		"list", "--db", db, "--query", "VENTO",
	}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	got := listed.String()
	for _, want := range []string{"Vento", "Sul", "voador", "Pombos: 1\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("list missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Alcance") {
		t.Errorf("list still shows the old name:\n%s", got)
	}
}

// Boundary case: unnamed fields survive an edit, an edit with no field flags
// is a harmless confirmation, and an archived bird leaves the normal list but
// remains reachable through the status filter.
func TestPombosEditKeepsUnnamedFieldsAndArchiveFilters(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	id := seedEditablePigeon(t, db)

	if err := pombosCommand([]string{
		"edit", "--db", db, "--anilha", "1234567/24", "--nome", "Nuvem",
	}, catalog(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	p := birdByID(t, db, id)
	if p.Name != "Nuvem" || p.Sex != "M" || p.BirthDate != "2024-03-01" ||
		p.BirthPrecision != "dia" || p.Code != "" || p.Status != "ativo" {
		t.Fatalf("partial edit changed other fields: %+v", p)
	}

	var noop bytes.Buffer
	if err := pombosCommand([]string{
		"edit", "--db", db, "--anilha", "POR 2024 1234567",
	}, catalog(), &noop); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noop.String(), "POR 2024 1234567") {
		t.Fatalf("no-op confirmation = %q", noop.String())
	}

	var archived bytes.Buffer
	if err := pombosCommand([]string{
		"archive", "--db", db, "--anilha", "por-24-1234567",
	}, catalog(), &archived); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(archived.String(), "POR 2024 1234567") {
		t.Fatalf("archive confirmation = %q", archived.String())
	}
	if got := birdByID(t, db, id).Status; got != "arquivado" {
		t.Fatalf("status after archive = %q", got)
	}
	if got := pigeonCount(t, db); got != 1 {
		t.Fatalf("archive deleted rows: count = %d", got)
	}

	var normal, filtered bytes.Buffer
	if err := pombosCommand([]string{"list", "--db", db}, catalog(), &normal); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(normal.String(), "Pombos: 0\n") {
		t.Fatalf("archived bird still in the normal list:\n%s", normal.String())
	}
	if err := pombosCommand([]string{
		"list", "--db", db, "--estado", "arquivado",
	}, catalog(), &filtered); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(filtered.String(), "Nuvem") ||
		!strings.Contains(filtered.String(), "arquivado") ||
		!strings.Contains(filtered.String(), "Pombos: 1\n") {
		t.Fatalf("status-filtered list = %q", filtered.String())
	}
}

// Invalid case: every rejection happens before a write, leaves no partial
// output and keeps the row count and the stored fields unchanged.
func TestPombosEditAndArchiveRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	id := seedEditablePigeon(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown ring", []string{"edit", "--db", db, "--anilha", "POR 24 0000000", "--nome", "X"}, "Pombo não encontrado"},
		{"malformed ring", []string{"edit", "--db", db, "--anilha", "!!", "--nome", "X"}, "Anilha inválida"},
		{"invalid sex", []string{"edit", "--db", db, "--anilha", "1234567", "--sexo", "X"}, "Sexo inválido"},
		{"bad birth date", []string{"edit", "--db", db, "--anilha", "1234567", "--nascimento", "2024-13-99"}, "Data de nascimento inválida"},
		{"unknown loft", []string{"edit", "--db", db, "--anilha", "1234567", "--pombal", "ausente"}, "Pombal não encontrado"},
		{"invalid status", []string{"edit", "--db", db, "--anilha", "1234567", "--estado", "desconhecido"}, "Estado inválido"},
		{"missing ring", []string{"edit", "--db", db, "--nome", "X"}, "A anilha é obrigatória"},
		{"edit extra argument", []string{"edit", "--db", db, "--anilha", "1234567", "extra"}, "uso: columgo-cli pombos edit"},
		{"missing database", []string{"edit", "--db", missingDB, "--anilha", "1234567"}, "base de dados não encontrada"},
		{"archive unknown ring", []string{"archive", "--db", db, "--anilha", "POR 24 0000000"}, "Pombo não encontrado"},
		{"archive missing ring", []string{"archive", "--db", db}, "A anilha é obrigatória"},
		{"archive extra argument", []string{"archive", "--db", db, "--anilha", "1234567", "extra"}, "uso: columgo-cli pombos archive"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad edit/archive must fail")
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
			p := birdByID(t, db, id)
			if p.Name != "Alcance" || p.Sex != "M" || p.BirthDate != "2024-03-01" ||
				p.Code != "" || p.Status != "ativo" {
				t.Fatalf("failed command changed the bird: %+v", p)
			}
		})
	}
}

// Every new visible string comes from both catalogues.
func TestPombosEditKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.estado", "cli.flag.codigo", "cli.args.pombos.edit",
		"cli.args.pombos.archive", "cli.pombos.edited", "cli.pombos.archived",
		store.KeyPigeonMissing, store.KeyRingInvalid, store.KeyStatusInvalid,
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
