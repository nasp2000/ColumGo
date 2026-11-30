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

// Typical case: a general contact and a loft contact are stored with their
// fields, listed together, and filtered by loft on request.
func TestContactosAddListAndLoftFilter(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	loftID := addLoft(t, db, "Norte")

	var general bytes.Buffer
	err := contactosCommand([]string{
		"add", "--db", db, "--nome", "Ana", "--funcao", "criador",
		"--telefone", "111", "--email", "ana@example.pt",
		"--morada", "Rua A", "--notas", "nota",
	}, catalog(), &general)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(general.String(), "Ana") {
		t.Fatalf("general confirmation = %q", general.String())
	}

	var bound bytes.Buffer
	if err := contactosCommand([]string{
		"add", "--db", db, "--nome", "João", "--pombal", "Norte",
		"--funcao", "veterinário", "--telefone", "222",
	}, catalog(), &bound); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(bound.String(), "João") {
		t.Fatalf("loft confirmation = %q", bound.String())
	}

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 2 {
		t.Fatalf("all contacts = %+v, %v", all, err)
	}
	if all[0].Name != "Ana" || all[0].Role != "criador" || all[0].Phone != "111" ||
		all[0].Email != "ana@example.pt" || all[0].Address != "Rua A" ||
		all[0].Notes != "nota" || all[0].Entity != "" || all[0].EntityID != "" {
		t.Fatalf("general contact = %+v", all[0])
	}
	if all[1].Name != "João" || all[1].Entity != "loft" ||
		all[1].EntityID != loftID || all[1].Role != "veterinário" {
		t.Fatalf("loft contact = %+v", all[1])
	}
	inLoft, err := s.Contacts("loft", loftID)
	if err != nil || len(inLoft) != 1 || inLoft[0].Name != "João" {
		t.Fatalf("Contacts = %+v, %v", inLoft, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var listed bytes.Buffer
	if err := contactosCommand([]string{"list", "--db", db}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	got := listed.String()
	for _, want := range []string{"Ana", "João", "criador", "veterinário", "Norte", "Contactos: 2\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("list missing %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "Ana") >= strings.Index(got, "João") {
		t.Errorf("list not ordered by name:\n%s", got)
	}

	var filtered bytes.Buffer
	if err := contactosCommand([]string{
		"list", "--db", db, "--pombal", "Norte",
	}, catalog(), &filtered); err != nil {
		t.Fatal(err)
	}
	got = filtered.String()
	if !strings.Contains(got, "João") || !strings.Contains(got, "Contactos: 1\n") {
		t.Fatalf("loft-filtered list = %q", got)
	}
	if strings.Contains(got, "Ana") {
		t.Errorf("loft-filtered list shows a general contact:\n%s", got)
	}
}

// Boundary case: an empty address book, a name-only contact, repeated names
// and a loft with no contacts all behave as plain data, not special cases.
func TestContactosDefaultsAndEmptyLists(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	createDB(t, db)

	var empty bytes.Buffer
	if err := contactosCommand([]string{"list", "--db", db}, catalog(), &empty); err != nil {
		t.Fatal(err)
	}
	if strings.Count(empty.String(), "\n") != 2 ||
		!strings.Contains(empty.String(), "Contactos: 0\n") {
		t.Fatalf("empty list = %q", empty.String())
	}

	loftID := addLoft(t, db, "Norte")
	for _, name := range []string{"Ana", "Ana"} {
		if err := contactosCommand([]string{
			"add", "--db", db, "--nome", name,
		}, catalog(), &bytes.Buffer{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := rowCount(t, db, "contact"); got != 2 {
		t.Fatalf("contact rows = %d, want 2", got)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 2 {
		t.Fatalf("AllContacts = %+v, %v", all, err)
	}
	if all[0].Role != "" || all[0].Phone != "" || all[0].Email != "" ||
		all[0].Address != "" || all[0].Notes != "" {
		t.Fatalf("defaults are not empty: %+v", all[0])
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var noContacts bytes.Buffer
	if err := contactosCommand([]string{
		"list", "--db", db, "--pombal", loftID,
	}, catalog(), &noContacts); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(noContacts.String(), "Contactos: 0\n") {
		t.Fatalf("loft without contacts = %q", noContacts.String())
	}
}

// Invalid case: every rejection leaves no output and no new row.
func TestContactosRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	addLoft(t, db, "Norte")
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no subcommand", nil, "uso: columgo-cli contactos"},
		{"unknown subcommand", []string{"renomear"}, "subcomando desconhecido"},
		{"add without name", []string{"add", "--db", db}, "O nome do contacto é obrigatório"},
		{"add unknown loft", []string{"add", "--db", db, "--nome", "Ana", "--pombal", "ausente"}, "Pombal não encontrado"},
		{"add extra argument", []string{"add", "--db", db, "--nome", "Ana", "extra"}, "uso: columgo-cli contactos add"},
		{"list unknown loft", []string{"list", "--db", db, "--pombal", "ausente"}, "Pombal não encontrado"},
		{"list extra argument", []string{"list", "--db", db, "extra"}, "uso: columgo-cli contactos"},
		{"missing database", []string{"list", "--db", missingDB}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := contactosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad contact command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("partial output = %q", out.String())
			}
			if got := rowCount(t, db, "contact"); got != 0 {
				t.Fatalf("contact rows = %d, want 0", got)
			}
		})
	}
}

// Every new visible string comes from both catalogues.
func TestContactosKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.nome.contacto", "cli.flag.funcao", "cli.flag.telefone",
		"cli.flag.email", "cli.flag.morada", "cli.flag.notas",
		"cli.args.contactos", "cli.contactos.subcommand", "cli.args.contactos.add",
		"cli.contactos.header", "cli.contactos.row", "cli.contactos.count",
		"cli.contactos.added", "cli.flag.id", "cli.contacto.required",
		"cli.args.contactos.edit", "cli.args.contactos.remove",
		"cli.contactos.edited", "cli.contactos.removed",
		store.KeyContactNameRequired, store.KeyContactEntityMissing,
		store.KeyContactMissing, store.KeyContactInUse,
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}
	for _, lang := range i18n.Languages {
		usage := i18n.New(lang).T("cli.usage")
		for _, word := range []string{"contactos edit", "contactos remove"} {
			if !strings.Contains(usage, word) {
				t.Errorf("%s: usage is missing %q", lang, word)
			}
		}
	}
}

// Typical case: edit changes only the named fields, can move the contact to
// another loft, and remove deletes it from the database.
func TestContactosEditAndRemoveTypical(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	addLoft(t, db, "Norte")
	addLoft(t, db, "Sul")
	var out bytes.Buffer
	if err := contactosCommand([]string{
		"add", "--db", db, "--nome", "Ana", "--pombal", "Norte",
		"--funcao", "vet", "--telefone", "111", "--email", "ana@example.pt",
		"--morada", "Rua A", "--notas", "nota",
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 1 {
		t.Fatalf("contacts = %+v, %v", all, err)
	}
	id := all[0].ID
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := contactosCommand([]string{
		"edit", "--db", db, "--id", id, "--nome", "Maria",
		"--funcao", "owner", "--telefone", "222", "--pombal", "Sul",
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Maria") || !strings.Contains(out.String(), id) {
		t.Fatalf("edit confirmation = %q", out.String())
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetContact(id)
	if err != nil {
		t.Fatal(err)
	}
	lofts, err := s.ListLofts()
	if err != nil {
		t.Fatal(err)
	}
	sulID := ""
	for _, l := range lofts {
		if l.Name == "Sul" {
			sulID = l.ID
		}
	}
	if got.Name != "Maria" || got.Role != "owner" || got.Phone != "222" ||
		got.Entity != "loft" || got.EntityID != sulID ||
		got.Email != "ana@example.pt" || got.Address != "Rua A" || got.Notes != "nota" {
		t.Fatalf("edited contact = %+v", got)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := contactosCommand([]string{"remove", "--db", db, "--id", id}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Maria") {
		t.Fatalf("remove confirmation = %q", out.String())
	}
	if got := rowCount(t, db, "contact"); got != 0 {
		t.Fatalf("contact rows after remove = %d", got)
	}
}

// Boundary case: an edit without field flags is a no-op, an empty --pombal
// clears the loft link, duplicate names remain distinct and the last removal
// empties the table.
func TestContactosEditRemoveBoundary(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	addLoft(t, db, "Norte")
	var out bytes.Buffer
	for _, name := range []string{"Ana", "Ana"} {
		if err := contactosCommand([]string{
			"add", "--db", db, "--nome", name, "--pombal", "Norte", "--telefone", "111",
		}, catalog(), &out); err != nil {
			t.Fatal(err)
		}
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 2 {
		t.Fatalf("contacts = %+v, %v", all, err)
	}
	first := all[0]
	second := all[1]
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := contactosCommand([]string{"edit", "--db", db, "--id", first.ID}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	if err := contactosCommand([]string{
		"edit", "--db", db, "--id", first.ID, "--pombal=", "--telefone=",
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetContact(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Entity != "" || got.EntityID != "" || got.Phone != "" || got.Name != "Ana" {
		t.Fatalf("cleared contact = %+v", got)
	}
	stillBound, err := s.GetContact(second.ID)
	if err != nil || stillBound.EntityID == "" {
		t.Fatalf("second contact = %+v, %v", stillBound, err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first.ID, second.ID} {
		if err := contactosCommand([]string{"remove", "--db", db, "--id", id}, catalog(), &out); err != nil {
			t.Fatal(err)
		}
	}
	if got := rowCount(t, db, "contact"); got != 0 {
		t.Fatalf("contact rows after both removals = %d", got)
	}
}

// Invalid case: missing ids, unknown ids, extra arguments, unknown lofts,
// blank names and a missing database all fail without touching the table.
func TestContactosEditRemoveRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	addLoft(t, db, "Norte")
	var out bytes.Buffer
	if err := contactosCommand([]string{"add", "--db", db, "--nome", "Ana"}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 1 {
		t.Fatalf("contacts = %+v, %v", all, err)
	}
	id := all[0].ID
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	missingDB := filepath.Join(dir, "missing.sqlite")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"edit without id", []string{"edit", "--db", db}, "O ID do contacto é obrigatório"},
		{"remove without id", []string{"remove", "--db", db}, "O ID do contacto é obrigatório"},
		{"edit unknown id", []string{"edit", "--db", db, "--id", "ausente"}, "Contacto não encontrado"},
		{"remove unknown id", []string{"remove", "--db", db, "--id", "ausente"}, "Contacto não encontrado"},
		{"edit extra argument", []string{"edit", "--db", db, "--id", id, "extra"}, "uso: columgo-cli contactos edit"},
		{"remove extra argument", []string{"remove", "--db", db, "--id", id, "extra"}, "uso: columgo-cli contactos remove"},
		{"edit blank name", []string{"edit", "--db", db, "--id", id, "--nome", " "}, "O nome do contacto é obrigatório"},
		{"edit unknown loft", []string{"edit", "--db", db, "--id", id, "--pombal", "ausente"}, "Pombal não encontrado"},
		{"edit missing database", []string{"edit", "--db", missingDB, "--id", id}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out.Reset()
			err := contactosCommand(tc.args, catalog(), &out)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("partial output = %q", out.String())
			}
		})
	}
	if got := rowCount(t, db, "contact"); got != 1 {
		t.Fatalf("contact rows after invalid input = %d, want 1", got)
	}
}
