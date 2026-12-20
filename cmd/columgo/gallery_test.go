// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

func galleryPNG(t *testing.T, w, h int) []byte {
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
	return buf.Bytes()
}

func galleryFixture(t *testing.T, pigeons int, withContact bool) (string, []string, string) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "gallery.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	rings := make([]string, 0, pigeons)
	for i, ring := range []string{"POR 24 8200001", "POR 24 8200002"} {
		if i >= pigeons {
			break
		}
		bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: ring, Name: []string{"Alcance", "Sereno"}[i]})
		if err != nil {
			t.Fatal(err)
		}
		rings = append(rings, bird.Ring)
	}
	contactName := ""
	if withContact {
		contact, err := s.AddContact(store.ContactInput{Name: "Pombal Demo", Entity: store.AttachmentLoft, EntityID: loft.ID})
		if err != nil {
			t.Fatal(err)
		}
		contactName = contact.ID
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, ring := range rings {
		if _, err := service.ImportPigeonPhoto(db, ring, "bird.png", galleryPNG(t, 64, 64)); err != nil {
			t.Fatal(err)
		}
	}
	if contactName != "" {
		if _, err := service.ImportContactPhoto(db, contactName, "loft.png", galleryPNG(t, 48, 48)); err != nil {
			t.Fatal(err)
		}
	}
	return db, rings, contactName
}

// Typical case: the dashboard shows the photos at the bottom, navigates with
// the arrows (wrapping around) and a tap on a pigeon photo opens its pedigree.
func TestDashboardGallerySlideshow(t *testing.T) {
	test.NewApp()
	db, rings, _ := galleryFixture(t, 2, true)
	var opened []string
	view := dashboardTab(i18n.New("pt-PT"), db, DashboardActions{
		Pedigree: func(ring string) { opened = append(opened, ring) },
	})
	waitDone(t, view.boot)
	if !view.galleryBox.Visible() || len(view.photos) != 3 {
		t.Fatalf("gallery visible=%v photos=%d, want 3", view.galleryBox.Visible(), len(view.photos))
	}
	if view.galleryCaption.Text != rings[0]+" — Alcance" || view.galleryCounter.Text != "1 / 3" {
		t.Fatalf("first slide = %q %q", view.galleryCaption.Text, view.galleryCounter.Text)
	}
	if view.galleryImage.image.Image == nil {
		t.Fatal("first slide has no loaded image")
	}
	view.galleryNext.OnTapped()
	if view.galleryCaption.Text != rings[1]+" — Sereno" || view.galleryCounter.Text != "2 / 3" {
		t.Fatalf("next slide = %q %q", view.galleryCaption.Text, view.galleryCounter.Text)
	}
	view.galleryNext.OnTapped()
	if view.galleryCaption.Text != "Pombal Demo" || view.galleryCounter.Text != "3 / 3" {
		t.Fatalf("contact slide = %q %q", view.galleryCaption.Text, view.galleryCounter.Text)
	}
	view.galleryNext.OnTapped()
	if view.photoIndex != 0 || view.galleryCounter.Text != "1 / 3" {
		t.Fatalf("wrap next = index %d counter %q", view.photoIndex, view.galleryCounter.Text)
	}
	view.galleryPrev.OnTapped()
	if view.photoIndex != 2 {
		t.Fatalf("wrap previous = index %d, want 2", view.photoIndex)
	}
	view.galleryPrev.OnTapped()
	view.galleryImage.Tapped(&fyne.PointEvent{})
	if len(opened) != 1 || opened[0] != rings[1] {
		t.Fatalf("opened pedigrees = %v, want [%s]", opened, rings[1])
	}
}

// Limit case: one photo has disabled arrows, keeps the same index when
// stepped and still opens the pigeon pedigree.
func TestDashboardGallerySinglePhoto(t *testing.T) {
	test.NewApp()
	db, rings, _ := galleryFixture(t, 1, false)
	opened := ""
	view := dashboardTab(i18n.New("pt-PT"), db, DashboardActions{Pedigree: func(ring string) { opened = ring }})
	waitDone(t, view.boot)
	if len(view.photos) != 1 || view.galleryCounter.Text != "1 / 1" {
		t.Fatalf("photos=%d counter=%q, want 1 / 1", len(view.photos), view.galleryCounter.Text)
	}
	if !view.galleryPrev.Disabled() || !view.galleryNext.Disabled() {
		t.Fatal("single-photo arrows must be disabled")
	}
	view.stepPhoto(1)
	if view.photoIndex != 0 {
		t.Fatalf("index after step = %d, want 0", view.photoIndex)
	}
	view.galleryImage.Tapped(&fyne.PointEvent{})
	if opened != rings[0] {
		t.Fatalf("opened = %q, want %q", opened, rings[0])
	}
}

// Invalid/degenerate case: without photos the gallery is hidden; a contact
// photo can be shown but tapping it does not open a pigeon pedigree.
func TestDashboardGalleryEmptyAndContactOnly(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	empty := dashboardTab(cat, filepath.Join(t.TempDir(), "empty.sqlite"), DashboardActions{})
	waitDone(t, empty.boot)
	if empty.galleryBox.Visible() || len(empty.photos) != 0 {
		t.Fatalf("empty gallery visible=%v photos=%d", empty.galleryBox.Visible(), len(empty.photos))
	}

	db, _, _ := galleryFixture(t, 0, true)
	opened := ""
	contactView := dashboardTab(cat, db, DashboardActions{Pedigree: func(ring string) { opened = ring }})
	waitDone(t, contactView.boot)
	if !contactView.galleryBox.Visible() || len(contactView.photos) != 1 {
		t.Fatalf("contact gallery visible=%v photos=%d", contactView.galleryBox.Visible(), len(contactView.photos))
	}
	contactView.galleryImage.Tapped(&fyne.PointEvent{})
	if opened != "" {
		t.Fatalf("contact photo opened pedigree %q", opened)
	}
}
