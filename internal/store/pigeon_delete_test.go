// SPDX-License-Identifier: MIT

package store

import (
	"os"
	"testing"
)

// Typical case: the bird and both files it owns disappear together.
func TestDeletePigeonRemovesBirdAndFiles(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 700001"})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := s.AddPigeonPhoto(bird.ID, AddAttachmentInput{
		OriginalName: "foto.jpg", MIME: "image/jpeg", Data: jpegData(),
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.AddAttachment(AddAttachmentInput{
		EntityType: AttachmentPigeon, EntityID: bird.ID,
		OriginalName: "ficha.pdf", MIME: "application/pdf", Data: []byte("%PDF-1.4"),
	})
	if err != nil {
		t.Fatal(err)
	}
	photoPath := s.AttachmentPath(photo)
	docPath := s.AttachmentPath(doc)

	if err := s.DeletePigeon(bird.ID); err != nil {
		t.Fatal(err)
	}
	var birds, files int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&birds); err != nil || birds != 0 {
		t.Fatalf("pigeon rows = %d, %v", birds, err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM attachment`).Scan(&files); err != nil || files != 0 {
		t.Fatalf("attachment rows = %d, %v", files, err)
	}
	for _, path := range []string{photoPath, docPath} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("file still present at %s: %v", path, err)
		}
	}
}

// Boundary case: a bird without files is removed cleanly and an unknown id
// is rejected by the same API.
func TestDeletePigeonWithoutAttachments(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 700002"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePigeon(bird.ID); err != nil {
		t.Fatal(err)
	}
	var birds int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&birds); err != nil || birds != 0 {
		t.Fatalf("pigeon rows = %d, %v", birds, err)
	}
	if _, _, err := s.PigeonDeleteBlockers(bird.ID); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("a removed pigeon must no longer be found")
	}
}

// Invalid case: parents and birds used by other records are kept, with the
// counts available for a translated message.
func TestDeletePigeonBlocksParentsAndReferences(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 700003"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 700004", SireID: parent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 700005"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO transfer (id, pigeon_id, date, kind)
		VALUES ('t1', ?, '2024-01-01', 'venda')`, used.ID); err != nil {
		t.Fatal(err)
	}

	if children, references, err := s.PigeonDeleteBlockers(parent.ID); err != nil ||
		children != 1 || references != 0 {
		t.Fatalf("parent blockers = %d, %d, %v", children, references, err)
	}
	if err := s.DeletePigeon(parent.ID); errorKey(t, err) != KeyPigeonHasOffspring {
		t.Fatal("a parent with a child must be kept")
	}
	if children, references, err := s.PigeonDeleteBlockers(used.ID); err != nil ||
		children != 0 || references != 1 {
		t.Fatalf("used blockers = %d, %d, %v", children, references, err)
	}
	if err := s.DeletePigeon(used.ID); errorKey(t, err) != KeyPigeonInUse {
		t.Fatal("a pigeon with linked records must be kept")
	}
	if err := s.DeletePigeon("ausente"); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown pigeon must be rejected")
	}

	var birds, transfers int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&birds); err != nil || birds != 3 {
		t.Fatalf("pigeon rows = %d, %v", birds, err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM transfer`).Scan(&transfers); err != nil || transfers != 1 {
		t.Fatalf("transfer rows = %d, %v", transfers, err)
	}
	if child.ID == "" {
		t.Fatal("the child seed is missing")
	}
}

// Typical case: deleting one bird also removes its generated documents and
// attachment files. Boundary case: clearing an empty database succeeds.
func TestDeletePigeonRemovesDocumentsAndClearEmpty(t *testing.T) {
	s, _ := tempDB(t)
	if err := s.DeleteAllPigeons(); err != nil {
		t.Fatalf("clearing an empty database failed: %v", err)
	}
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 700010"})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := s.RecordDocument(DocumentInput{
		Kind: DocumentPedigree, TemplateID: "pedigree-4", EntityID: bird.ID, Data: []byte("%PDF-1.4"),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := s.DocumentPath(doc)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("document file missing before delete: %v", err)
	}
	if err := s.DeletePigeon(bird.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("document file still present: %v", err)
	}
	var docs int
	if err := s.DB().QueryRow(`SELECT count(*) FROM document`).Scan(&docs); err != nil || docs != 0 {
		t.Fatalf("document rows = %d, %v", docs, err)
	}
}

// Typical case: clearing removes parent-linked birds and their files in one
// transaction while keeping the loft. Invalid case: a bird used by another
// record blocks the clear and leaves every bird untouched.
func TestDeleteAllPigeonsTypicalAndBlocked(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 700020", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(PigeonInput{
		LoftID: loft.ID, Ring: "POR 24 700021", SireID: parent.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	photo, err := s.AddPigeonPhoto(parent.ID, AddAttachmentInput{
		OriginalName: "foto.jpg", MIME: "image/jpeg", Data: jpegData(),
	})
	if err != nil {
		t.Fatal(err)
	}
	photoPath := s.AttachmentPath(photo)
	if _, err := s.DB().Exec(`INSERT INTO transfer (id, pigeon_id, date, kind)
		VALUES ('t1', ?, '2024-01-01', 'venda')`, child.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAllPigeons(); errorKey(t, err) != KeyPigeonsInUse {
		t.Fatalf("blocked clear error = %v", err)
	}
	var birds int
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&birds); err != nil || birds != 2 {
		t.Fatalf("blocked clear changed birds: %d, %v", birds, err)
	}
	if _, err := s.DB().Exec(`DELETE FROM transfer`); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteAllPigeons(); err != nil {
		t.Fatal(err)
	}
	if err := s.DB().QueryRow(`SELECT count(*) FROM pigeon`).Scan(&birds); err != nil || birds != 0 {
		t.Fatalf("birds after clear = %d, %v", birds, err)
	}
	var attachments int
	if err := s.DB().QueryRow(`SELECT count(*) FROM attachment`).Scan(&attachments); err != nil || attachments != 0 {
		t.Fatalf("attachments after clear = %d, %v", attachments, err)
	}
	if _, err := os.Stat(photoPath); !os.IsNotExist(err) {
		t.Fatalf("photo file still present: %v", err)
	}
	var lofts int
	if err := s.DB().QueryRow(`SELECT count(*) FROM loft`).Scan(&lofts); err != nil || lofts != 1 {
		t.Fatalf("lofts after clear = %d, %v", lofts, err)
	}
}
