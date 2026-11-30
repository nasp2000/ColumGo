// SPDX-License-Identifier: MIT

package service

import (
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func contactFixture(t *testing.T) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.CreateLoft(store.LoftInput{Name: "Norte"}); err != nil {
		t.Fatal(err)
	}
	return db
}

// Typical case: the service adds, lists, edits and deletes a real contact.
func TestContactServiceTypical(t *testing.T) {
	db := contactFixture(t)
	lofts, err := Lofts(db)
	if err != nil || len(lofts) != 1 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
	created, err := AddContact(db, store.ContactInput{
		Name: "Ana", Entity: "loft", EntityID: lofts[0].ID, Role: "vet", Phone: "111",
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].ID != created.ID {
		t.Fatalf("contacts = %+v, %v", rows, err)
	}
	if err := UpdateContact(db, created.ID, store.ContactInput{
		Name: "Maria", Entity: "loft", EntityID: lofts[0].ID, Role: "owner", Phone: "222",
	}); err != nil {
		t.Fatal(err)
	}
	rows, err = Contacts(db)
	if err != nil || len(rows) != 1 || rows[0].Name != "Maria" || rows[0].Phone != "222" {
		t.Fatalf("edited contacts = %+v, %v", rows, err)
	}
	if err := DeleteContact(db, created.ID); err != nil {
		t.Fatal(err)
	}
	rows, err = Contacts(db)
	if err != nil || len(rows) != 0 {
		t.Fatalf("contacts after delete = %+v, %v", rows, err)
	}
}

// Limit case: an empty address book, a name-only contact and a general contact
// are all valid; the empty loft list keeps the editor usable.
func TestContactServiceLimits(t *testing.T) {
	db := contactFixture(t)
	rows, err := Contacts(db)
	if err != nil || len(rows) != 0 {
		t.Fatalf("empty contacts = %+v, %v", rows, err)
	}
	general, err := AddContact(db, store.ContactInput{Name: "Geral"})
	if err != nil {
		t.Fatal(err)
	}
	if general.Entity != "" || general.Phone != "" {
		t.Fatalf("general contact = %+v", general)
	}
	if err := UpdateContact(db, general.ID, store.ContactInput{Name: "Geral"}); err != nil {
		t.Fatal(err)
	}
	if err := DeleteContact(db, general.ID); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty.sqlite")
	lofts, err := Lofts(empty)
	if err != nil || len(lofts) != 0 {
		t.Fatalf("empty lofts = %+v, %v", lofts, err)
	}
}

// Invalid case: validation, unknown ids and unknown lofts keep their store keys.
func TestContactServiceInvalid(t *testing.T) {
	db := contactFixture(t)
	if key := errorKey(AddContactError(t, db)); key != store.KeyContactNameRequired {
		t.Fatalf("blank name key = %q", key)
	}
	if key := errorKey(UpdateContact(db, "ausente", store.ContactInput{Name: "Ana"})); key != store.KeyContactMissing {
		t.Fatalf("update missing key = %q", key)
	}
	if key := errorKey(DeleteContact(db, "ausente")); key != store.KeyContactMissing {
		t.Fatalf("delete missing key = %q", key)
	}
	lofts, err := Lofts(db)
	if err != nil || len(lofts) != 1 {
		t.Fatalf("lofts = %+v, %v", lofts, err)
	}
	if key := errorKey(AddContactErrorLoft(t, db, lofts[0].ID)); key != store.KeyContactEntityMissing {
		t.Fatalf("unknown loft key = %q", key)
	}
}

func AddContactError(t *testing.T, db string) error {
	t.Helper()
	_, err := AddContact(db, store.ContactInput{Name: " "})
	return err
}

func AddContactErrorLoft(t *testing.T, db, id string) error {
	t.Helper()
	_, err := AddContact(db, store.ContactInput{
		Name: "Ana", Entity: "loft", EntityID: id + "-ausente",
	})
	return err
}
