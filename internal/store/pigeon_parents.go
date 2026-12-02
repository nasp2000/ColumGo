// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"strings"
)

// SetPigeonParents assigns or clears the parents of an existing bird. An empty
// value clears that link. Both links are validated before anything is written.
func (s *Store) SetPigeonParents(id, sireID, damID string) error {
	found, err := s.exists("pigeon", id)
	if err != nil {
		return err
	}
	if !found {
		return invalid(KeyPigeonMissing, id)
	}
	sireID, damID = strings.TrimSpace(sireID), strings.TrimSpace(damID)
	if err := s.validateParentLinks(id, sireID, damID); err != nil {
		return err
	}
	result, err := s.db.Exec(`UPDATE pigeon SET sire_id=?, dam_id=?,
		sire_origin=CASE WHEN ? = '' THEN sire_origin ELSE NULL END,
		dam_origin=CASE WHEN ? = '' THEN dam_origin ELSE NULL END,
		updated_at=? WHERE id=?`,
		nullableText(sireID), nullableText(damID), sireID, damID, nowStamp(), id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyPigeonMissing, id)
	}
	return nil
}

// validateParentLinks is shared by creation, editing and explicit parent
// assignment, so no write path can introduce a self-parent or an ancestry
// cycle. An empty child ID means a new bird, which cannot yet be an ancestor.
func (s *Store) validateParentLinks(childID, sireID, damID string) error {
	roles := []struct {
		id  string
		key string
		sex string
	}{
		{id: sireID, key: KeyPigeonSireFemale, sex: "F"},
		{id: damID, key: KeyPigeonDamMale, sex: "M"},
	}
	for _, role := range roles {
		if role.id == "" {
			continue
		}
		label, found, err := s.parentLabel(role.id)
		if err != nil {
			return err
		}
		if !found {
			return invalid(KeyPigeonMissing, role.id)
		}
		if childID != "" && role.id == childID {
			return invalid(KeyPigeonParentSelf, label)
		}
		// Imported pedigrees often leave the parent sex unknown; only a
		// known contradiction is refused, never a missing value.
		sex, err := s.pigeonSex(role.id)
		if err != nil {
			return err
		}
		if sex == role.sex {
			return invalid(role.key, label)
		}
	}
	if childID == "" {
		return nil
	}
	for _, parentID := range []string{sireID, damID} {
		if parentID == "" {
			continue
		}
		cycle, err := s.parentsReach(childID, parentID)
		if err != nil {
			return err
		}
		if cycle {
			label, _, err := s.parentLabel(parentID)
			if err != nil {
				return err
			}
			return invalid(KeyPigeonParentCycle, label)
		}
	}
	return nil
}

// pigeonSex reads the stored sex so a sire cannot be a female and a dam
// cannot be a male. An unknown sex is allowed.
func (s *Store) pigeonSex(id string) (string, error) {
	var sex sql.NullString
	err := s.db.QueryRow(`SELECT sex FROM pigeon WHERE id = ?`, id).Scan(&sex)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return sex.String, nil
}

// parentLabel returns the readable ring of a bird, falling back to its id.
func (s *Store) parentLabel(id string) (string, bool, error) {
	var ringColumn, numberColumn sql.NullString
	err := s.db.QueryRow(`SELECT ring, ring_number FROM pigeon WHERE id = ?`, id).
		Scan(&ringColumn, &numberColumn)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if ringColumn.Valid && ringColumn.String != "" {
		return ringColumn.String, true, nil
	}
	if numberColumn.Valid && numberColumn.String != "" {
		return numberColumn.String, true, nil
	}
	return id, true, nil
}

// parentsReach walks upwards from a proposed parent looking for the child.
// The visited set bounds the walk even if older rows already hold a cycle.
func (s *Store) parentsReach(childID, parentID string) (bool, error) {
	seen := map[string]bool{childID: true}
	queue := []string{parentID}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		if id == childID {
			return true, nil
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		var sire, dam sql.NullString
		err := s.db.QueryRow(`SELECT sire_id, dam_id FROM pigeon WHERE id = ?`, id).
			Scan(&sire, &dam)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return false, err
		}
		if sire.Valid && sire.String != "" {
			queue = append(queue, sire.String)
		}
		if dam.Valid && dam.String != "" {
			queue = append(queue, dam.String)
		}
	}
	return false, nil
}
