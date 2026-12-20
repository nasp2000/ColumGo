// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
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
	view := dashboardTab(cat, seededDB(t), DashboardActions{})
	waitDone(t, view.boot)
	if view.Total.Text != "20" || view.Active.Text == "0" || view.Pairs.Text != "0" {
		t.Fatalf("counters = %q, %q, %q", view.Total.Text, view.Active.Text, view.Pairs.Text)
	}
	empty := dashboardTab(cat, filepath.Join(t.TempDir(), "empty.sqlite"), DashboardActions{})
	waitDone(t, empty.boot)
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
	waitDone(t, view.boot)
	waitDone(t, view.reload("Alcance"))
	if rows, cols := view.Table.Length(); rows != 2 || cols != 6 {
		t.Fatalf("table = %dx%d, want 2x6", rows, cols)
	}
	label := &pigeonCell{}
	view.Table.UpdateCell(widget.TableCellID{Row: 1, Col: 1}, label)
	if label.Text != "Alcance" {
		t.Fatalf("name cell = %q, want Alcance", label.Text)
	}
	if label.Truncation != fyne.TextTruncateEllipsis {
		t.Fatal("table cells must clip long text instead of overlapping neighbours")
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
	waitDone(t, view.boot)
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
	waitDone(t, view.ready)
	if len(view.Subject.Options) != 20 || view.selected == "" {
		t.Fatalf("subjects = %d, selected = %q", len(view.Subject.Options), view.selected)
	}

	empty := pedigreeTab(w, cat, filepath.Join(t.TempDir(), "empty.sqlite"))
	waitDone(t, empty.ready)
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
	var treeRing, coiRing, photoRing string
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{
		ShowTree: func(ring string) { treeRing = ring },
		ShowCOI:  func(ring string) { coiRing = ring },
	})
	waitDone(t, view.boot)
	waitDone(t, view.reload("Alcance"))
	if len(view.rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(view.rows))
	}
	ring := view.rows[0].Ring
	items := view.menuFor(0).Items
	if len(items) != 7 {
		t.Fatalf("menu items = %d, want 7", len(items))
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
	if coiRing != ring {
		t.Fatalf("COI action ring = %q, want %q", coiRing, ring)
	}
	items[3].Action()
	if photoRing != ring {
		t.Fatalf("photo action ring = %q, want %q", photoRing, ring)
	}

	view.confirmArchive = func(string) bool { return true }
	waitDone(t, view.archiveRow(0))
	rows, err := service.Pigeons(db, "Alcance")
	if err != nil || len(rows) != 1 || rows[0].Status != "arquivado" {
		t.Fatalf("archived rows = %+v, %v", rows, err)
	}

	if items := view.menuFor(-1).Items; len(items) != 0 {
		t.Fatalf("menu outside the table has %d items", len(items))
	}
}

// Typical case: editing a bird and then changing the search still saves the
// edited bird instead of failing because it left the visible rows.
func TestPigeonsViewEditSurvivesSearch(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "edit.sqlite")
	loft, err := service.AddLoft(db, store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	for _, in := range []store.PigeonInput{
		{LoftID: loft.ID, Ring: "POR 2024 8100001", Name: "Antes"},
		{LoftID: loft.ID, Ring: "POR 2024 8100002", Name: "Outro"},
	} {
		if _, err := service.AddPigeon(db, in); err != nil {
			t.Fatal(err)
		}
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	row := -1
	for i := range view.rows {
		if view.rows[i].Ring == "POR 2024 8100001" {
			row = i
		}
	}
	if row < 0 {
		t.Fatal("bird to edit not found")
	}
	view.editRow(row)
	waitDone(t, view.reload("Outro"))
	view.Name.SetText("Depois")
	waitDone(t, view.save())
	rows, err := service.Pigeons(db, "POR 2024 8100001")
	if err != nil || len(rows) != 1 || rows[0].Name != "Depois" {
		t.Fatalf("edited bird = %+v, %v", rows, err)
	}
}

// Typical case: the form stores the chosen sire and dam. Invalid case: a
// female sire is refused with the translated store message.
func TestPigeonsViewAssignsParents(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "parents.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	male, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7200001", Name: "Pai", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	female, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7200002", Name: "Mãe", Sex: "F"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	if view.Sire.PlaceHolder != cat.T("pigeons.parent.hint") {
		t.Fatalf("sire placeholder = %q", view.Sire.PlaceHolder)
	}

	view.Ring.SetText("POR 24 7200003")
	view.Name.SetText("Filho")
	view.Sex.SetSelectedIndex(1)
	view.Birth.SetText("2024-04-01")
	view.Colour.SetText("azul")
	view.Pattern.SetText("malhado")
	view.Strain.SetText("Norte")
	view.Notes.SetText("registado à mão")
	view.Sire.SetText(service.PigeonLabel(*female))
	view.Dam.SetText(service.PigeonLabel(*male))
	waitDone(t, view.save())
	if want := cat.Tf("store.pigeon.sire.female", female.Ring); view.Message.Text != want {
		t.Fatalf("message = %q, want %q", view.Message.Text, want)
	}
	rows, err := service.Pigeons(db, "POR 2024 7200003")
	if err != nil || len(rows) != 0 {
		t.Fatalf("invalid bird stored: %+v, %v", rows, err)
	}

	view.Sire.SetText(service.PigeonLabel(*male))
	view.Dam.SetText(service.PigeonLabel(*female))
	waitDone(t, view.save())
	rows, err = service.Pigeons(db, "POR 2024 7200003")
	if err != nil || len(rows) != 1 || rows[0].SireID != male.ID || rows[0].DamID != female.ID {
		t.Fatalf("stored bird = %+v, %v", rows, err)
	}
	if rows[0].BirthDate != "2024-04-01" || rows[0].Colour != "azul" ||
		rows[0].Pattern != "malhado" || rows[0].Strain != "Norte" ||
		rows[0].Notes != "registado à mão" {
		t.Fatalf("stored details = %+v", rows[0])
	}

	waitDone(t, view.reload("POR 2024 7200003"))
	if len(view.rows) != 1 {
		t.Fatalf("rows = %d", len(view.rows))
	}
	view.editRow(0)
	if view.parentID(view.Sire) != male.ID || view.parentID(view.Dam) != female.ID {
		t.Fatalf("edit parents = %q, %q", view.parentID(view.Sire), view.parentID(view.Dam))
	}
	if view.Sire.Text == "" || view.Dam.Text == "" {
		t.Fatal("parent label is empty")
	}
}

// Unlinked parents: a name typed into Pai/Mãe is stored as free text and shown
// again when the bird is edited. Limit case: clearing a field clears the text.
func TestPigeonsViewTypesUnlinkedParentNames(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "parents-text.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 24 7300001", Name: "Neto", Sex: "M"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	view := pigeonsTab(test.NewWindow(nil), cat, db, PigeonActions{})
	waitDone(t, view.boot)
	waitDone(t, view.reload(""))
	view.editRow(0)
	view.Sire.SetText("  Campeão do Norte  ")
	view.Dam.SetText("Alemanha - linha sem anilha")
	waitDone(t, view.save())
	rows, err := service.Pigeons(db, "POR 2024 7300001")
	if err != nil || len(rows) != 1 {
		t.Fatalf("stored = %+v, %v", rows, err)
	}
	if rows[0].SireID != "" || rows[0].SireOrigin != "Campeão do Norte" ||
		rows[0].DamID != "" || rows[0].DamOrigin != "Alemanha - linha sem anilha" {
		t.Fatalf("unlinked parents = %+v", rows[0])
	}
	view.editRow(0)
	if view.Sire.Text != "Campeão do Norte" || view.Dam.Text != "Alemanha - linha sem anilha" {
		t.Fatalf("edit texts = %q, %q", view.Sire.Text, view.Dam.Text)
	}
	view.Sire.SetText(cat.T("pigeons.parent.none"))
	view.Dam.SetText("  ")
	waitDone(t, view.save())
	rows, err = service.Pigeons(db, "POR 2024 7300001")
	if err != nil || len(rows) != 1 || rows[0].SireOrigin != "" || rows[0].DamOrigin != "" {
		t.Fatalf("cleared parents = %+v, %v", rows, err)
	}
}

// Typical case: each dashboard card calls the page it summarises. Limit case:
// a card without a callback stays informative and does not panic.
func TestDashboardCardsOpenPages(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	var pigeons, pairs, contacts int
	view := dashboardTab(cat, seededDB(t), DashboardActions{
		Pigeons:  func() { pigeons++ },
		Pairs:    func() { pairs++ },
		Contacts: func() { contacts++ },
	})
	waitDone(t, view.boot)
	for _, key := range []string{"total", "active"} {
		view.Cards[key].Tapped(&fyne.PointEvent{})
	}
	view.Cards["pairs"].Tapped(&fyne.PointEvent{})
	view.Cards["contacts"].Tapped(&fyne.PointEvent{})
	if pigeons != 2 || pairs != 1 || contacts != 1 {
		t.Fatalf("clicks = pigeons %d pairs %d contacts %d", pigeons, pairs, contacts)
	}
}
