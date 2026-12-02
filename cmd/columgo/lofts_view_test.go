// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: a loft is added, selected, edited and removed.
func TestLoftsViewTypical(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "lofts.sqlite")
	v := loftsTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.refresh())
	if len(v.rows) != 0 {
		t.Fatalf("initial rows = %+v", v.rows)
	}
	v.Name.SetText("Norte")
	v.Owner.SetText("Ana")
	v.Country.SetText("Portugal")
	waitDone(t, v.save())
	rows, err := service.Lofts(db)
	if err != nil || len(rows) != 1 || rows[0].Owner != "Ana" {
		t.Fatalf("saved rows = %+v, %v", rows, err)
	}
	v.selectedID = rows[0].ID
	v.editSelected()
	if v.Name.Text != "Norte" || v.editingID != rows[0].ID {
		t.Fatalf("edit form = %q, %q", v.Name.Text, v.editingID)
	}
	v.Owner.SetText("Rui")
	waitDone(t, v.save())
	rows, err = service.Lofts(db)
	if err != nil || rows[0].Owner != "Rui" {
		t.Fatalf("edited rows = %+v, %v", rows, err)
	}
	v.selectedID = rows[0].ID
	v.confirmDelete = func(string) bool { return true }
	waitDone(t, v.removeSelected())
	rows, err = service.Lofts(db)
	if err != nil || len(rows) != 0 {
		t.Fatalf("removed rows = %+v, %v", rows, err)
	}
}

// Limit case: cancelling the confirmation keeps the loft; a general loft
// needs only a name.
func TestLoftsViewLimits(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "limits.sqlite")
	v := loftsTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.refresh())
	v.Name.SetText("Sul")
	waitDone(t, v.save())
	v.selectedID = v.rows[0].ID
	v.confirmDelete = func(string) bool { return false }
	waitDone(t, v.removeSelected())
	if rows, err := service.Lofts(db); err != nil || len(rows) != 1 {
		t.Fatalf("cancelled rows = %+v, %v", rows, err)
	}
	if v.Name.Text != "" || v.editingID != "" {
		t.Fatalf("cancelled removal changed the form: %q", v.Name.Text)
	}
}

// Invalid case: a blank name is refused and a loft with a pigeon cannot be
// removed.
func TestLoftsViewInvalid(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "invalid.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Cheio"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7500001"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	v := loftsTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.refresh())
	v.Name.SetText("  ")
	waitDone(t, v.save())
	if v.Message.Text != cat.T(store.KeyLoftNameRequired) {
		t.Fatalf("blank name message = %q", v.Message.Text)
	}
	v.selectedID = loft.ID
	v.confirmDelete = func(string) bool { return true }
	waitDone(t, v.removeSelected())
	if v.Message.Text != cat.T(store.KeyLoftNotEmpty) {
		t.Fatalf("in-use message = %q", v.Message.Text)
	}
	if rows, err := service.Lofts(db); err != nil || len(rows) != 1 {
		t.Fatalf("loft with pigeon disappeared: %+v, %v", rows, err)
	}
}
