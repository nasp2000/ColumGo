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

// createDB makes an empty database for commands that require an existing one.
func createDB(t *testing.T, path string) {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

// rowCount counts rows without going through the command being tested.
func rowCount(t *testing.T, path, table string) int {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var n int
	if err := s.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func addLoft(t *testing.T, db, name string) string {
	t.Helper()
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	l, err := s.CreateLoft(store.LoftInput{Name: name, Country: "PT"})
	if err != nil {
		t.Fatal(err)
	}
	return l.ID
}

// Typical case: a full registration, an edit by loft name that changes only
// two fields, a list and a deletion by id.
func TestPombaisAddEditListDelete(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	createDB(t, db)

	var created bytes.Buffer
	err := pombaisCommand([]string{
		"add", "--db", db, "--nome", "  Pombal do Norte  ", "--responsavel", "Ana",
		"--morada", "Rua 1", "--pais", "PT", "--telefone", "123",
		"--email", "ana@example.pt", "--notas", "nota",
	}, catalog(), &created)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(created.String(), "Pombal do Norte") {
		t.Fatalf("creation confirmation = %q", created.String())
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	lofts, err := s.ListLofts()
	if err != nil || len(lofts) != 1 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
	id := lofts[0].ID
	l := &lofts[0]
	if l.Name != "Pombal do Norte" || l.Owner != "Ana" || l.Address != "Rua 1" ||
		l.Country != "PT" || l.Phone != "123" || l.Email != "ana@example.pt" ||
		l.Notes != "nota" {
		t.Fatalf("created loft = %+v", l)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var edited bytes.Buffer
	if err := pombaisCommand([]string{
		"edit", "--db", db, "--pombal", "pombal do norte",
		"--nome", "Norte", "--responsavel", "João",
	}, catalog(), &edited); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(edited.String(), "Norte") {
		t.Fatalf("edit confirmation = %q", edited.String())
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	l, err = s.GetLoft(id)
	if err != nil {
		t.Fatal(err)
	}
	if l.Name != "Norte" || l.Owner != "João" || l.Address != "Rua 1" ||
		l.Country != "PT" || l.Phone != "123" || l.Email != "ana@example.pt" ||
		l.Notes != "nota" {
		t.Fatalf("partial edit changed other fields: %+v", l)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var listed bytes.Buffer
	if err := pombaisCommand([]string{"list", "--db", db}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	got := listed.String()
	for _, want := range []string{"Norte", "João", "PT", "Pombais: 1\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("list missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Pombal do Norte") {
		t.Errorf("list still shows the old name:\n%s", got)
	}

	var deleted bytes.Buffer
	if err := pombaisCommand([]string{
		"delete", "--db", db, "--pombal", id,
	}, catalog(), &deleted); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(deleted.String(), "Norte") {
		t.Fatalf("delete confirmation = %q", deleted.String())
	}
	if got := rowCount(t, db, "loft"); got != 0 {
		t.Fatalf("loft rows after delete = %d", got)
	}
	var empty bytes.Buffer
	if err := pombaisCommand([]string{"list", "--db", db}, catalog(), &empty); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(empty.String(), "Pombais: 0\n") {
		t.Fatalf("list after delete = %q", empty.String())
	}
}

// Boundary case: optional fields default to empty, an edit with no flags is a
// no-op, names sort the list and a loft holding a pigeon cannot be deleted.
func TestPombaisDefaultsOrderAndNonEmptyGuard(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	createDB(t, db)

	var empty bytes.Buffer
	if err := pombaisCommand([]string{"list", "--db", db}, catalog(), &empty); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(empty.String(), "Pombais: 0\n") {
		t.Fatalf("empty list = %q", empty.String())
	}

	id := addLoft(t, db, "Zul")
	addLoft(t, db, "Alfa")
	if err := pombaisCommand([]string{
		"add", "--db", db, "--nome", "Meio",
	}, catalog(), &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	meioID, found, err := s.ResolveLoft("Meio")
	if err != nil || !found {
		t.Fatalf("resolve Meio = %q, %v", meioID, err)
	}
	l, err := s.GetLoft(meioID)
	if err != nil {
		t.Fatal(err)
	}
	if l.Owner != "" || l.Address != "" || l.Country != "" || l.Phone != "" ||
		l.Email != "" || l.Notes != "" {
		t.Fatalf("defaults are not empty: %+v", l)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{LoftID: id, Ring: "1234"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var noop bytes.Buffer
	if err := pombaisCommand([]string{
		"edit", "--db", db, "--pombal", id,
	}, catalog(), &noop); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noop.String(), "Zul") {
		t.Fatalf("no-op confirmation = %q", noop.String())
	}

	var ordered bytes.Buffer
	if err := pombaisCommand([]string{"list", "--db", db}, catalog(), &ordered); err != nil {
		t.Fatal(err)
	}
	got := ordered.String()
	if strings.Index(got, "Alfa") >= strings.Index(got, "Meio") ||
		strings.Index(got, "Meio") >= strings.Index(got, "Zul") {
		t.Fatalf("list not ordered by name:\n%s", got)
	}

	var refused bytes.Buffer
	err = pombaisCommand([]string{
		"delete", "--db", db, "--pombal", "Zul",
	}, catalog(), &refused)
	if err == nil || !strings.Contains(err.Error(), "Não é possível apagar um pombal com pombos") {
		t.Fatalf("delete error = %v", err)
	}
	if refused.Len() != 0 || rowCount(t, db, "loft") != 3 {
		t.Fatalf("refused delete wrote output or removed a row: %q", refused.String())
	}
}

// Invalid case: no rejection writes output or changes a row.
func TestPombaisRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	id := addLoft(t, db, "Norte")
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no subcommand", nil, "uso: columgo-cli pombais"},
		{"unknown subcommand", []string{"voar"}, "subcomando desconhecido"},
		{"add without name", []string{"add", "--db", db}, "O nome do pombal é obrigatório"},
		{"add extra argument", []string{"add", "--db", db, "--nome", "Sul", "extra"}, "uso: columgo-cli pombais add"},
		{"edit unknown loft", []string{"edit", "--db", db, "--pombal", "ausente"}, "Pombal não encontrado"},
		{"edit empty name", []string{"edit", "--db", db, "--pombal", id, "--nome", "  "}, "O nome do pombal é obrigatório"},
		{"edit missing target", []string{"edit", "--db", db, "--nome", "Sul"}, "É necessário indicar o pombal"},
		{"delete unknown loft", []string{"delete", "--db", db, "--pombal", "ausente"}, "Pombal não encontrado"},
		{"delete missing target", []string{"delete", "--db", db}, "É necessário indicar o pombal"},
		{"list extra argument", []string{"list", "--db", db, "extra"}, "uso: columgo-cli pombais"},
		{"missing database", []string{"list", "--db", missingDB}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombaisCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad loft command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("partial output = %q", out.String())
			}
			if got := rowCount(t, db, "loft"); got != 1 {
				t.Fatalf("loft rows = %d, want 1", got)
			}
			s, err := store.Open(db)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			l, err := s.GetLoft(id)
			if err != nil || l.Name != "Norte" || l.Owner != "" {
				t.Fatalf("failed command changed the loft: %+v, %v", l, err)
			}
		})
	}
}

// Every new visible string comes from both catalogues.
func TestPombaisKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.nome.pombal", "cli.flag.responsavel", "cli.flag.morada",
		"cli.flag.pais", "cli.flag.telefone", "cli.flag.email", "cli.flag.notas",
		"cli.args.pombais", "cli.pombais.subcommand", "cli.args.pombais.add",
		"cli.args.pombais.edit", "cli.args.pombais.delete", "cli.pombais.header",
		"cli.pombais.row", "cli.pombais.count", "cli.pombais.added",
		"cli.pombais.edited", "cli.pombais.deleted",
		store.KeyLoftNameRequired, store.KeyLoftNotEmpty, store.KeyLoftMissing,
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
