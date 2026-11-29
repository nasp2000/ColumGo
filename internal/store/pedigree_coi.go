// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"

	"github.com/nasp2000/columgo/internal/core/coi"
)

// COI returns Wright's inbreeding coefficient of a bird within the given
// number of generations. Only ancestors inside that window are loaded: the
// oldest ones become unrelated founders, which is the usual truncated
// coefficient. The pure calculation lives in internal/core/coi.
func (s *Store) COI(id string, generations int) (float64, error) {
	if err := s.checkTreeRequest(id, generations); err != nil {
		return 0, err
	}
	nodes, err := s.coiNodes(id, generations)
	if err != nil {
		return 0, err
	}
	return coi.Pedigree{Nodes: nodes}.Inbreeding(coi.ID(id)), nil
}

// coiNodes collects the subject and its known ancestors up to the limit. Links
// pointing outside the window or to a missing row are dropped, so those birds
// are treated as unrelated founders. A visited set stops old cyclic data.
func (s *Store) coiNodes(id string, generations int) (map[coi.ID]coi.Node, error) {
	links := map[string][2]string{}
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
			links[current] = [2]string{sire.String, dam.String}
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
				next = append(next, parentID)
			}
		}
		frontier = next
	}

	nodes := make(map[coi.ID]coi.Node, len(seen))
	for birdID := range seen {
		parents := links[birdID]
		node := coi.Node{}
		if parents[0] != "" && seen[parents[0]] {
			node.Sire = coi.ID(parents[0])
		}
		if parents[1] != "" && seen[parents[1]] {
			node.Dam = coi.ID(parents[1])
		}
		nodes[coi.ID(birdID)] = node
	}
	return nodes, nil
}
