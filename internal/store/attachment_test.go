// SPDX-License-Identifier: MIT

package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"
)

func jpegData() []byte { return []byte("fake-jpeg-bytes") }

// Typical case: a photo is stored for a pigeon and a document for a loft,
// both on disk with a hash, and the bird's card points at its own image.
func TestAttachmentAndPhotoRoundTrip(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7000001", Name: "Alcance"})
	if err != nil {
		t.Fatal(err)
	}
	data := jpegData()
	a, err := s.AddPigeonPhoto(bird.ID, AddAttachmentInput{
		OriginalName: "C:\\fotos\\alcance.jpg",
		MIME:         "image/jpeg; charset=binary",
		Data:         data,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantSum := sha256.Sum256(data)
	if a.EntityType != AttachmentPigeon || a.EntityID != bird.ID ||
		a.OriginalName != "alcance.jpg" || a.MIME != "image/jpeg" ||
		a.Size != int64(len(data)) || a.SHA256 != hex.EncodeToString(wantSum[:]) ||
		!strings.HasPrefix(a.Path, "media/") || !strings.HasSuffix(a.Path, ".jpg") ||
		a.CreatedAt.IsZero() {
		t.Fatalf("attachment = %+v", a)
	}
	stored, err := os.ReadFile(s.AttachmentPath(a))
	if err != nil || !bytes.Equal(stored, data) {
		t.Fatalf("stored bytes = %q, %v", stored, err)
	}
	card, err := s.GetPigeon(bird.ID)
	if err != nil || card.PhotoID != a.ID {
		t.Fatalf("photo link = %q, %v", card.PhotoID, err)
	}
	got, err := s.GetAttachment(a.ID)
	if err != nil || got.ID != a.ID || got.SHA256 != a.SHA256 {
		t.Fatalf("GetAttachment = %+v, %v", got, err)
	}
	files, err := s.ListAttachments(AttachmentPigeon, bird.ID)
	if err != nil || len(files) != 1 {
		t.Fatalf("pigeon attachments = %+v, %v", files, err)
	}

	doc, err := s.AddAttachment(AddAttachmentInput{
		EntityType: AttachmentLoft, EntityID: loft.ID,
		OriginalName: "contrato.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.4"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(doc.Path, ".pdf") || doc.MIME != "application/pdf" {
		t.Fatalf("document attachment = %+v", doc)
	}
	loftFiles, err := s.ListAttachments(AttachmentLoft, loft.ID)
	if err != nil || len(loftFiles) != 1 || loftFiles[0].ID != doc.ID {
		t.Fatalf("loft attachments = %+v, %v", loftFiles, err)
	}
}

// Boundary case: a one-byte image, a photo that is cleared, a file that is
// deleted, and empty lists for entities with no files.
func TestAttachmentLimitsAndCleanup(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7000002"})
	if err != nil {
		t.Fatal(err)
	}
	none, err := s.ListAttachments(AttachmentPigeon, bird.ID)
	if err != nil || len(none) != 0 {
		t.Fatalf("empty attachment list = %+v, %v", none, err)
	}

	a, err := s.AddAttachment(AddAttachmentInput{
		EntityType: AttachmentPigeon, EntityID: bird.ID,
		OriginalName: "tiny.png", MIME: "image/png", Data: []byte{0},
	})
	if err != nil || a.Size != 1 {
		t.Fatalf("one-byte attachment = %+v, %v", a, err)
	}
	if err := s.SetPigeonPhoto(bird.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	// A direct write cannot point at a file that is not an attachment.
	if _, err := s.DB().Exec(`UPDATE pigeon SET photo_id = 'ausente' WHERE id = ?`, bird.ID); err == nil {
		t.Fatal("the photo foreign key trigger must reject an unknown attachment")
	}
	card, err := s.GetPigeon(bird.ID)
	if err != nil || card.PhotoID != a.ID {
		t.Fatalf("photo changed = %q, %v", card.PhotoID, err)
	}

	if err := s.ClearPigeonPhoto(bird.ID); err != nil {
		t.Fatal(err)
	}
	file := s.AttachmentPath(a)
	if err := s.DeleteAttachment(a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) {
		t.Fatalf("attachment file still present: %v", err)
	}
	left, err := s.ListAttachments(AttachmentPigeon, bird.ID)
	if err != nil || len(left) != 0 {
		t.Fatalf("attachments after delete = %+v, %v", left, err)
	}
}

// Invalid case: types, owners, names, MIME, size and photo rules all reject
// the write without leaving a file or a database row behind.
func TestAttachmentAndPhotoValidation(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	one, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7000003"})
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7000004"})
	if err != nil {
		t.Fatal(err)
	}
	valid := AddAttachmentInput{
		EntityType: AttachmentPigeon, EntityID: one.ID,
		OriginalName: "foto.jpg", MIME: "image/jpeg", Data: jpegData(),
	}

	badType := valid
	badType.EntityType = "pombo"
	if _, err := s.AddAttachment(badType); errorKey(t, err) != KeyAttachmentTypeInvalid {
		t.Fatal("unknown attachment type must be rejected")
	}
	badEntity := valid
	badEntity.EntityID = "ausente"
	if _, err := s.AddAttachment(badEntity); errorKey(t, err) != KeyAttachmentEntity {
		t.Fatal("unknown owner must be rejected")
	}
	badName := valid
	badName.OriginalName = "  "
	if _, err := s.AddAttachment(badName); errorKey(t, err) != KeyAttachmentName {
		t.Fatal("an empty file name must be rejected")
	}
	badMIME := valid
	badMIME.MIME = "não/tipo"
	if _, err := s.AddAttachment(badMIME); errorKey(t, err) != KeyAttachmentMIME {
		t.Fatal("an invalid MIME type must be rejected")
	}
	empty := valid
	empty.Data = nil
	if _, err := s.AddAttachment(empty); errorKey(t, err) != KeyAttachmentEmpty {
		t.Fatal("an empty file must be rejected")
	}
	large := valid
	large.Data = make([]byte, MaxAttachmentBytes+1)
	if _, err := s.AddAttachment(large); errorKey(t, err) != KeyAttachmentLarge {
		t.Fatal("an oversized file must be rejected")
	}

	photo, err := s.AddAttachment(valid)
	if err != nil {
		t.Fatal(err)
	}
	document, err := s.AddAttachment(AddAttachmentInput{
		EntityType: AttachmentPigeon, EntityID: one.ID,
		OriginalName: "ficha.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.4"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonPhoto(one.ID, document.ID); errorKey(t, err) != KeyPhotoNotImage {
		t.Fatal("a document must not become a photo")
	}
	if err := s.SetPigeonPhoto(two.ID, photo.ID); errorKey(t, err) != KeyPhotoWrongBird {
		t.Fatal("a photo from another bird must be rejected")
	}
	if err := s.SetPigeonPhoto(one.ID, "ausente"); errorKey(t, err) != KeyAttachmentMissing {
		t.Fatal("an unknown attachment must be rejected")
	}
	if err := s.SetPigeonPhoto("ausente", photo.ID); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown pigeon must be rejected")
	}
	if _, err := s.GetAttachment("ausente"); errorKey(t, err) != KeyAttachmentMissing {
		t.Fatal("an unknown attachment lookup must carry the catalogue key")
	}
	if err := s.SetPigeonPhoto(one.ID, photo.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAttachment(photo.ID); errorKey(t, err) != KeyAttachmentInUse {
		t.Fatal("a photo in use must not be deleted")
	}
	if err := s.DeleteAttachment("ausente"); errorKey(t, err) != KeyAttachmentMissing {
		t.Fatal("an unknown attachment must not be deleted")
	}

	var rows int
	if err := s.DB().QueryRow(`SELECT count(*) FROM attachment`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("attachment rows = %d, %v", rows, err)
	}
}
