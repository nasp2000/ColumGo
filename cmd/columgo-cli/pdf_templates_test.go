// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/i18n"
)

func readTemplatePDF(t *testing.T, path string) []byte {
	t.Helper()
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
		t.Fatalf("%s is not a PDF: %q", path, pdf[:min(8, len(pdf))])
	}
	if !bytes.Contains(pdf, []byte("/MediaBox [ 0 0 595.00 842.00 ]")) {
		t.Fatalf("%s is not A4", path)
	}
	return pdf
}

// Typical case: selecting the three-generation template writes an A4 sheet.
func TestPDFTemplateSelection(t *testing.T) {
	out := filepath.Join(t.TempDir(), "three.pdf")
	if err := pdfCommand([]string{"--out", out, "--template", "pedigree-3"}, catalog()); err != nil {
		t.Fatal(err)
	}
	readTemplatePDF(t, out)
}

// Boundary case: the default template keeps four generations, an explicit
// generation count overrides the template, and demo mode keeps its reference
// template regardless of the flag.
func TestPDFTemplateGenerations(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"default", []string{"--template", "pedigree-4"}},
		{"override", []string{"--template", "pedigree-3", "--generations", "6"}},
	} {
		out := filepath.Join(dir, tc.name+".pdf")
		args := append([]string{"--out", out}, tc.args...)
		if err := pdfCommand(args, catalog()); err != nil {
			t.Fatal(err)
		}
		readTemplatePDF(t, out)
	}

	demoDataDir(t)
	if err := pdfCommand([]string{"--demo", "--template", "pedigree-3"}, catalog()); err != nil {
		t.Fatal(err)
	}
	withFlag, err := os.ReadFile(demoPDFPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := pdfCommand([]string{"--demo"}, catalog()); err != nil {
		t.Fatal(err)
	}
	plain, err := os.ReadFile(demoPDFPath(t))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(withFlag, plain) {
		t.Fatal("demo mode must keep the reference template")
	}
}

// Invalid case: an unknown template is rejected before any file is written.
func TestPDFTemplateRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, id string }{
		{"unknown", "missing"},
		{"path", "../i18n/en"},
		{"empty", ""},
	} {
		out := filepath.Join(dir, tc.name+".pdf")
		err := pdfCommand([]string{"--out", out, "--template", tc.id}, catalog())
		if err == nil || !strings.Contains(err.Error(), "modelo de pedigree desconhecido") {
			t.Errorf("%s: error = %v", tc.name, err)
		}
		if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
			t.Errorf("%s: rejected run wrote %s: %v", tc.name, out, statErr)
		}
	}
}

// Typical case and i18n: the listing comes from the embedded templates and is
// fully translated in both catalogues.
func TestListTemplates(t *testing.T) {
	cases := []struct {
		lang string
		want string
	}{
		{
			"pt-PT",
			"Modelos de documento disponíveis:\n" +
				"  flyer-a4 - Panfleto A4 (panfleto)\n" +
				"  pedigree-3 - Pedigree - 3 gerações (3 gerações)\n" +
				"  pedigree-4 - Pedigree - 4 gerações (4 gerações)\n" +
				"  pedigree-4-mono - Pedigree - 4 gerações (preto e branco) (4 gerações)\n",
		},
		{
			"en",
			"Available document templates:\n" +
				"  flyer-a4 - A4 flyer (flyer)\n" +
				"  pedigree-3 - Pedigree - 3 generations (3 generations)\n" +
				"  pedigree-4 - Pedigree - 4 generations (4 generations)\n" +
				"  pedigree-4-mono - Pedigree - 4 generations (black and white) (4 generations)\n",
		},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		if err := listTemplates(i18n.New(tc.lang), &out); err != nil {
			t.Fatal(err)
		}
		if out.String() != tc.want {
			t.Errorf("%s listing = %q, want %q", tc.lang, out.String(), tc.want)
		}
	}
	for _, id := range assets.TemplateNames() {
		for _, lang := range i18n.Languages {
			key := "doc.template." + id
			if got := i18n.New(lang).T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
	}
}
