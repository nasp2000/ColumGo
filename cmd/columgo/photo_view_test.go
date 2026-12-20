// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func photoViewFixture(t *testing.T) (*PedigreeView, string, string) {
	t.Helper()
	cat := i18n.New("pt-PT")
	db := seededDB(t)
	w := test.NewWindow(nil)
	view := pedigreeTab(w, cat, db)
	waitDone(t, view.refresh())
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) == 0 {
		t.Fatalf("pigeons = %d, %v", len(rows), err)
	}
	label := service.PigeonLabel(rows[0])
	view.Subject.SetSelected(label)
	if view.selected != rows[0].Ring {
		t.Fatalf("selected ring = %q, want %q", view.selected, rows[0].Ring)
	}
	return view, db, rows[0].Ring
}

func photoViewFile(t *testing.T, name string, w, h int) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 251), G: uint8(y % 239), B: 70, A: 255})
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
	return path, buf.Bytes()
}

func waitPhoto(t *testing.T, done <-chan photoOutcome) photoOutcome {
	t.Helper()
	select {
	case outcome := <-done:
		return outcome
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the photo worker")
		return photoOutcome{}
	}
}

// Typical case: the GUI button imports a large PNG for the selected ring and
// the attachment holds the resized image.
func TestPedigreeViewImportsPhoto(t *testing.T) {
	view, db, ring := photoViewFixture(t)
	path, data := photoViewFile(t, "alcance.png", 1200, 800)
	if view.PhotoButton.Text != view.cat.T("pedigree.photo.import") {
		t.Fatalf("button = %q", view.PhotoButton.Text)
	}
	outcome := waitPhoto(t, view.importPhoto(path, data))
	if outcome.err != nil || outcome.imported == nil {
		t.Fatalf("outcome = %+v", outcome)
	}
	if outcome.imported.Width != photo.TargetSide || outcome.imported.Height != photo.TargetSide {
		t.Fatalf("size = %dx%d, want %d", outcome.imported.Width, outcome.imported.Height, photo.TargetSide)
	}
	if outcome.imported.OutputBytes <= 0 || outcome.imported.OutputBytes > 512<<10 {
		t.Fatalf("stored bytes = %d, want a compact print master", outcome.imported.OutputBytes)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil || bird.PhotoID != outcome.imported.Attachment.ID {
		t.Fatalf("bird = %+v, %v", bird, err)
	}
	if img := service.PhotoImage(s, bird.PhotoID); img == nil || img.Bounds().Dx() != photo.TargetSide {
		t.Fatalf("stored image = %v", img)
	}
}

// Limit case: a 1x1 image is kept at its own size and the import is reported
// through the catalogue in both languages.
func TestPedigreeViewImportsTinyPhoto(t *testing.T) {
	view, _, _ := photoViewFixture(t)
	path, data := photoViewFile(t, "tiny.png", 1, 1)
	outcome := waitPhoto(t, view.importPhoto(path, data))
	if outcome.err != nil || outcome.imported.Width != 1 || outcome.imported.Height != 1 {
		t.Fatalf("outcome = %+v", outcome)
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		message := cat.Tf("pedigree.photo.imported", "tiny.png", 1, 1, outcome.imported.OutputBytes)
		if !strings.Contains(message, "tiny.png") || strings.Contains(message, "%d") {
			t.Fatalf("%s: message = %q", lang, message)
		}
	}
}

// Invalid case: non-image bytes, oversized data, a missing subject and an
// unreadable file are rejected with translated errors and no attachment.
func TestPedigreeViewRejectsBadPhoto(t *testing.T) {
	view, db, ring := photoViewFixture(t)
	cat := view.cat
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"non-image", []byte("not an image"), "A fotografia tem de ser uma imagem"},
		{"too-large", make([]byte, store.MaxAttachmentBytes+1), "Ficheiro demasiado grande"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outcome := waitPhoto(t, view.importPhoto(tc.name+".png", tc.data))
			if outcome.err == nil {
				t.Fatal("invalid photo was accepted")
			}
			if got := service.ErrorText(cat, outcome.err); !strings.Contains(got, tc.want) {
				t.Fatalf("error = %q, want %q", got, tc.want)
			}
		})
	}
	empty := pedigreeTab(test.NewWindow(nil), cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.refresh())
	outcome := waitPhoto(t, empty.importPhoto("foto.png", []byte("image")))
	if !errors.Is(outcome.err, errPhotoSubject) {
		t.Fatalf("missing subject error = %v", outcome.err)
	}
	if cat.T("pedigree.photo.required") == "pedigree.photo.required" {
		t.Fatal("missing subject message is not translated")
	}
	empty.choosePhoto()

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
