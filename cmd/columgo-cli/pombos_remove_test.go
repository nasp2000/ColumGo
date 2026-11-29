// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// runRemove injects stdin and the terminal flag so the confirmation path can
// be tested without touching the process console. It takes the full command
// line, including the subcommand, and strips it like pombosCommand does.
func runRemove(args []string, cat *i18n.Catalog, answer string, terminal bool) (error, string) {
	var out bytes.Buffer
	err := pombosRemoveCommandWithInput(args[1:], cat, &out,
		strings.NewReader(answer), terminal)
	return err, out.String()
}

// Typical case: --yes removes the bird, its photo and its documents from the
// database and from disk, and the usual list no longer finds it.
func TestPombosRemoveWithYesDeletesFiles(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	_, id := seedShowDB(t, db)

	s, err := store.Open(db)
	if err != nil {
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
		OriginalName: "ficha.pdf", MIME: "application/pdf", Data: []byte("pdf"),
	})
	if err != nil {
		t.Fatal(err)
	}
	photoPath, docPath := s.AttachmentPath(photo), s.AttachmentPath(doc)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	err, out := runRemove([]string{
		"remove", "--db", db, "--anilha", "1234567/24", "--yes",
	}, catalog(), "", false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Pombo removido", "POR 2024 1234567", id} {
		if !strings.Contains(out, want) {
			t.Errorf("confirmation missing %q: %q", want, out)
		}
	}
	if got := rowCount(t, db, "pigeon"); got != 0 {
		t.Fatalf("pigeon rows = %d, want 0", got)
	}
	if got := rowCount(t, db, "attachment"); got != 0 {
		t.Fatalf("attachment rows = %d, want 0", got)
	}
	for _, path := range []string{photoPath, docPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("file still present at %s: %v", path, err)
		}
	}

	var listed bytes.Buffer
	if err := pombosCommand([]string{"list", "--db", db}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.String(), "Pombos: 0\n") {
		t.Fatalf("list after removal = %q", listed.String())
	}
}

// Boundary case: both accepted answers confirm on a terminal, while any
// other answer cancels and keeps the record and its ring.
func TestPombosRemoveInteractiveConfirmation(t *testing.T) {
	cases := []struct {
		name    string
		answer  string
		confirm bool
	}{
		{"short answer", "s\n", true},
		{"long answer", "sim\n", true},
		{"declined", "nao\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			db := filepath.Join(dir, "data.sqlite")
			seedShowDB(t, db)

			err, out := runRemove([]string{
				"remove", "--db", db, "--anilha", "POR 24 1234567",
			}, catalog(), tc.answer, true)
			if !strings.Contains(out, "Remover POR 2024 1234567? Escreva s para confirmar:") {
				t.Fatalf("prompt = %q", out)
			}
			if tc.confirm {
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(out, "Pombo removido") {
					t.Fatalf("confirmation = %q", out)
				}
				if got := rowCount(t, db, "pigeon"); got != 0 {
					t.Fatalf("pigeon rows = %d, want 0", got)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "Remoção cancelada") {
				t.Fatalf("decline error = %v", err)
			}
			if strings.Contains(out, "Pombo removido") {
				t.Fatalf("declined removal printed a confirmation: %q", out)
			}
			if got := rowCount(t, db, "pigeon"); got != 1 {
				t.Fatalf("pigeon rows = %d, want 1", got)
			}
		})
	}
}

// Invalid case: every rejection writes nothing and leaves every row intact.
func TestPombosRemoveRejectBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedShowDB(t, db)
	missingDB := filepath.Join(dir, "missing.sqlite")

	run := func(args []string) (error, string) {
		var out bytes.Buffer
		if len(args) > 0 && args[0] == "remove" {
			err := pombosRemoveCommandWithInput(args[1:], catalog(), &out,
				strings.NewReader("sim\n"), false)
			return err, out.String()
		}
		err := pombosCommand(args, catalog(), &out)
		return err, out.String()
	}

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no subcommand", nil, "uso: columgo-cli pombos"},
		{"unknown subcommand", []string{"apagar"}, "subcomando desconhecido"},
		{"missing ring", []string{"remove", "--db", db}, "A anilha é obrigatória"},
		{"extra argument", []string{
			"remove", "--db", db, "--anilha", "1234567/24", "extra",
		}, "uso: columgo-cli pombos remove"},
		{"invalid ring", []string{
			"remove", "--db", db, "--anilha", "abc", "--yes",
		}, "Anilha inválida"},
		{"unknown bird", []string{
			"remove", "--db", db, "--anilha", "9999999/24", "--yes",
		}, "Pombo não encontrado"},
		{"missing database", []string{
			"remove", "--db", missingDB, "--anilha", "1234567/24", "--yes",
		}, "base de dados não encontrada"},
		{"no terminal without yes", []string{
			"remove", "--db", db, "--anilha", "1234567/24",
		}, "Confirmação interativa indisponível"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, out := run(tc.args)
			if err == nil {
				t.Fatal("bad remove command must fail")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want %q", err, tc.want)
			}
			if out != "" {
				t.Errorf("partial output = %q", out)
			}
			if got := rowCount(t, db, "pigeon"); got != 1 {
				t.Fatalf("pigeon rows = %d, want 1", got)
			}
		})
	}
}

// A parent with one child is refused before the prompt, with the descendant
// count in the error.
func TestPombosRemoveBlocksParentWithDescendants(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreatePigeon(store.PigeonInput{LoftID: loftID, Ring: "POR 24 1111111"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loftID, Ring: "POR 24 1111112", SireID: parent.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	err, out := runRemove([]string{
		"remove", "--db", db, "--anilha", "1111111/24", "--yes",
	}, catalog(), "", false)
	if err == nil || !strings.Contains(err.Error(), "1 descendente(s)") {
		t.Fatalf("parent removal error = %v", err)
	}
	if out != "" {
		t.Fatalf("refused removal wrote output: %q", out)
	}
	if got := rowCount(t, db, "pigeon"); got != 2 {
		t.Fatalf("pigeon rows = %d, want 2", got)
	}
}

// A bird used by another record is also refused before the prompt.
func TestPombosRemoveBlocksLinkedRecords(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	createDB(t, db)
	loftID := addLoft(t, db, "Norte")

	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loftID, Ring: "POR 24 2222222"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO transfer (id, pigeon_id, date, kind)
		VALUES ('t1', ?, '2024-01-01', 'venda')`, bird.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	err, out := runRemove([]string{
		"remove", "--db", db, "--anilha", "POR 24 2222222", "--yes",
	}, catalog(), "", false)
	if err == nil || !strings.Contains(err.Error(), "1 registo(s) associado(s)") {
		t.Fatalf("linked removal error = %v", err)
	}
	if out != "" {
		t.Fatalf("refused removal wrote output: %q", out)
	}
	if got := rowCount(t, db, "pigeon"); got != 1 {
		t.Fatalf("pigeon rows = %d, want 1", got)
	}
}

// Every visible string comes from both catalogues, including the English
// prompt, confirmation and the two translated guard messages.
func TestPombosRemoveKeysTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.yes", "cli.args.pombos.remove", "cli.pombos.remove.prompt",
		"cli.pombos.remove.confirm.short", "cli.pombos.remove.confirm.long",
		"cli.pombos.remove.no.tty", "cli.pombos.remove.cancelled",
		"cli.pombos.removed", store.KeyPigeonHasOffspring, store.KeyPigeonInUse,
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
	err, out := runRemove([]string{
		"remove", "--db", db, "--anilha", "1234567/24", "--yes",
	}, i18n.New("en"), "", false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Pigeon removed: POR 2024 1234567") {
		t.Fatalf("English confirmation = %q", out)
	}

	dir = t.TempDir()
	db = filepath.Join(dir, "data.sqlite")
	seedShowDB(t, db)
	err, out = runRemove([]string{
		"remove", "--db", db, "--anilha", "1234567/24",
	}, i18n.New("en"), "y\n", true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Remove POR 2024 1234567? Type y to confirm:") {
		t.Fatalf("English prompt = %q", out)
	}
	if !strings.Contains(out, "Pigeon removed") {
		t.Fatalf("English interactive confirmation = %q", out)
	}
}
