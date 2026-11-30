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
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
)

func runFlyer(db string, args []string, cat *i18n.Catalog) (error, string) {
	var out bytes.Buffer
	err := pombosFlyerCommand(append([]string{"--db", db}, args...), cat, &out)
	return err, out.String()
}

// A4 validation shared by the flyer tests: an independent parser must see one
// 595 × 842 pt page, the same geometry the two build targets print.
func requireFlyerA4(t *testing.T, pdf []byte) {
	t.Helper()
	ctx, err := pdfcpu.Read(bytes.NewReader(pdf), nil)
	if err != nil {
		t.Fatalf("pdfcpu cannot read the flyer: %v", err)
	}
	if err := ctx.EnsurePageCount(); err != nil {
		t.Fatalf("page count: %v", err)
	}
	if ctx.PageCount != 1 {
		t.Fatalf("pdfcpu reports %d pages, want 1", ctx.PageCount)
	}
	dims, err := ctx.PageDims()
	if err != nil {
		t.Fatalf("page dimensions: %v", err)
	}
	if len(dims) != 1 || dims[0].Width != 595 || dims[0].Height != 842 {
		t.Fatalf("pages = %v, want one 595 x 842 pt page", dims)
	}
}

// Typical case: the flyer is recorded as its own kind, is a single A4 page and
// appears in the document listing. A printer failure keeps the saved file.
func TestPombosFlyerWritesRecordsAndPrints(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	err, out := runFlyer(db, []string{"--anilha", "7000705/24"}, catalog())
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
	if len(pdf) == 0 || len(pdf) >= 2<<20 {
		t.Fatalf("pdf bytes = %d, want 1..2 MB", len(pdf))
	}
	requireFlyerA4(t, pdf)
	if !bytes.Contains(pdf, []byte("/FontFile2")) {
		t.Fatal("flyer PDF has no embedded TrueType font")
	}

	var listed bytes.Buffer
	if err := pombosDocumentosCommand([]string{"--db", db, "--anilha", "7000705/24"}, catalog(), &listed); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.String(), "panfleto") ||
		!strings.Contains(listed.String(), "flyer-a4") ||
		!strings.Contains(listed.String(), path) {
		t.Fatalf("listing = %q", listed.String())
	}

	original := printPDF
	t.Cleanup(func() { printPDF = original })
	printPDF = func(string) error { return errors.New("sem impressora") }
	err, out = runFlyer(db, []string{"--anilha", "7000705/24", "--print"}, catalog())
	if err == nil || !strings.Contains(err.Error(), "sem impressora") || out != "" {
		t.Fatalf("error = %v, output = %q", err, out)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "documents"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("documents = %v, err = %v", entries, err)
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
	if len(records) != 2 || records[0].Kind != store.DocumentFlyer {
		t.Fatalf("records = %+v", records)
	}
}

// Limit case: a textual preview lists the real bird data and writes nothing,
// including when the loft has no contacts and no photo is present.
func TestPombosFlyerPreviewIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)

	err, out := runFlyer(db, []string{"--anilha", "7000705/24", "--preview"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"POR 2024 7000705", "Sujeito", "Norte"} {
		if !strings.Contains(out, want) {
			t.Fatalf("preview = %q, missing %q", out, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "documents")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote files: %v", err)
	}
}

// Invalid case: missing ring, stray arguments, mutually exclusive flags, bad
// templates and unknown rings are rejected before any file is recorded.
func TestPombosFlyerRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "data.sqlite")
	seedPedigreeDB(t, db)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"ring", []string{"--preview"}, "A anilha é obrigatória"},
		{"extra", []string{"--anilha", "7000705/24", "extra"}, "uso: columgo-cli pombos flyer"},
		{"flags", []string{"--anilha", "7000705/24", "--preview", "--print"}, "não podem ser usados juntos"},
		{"unknown template", []string{"--anilha", "7000705/24", "--template", "missing"}, "não é um panfleto"},
		{"pedigree template", []string{"--anilha", "7000705/24", "--template", "pedigree-4"}, "não é um panfleto"},
		{"traversal", []string{"--anilha", "7000705/24", "--template", "../pedigree-4"}, "não é um panfleto"},
		{"unknown bird", []string{"--anilha", "POR 99 9999999"}, "não encontrado"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err, out := runFlyer(db, tc.args, catalog())
			if err == nil || !strings.Contains(err.Error(), tc.want) || out != "" {
				t.Fatalf("error = %v, output = %q, want %q", err, out, tc.want)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "documents")); !os.IsNotExist(err) {
		t.Fatalf("rejected input wrote files: %v", err)
	}
}

// Translated strings: every new flyer key exists in both catalogues and the
// English command rejects a missing database without a visible fallback.
func TestPombosFlyerTranslated(t *testing.T) {
	keys := []string{
		"nav.flyer", "flyer.title", "flyer.subject", "flyer.empty",
		"flyer.export", "flyer.print", "flyer.open", "flyer.contacts",
		"doc.template.flyer-a4", "cli.flag.flyer.template", "cli.args.pombos.flyer",
		"cli.flyer.written", "cli.flyer.printed", "cli.flyer.print.failed",
		"cli.flyer.template.wrong", "cli.flyer.preview.header", "cli.flyer.preview.line",
		"cli.document.kind.flyer", "cli.pdf.template.entry.kindless",
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}
	if err := pombosFlyerCommand([]string{"--db", filepath.Join(t.TempDir(), "missing.sqlite")}, i18n.New("en"), &bytes.Buffer{}); err == nil {
		t.Fatal("missing database must be rejected")
	}
}
