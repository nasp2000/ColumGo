// SPDX-License-Identifier: MIT

package service

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func pigeonFixture(t *testing.T) (string, store.Loft) {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	loft, err := AddLoft(db, store.LoftInput{Name: "Norte", Owner: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	return db, *loft
}

// Typical case: a manually entered ring and name are stored and listed.
func TestAddPigeonTypical(t *testing.T) {
	db, loft := pigeonFixture(t)
	bird, err := AddPigeon(db, store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2025 0000001", Name: "Novo", Sex: "M",
	})
	if err != nil {
		t.Fatal(err)
	}
	if bird.Ring != "POR 2025 0000001" || bird.Name != "Novo" || bird.Sex != "M" {
		t.Fatalf("bird = %+v", bird)
	}
	rows, err := Pigeons(db, "Novo")
	if err != nil || len(rows) != 1 || rows[0].ID != bird.ID {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
}

// Limit case: the shortest accepted ring and a missing name are valid.
func TestAddPigeonLimit(t *testing.T) {
	db, loft := pigeonFixture(t)
	bird, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "0001"})
	if err != nil {
		t.Fatal(err)
	}
	if bird.Name != "" || bird.Sex != "?" {
		t.Fatalf("bird = %+v", bird)
	}
}

// Invalid case: an empty ring, a duplicate ring and a missing loft are all
// rejected without writing a second bird.
func TestAddPigeonInvalid(t *testing.T) {
	db, loft := pigeonFixture(t)
	if _, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: " "}); err == nil {
		t.Fatal("empty ring accepted")
	}
	if _, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000002"}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000002"}); errorKey(err) != store.KeyRingDuplicate {
		t.Fatalf("duplicate error = %v", err)
	}
	if _, err := AddPigeon(db, store.PigeonInput{LoftID: "ausente", Ring: "POR 2025 0000003"}); errorKey(err) != store.KeyLoftMissing {
		t.Fatalf("loft error = %v", err)
	}
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %d, %v", len(rows), err)
	}
}

// Typical case: editing the visible fields keeps the stored parents.
func TestUpdatePigeonTypical(t *testing.T) {
	db, loft := pigeonFixture(t)
	sire, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 0000010", Name: "Pai"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := AddPigeon(db, store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2025 0000020", Name: "Antes", SireID: sire.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	bird.Name = "Depois"
	bird.Sex = "F"
	updated, err := UpdatePigeon(db, *bird)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "Depois" || updated.Sex != "F" || updated.SireID != sire.ID || updated.Ring != bird.Ring {
		t.Fatalf("updated = %+v", updated)
	}
}

// Limit case: saving an unchanged bird succeeds and keeps the same identity.
func TestUpdatePigeonUnchanged(t *testing.T) {
	db, loft := pigeonFixture(t)
	bird, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000030", Name: "Igual"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := UpdatePigeon(db, *bird)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != bird.ID || updated.Name != "Igual" {
		t.Fatalf("updated = %+v", updated)
	}
}

// Invalid case: an edit cannot reuse another bird's ring or move to an
// unknown loft.
func TestUpdatePigeonInvalid(t *testing.T) {
	db, loft := pigeonFixture(t)
	first, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000040"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000041"})
	if err != nil {
		t.Fatal(err)
	}
	second.Ring = first.Ring
	if _, err := UpdatePigeon(db, *second); errorKey(err) != store.KeyRingDuplicate {
		t.Fatalf("duplicate error = %v", err)
	}
	second.Ring = "POR 2025 0000041"
	second.LoftID = "ausente"
	if _, err := UpdatePigeon(db, *second); errorKey(err) != store.KeyLoftMissing {
		t.Fatalf("loft error = %v", err)
	}
}

// Typical case: archiving changes the stored status without deleting the row.
func TestArchivePigeonTypical(t *testing.T) {
	db, loft := pigeonFixture(t)
	bird, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000050"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ArchivePigeon(db, bird.Ring); err != nil {
		t.Fatal(err)
	}
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 1 || rows[0].Status != "arquivado" {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
}

// Limit case: archiving twice is harmless.
func TestArchivePigeonTwice(t *testing.T) {
	db, loft := pigeonFixture(t)
	bird, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000060"})
	if err != nil {
		t.Fatal(err)
	}
	if err := ArchivePigeon(db, bird.Ring); err != nil {
		t.Fatal(err)
	}
	if err := ArchivePigeon(db, bird.Ring); err != nil {
		t.Fatal(err)
	}
}

// Invalid case: an unknown ring reports the store rejection.
func TestArchivePigeonMissing(t *testing.T) {
	db, _ := pigeonFixture(t)
	if err := ArchivePigeon(db, "POR 2025 9999999"); errorKey(err) != store.KeyPigeonMissing {
		t.Fatalf("error = %v", err)
	}
	if err := ArchivePigeon(db, ""); err == nil {
		t.Fatal("empty ring accepted")
	}
}

// A loft can be created on demand and a missing name is rejected.
func TestAddLoft(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	loft, err := AddLoft(db, store.LoftInput{Name: "Sul", Owner: "Rui"})
	if err != nil || loft.Name != "Sul" || loft.Owner != "Rui" {
		t.Fatalf("loft = %+v, %v", loft, err)
	}
	if _, err := AddLoft(db, store.LoftInput{}); err == nil {
		t.Fatal("empty loft name accepted")
	}
	lofts, err := Lofts(db)
	if err != nil || len(lofts) != 1 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
}

// errorKey must not hide a non-store error.
func TestErrorKeyFallback(t *testing.T) {
	if got := errorKey(errors.New("boom")); got != "" {
		t.Fatalf("errorKey = %q", got)
	}
}

// Typical case: deleting by ring removes the bird. Invalid cases: an unknown
// ring and a parent with offspring are refused with the store keys.
func TestDeletePigeonService(t *testing.T) {
	db, loft := pigeonFixture(t)
	bird, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000070"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := AddPigeon(db, store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2025 0000071", SireID: bird.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := DeletePigeon(db, bird.Ring); errorKey(err) != store.KeyPigeonHasOffspring {
		t.Fatalf("parent delete error = %v", err)
	}
	if err := DeletePigeon(db, "POR 2025 9999999"); errorKey(err) != store.KeyPigeonMissing {
		t.Fatalf("missing delete error = %v", err)
	}
	if err := DeletePigeon(db, child.Ring); err != nil {
		t.Fatal(err)
	}
	if err := DeletePigeon(db, bird.Ring); err != nil {
		t.Fatal(err)
	}
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows after delete = %d, %v", len(rows), err)
	}
}

// Typical case: clearing removes every bird and their files. Invalid case: a
// transfer referencing a bird blocks the clear without losing rows.
func TestDeleteAllPigeonsService(t *testing.T) {
	db, loft := pigeonFixture(t)
	first, err := AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2025 0000080"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := AddPigeon(db, store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2025 0000081", SireID: first.ID,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPigeonPhoto(db, first.Ring, "foto.png", photoBytes(t, 200, 200)); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO transfer (id, pigeon_id, date, kind)
		VALUES ('t1', ?, '2024-01-01', 'venda')`, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAllPigeons(db); errorKey(err) != store.KeyPigeonsInUse {
		t.Fatalf("blocked clear error = %v", err)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`DELETE FROM transfer`); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := DeleteAllPigeons(db); err != nil {
		t.Fatal(err)
	}
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows after clear = %d, %v", len(rows), err)
	}
}
