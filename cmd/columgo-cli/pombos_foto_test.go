// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func fotoFixture(t *testing.T) (string, string) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	loftID := addLoft(t, db, "Norte")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loftID, Ring: "POR 2024 1234567", Name: "Alcance", Sex: "F",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return db, bird.Ring
}

func fotoFile(t *testing.T, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 251), G: uint8(y % 239), B: 90, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// Typical case: the command imports by ring and reports the golden side and
// the final byte count, while the pigeon points at the stored attachment.
func TestPombosFotoTypical(t *testing.T) {
	db, ring := fotoFixture(t)
	file := fotoFile(t, "alcance.png", 1200, 800)
	var out bytes.Buffer
	if err := pombosFotoCommand([]string{
		"--db", db, "--anilha", ring, "--ficheiro", file,
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "alcance.png") ||
		!strings.Contains(out.String(), "897x897") ||
		!strings.Contains(out.String(), " bytes") {
		t.Fatalf("output = %q", out.String())
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil || bird.PhotoID == "" {
		t.Fatalf("bird = %+v, %v", bird, err)
	}
	attachment, err := s.GetAttachment(bird.PhotoID)
	if err != nil || attachment.MIME != "image/jpeg" {
		t.Fatalf("attachment = %+v, %v", attachment, err)
	}
}

// Limit case: a 1x1 image is stored at its own size and pombos show still
// resolves the photo path by ring.
func TestPombosFotoLimits(t *testing.T) {
	db, ring := fotoFixture(t)
	file := fotoFile(t, "tiny.png", 1, 1)
	var out bytes.Buffer
	if err := pombosFotoCommand([]string{
		"--db", db, "--anilha", ring, "--ficheiro", file,
	}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "1x1") {
		t.Fatalf("output = %q", out.String())
	}
	out.Reset()
	if err := pombosShowCommand([]string{"--db", db, "--anilha", ring}, catalog(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "tiny.png") {
		t.Fatalf("show output = %q", out.String())
	}
}

// Invalid case: non-image bytes, a file above the size limit, a missing ring,
// missing flags, extra arguments and a missing file all fail without output.
func TestPombosFotoRejectsBadInput(t *testing.T) {
	db, ring := fotoFixture(t)
	dir := t.TempDir()
	nonImage := filepath.Join(dir, "not-an-image.png")
	if err := os.WriteFile(nonImage, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	large := filepath.Join(dir, "large.png")
	if err := os.WriteFile(large, make([]byte, store.MaxAttachmentBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	valid := fotoFile(t, "valid.png", 8, 8)
	missing := filepath.Join(dir, "missing.png")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"non-image", []string{"--db", db, "--anilha", ring, "--ficheiro", nonImage}, "A fotografia tem de ser uma imagem"},
		{"too-large", []string{"--db", db, "--anilha", ring, "--ficheiro", large}, "Ficheiro demasiado grande"},
		{"unknown ring", []string{"--db", db, "--anilha", "POR 2024 0000000", "--ficheiro", valid}, "Pombo não encontrado"},
		{"missing ring", []string{"--db", db, "--ficheiro", nonImage}, "uso: columgo-cli pombos foto"},
		{"missing file flag", []string{"--db", db, "--anilha", ring}, "uso: columgo-cli pombos foto"},
		{"extra argument", []string{"--db", db, "--anilha", ring, "--ficheiro", nonImage, "extra"}, "uso: columgo-cli pombos foto"},
		{"missing file", []string{"--db", db, "--anilha", ring, "--ficheiro", missing}, "Não foi possível ler a imagem"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			err := pombosFotoCommand(tc.args, catalog(), &out)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
			if out.Len() != 0 {
				t.Errorf("partial output = %q", out.String())
			}
		})
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil || bird.PhotoID != "" {
		t.Fatalf("bird after invalid input = %+v, %v", bird, err)
	}
}

// Every visible string and the usage line resolve in both catalogues.
func TestPombosFotoTranslated(t *testing.T) {
	keys := []string{
		"cli.flag.foto", "cli.args.pombos.foto", "cli.photo.read.failed",
		"cli.photo.imported", "store.photo.not.image", "store.attachment.too.large",
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		for _, key := range keys {
			if got := cat.T(key); got == key {
				t.Errorf("%s: missing translation for %q", lang, key)
			}
		}
		if !strings.Contains(cat.T("cli.usage"), "pombos foto") {
			t.Errorf("%s: usage is missing pombos foto", lang)
		}
		if !strings.Contains(cat.T("cli.pombos.subcommand"), "foto") {
			t.Errorf("%s: subcommand list is missing foto", lang)
		}
	}
}

// Typical case: the PDF produced by pombos pedigree embeds the subject photo
// at 300 dpi for its printed box, stays A4 and fits under 2 MB.
func TestPombosPedigreePDFEmbedsPhoto(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	seedPedigreeDB(t, db)
	file := fotoFile(t, "sujeito.png", 1200, 800)
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.ImportPigeonPhoto(db, "POR 2024 7000705", "sujeito.png", data); err != nil {
		t.Fatal(err)
	}
	err, out := runPedigree(db, []string{"--anilha", "7000705/24", "--geracoes", "3"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(strings.Split(strings.Split(out, " gravado em ")[1], " (")[0])
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(pdf) == 0 || len(pdf) >= 2<<20 {
		t.Fatalf("pdf bytes = %d, want 1..2 MB", len(pdf))
	}
	if !strings.Contains(string(pdf), "/MediaBox [ 0 0 595.00 842.00 ]") {
		t.Fatal("pedigree with photo is not A4")
	}
	if !strings.Contains(string(pdf), "/Subtype /Image") {
		t.Fatal("pedigree with photo has no image XObject")
	}
	wantSide, err := photo.PixelsForPrintWidth(photo.MaxPrintWidthMM, photo.DefaultDPI)
	if err != nil {
		t.Fatal(err)
	}
	for _, dimension := range []string{"Width", "Height"} {
		pattern := regexp.MustCompile(`/` + dimension + `\s+` + strconv.Itoa(wantSide))
		if !pattern.Match(pdf) {
			t.Fatalf("image XObject has no %s %d", dimension, wantSide)
		}
	}
}

// Limit case: a pedigree without any photo has no image XObject; the document
// is still an A4 PDF under 2 MB.
func TestPombosPedigreePDFWithoutPhoto(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	seedPedigreeDB(t, db)
	err, out := runPedigree(db, []string{"--anilha", "7000705/24", "--geracoes", "3"}, catalog())
	if err != nil {
		t.Fatal(err)
	}
	path := strings.TrimSpace(strings.Split(strings.Split(out, " gravado em ")[1], " (")[0])
	pdf, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(pdf) == 0 || len(pdf) >= 2<<20 {
		t.Fatalf("pdf bytes = %d, want 1..2 MB", len(pdf))
	}
	if !strings.Contains(string(pdf), "/MediaBox [ 0 0 595.00 842.00 ]") {
		t.Fatal("pedigree without photo is not A4")
	}
	if strings.Contains(string(pdf), "/Subtype /Image") {
		t.Fatal("pedigree without photo has an image XObject")
	}
}
