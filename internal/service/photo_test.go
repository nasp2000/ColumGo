// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nasp2000/columgo/internal/core/photo"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

func photoFixture(t *testing.T) (string, string, string) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2022 1111111", Name: "Pai", Sex: "M",
	})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2024 1234567", Name: "Alcance", Sex: "F", SireID: parent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return db, child.Ring, parent.Ring
}

func photoBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 251), G: uint8(y % 239), B: uint8((x + y) % 223), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x % 251), G: 128, B: uint8(y % 239), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Typical case: a large PNG is resized to the golden side, compressed and
// linked to the pigeon named by its ring.
func TestImportPigeonPhotoTypical(t *testing.T) {
	db, ring, _ := photoFixture(t)
	input := photoBytes(t, 1200, 800)
	result, err := ImportPigeonPhoto(db, ring, "foto.png", input)
	if err != nil {
		t.Fatal(err)
	}
	if result.Width != photo.TargetSide || result.Height != photo.TargetSide {
		t.Fatalf("stored size = %dx%d, want %d", result.Width, result.Height, photo.TargetSide)
	}
	if result.OutputBytes >= result.InputBytes {
		t.Fatalf("stored bytes = %d, input = %d; no reduction", result.OutputBytes, result.InputBytes)
	}
	if result.Attachment.MIME != "image/jpeg" || result.Attachment.Size != int64(result.OutputBytes) {
		t.Fatalf("attachment = %+v", result.Attachment)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil || bird.PhotoID != result.Attachment.ID {
		t.Fatalf("bird photo = %q, want %q, err %v", bird.PhotoID, result.Attachment.ID, err)
	}
	stored := PhotoImage(s, bird.PhotoID)
	if stored == nil || stored.Bounds().Dx() != photo.TargetSide {
		t.Fatalf("stored image = %v", stored)
	}
}

// Limit case: a 1x1 image is kept at its size, an exact-target image is
// accepted and a JPEG input decodes and re-encodes through the same path.
func TestImportPigeonPhotoLimits(t *testing.T) {
	db, ring, _ := photoFixture(t)
	tiny, err := ImportPigeonPhoto(db, ring, "tiny.png", photoBytes(t, 1, 1))
	if err != nil || tiny.Width != 1 || tiny.Height != 1 {
		t.Fatalf("tiny photo = %+v, %v", tiny, err)
	}
	exact, err := ImportPigeonPhoto(db, ring, "exact.png", photoBytes(t, photo.TargetSide, photo.TargetSide))
	if err != nil || exact.Width != photo.TargetSide || exact.Height != photo.TargetSide {
		t.Fatalf("exact photo = %+v, %v", exact, err)
	}
	if _, err := ImportPigeonPhoto(db, ring, "foto.jpg", jpegBytes(t, 640, 480)); err != nil {
		t.Fatalf("jpeg input: %v", err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.AllContacts(); err != nil {
		t.Fatalf("store still usable: %v", err)
	}
}

// Invalid case: non-image bytes, oversized and empty inputs, missing names
// and unknown rings keep the existing neutral store keys.
func TestImportPigeonPhotoInvalid(t *testing.T) {
	db, ring, _ := photoFixture(t)
	cases := []struct {
		name string
		ring string
		file string
		data []byte
		key  string
	}{
		{"non-image", ring, "foto.png", []byte("this is not an image"), store.KeyPhotoNotImage},
		{"too-large", ring, "foto.png", make([]byte, store.MaxAttachmentBytes+1), store.KeyAttachmentLarge},
		{"empty", ring, "foto.png", []byte{}, store.KeyAttachmentEmpty},
		{"missing name", ring, "", photoBytes(t, 8, 8), store.KeyAttachmentName},
		{"unknown ring", "POR 2024 0000000", "foto.png", photoBytes(t, 8, 8), store.KeyPigeonMissing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if key := errorKey(importError(t, db, tc.ring, tc.file, tc.data)); key != tc.key {
				t.Fatalf("error key = %q, want %q", key, tc.key)
			}
		})
	}
}

func importError(t *testing.T, db, ring, name string, data []byte) error {
	t.Helper()
	_, err := ImportPigeonPhoto(db, ring, name, data)
	return err
}

// Typical case: both the subject and its sire reach doc.Individual.Photo from
// their stored attachments, and the resulting PDF stays A4.
func TestPedigreeDataCarriesPhotos(t *testing.T) {
	db, ring, sireRing := photoFixture(t)
	if _, err := ImportPigeonPhoto(db, ring, "alcance.png", photoBytes(t, 900, 1200)); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPigeonPhoto(db, sireRing, "pai.png", jpegBytes(t, 800, 600)); err != nil {
		t.Fatal(err)
	}
	input, err := PedigreeData(db, ring, "Pedigree", 4)
	if err != nil {
		t.Fatal(err)
	}
	if input.Tree.Self.Photo == nil || input.Tree.Sire == nil || input.Tree.Sire.Self.Photo == nil {
		t.Fatalf("tree photos = %v, %v", input.Tree.Self.Photo, input.Tree.Sire)
	}
	if got := input.Tree.Self.Photo.Bounds().Dx(); got != photo.TargetSide {
		t.Fatalf("subject photo width = %d, want %d", got, photo.TargetSide)
	}
	pdf, err := doc.RenderPDF(doc.Pedigree(*input))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pdf), "/MediaBox [ 0 0 595.00 842.00 ]") {
		t.Fatal("pedigree with photos is not A4")
	}
}
