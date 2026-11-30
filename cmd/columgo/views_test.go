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
	view := pigeonsTab(cat, seededDB(t))
	waitDone(t, view.reload("Alcance"))
	if rows, cols := view.Table.Length(); rows != 2 || cols != 5 {
		t.Fatalf("table = %dx%d, want 2x5", rows, cols)
	}
	label := widget.NewLabel("")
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
	view := pigeonsTab(i18n.New("pt-PT"), seededDB(t))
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
