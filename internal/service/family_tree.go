// SPDX-License-Identifier: MIT

package service

import (
	"github.com/nasp2000/columgo/internal/store"
)

// TreeAscending and TreeDescending name the two directions offered by the
// interactive family tree.
const (
	TreeAscending  = "asc"
	TreeDescending = "desc"
)

// FamilyTreeData is the real data shown by the interactive tree view.
type FamilyTreeData struct {
	Subject     *store.Pigeon
	Direction   string
	Generations int
	Entries     []store.PedigreeEntry
	COI         float64
}

// FamilyTree reads 3 to 6 generations of ancestors or descendants of one
// stored bird. The store owns the generation bounds; this function only names
// the direction and leaves generation values untouched so bad input is visible.
func FamilyTree(dbPath, ring, direction string, generations int) (*FamilyTreeData, error) {
	if direction != TreeAscending && direction != TreeDescending {
		return nil, &store.Error{Key: store.KeyTreeDirectionInvalid, Value: direction}
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	entries := []store.PedigreeEntry{}
	if direction == TreeAscending {
		entries, err = s.Ancestors(bird.ID, generations)
	} else {
		entries, err = s.Descendants(bird.ID, generations)
	}
	if err != nil {
		return nil, err
	}
	coi, err := s.COI(bird.ID, generations)
	if err != nil {
		return nil, err
	}
	return &FamilyTreeData{
		Subject: bird, Direction: direction, Generations: generations,
		Entries: entries, COI: coi,
	}, nil
}
