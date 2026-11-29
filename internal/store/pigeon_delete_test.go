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
