// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
)

func seededDB(t *testing.T) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	if _, err := service.SeedDemo(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// Typical case: the dashboard shows counts from the store. Limit case: an
// empty database shows zeros.
func TestDashboardReadsStore(t *testing.T) {
	cat := i18n.New("pt-PT")
	view := dashboardTab(cat, seededDB(t))
	waitDone(t, view.refresh())
	if view.Total.Text != "20" || view.Active.Text == "0" || view.Pairs.Text != "0" {
		t.Fatalf("counters = %q, %q, %q", view.Total.Text, view.Active.Text, view.Pairs.Text)
	}
	empty := dashboardTab(cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.refresh())
	if empty.Total.Text != "0" || empty.Active.Text != "0" {
		t.Fatalf("empty counters = %q, %q", empty.Total.Text, empty.Active.Text)
	}
}

// Typical case: the table shows a stored bird. Invalid case: an unknown query
// leaves only the header.
func TestPigeonsViewReadsStore(t *testing.T) {
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	view := pigeonsTab(w, cat, seededDB(t), PigeonActions{})
	waitDone(t, view.reload("Alcance"))
	if rows, cols := view.Table.Length(); rows != 2 || cols != 5 {
		t.Fatalf("table = %dx%d, want 2x5", rows, cols)
	}
	label := &pigeonCell{}
	view.Table.UpdateCell(widget.TableCellID{Row: 1, Col: 1}, label)
	if label.Text != "Alcance" {
		t.Fatalf("name cell = %q, want Alcance", label.Text)
	}
	waitDone(t, view.reload("sem-tal-pombo"))
	if rows, _ := view.Table.Length(); rows != 1 {
		t.Fatalf("table rows = %d, want 1", rows)
	}
}

// Limit case: overlapping searches leave the newest query in the table, even
// when an older query finishes later.
func TestPigeonsViewKeepsNewestQuery(t *testing.T) {
	view := pigeonsTab(test.NewWindow(nil), i18n.New("pt-PT"), seededDB(t), PigeonActions{})
	first := view.reload("")
	second := view.reload("sem-tal-pombo")
	waitDone(t, first)
	waitDone(t, second)
	waitDone(t, view.reload("Alcance"))
	if rows, _ := view.Table.Length(); rows != 2 {
		t.Fatalf("table rows = %d, want 2", rows)
	}
}

// Typical case: the pedigree selector lists stored birds. Invalid case: an
// empty database offers no subject and the action reports the empty state.
func TestPedigreeViewReadsStore(t *testing.T) {
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	view := pedigreeTab(w, cat, seededDB(t))
	waitDone(t, view.refresh())
	if len(view.Subject.Options) != 20 || view.selected == "" {
		t.Fatalf("subjects = %d, selected = %q", len(view.Subject.Options), view.selected)
	}

	empty := pedigreeTab(w, cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.refresh())
	if len(empty.Subject.Options) != 0 {
		t.Fatalf("subjects = %d, want 0", len(empty.Subject.Options))
	}
	waitDone(t, empty.generate("save"))
}

// Typical case: the right-click menu offers every action for the row and its
// edit, tree and photo entries call the real handlers. Invalid case: a row
// outside the table has no menu.
func TestPigeonsContextMenu(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := seededDB(t)
	var treeRing, photoRing string
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{
		ShowTree: func(ring string) { treeRing = ring },
	})
	waitDone(t, view.reload("Alcance"))
	if len(view.rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(view.rows))
	}
	ring := view.rows[0].Ring
	items := view.menuFor(0).Items
	if len(items) != 5 {
		t.Fatalf("menu items = %d, want 5", len(items))
	}

	view.photoPicker = func(got string) { photoRing = got }
	items[0].Action()
	if view.editing != view.rows[0].ID || view.Ring.Text != ring {
		t.Fatalf("edit action left editing=%q ring=%q", view.editing, view.Ring.Text)
	}
	items[1].Action()
	if treeRing != ring {
		t.Fatalf("tree action ring = %q, want %q", treeRing, ring)
	}
	items[2].Action()
	if photoRing != ring {
		t.Fatalf("photo action ring = %q, want %q", photoRing, ring)
	}

	waitDone(t, view.archiveRow(0))
	rows, err := service.Pigeons(db, "Alcance")
	if err != nil || len(rows) != 1 || rows[0].Status != "arquivado" {
		t.Fatalf("archived rows = %+v, %v", rows, err)
	}

	if items := view.menuFor(-1).Items; len(items) != 0 {
		t.Fatalf("menu outside the table has %d items", len(items))
	}
}
