// SPDX-License-Identifier: MIT

package service

import (
	"fmt"
	"strings"
	"time"

	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

// OverviewData is the real counter set shown on the dashboard.
type OverviewData struct {
	Pigeons int
	Active  int
	Pairs   int
}

// Overview reads the dashboard counters from the store.
func Overview(dbPath string) (OverviewData, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return OverviewData{}, err
	}
	defer s.Close()
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil {
		return OverviewData{}, err
	}
	active, err := s.ListPigeons(store.PigeonFilter{Status: "ativo"})
	if err != nil {
		return OverviewData{}, err
	}
	pairs, err := s.ActiveBreedingPairs("")
	if err != nil {
		return OverviewData{}, err
	}
	return OverviewData{Pigeons: len(birds), Active: len(active), Pairs: len(pairs)}, nil
}

// Pigeons lists the birds matching a desktop search string. An empty query
// lists every bird.
func Pigeons(dbPath, query string) ([]store.Pigeon, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.ListPigeons(store.PigeonFilter{Query: query})
}

// PedigreeLabels carries the translated labels for the bottom owner/loft line.
type PedigreeLabels struct {
	Owner string
	Loft  string
}

// PedigreeData builds the printable input for one bird from the store. The
// loft and its contacts come from the same entity the CLI writes, and the COI
// and completeness are measured instead of fixed.
func PedigreeData(dbPath, ringName, title string, generations int) (*doc.PedigreeInput, error) {
	return PedigreeDataWithLabels(dbPath, ringName, title, generations, PedigreeLabels{})
}

// PedigreeDataWithLabels is PedigreeData with the translated owner/loft
// labels used by the document footer.
func PedigreeDataWithLabels(dbPath, ringName, title string, generations int, labels PedigreeLabels) (*doc.PedigreeInput, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ringName)
	if err != nil {
		return nil, err
	}
	if generations < 3 {
		generations = 3
	}
	if generations > 6 {
		generations = 6
	}
	coi, err := s.COI(bird.ID, generations)
	if err != nil {
		return nil, err
	}
	loftName := ""
	contacts := []string{}
	if loft, err := s.GetLoft(bird.LoftID); err == nil {
		loftName = loft.Name
		for _, c := range contactsFor(s, store.AttachmentLoft, loft.ID) {
			contacts = append(contacts, c)
		}
	}
	tree := pedigreeTree(s, bird, generations)
	expected := 1
	for i := 0; i < generations; i++ {
		expected *= 2
	}
	expected--
	completeness := float64(treeNodes(tree)) / float64(expected)
	profile := readProfile(s, dbPath)
	footer := LoftFooterLines(s, bird, labels.Owner, labels.Loft)
	if line := saleLine(s); line != "" {
		footer = append(footer, line)
	}
	return &doc.PedigreeInput{
		Title: title, Loft: loftName, Contacts: contacts, Tree: tree,
		Generated: time.Now().UTC(), COI: coi, Completeness: completeness,
		FooterInfo: footer, BrandName: profile.Name, BrandContacts: profile.Contacts, Logo: profile.Logo,
	}, nil
}

func contactsFor(s *store.Store, entity, entityID string) []string {
	rows, err := s.Contacts(entity, entityID)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(rows))
	for _, c := range rows {
		line := c.Name
		if c.Phone != "" {
			line += " " + c.Phone
		}
		if c.Email != "" {
			line += " " + c.Email
		}
		out = append(out, line)
	}
	return out
}

// pedigreeTree follows the current lineage only, so a common ancestor still
// appears in every slot while a legacy cycle is cut.
func pedigreeTree(s *store.Store, subject *store.Pigeon, generations int) *doc.Tree {
	var build func(*store.Pigeon, int, map[string]bool) *doc.Tree
	build = func(bird *store.Pigeon, gen int, ancestors map[string]bool) *doc.Tree {
		if bird == nil || gen >= generations || ancestors[bird.ID] {
			return nil
		}
		node := &doc.Tree{Self: doc.Individual{
			Ring: bird.Ring, Name: bird.Name, Sex: bird.Sex,
			Strain: bird.Strain, Note: bird.Notes,
			Photo: PhotoImage(s, bird.PhotoID),
		}}
		lineage := make(map[string]bool, len(ancestors)+1)
		for id := range ancestors {
			lineage[id] = true
		}
		lineage[bird.ID] = true
		for _, link := range []struct {
			id   string
			sire bool
		}{{bird.SireID, true}, {bird.DamID, false}} {
			if link.id == "" {
				continue
			}
			parent, err := s.GetPigeon(link.id)
			if err != nil {
				continue
			}
			if link.sire {
				node.Sire = build(parent, gen+1, lineage)
			} else {
				node.Dam = build(parent, gen+1, lineage)
			}
		}
		return node
	}
	return build(subject, 0, map[string]bool{})
}

func treeNodes(t *doc.Tree) int {
	if t == nil {
		return 0
	}
	return 1 + treeNodes(t.Sire) + treeNodes(t.Dam)
}

// PigeonLabel is the selector text for one bird. It is built from stored
// values only.
func PigeonLabel(bird store.Pigeon) string {
	name := strings.TrimSpace(bird.Name)
	if name == "" {
		return bird.Ring
	}
	return fmt.Sprintf("%s — %s", bird.Ring, name)
}
