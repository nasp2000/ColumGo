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

// seedShowDB creates the loft and the bird used by the sheet tests. The ring
// is stored in canonical form so any written form can find it.
func seedShowDB(t *testing.T, db string) (string, string) {
	t.Helper()
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loftID, Ring: "POR 24 1234567", Name: "Alcance",
		Sex: "M", BirthDate: "2024-03-01", BirthPrecision: "dia", ERing: "PT12345",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return loftID, p.ID
}

// Typical case: a full sheet found by an alternative ring spelling shows the
// identity, the ring, the loft, sex, status, the photo and the other files.
func TestPombosShowFullSheet(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	_, id := seedShowDB(t, db)

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPigeon(id)
	if err != nil {
		t.Fatal(err)
	}
	p.Code, p.Status = "C-42", "voador"
	if err := s.UpdatePigeon(*p); err != nil {
		t.Fatal(err)
	}
	photo, err := s.AddPigeonPhoto(id, store.AddAttachmentInput{
		OriginalName: "foto.png", MIME: "image/png", Data: []byte("imagem"),
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.AddAttachment(store.AddAttachmentInput{
		EntityType: store.AttachmentPigeon, EntityID: id,
		OriginalName: "pedigree.pdf", MIME: "application/pdf", Data: []byte("pdf"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := pombosCommand([]string{
		"show", "--db", db, "--anilha", "1234567/24",
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{
		"Ficha do pombo\n", id, "Nome: Alcance\n", "Código: C-42\n",
		"Anilha: POR 2024 1234567\n", "Anilha eletrónica: PT12345\n",
		"Nascimento: 2024-03-01\n", "Pombal: Norte\n", "Sexo: M\n",
		"Estado: voador\n", "Fotografia: foto.png (", photo.Path,
		"Anexos: 1\n", "pedigree.pdf", "application/pdf", doc.Path,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("sheet missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Fotografia: sem fotografia") {
		t.Errorf("sheet reports no photo:\n%s", got)
	}
	if strings.Count(got, "foto.png") != 1 {
		t.Errorf("photo repeated among the attachments:\n%s", got)
	}
}

// Boundary case: a minimal bird has no name, code, birth date, photo or
// attachments, while an archived bird still shows its status and two files.
func TestPombosShowMinimalAndArchived(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	minimal, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loftID, Ring: "POR 24 1111111",
	})
	if err != nil {
		t.Fatal(err)
	}
	archived, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loftID, Ring: "POR 24 2222222", Name: "Antigo",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ArchivePigeon(archived.ID); err != nil {
		t.Fatal(err)
	}
	for _, doc := range []struct{ name, mime string }{
		{"nota.txt", "text/plain"}, {"contrato.pdf", "application/pdf"},
	} {
		if _, err := s.AddAttachment(store.AddAttachmentInput{
			EntityType: store.AttachmentPigeon, EntityID: archived.ID,
			OriginalName: doc.name, MIME: doc.mime, Data: []byte("dados"),
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var minimalOut bytes.Buffer
	if err := pombosCommand([]string{
		"show", "--db", db, "--anilha", "1111111/24",
	}, catalog(), &minimalOut); err != nil {
		t.Fatal(err)
	}
	got := minimalOut.String()
	for _, want := range []string{
		minimal.ID, "Anilha: POR 2024 1111111\n", "Sexo: ?\n",
		"Estado: ativo\n", "Fotografia: sem fotografia\n", "Anexos: nenhum\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("minimal sheet missing %q:\n%s", want, got)
		}
	}
	for _, absent := range []string{"Nome:", "Código:", "Nascimento:", "Anilha eletrónica:"} {
		if strings.Contains(got, absent) {
			t.Errorf("minimal sheet shows empty field %q:\n%s", absent, got)
		}
	}

	var archivedOut bytes.Buffer
	if err := pombosCommand([]string{
		"show", "--db", db, "--anilha", "POR 24 2222222",
	}, catalog(), &archivedOut); err != nil {
		t.Fatal(err)
	}
	got = archivedOut.String()
	for _, want := range []string{
		"Antigo", "Estado: arquivado\n", "Anexos: 2\n",
		"nota.txt", "text/plain", "contrato.pdf", "application/pdf",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("archived sheet missing %q:\n%s", want, got)
		}
	}
}

// Invalid case: no rejection writes output or changes a row.
func TestPombosShowRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedShowDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no subcommand", nil, "uso: columgo-cli pombos"},
		{"unknown subcommand", []string{"detalhes"}, "subcomando desconhecido"},
		{"missing ring", []string{"show", "--db", db}, "A anilha é obrigatória"},
		{"extra argument", []string{
			"show", "--db", db, "--anilha", "1234567/24", "extra",
		}, "uso: columgo-cli pombos show"},
		{"invalid ring", []string{
			"show", "--db", db, "--anilha", "abc",
		}, "Anilha inválida"},
		{"unknown bird", []string{
			"show", "--db", db, "--anilha", "9999999/24",
		}, "Pombo não encontrado"},
		{"missing database", []string{
			"show", "--db", missingDB, "--anilha", "1234567/24",
		}, "base de dados não encontrada"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosCommand(tc.args, catalog(), &out)
			if err == nil {
				t.Fatal("bad show command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("partial output = %q", out.String())
			}
			if got := rowCount(t, db, "pigeon"); got != 1 {
				t.Fatalf("pigeon rows = %d, want 1", got)
			}
		})
	}
}

// A photo link to a missing file must fail before any line is written.
func TestPombosShowDanglingPhotoHasNoPartialOutput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedShowDB(t, db)

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE pigeon SET photo_id = 'sem-anexo' WHERE ring_number = '1234567'`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	err = pombosCommand([]string{
		"show", "--db", db, "--anilha", "1234567/24",
	}, catalog(), &out)
	if err == nil || !strings.Contains(err.Error(), "Anexo não encontrado") {
		t.Fatalf("dangling photo error = %v", err)
	}
	if out.Len() != 0 {
		t.Fatalf("partial output = %q", out.String())
	}
	if got := rowCount(t, db, "attachment"); got != 0 {
		t.Fatalf("attachment rows = %d, want 0", got)
	}
}

// Every visible string comes from both catalogues, including a full sheet
// rendered in English.
func TestPombosShowKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.args.pombos.show", "cli.pombos.show.title", "cli.pombos.show.id",
		"cli.pombos.show.name", "cli.pombos.show.code", "cli.pombos.show.ring",
		"cli.pombos.show.ering", "cli.pombos.show.birth", "cli.pombos.show.loft",
		"cli.pombos.show.sex", "cli.pombos.show.status", "cli.pombos.show.photo",
		"cli.pombos.show.photo.none", "cli.pombos.show.attachments",
		"cli.pombos.show.attachments.none", "cli.pombos.show.attachment",
		"cli.flag.anilha", "cli.flag.db", store.KeyRingRequired,
		store.KeyRingInvalid, store.KeyPigeonMissing, store.KeyAttachmentMissing,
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
	seedShowDB(t, db)
	var out bytes.Buffer
	if err := pombosCommand([]string{
		"show", "--db", db, "--anilha", "1234567/24",
	}, i18n.New("en"), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Pigeon sheet\n", "Ring: POR 2024 1234567\n", "Loft: Norte\n",
		"Photo: none\n", "Attachments: none\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("English sheet missing %q:\n%s", want, out.String())
		}
	}
}
