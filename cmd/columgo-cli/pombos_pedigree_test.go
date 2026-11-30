// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// seedPedigreeDB builds a subject with two known grandparents and an unknown
// branch on the dam side.
func seedPedigreeDB(t *testing.T, db string) {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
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
	grandSire := create("POR 24 7000701", "Avô", "", "")
	grandDam := create("POR 24 7000702", "Avó", "", "")
	sire := create("POR 24 7000703", "Pai", grandSire.ID, grandDam.ID)
	dam := create("POR 24 7000704", "Mãe", "", "")
	create("POR 24 7000705", "Sujeito", sire.ID, dam.ID)
}

func runPedigree(db string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosPedigreeCommand(append([]string{"--db", db}, args...), cat, &out)
	return err, out.String()
}

func TestPombosPedigreePreviewIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	err, out := runPedigree(db, []string{"--anilha", "7000705/24", "--geracoes", "3", "--preview"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	want := "Pré-visualização de POR 2024 7000705 (3 gerações):\n" +
		"POR 2024 7000705 - Sujeito\n" +
		"  POR 2024 7000703 - Pai\n" +
		"    POR 2024 7000701 - Avô\n" +
		"    POR 2024 7000702 - Avó\n" +
		"  POR 2024 7000704 - Mãe\n" +
		"    —\n" +
		"    —\n"
	if out != want {
		t.Fatalf("output = %q, want %q", out, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "documents")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote files: %v", err)
	}
}

func TestPombosPedigreeWritesRecordsAndPrints(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	err, out := runPedigree(db, []string{
		"--anilha", "7000705/24", "--template", "pedigree-3", "--geracoes", "3",
	}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "gravado em ") || !strings.Contains(out, ", documento ") {
		t.Fatalf("output = %q", out)
	}
	path := strings.TrimSpace(strings.Split(strings.Split(out, " gravado em ")[1], " (")[0])
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF")) {
		t.Fatal("generated file is not a PDF")
	}

	var listed bytes.Buffer
	if err := pombosDocumentosCommand([]string{"--db", db, "--anilha", "7000705/24"}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.String(), "Documentos de POR 2024 7000705") ||
		!strings.Contains(listed.String(), "pedigree-3") ||
		!strings.Contains(listed.String(), path) {
		t.Fatalf("listing = %q", listed.String())
	}

	original := printPDF
	t.Cleanup(func() { printPDF = original })
	var printed string
	printPDF = func(p string) error { printed = p; return nil }
	err, out = runPedigree(db, []string{"--anilha", "7000705/24", "--print"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	if printed == "" || !strings.Contains(out, "impresso a partir de "+printed) {
		t.Fatalf("printed = %q, output = %q", printed, out)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	records, err := s.Documents("")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("recorded documents = %d, want 2", len(records))
	}
	if _, err := os.Stat(printed); err != nil {
		t.Fatal(err)
	}
}

func TestPombosPedigreePrinterFailureKeepsDocument(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	original := printPDF
	t.Cleanup(func() { printPDF = original })
	printPDF = func(string) error { return errors.New("sem impressora") }
	err, out := runPedigree(db, []string{"--anilha", "7000705/24", "--print"}, catalog())
	if err == nil || !strings.Contains(err.Error(), "sem impressora") {
		t.Fatalf("error = %v", err)
	}
	if out != "" {
		t.Fatalf("unexpected output = %q", out)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "documents"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("documents = %v, err = %v", entries, err)
	}
}

func TestPombosPedigreeRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"missing ring", []string{"--preview"}, "A anilha é obrigatória"},
		{"invalid template", []string{"--anilha", "7000705/24", "--template", "ficha"}, "modelo de pedigree desconhecido"},
		{"few generations", []string{"--anilha", "7000705/24", "--geracoes", "2"}, "gerações fora do intervalo"},
		{"many generations", []string{"--anilha", "7000705/24", "--geracoes", "7"}, "gerações fora do intervalo"},
		{"both modes", []string{"--anilha", "7000705/24", "--preview", "--print"}, "não podem ser usados juntos"},
		{"unknown bird", []string{"--anilha", "8888888/24", "--preview"}, "Pombo não encontrado"},
		{"extra argument", []string{"--anilha", "7000705/24", "extra"}, "uso: columgo-cli pombos pedigree"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, out := runPedigree(db, tc.args, catalog())
			if err == nil {
				t.Fatal("bad pedigree command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out != "" {
				t.Errorf("partial output = %q", out)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "documents")); !os.IsNotExist(err) {
		t.Fatalf("rejected commands wrote files: %v", err)
	}
}

func TestPombosDocumentosEmptyAndInvalid(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	var out bytes.Buffer
	if err := pombosDocumentosCommand(
		[]string{"--db", db, "--anilha", "7000705/24"}, catalog(), &out,
	); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Documentos de POR 2024 7000705:\n  (sem documentos)\n" {
		t.Fatalf("output = %q", out.String())
	}

	out.Reset()
	err := pombosDocumentosCommand([]string{"--db", db}, catalog(), &out)
	if err == nil || !strings.Contains(err.Error(), "A anilha é obrigatória") || out.String() != "" {
		t.Fatalf("error = %v, output = %q", err, out.String())
	}
}

func TestPombosPedigreeDocumentsTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.preview", "cli.flag.print", "cli.args.pombos.pedigree",
		"cli.args.pombos.documentos", "cli.pedigree.mutually.exclusive",
		"cli.pedigree.preview.header", "cli.pedigree.preview.known",
		"cli.pedigree.preview.unknown", "cli.pedigree.written",
		"cli.pedigree.printed", "cli.pedigree.print.failed",
		"cli.pombos.documentos.header", "cli.pombos.documentos.entry",
		"cli.pombos.documentos.empty", "cli.document.kind.pedigree",
		"store.document.kind.invalid", "store.document.template.required",
		"store.document.entity.missing", "store.document.empty",
		"store.document.too.large", "store.document.params.invalid",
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
	seedPedigreeDB(t, db)
	err, out := runPedigree(db, []string{"--anilha", "7000705/24", "--geracoes", "3", "--preview"}, i18n.New("en"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "Preview of POR 2024 7000705 (3 generations):\n") {
		t.Fatalf("English preview = %q", out)
	}
}

// Typical case: the footer takes contacts from the bird's loft, not from the
// pigeon entity, and shows their phone and email in one line each.
func TestPedigreeFooterReadsLoftContacts(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	seedPedigreeDB(t, db)
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	lofts, err := s.ListLofts()
	if err != nil || len(lofts) != 1 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
	loftID := lofts[0].ID
	contact, err := s.AddContact(store.ContactInput{
		Name: "Ana", Entity: store.AttachmentLoft, EntityID: loftID,
		Phone: "111", Email: "ana@example.pt",
	})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.GetPigeonByRing("7000705/24")
	if err != nil {
		t.Fatal(err)
	}
	name, lines := pedigreeFooter(s, bird)
	if name != "Norte" || len(lines) != 1 || lines[0] != "Ana 111 ana@example.pt" {
		t.Fatalf("footer = %q, %v", name, lines)
	}
	if err := s.DeleteContact(contact.ID); err != nil {
		t.Fatal(err)
	}
}

// Limit case: a general contact and a contact of another loft are excluded.
func TestPedigreeFooterIgnoresOtherEntities(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	seedPedigreeDB(t, db)
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	lofts, err := s.ListLofts()
	if err != nil || len(lofts) != 1 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
	if _, err := s.AddContact(store.ContactInput{Name: "Geral", Phone: "999"}); err != nil {
		t.Fatal(err)
	}
	bird, err := s.GetPigeonByRing("7000705/24")
	if err != nil {
		t.Fatal(err)
	}
	name, lines := pedigreeFooter(s, bird)
	if name != "Norte" || len(lines) != 0 {
		t.Fatalf("footer = %q, %v", name, lines)
	}
}

// Invalid case: a bird without a loft still has a footer with no contact lines.
func TestPedigreeFooterWithoutLoft(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	createDB(t, db)
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	loftID := addLoft(t, db, "Norte")
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loftID, Ring: "POR 2024 7000705", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	bird.LoftID = ""
	name, lines := pedigreeFooter(s, bird)
	if name != "" || len(lines) != 0 {
		t.Fatalf("footer = %q, %v", name, lines)
	}
}
