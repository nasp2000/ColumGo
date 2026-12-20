// SPDX-License-Identifier: MIT

package service

import (
	"github.com/nasp2000/columgo/internal/store"
	"image"
)

// TreeAscending and TreeDescending name the two directions offered by the
// interactive family tree.
const (
	TreeAscending  = "asc"
	TreeDescending = "desc"
)

// TreeNode is one bird shown in the graphical tree.
type TreeNode struct {
	ID         string
	Ring       string
	Name       string
	Sex        string
	PhotoID    string
	Generation int
	Role       string // subject, ancestor, descendant
}

// FamilyTreeData is the real data shown by the interactive tree view.
type FamilyTreeData struct {
	Subject     *store.Pigeon
	Direction   string
	Generations int
	Entries     []store.PedigreeEntry
	COI         float64
	Shared      []string
	Nodes       []TreeNode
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
	nodes, err := treeNodesFor(s, bird, entries, generations)
	if err != nil {
		return nil, err
	}
	return &FamilyTreeData{
		Subject: bird, Direction: direction, Generations: generations,
		Entries: entries, COI: coi, Shared: sharedAncestorLabels(s, bird, generations), Nodes: nodes,
	}, nil
}

// FamilyTreeGraph reads ancestors and descendants (both) for the graphical view.
func FamilyTreeGraph(dbPath, ring string, generations int) (*FamilyTreeData, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	anc, err := s.Ancestors(bird.ID, generations)
	if err != nil {
		return nil, err
	}
	desc, err := s.Descendants(bird.ID, generations)
	if err != nil {
		return nil, err
	}
	entries := append(append([]store.PedigreeEntry{}, anc...), desc...)
	coi, err := s.COI(bird.ID, generations)
	if err != nil {
		return nil, err
	}
	nodes, err := graphNodes(s, bird, anc, desc)
	if err != nil {
		return nil, err
	}
	return &FamilyTreeData{
		Subject: bird, Generations: generations, Entries: entries, COI: coi,
		Shared: sharedAncestorLabels(s, bird, generations), Nodes: nodes,
	}, nil
}

func sharedAncestorLabels(s *store.Store, bird *store.Pigeon, generations int) []string {
	if bird.SireID == "" || bird.DamID == "" {
		return nil
	}
	rows, err := s.CommonAncestors(bird.SireID, bird.DamID, generations)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, row := range rows {
		label := row.Ring
		if row.Name != "" {
			if label != "" {
				label += " — " + row.Name
			} else {
				label = row.Name
			}
		}
		out = append(out, label)
	}
	return out
}

func treeNodesFor(s *store.Store, subject *store.Pigeon, entries []store.PedigreeEntry, generations int) ([]TreeNode, error) {
	_ = generations
	nodes := []TreeNode{{ID: subject.ID, Ring: subject.Ring, Name: subject.Name, Sex: subject.Sex, PhotoID: subject.PhotoID, Generation: 0, Role: "subject"}}
	for _, e := range entries {
		p, err := s.GetPigeon(e.ID)
		if err != nil {
			continue
		}
		nodes = append(nodes, TreeNode{ID: p.ID, Ring: p.Ring, Name: p.Name, Sex: p.Sex, PhotoID: p.PhotoID, Generation: e.Generation, Role: "relative"})
	}
	return nodes, nil
}

func graphNodes(s *store.Store, subject *store.Pigeon, anc, desc []store.PedigreeEntry) ([]TreeNode, error) {
	nodes := []TreeNode{{ID: subject.ID, Ring: subject.Ring, Name: subject.Name, Sex: subject.Sex, PhotoID: subject.PhotoID, Generation: 0, Role: "subject"}}
	seen := map[string]bool{subject.ID: true}
	add := func(entries []store.PedigreeEntry, role string) {
		for _, e := range entries {
			if seen[e.ID] {
				continue
			}
			p, err := s.GetPigeon(e.ID)
			if err != nil {
				continue
			}
			seen[e.ID] = true
			nodes = append(nodes, TreeNode{ID: p.ID, Ring: p.Ring, Name: p.Name, Sex: p.Sex, PhotoID: p.PhotoID, Generation: e.Generation, Role: role})
		}
	}
	add(anc, "ancestor")
	add(desc, "descendant")
	return nodes, nil
}

// PhotoImageByID loads a photo for display; missing photo returns nil.
func PhotoImageByID(dbPath, photoID string) image.Image {
	if photoID == "" {
		return nil
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil
	}
	defer s.Close()
	return PhotoImage(s, photoID)
}
