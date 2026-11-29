// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"sort"
)

// CommonAncestor is a bird reachable going up from both sides of a comparison.
// The two generation fields give the distance from each bird, so the same
// ancestor can be a parent of one and a grandparent of the other.
type CommonAncestor struct {
	GenerationA int
	GenerationB int
	ID          string
	Ring        string
	Name        string
	Sex         string
}

// CommonAncestors returns the ancestors shared by idA and idB within the
// generation limit, ordered by distance from A, distance from B, ring and id.
// A missing parent row ends that branch; a visited set on each side stops old
// data that already holds a cycle instead of looping for ever.
func (s *Store) CommonAncestors(idA, idB string, generations int) ([]CommonAncestor, error) {
	if err := s.checkTreeRequest(idA, generations); err != nil {
		return nil, err
	}
	if err := s.checkTreeRequest(idB, generations); err != nil {
		return nil, err
	}
	fromA, err := s.ancestorLevels(idA, generations)
	if err != nil {
		return nil, err
	}
	fromB, err := s.ancestorLevels(idB, generations)
	if err != nil {
		return nil, err
	}

	out := []CommonAncestor{}
	for id, levelA := range fromA {
		levelB, shared := fromB[id]
		if !shared {
			continue
		}
		entry, found, err := s.treeEntry(id)
		if err != nil {
			return nil, err
		}
		if !found {
			continue
		}
		out = append(out, CommonAncestor{
			GenerationA: levelA,
			GenerationB: levelB,
			ID:          entry.ID,
			Ring:        entry.Ring,
			Name:        entry.Name,
			Sex:         entry.Sex,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GenerationA != out[j].GenerationA {
			return out[i].GenerationA < out[j].GenerationA
		}
		if out[i].GenerationB != out[j].GenerationB {
			return out[i].GenerationB < out[j].GenerationB
		}
		if out[i].Ring != out[j].Ring {
			return out[i].Ring < out[j].Ring
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ancestorLevels walks one pedigree upwards and records the first, shortest
// distance at which each ancestor was found. The subject is never included in
// its own ancestry, even when old data links back to it.
func (s *Store) ancestorLevels(id string, generations int) (map[string]int, error) {
	levels := map[string]int{}
	seen := map[string]bool{id: true}
	frontier := []string{id}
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
				_, found, err := s.treeEntry(parentID)
				if err != nil {
					return nil, err
				}
				if !found {
					continue
				}
				seen[parentID] = true
				levels[parentID] = level
				next = append(next, parentID)
			}
		}
		frontier = next
	}
	return levels, nil
}
