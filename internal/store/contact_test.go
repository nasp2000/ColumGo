// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"testing"
)

// Typical case: a full edit moves a contact between lofts and a clean delete
// removes only that row.
func TestUpdateDeleteContactTypical(t *testing.T) {
	s, _ := tempDB(t)
	loftA, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	loftB, err := s.CreateLoft(LoftInput{Name: "Sul"})
	if err != nil {
		t.Fatal(err)
	}
	contact, err := s.AddContact(ContactInput{
		Name: "Ana", Entity: "loft", EntityID: loftA.ID, Role: "vet",
		Phone: "111", Email: "ana@example.pt", Address: "Rua A", Notes: "nota",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateContact(contact.ID, ContactInput{
		Name: "  Maria  ", Entity: "loft", EntityID: loftB.ID, Role: "owner",
		Phone: "222", Email: "maria@example.pt", Address: "Rua B", Notes: "nova",
	}); err != nil {
		t.Fatal(err)
	}
	updated, err := s.GetContact(contact.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != contact.ID || updated.Name != "Maria" || updated.EntityID != loftB.ID ||
		updated.Role != "owner" || updated.Phone != "222" || updated.Email != "maria@example.pt" ||
		updated.Address != "Rua B" || updated.Notes != "nova" {
		t.Fatalf("updated contact = %+v", updated)
	}
	old, err := s.Contacts("loft", loftA.ID)
	if err != nil || len(old) != 0 {
		t.Fatalf("old loft contacts = %d, %v", len(old), err)
	}
	newer, err := s.Contacts("loft", loftB.ID)
	if err != nil || len(newer) != 1 || newer[0].ID != contact.ID {
		t.Fatalf("new loft contacts = %+v, %v", newer, err)
	}
	if err := s.DeleteContact(contact.ID); err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 0 {
		t.Fatalf("contacts after delete = %d, %v", len(all), err)
	}
	if _, err := s.GetContact(contact.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("GetContact after delete = %v", err)
	}
	if _, err := s.GetLoft(loftA.ID); err != nil {
		t.Fatalf("loft A was removed: %v", err)
	}
	if _, err := s.GetLoft(loftB.ID); err != nil {
		t.Fatalf("loft B was removed: %v", err)
	}
}

// Boundary case: a name-only general contact is a full replacement of the
// optional fields, duplicate names are allowed and deleting the last row leaves
// the table empty.
func TestUpdateDeleteContactBoundary(t *testing.T) {
	s, _ := tempDB(t)
	first, err := s.AddContact(ContactInput{Name: "João", Phone: "111", Notes: "antigo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateContact(first.ID, ContactInput{Name: "João"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetContact(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Entity != "" || got.EntityID != "" || got.Phone != "" || got.Notes != "" {
		t.Fatalf("name-only update kept old values: %+v", got)
	}
	second, err := s.AddContact(ContactInput{Name: "João"})
	if err != nil {
		t.Fatal(err)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 2 || all[0].Name != "João" || all[1].Name != "João" {
		t.Fatalf("duplicate-name contacts = %+v, %v", all, err)
	}
	seen := map[string]bool{}
	for _, c := range all {
		seen[c.ID] = true
	}
	if !seen[first.ID] || !seen[second.ID] {
		t.Fatalf("duplicate-name ids = %+v", all)
	}
	if err := s.DeleteContact(first.ID); err != nil {
		t.Fatal(err)
	}
	all, err = s.AllContacts()
	if err != nil || len(all) != 1 || all[0].ID != second.ID {
		t.Fatalf("contacts after one delete = %+v, %v", all, err)
	}
	if err := s.DeleteContact(second.ID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.DB().QueryRow(`SELECT count(*) FROM contact`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("contact rows = %d, %v", count, err)
	}
}

// Invalid case: bad names, unknown lofts and unknown ids are keyed errors that
// leave the row untouched; a referenced contact cannot be deleted.
func TestUpdateDeleteContactInvalid(t *testing.T) {
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	contact, err := s.AddContact(ContactInput{Name: "Ana", Entity: "loft", EntityID: loft.ID})
	if err != nil {
		t.Fatal(err)
	}
	if key := errorKey(t, s.UpdateContact(contact.ID, ContactInput{Name: "  "})); key != KeyContactNameRequired {
		t.Fatalf("blank name key = %q", key)
	}
	if key := errorKey(t, s.UpdateContact(contact.ID, ContactInput{
		Name: "Ana", Entity: "loft", EntityID: "ausente",
	})); key != KeyContactEntityMissing {
		t.Fatalf("unknown loft key = %q", key)
	}
	if key := errorKey(t, s.UpdateContact("ausente", ContactInput{Name: "Ana"})); key != KeyContactMissing {
		t.Fatalf("unknown update id key = %q", key)
	}
	if key := errorKey(t, s.DeleteContact("ausente")); key != KeyContactMissing {
		t.Fatalf("unknown delete id key = %q", key)
	}
	unchanged, err := s.GetContact(contact.ID)
	if err != nil || unchanged.Name != "Ana" || unchanged.EntityID != loft.ID {
		t.Fatalf("failed edits changed the contact: %+v, %v", unchanged, err)
	}

	bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 2024 7000705", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	mustExec(t, s, `UPDATE pigeon SET breeder_id = ? WHERE id = ?`, contact.ID, bird.ID)
	if key := errorKey(t, s.DeleteContact(contact.ID)); key != KeyContactInUse {
		t.Fatalf("referenced delete key = %q", key)
	}
	all, err := s.AllContacts()
	if err != nil || len(all) != 1 || all[0].ID != contact.ID {
		t.Fatalf("referenced contact was removed: %+v, %v", all, err)
	}
	if _, err := s.GetPigeon(bird.ID); err != nil {
		t.Fatalf("pigeon was changed: %v", err)
	}
}
