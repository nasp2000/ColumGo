// SPDX-License-Identifier: MIT

package service

import (
	"os"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func galleryTestDB(t *testing.T) (string, *store.Store, string, string) {
	t.Helper()
	db := t.TempDir() + "/gallery.sqlite"
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 8100001", Name: "Alcance"})
	if err != nil {
		t.Fatal(err)
	}
	contact, err := s.AddContact(store.ContactInput{Name: "Equipa Norte", Entity: store.AttachmentLoft, EntityID: loft.ID})
	if err != nil {
		t.Fatal(err)
	}
	return db, s, bird.Ring, contact.ID
}

// Typical case: current pigeon and contact photos are listed in order with
// metadata only, without embedding the image bytes in the listing.
func TestPhotoGalleryTypical(t *testing.T) {
	db, s, ring, contactID := galleryTestDB(t)
	defer s.Close()
	if _, err := ImportPigeonPhoto(db, ring, "bird.png", photoBytes(t, 64, 64)); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportContactPhoto(db, contactID, "loft.png", photoBytes(t, 48, 48)); err != nil {
		t.Fatal(err)
	}
	photos, err := PhotoGallery(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(photos) != 2 {
		t.Fatalf("photos = %d, want 2: %+v", len(photos), photos)
	}
	if photos[0].Kind != GalleryPigeon || photos[0].Ring != ring || photos[0].Name != "Alcance" || photos[0].PhotoID == "" {
		t.Fatalf("first photo = %+v, want pigeon", photos[0])
	}
	if photos[1].Kind != GalleryContact || photos[1].Name != "Equipa Norte" || photos[1].PhotoID == "" {
		t.Fatalf("second photo = %+v, want contact", photos[1])
	}
}

// Limit case: an empty database has no photos and does not error.
func TestPhotoGalleryEmpty(t *testing.T) {
	db, s, _, _ := galleryTestDB(t)
	defer s.Close()
	photos, err := PhotoGallery(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(photos) != 0 {
		t.Fatalf("photos = %+v, want none", photos)
	}
}

// Invalid case: a missing attachment file is skipped instead of appearing as
// a broken slide.
func TestPhotoGallerySkipsMissingFile(t *testing.T) {
	db, s, ring, _ := galleryTestDB(t)
	defer s.Close()
	result, err := ImportPigeonPhoto(db, ring, "bird.png", photoBytes(t, 32, 32))
	if err != nil {
		t.Fatal(err)
	}
	attachment, err := s.GetAttachment(result.Attachment.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := s.AttachmentPath(attachment)
	if path == "" {
		t.Fatal("attachment path is empty")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	photos, err := PhotoGallery(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(photos) != 0 {
		t.Fatalf("photos = %+v, want missing file skipped", photos)
	}
}
