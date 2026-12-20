// SPDX-License-Identifier: MIT

package main

import (
	"path/filepath"
	"strings"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/service"
	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: the seeded contact is shown, and a new contact can be added,
// edited and removed through the buttons on the screen.
func TestContactsViewTypical(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := seededDB(t)
	v := contactsTab(w, cat, db)
	waitDone(t, v.boot)

	rows, err := service.Contacts(db)
	if err != nil || len(rows) != 1 {
		t.Fatalf("seeded contacts = %+v, %v", rows, err)
	}
	if n, cols := v.Table.Length(); n != 2 || cols != 7 {
		t.Fatalf("table = %dx%d, want 2x7", n, cols)
	}
	label := &contactCell{}
	v.Table.UpdateCell(widget.TableCellID{Row: 1, Col: 0}, label)
	if label.Text != rows[0].Name {
		t.Fatalf("seeded row = %q, want %q", label.Text, rows[0].Name)
	}
	if len(v.Loft.Options) != 2 {
		t.Fatalf("loft options = %v", v.Loft.Options)
	}

	v.Name.SetText("Ana")
	v.Team.SetText("Equipa Norte")
	v.Phone.SetText("111")
	v.Loft.SetSelectedIndex(1)
	waitDone(t, v.save())
	rows, err = service.Contacts(db)
	if err != nil || len(rows) != 2 {
		t.Fatalf("contacts after add = %+v, %v", rows, err)
	}
	var added store.Contact
	for _, row := range rows {
		if row.Name == "Ana" {
			added = row
		}
	}
	if added.ID == "" || added.Phone != "111" || added.Team != "Equipa Norte" ||
		added.Entity != "loft" || added.EntityID == "" {
		t.Fatalf("added contact = %+v", added)
	}
	if got := v.Message.Text; got != cat.Tf("contacts.saved", "Ana") {
		t.Fatalf("message = %q", got)
	}

	v.selectedID = added.ID
	v.Buttons["edit"].OnTapped()
	if v.editingID != added.ID || v.Name.Text != "Ana" || v.Loft.SelectedIndex() != 1 {
		t.Fatalf("edit form = %q, %q, %d", v.editingID, v.Name.Text, v.Loft.SelectedIndex())
	}
	v.Role.SetText("vet")
	waitDone(t, v.save())
	rows, err = service.Contacts(db)
	if err != nil || len(rows) != 2 {
		t.Fatalf("contacts after edit = %+v, %v", rows, err)
	}
	for _, row := range rows {
		if row.ID == added.ID && row.Role != "vet" {
			t.Fatalf("edited contact = %+v", row)
		}
	}

	v.selectedID = added.ID
	waitDone(t, v.deleteContact(v.selectedID))
	rows, err = service.Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].ID != v.rows[0].ID {
		t.Fatalf("contacts after remove = %+v, %v", rows, err)
	}
}

// Limit case: an empty address book shows only the header, a general contact
// needs no loft, and edit/remove without a selection explain what to do.
func TestContactsViewLimits(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := filepath.Join(t.TempDir(), "empty.sqlite")
	v := contactsTab(w, cat, db)
	waitDone(t, v.boot)
	if n, _ := v.Table.Length(); n != 1 {
		t.Fatalf("empty table rows = %d, want 1", n)
	}
	if len(v.Loft.Options) != 1 || v.Loft.Options[0] != cat.T("contacts.no.loft") {
		t.Fatalf("empty loft options = %v", v.Loft.Options)
	}
	v.Buttons["edit"].OnTapped()
	if v.Message.Text != cat.T("contacts.select.required") {
		t.Fatalf("edit message = %q", v.Message.Text)
	}
	waitDone(t, v.removeSelected())
	if v.Message.Text != cat.T("contacts.select.required") {
		t.Fatalf("remove message = %q", v.Message.Text)
	}
	v.Name.SetText("Geral")
	waitDone(t, v.save())
	rows, err := service.Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].Entity != "" {
		t.Fatalf("general contact = %+v, %v", rows, err)
	}
}

// Invalid case: a blank name and a referenced contact are rejected with the
// translated store key, and no row is lost.
func TestContactsViewInvalid(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	contact, err := s.AddContact(store.ContactInput{Name: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 1234567", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE pigeon SET breeder_id = ? WHERE id = ?`, contact.ID, bird.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	v := contactsTab(w, cat, db)
	waitDone(t, v.boot)
	v.Name.SetText("  ")
	waitDone(t, v.save())
	if v.Message.Text != cat.T(store.KeyContactNameRequired) {
		t.Fatalf("blank name message = %q", v.Message.Text)
	}
	rows, err := service.Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].Name != "Ana" {
		t.Fatalf("contacts after bad save = %+v, %v", rows, err)
	}
	v.selectedID = contact.ID
	waitDone(t, v.deleteContact(v.selectedID))
	if v.Message.Text != cat.Tf(store.KeyContactInUse, "1") {
		t.Fatalf("in-use message = %q", v.Message.Text)
	}
	rows, err = service.Contacts(db)
	if err != nil || len(rows) != 1 {
		t.Fatalf("referenced contact was removed: %+v, %v", rows, err)
	}
}

// Typical case: a photo imported for the selected contact is stored and shown
// in the photo column. Limit case: no selection asks for one; invalid bytes
// are rejected without losing the contact.
func TestContactsViewPhoto(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := seededDB(t)
	v := contactsTab(w, cat, db)
	waitDone(t, v.boot)
	if len(v.rows) == 0 {
		t.Fatal("seeded contact missing")
	}
	contact := v.rows[0]
	if v.Photo.Image != nil {
		t.Fatal("contact without a photo already shows a preview")
	}
	v.selectedID = contact.ID
	path, data := photoViewFile(t, "equipa.png", 900, 700)
	outcome := waitPhoto(t, v.importPhoto(contact.ID, path, data))
	if outcome.err != nil || outcome.imported == nil {
		t.Fatalf("outcome = %+v", outcome)
	}
	rows, err := service.Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].PhotoID == "" {
		t.Fatalf("contacts after photo = %+v, %v", rows, err)
	}
	label := &contactCell{}
	v.Table.UpdateCell(widget.TableCellID{Row: 1, Col: 6}, label)
	if label.Text != "✓" {
		t.Fatalf("photo cell = %q, want a check mark", label.Text)
	}
	if !strings.Contains(v.Message.Text, "equipa.png") {
		t.Fatalf("message = %q", v.Message.Text)
	}
	if v.Photo.Image == nil {
		t.Fatal("imported photo is not shown beside the form")
	}

	v.selectedID = ""
	v.choosePhoto()
	if v.Message.Text != cat.T("contacts.photo.required") {
		t.Fatalf("no-selection message = %q", v.Message.Text)
	}
	outcome = waitPhoto(t, v.importPhoto(contact.ID, "nao-imagem.txt", []byte("texto")))
	if outcome.err == nil {
		t.Fatal("non-image accepted")
	}
	rows, err = service.Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].PhotoID == "" {
		t.Fatalf("invalid import lost the stored photo: %+v, %v", rows, err)
	}
}

// Typical case: the row context menu carries edit, photo and remove for the
// clicked contact without selecting through the table first. Limit case: no
// row yields no menu.
func TestContactsContextMenu(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := seededDB(t)
	v := contactsTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.boot)
	if len(v.rows) == 0 {
		t.Fatal("seeded contact missing")
	}
	contact := v.rows[0]
	if items := v.menuFor(-1).Items; len(items) != 0 {
		t.Fatalf("out-of-range menu = %+v", items)
	}
	items := v.menuFor(0).Items
	if len(items) != 3 {
		t.Fatalf("menu items = %d, want 3", len(items))
	}
	wantLabels := []string{cat.T("contacts.edit"), cat.T("contacts.photo.import"), cat.T("contacts.remove")}
	for i, want := range wantLabels {
		if items[i].Label != want {
			t.Fatalf("item %d = %q, want %q", i, items[i].Label, want)
		}
	}
	items[0].Action()
	if v.editingID != contact.ID || v.Name.Text != contact.Name {
		t.Fatalf("edit action = %q, %q", v.editingID, v.Name.Text)
	}
	gotPhoto := ""
	v.photoPicker = func(contactID string) { gotPhoto = contactID }
	items[1].Action()
	if gotPhoto != contact.ID {
		t.Fatalf("photo action = %q, want %q", gotPhoto, contact.ID)
	}
	asked := ""
	v.confirmDelete = func(name string) bool { asked = name; return false }
	items[2].Action()
	if asked != contact.Name {
		t.Fatalf("remove confirmation = %q, want %q", asked, contact.Name)
	}
}

// Typical case: cancelling keeps the contact; confirming removes it.
func TestContactsViewRemoveConfirm(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	w := test.NewWindow(nil)
	db := filepath.Join(t.TempDir(), "confirm.sqlite")
	v := contactsTab(w, cat, db)
	waitDone(t, v.boot)
	v.Name.SetText("Rui")
	waitDone(t, v.save())
	if len(v.rows) != 1 {
		t.Fatalf("rows = %d", len(v.rows))
	}
	v.selectedID = v.rows[0].ID

	var asked string
	v.confirmDelete = func(name string) bool { asked = name; return false }
	waitDone(t, v.removeSelected())
	if asked != "Rui" || len(v.rows) != 1 {
		t.Fatalf("cancelled removal asked=%q rows=%d", asked, len(v.rows))
	}
	v.confirmDelete = func(string) bool { return true }
	waitDone(t, v.removeSelected())
	rows, err := service.Contacts(db)
	if err != nil || len(rows) != 0 {
		t.Fatalf("rows after confirm = %+v, %v", rows, err)
	}
}

// Typical case: the search matches name or team. Limit case: no match shows
// only the header; clearing restores every contact.
func TestContactsViewSearch(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "search.sqlite")
	if _, err := service.AddContact(db, store.ContactInput{Name: "Ana", Team: "Norte"}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.AddContact(db, store.ContactInput{Name: "Rui", Team: "Sul"}); err != nil {
		t.Fatal(err)
	}
	v := contactsTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.boot)
	v.Search.SetText("norte")
	v.applyFilter()
	if len(v.rows) != 1 || v.rows[0].Name != "Ana" {
		t.Fatalf("team search = %+v", v.rows)
	}
	v.Search.SetText("sem-resultado")
	v.applyFilter()
	if len(v.rows) != 0 {
		t.Fatalf("empty search = %+v", v.rows)
	}
	v.Search.SetText("")
	v.applyFilter()
	if len(v.rows) != 2 {
		t.Fatalf("cleared search = %+v", v.rows)
	}
}

// Typical case: a stored photo is decoded only when its contact is selected,
// and the preview is cleared when the selection has no photo.
func TestContactsViewPhotoLoadedOnSelection(t *testing.T) {
	test.NewApp()
	cat := i18n.New("pt-PT")
	db := filepath.Join(t.TempDir(), "lazy.sqlite")
	withPhoto, err := service.AddContact(db, store.ContactInput{Name: "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := service.AddContact(db, store.ContactInput{Name: "Rui"})
	if err != nil {
		t.Fatal(err)
	}
	path, data := photoViewFile(t, "ana.png", 400, 300)
	if _, err := service.ImportContactPhoto(db, withPhoto.ID, path, data); err != nil {
		t.Fatal(err)
	}
	v := contactsTab(test.NewWindow(nil), cat, db)
	waitDone(t, v.boot)
	if v.Photo.Image != nil {
		t.Fatal("photo was decoded before any contact was selected")
	}
	v.showPhoto(withPhoto.ID)
	if v.Photo.Image == nil {
		t.Fatal("selected contact with a photo shows no preview")
	}
	v.showPhoto(plain.ID)
	if v.Photo.Image != nil {
		t.Fatal("preview kept the previous contact photo")
	}
}
