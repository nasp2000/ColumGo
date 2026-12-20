// SPDX-License-Identifier: MIT

package main

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func waitPreview(t *testing.T, shots <-chan *image.RGBA) *image.RGBA {
	t.Helper()
	select {
	case img := <-shots:
		return img
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the flyer preview")
		return nil
	}
}

func previewHasInk(img image.Image) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			if r < 0xffff || g < 0xffff || bl < 0xffff {
				return true
			}
		}
	}
	return false
}

// Typical case: Carregar loads the tree and shows the A4 flyer preview for the
// selected bird, including its imported photo.
func TestFamilyTreeLoadShowsFlyerPreview(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := seededDB(t)
	v := familyTreeTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.boot)
	selectRing(t, v, "POR 2024 1234567")
	_, photo := photoViewFile(t, "foto.png", 80, 80)
	if _, err := service.ImportPigeonPhoto(db, v.subject, "foto.png", photo); err != nil {
		t.Fatal(err)
	}
	shots := make(chan *image.RGBA, 1)
	v.previewShown = func(img *image.RGBA) { shots <- img }
	v.Load.OnTapped()
	img := waitPreview(t, shots)
	if img.Bounds().Dx() != 420 || img.Bounds().Dy() != 594 {
		t.Fatalf("preview bounds = %v, want 420x594", img.Bounds())
	}
	if !previewHasInk(img) {
		t.Fatal("preview is blank")
	}
	if v.data == nil || len(v.data.Entries) == 0 {
		t.Fatal("tree was not loaded before the preview")
	}
}

// Limit case: a bird with no ancestors and no photo still previews, and a
// generation count above the flyer's four columns is clamped instead of
// dropping the tree.
func TestFamilyTreePreviewLimit(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "single.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 9999999", Sex: "M"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	v := familyTreeTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.boot)
	v.Generations.SetSelectedIndex(3)
	shots := make(chan *image.RGBA, 1)
	v.previewShown = func(img *image.RGBA) { shots <- img }
	v.Load.OnTapped()
	img := waitPreview(t, shots)
	if img.Bounds().Dx() != 420 || img.Bounds().Dy() != 594 || !previewHasInk(img) {
		t.Fatalf("preview bounds=%v ink=%v", img.Bounds(), previewHasInk(img))
	}
	if v.Message.Text != cat.T("tree.empty") {
		t.Fatalf("message = %q", v.Message.Text)
	}
}

// Invalid case: no selected bird and an unknown ring never open a preview.
func TestFamilyTreePreviewInvalid(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	empty := familyTreeTab(test.NewWindow(nil), cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.boot)
	shown := make(chan *image.RGBA, 1)
	empty.previewShown = func(img *image.RGBA) { shown <- img }
	empty.Load.OnTapped()
	waitDone(t, empty.ready)
	if empty.Message.Text != cat.T("tree.select.required") {
		t.Fatalf("empty message = %q", empty.Message.Text)
	}
	select {
	case img := <-shown:
		t.Fatalf("preview opened without a subject: %v", img.Bounds())
	default:
	}

	v := familyTreeTab(test.NewWindow(nil), cat, seededDB(t))
	waitDone(t, v.boot)
	shown = make(chan *image.RGBA, 1)
	v.previewShown = func(img *image.RGBA) { shown <- img }
	v.subject = "POR 2024 0000000"
	v.Load.OnTapped()
	waitDone(t, v.ready)
	if v.Message.Text != cat.T("store.pigeon.missing") {
		t.Fatalf("invalid message = %q", v.Message.Text)
	}
	select {
	case img := <-shown:
		t.Fatalf("preview opened for unknown ring: %v", img.Bounds())
	default:
	}
}
