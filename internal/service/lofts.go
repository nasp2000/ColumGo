// SPDX-License-Identifier: MIT

package service

import (
	"github.com/nasp2000/columgo/internal/store"
)

// UpdateLoft replaces the editable fields of an existing loft.
func UpdateLoft(dbPath, id string, in store.LoftInput) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.UpdateLoft(id, in)
}

// DeleteLoft removes an empty loft. The store refuses one that still owns
// pigeons, so no bird loses its home silently.
func DeleteLoft(dbPath, id string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.DeleteLoft(id)
}
