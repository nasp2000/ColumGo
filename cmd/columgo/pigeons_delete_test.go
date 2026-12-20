// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: cancelling keeps the bird, confirming removes it. Invalid
// case: a row outside the table explains that a bird must be selected.
func TestPigeonsViewDeleteConfirm(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "delete.sqlite")
	loft, err := service.AddLoft(db, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	target, err := service.AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 8200001", Name: "Alvo"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 8200002", Name: "Outro"}); err != nil {
		t.Fatal(err)
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	row := -1
	for i := range view.rows {
		if view.rows[i].ID == target.ID {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("target row not found")
	}
	label := service.PigeonLabel(*target)
	asked := ""
	view.confirmDelete = func(got string) bool { asked = got; return false }
	waitDone(t, view.deleteRow(row))
	if asked != label || len(view.rows) != 2 {
		t.Fatalf("cancelled delete asked=%q rows=%d", asked, len(view.rows))
	}

	view.confirmDelete = func(string) bool { return true }
	waitDone(t, view.deleteRow(row))
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) != 1 || rows[0].ID == target.ID {
		t.Fatalf("rows after delete = %+v, %v", rows, err)
	}
	if view.Message.Text != cat.Tf("pigeons.deleted", target.Ring) {
		t.Fatalf("message = %q", view.Message.Text)
	}

	waitDone(t, view.deleteRow(-1))
	if view.Message.Text != cat.T("pigeons.select.required") {
		t.Fatalf("no-selection message = %q", view.Message.Text)
	}
}

// Invalid case: a parent bird and a referenced bird are kept with the
// translated store explanation.
func TestPigeonsViewDeleteBlocked(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "blocked.sqlite")
	loft, err := service.AddLoft(db, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := service.AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 8300001", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddPigeon(db, store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2024 8300002", SireID: parent.ID,
	}); err != nil {
		t.Fatal(err)
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	row := -1
	for i := range view.rows {
		if view.rows[i].ID == parent.ID {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("parent row not found")
	}
	view.confirmDelete = func(string) bool { return true }
	waitDone(t, view.deleteRow(row))
	if view.Message.Text != cat.Tf(store.KeyPigeonHasOffspring, "1") {
		t.Fatalf("blocked message = %q", view.Message.Text)
	}
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) != 2 {
		t.Fatalf("birds after blocked delete = %d, %v", len(rows), err)
	}
}

// Typical case: cancelling either confirmation keeps every bird; confirming
// both writes a backup first and then removes all birds, including the parent
// links between them.
func TestPigeonsViewClearList(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "clear.sqlite")
	loft, err := service.AddLoft(db, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	parent, err := service.AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 8400001", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddPigeon(db, store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2024 8400002", SireID: parent.ID,
	}); err != nil {
		t.Fatal(err)
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	asked := 0
	deleteAsked := 0
	view.confirmClearBackup = func(count int) bool { asked = count; return false }
	view.confirmClearDelete = func(int, string) bool { deleteAsked++; return true }
	waitDone(t, view.clearAll())
	if asked != 2 || deleteAsked != 0 || len(view.rows) != 2 {
		t.Fatalf("cancelled backup asked=%d delete=%d rows=%d", asked, deleteAsked, len(view.rows))
	}
	backups, err := filepath.Glob(filepath.Join(filepath.Dir(db), "backups", "*.zip"))
	if err != nil || len(backups) != 0 {
		t.Fatalf("backup created after cancel: %v, %v", backups, err)
	}

	var backupPath string
	view.confirmClearBackup = func(count int) bool { asked = count; return true }
	view.confirmClearDelete = func(count int, backup string) bool {
		deleteAsked++
		if count != 2 || backup == "" {
			t.Errorf("delete confirm count=%d backup=%q", count, backup)
		}
		backupPath = backup
		return false
	}
	waitDone(t, view.clearAll())
	if asked != 2 || deleteAsked != 1 || len(view.rows) != 2 {
		t.Fatalf("cancelled delete asked=%d delete=%d rows=%d", asked, deleteAsked, len(view.rows))
	}
	if filepath.Clean(filepath.Dir(backupPath)) != filepath.Join(filepath.Dir(db), "backups") ||
		!strings.HasPrefix(filepath.Base(backupPath), "before-clear-") {
		t.Fatalf("backup path = %q", backupPath)
	}
	if _, err := os.Stat(backupPath); err != nil {
		t.Fatalf("backup missing: %v", err)
	}

	view.confirmClearBackup = func(count int) bool { asked = count; return true }
	view.confirmClearDelete = func(count int, backup string) bool {
		deleteAsked++
		return count == 2 && backup != ""
	}
	waitDone(t, view.clearAll())
	if asked != 2 {
		t.Fatalf("confirm count = %d, want 2", asked)
	}
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows after clear = %d, %v", len(rows), err)
	}
	if view.Message.Text != cat.Tf("pigeons.cleared", 2) {
		t.Fatalf("message = %q", view.Message.Text)
	}
}

// Invalid case: a failing backup stops the clear before the deletion
// confirmation and leaves every bird untouched.
func TestPigeonsViewClearBackupFailure(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "clear.sqlite")
	loft, err := service.AddLoft(db, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 8400010"}); err != nil {
		t.Fatal(err)
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	view.confirmClearBackup = func(int) bool { return true }
	deleteAsked := 0
	view.confirmClearDelete = func(int, string) bool { deleteAsked++; return true }
	view.backupForClear = func(string) (string, error) { return "", errors.New("disco cheio") }
	waitDone(t, view.clearAll())
	if deleteAsked != 0 {
		t.Fatalf("deletion confirmation asked %d times after backup failure", deleteAsked)
	}
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) != 1 {
		t.Fatalf("birds after failed backup = %d, %v", len(rows), err)
	}
}

// Limit case: an empty database explains there is nothing to remove; a bird
// referenced by a transfer blocks the clear and leaves every row intact.
func TestPigeonsViewClearLimits(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")

	empty := pigeonsTab(test.NewWindow(nil), cat, filepath.Join(t.TempDir(), "empty.sqlite"), PigeonActions{})
	waitDone(t, empty.boot)
	waitDone(t, empty.reload(""))
	empty.confirmClearBackup = func(int) bool { t.Fatal("empty clear asked for backup"); return false }
	waitDone(t, empty.clearAll())
	if empty.Message.Text != cat.T("pigeons.clear.empty") {
		t.Fatalf("empty message = %q", empty.Message.Text)
	}

	db := filepath.Join(t.TempDir(), "used.sqlite")
	loft, err := service.AddLoft(db, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := service.AddPigeon(db, store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 8500001"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO transfer (id, pigeon_id, date, kind)
		VALUES ('t1', ?, '2024-01-01', 'venda')`, bird.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	view.confirmClearBackup = func(int) bool { return true }
	view.confirmClearDelete = func(int, string) bool { return true }
	waitDone(t, view.clearAll())
	if view.Message.Text != cat.Tf(store.KeyPigeonsInUse, "1") {
		t.Fatalf("blocked clear message = %q", view.Message.Text)
	}
	rows, err := service.Pigeons(db, "")
	if err != nil || len(rows) != 1 {
		t.Fatalf("birds after blocked clear = %d, %v", len(rows), err)
	}
}
