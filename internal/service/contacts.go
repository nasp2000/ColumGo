// SPDX-License-Identifier: MIT

package service

import "github.com/nasp2000/columgo/internal/store"

// Contacts returns every stored contact, general and loft-bound.
func Contacts(dbPath string) ([]store.Contact, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.AllContacts()
}

// Lofts returns the lofts offered by the contact editor.
func Lofts(dbPath string) ([]store.Loft, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.ListLofts()
}

// AddContact stores a new contact and returns the saved row.
func AddContact(dbPath string, in store.ContactInput) (*store.Contact, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.AddContact(in)
}

// UpdateContact replaces the editable fields of an existing contact.
func UpdateContact(dbPath, id string, in store.ContactInput) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.UpdateContact(id, in)
}

// DeleteContact removes an unreferenced contact.
func DeleteContact(dbPath, id string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.DeleteContact(id)
}
