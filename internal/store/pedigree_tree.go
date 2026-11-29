// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"sort"
	"strconv"
)

// DefaultTreeGenerations is the depth used when no limit is supplied.
const DefaultTreeGenerations = 4

// PedigreeEntry is one relative found while walking a family tree.
type PedigreeEntry struct {
	Generation int
	ID         string
	Ring       string
	Name       string
	Sex        string
}

// Ancestors returns the known parents, grandparents and so on of a bird, one
// level at a time. A branch stops at a missing row, and a visited set bounds
// the walk if older data already holds a cycle.
func (s *Store) Ancestors(id string, generations int) ([]PedigreeEntry, error) {
	if err := s.checkTreeRequest(id, generations); err != nil {
		return nil, err
	}
	seen := map[string]bool{id: true}
	frontier := []string{id}
	out := []PedigreeEntry{}
	for level := 1; level <= generations && len(frontier) > 0; level++ {
		next := []string{}
		for _, current := range frontier {
			var sire, dam sql.NullString
			err := s.db.QueryRow(`SELECT sire_id, dam_id FROM pigeon WHERE id = ?`, current).
				Scan(&sire, &dam)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return nil, err
			}
			for _, parentID := range []string{sire.String, dam.String} {
				if parentID == "" || seen[parentID] {
					continue
				}
				entry, found, err := s.treeEntry(parentID)
				if err != nil {
					return nil, err
				}
				if !found {
					continue
				}
				seen[parentID] = true
				entry.Generation = level
				next = append(next, parentID)
				out = append(out, entry)
			}
		}
		frontier = next
	}
	sortTree(out)
	return out, nil
}

// Descendants returns the children, grandchildren and so on of a bird. The
// same limit, visited set and ordering rules apply as for Ancestors.
func (s *Store) Descendants(id string, generations int) ([]PedigreeEntry, error) {
	if err := s.checkTreeRequest(id, generations); err != nil {
		return nil, err
	}
	seen := map[string]bool{id: true}
	frontier := []string{id}
	out := []PedigreeEntry{}
	for level := 1; level <= generations && len(frontier) > 0; level++ {
		next := []string{}
		for _, current := range frontier {
			rows, err := s.db.Query(`SELECT id, COALESCE(ring, COALESCE(ring_number, '')),
				COALESCE(name, ''), COALESCE(sex, '') FROM pigeon
				WHERE sire_id = ? OR dam_id = ? ORDER BY id`, current, current)
			if err != nil {
				return nil, err
			}
			for rows.Next() {
				var entry PedigreeEntry
				if err := rows.Scan(&entry.ID, &entry.Ring, &entry.Name, &entry.Sex); err != nil {
					rows.Close()
					return nil, err
				}
				if seen[entry.ID] {
					continue
				}
				seen[entry.ID] = true
				entry.Generation = level
				next = append(next, entry.ID)
				out = append(out, entry)
			}
			if err := rows.Err(); err != nil {
				rows.Close()
				return nil, err
			}
			if err := rows.Close(); err != nil {
				return nil, err
			}
		}
		frontier = next
	}
	sortTree(out)
	return out, nil
}

func (s *Store) checkTreeRequest(id string, generations int) error {
	if generations < 3 || generations > 6 {
		return invalid(KeyGenerationsInvalid, strconv.Itoa(generations))
	}
	found, err := s.exists("pigeon", id)
	if err != nil {
		return err
	}
	if !found {
		return invalid(KeyPigeonMissing, id)
	}
	return nil
}

func (s *Store) treeEntry(id string) (PedigreeEntry, bool, error) {
	var entry PedigreeEntry
	err := s.db.QueryRow(`SELECT id, COALESCE(ring, COALESCE(ring_number, '')),
		COALESCE(name, ''), COALESCE(sex, '') FROM pigeon WHERE id = ?`, id).
		Scan(&entry.ID, &entry.Ring, &entry.Name, &entry.Sex)
	if errors.Is(err, sql.ErrNoRows) {
		return PedigreeEntry{}, false, nil
	}
	if err != nil {
		return PedigreeEntry{}, false, err
	}
	return entry, true, nil
}

func sortTree(entries []PedigreeEntry) {
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Generation != entries[j].Generation {
			return entries[i].Generation < entries[j].Generation
		}
		if entries[i].Ring != entries[j].Ring {
			return entries[i].Ring < entries[j].Ring
		}
		return entries[i].ID < entries[j].ID
	})
}
