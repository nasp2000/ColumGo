// SPDX-License-Identifier: MIT

package service

import (
	"errors"
	"fmt"
	"strings"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

// ErrFlyerTemplate marks a template that exists but is not a flyer. It is a
// sentinel so the command line can translate it like other store failures.
var ErrFlyerTemplate = errors.New("flyer: template is not a flyer")

// FlyerLabels holds the catalogue strings the document prints. The service
// never invents visible text: the caller supplies the translated title and
// contacts heading before any file is written.
type FlyerLabels struct {
	Title    string
	Contacts string
	Owner    string
	Loft     string
}

// FlyerData gathers one pigeon, its loft and its contacts from the store and
// applies the declarative flyer template. Missing optional data simply leaves
// a line out; the bird itself is required.
func FlyerData(dbPath, ringName, templateID string, labels FlyerLabels) (*doc.FlyerInput, error) {
	return FlyerDataWithOptions(dbPath, ringName, templateID, labels, 0, nil)
}

// FlyerDataWithOptions is FlyerData with pedigree generations and selected
// contact lines for the wizard flow.
func FlyerDataWithOptions(dbPath, ringName, templateID string, labels FlyerLabels, generations int, contactLines []string) (*doc.FlyerInput, error) {
	style, err := flyerStyle(templateID)
	if err != nil {
		return nil, err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ringName)
	if err != nil {
		return nil, err
	}
	return flyerInput(s, bird, style, labels, generations, contactLines), nil
}

// FlyerPDF composes the flyer and renders the A4 PDF from stored data.
func FlyerPDF(dbPath, ringName, templateID string, labels FlyerLabels) ([]byte, error) {
	return FlyerPDFWithOptions(dbPath, ringName, templateID, labels, 0, nil)
}

// FlyerPDFWithOptions renders a flyer with optional pedigree lines and contacts.
func FlyerPDFWithOptions(dbPath, ringName, templateID string, labels FlyerLabels, generations int, contactLines []string) ([]byte, error) {
	input, err := FlyerDataWithOptions(dbPath, ringName, templateID, labels, generations, contactLines)
	if err != nil {
		return nil, err
	}
	return doc.RenderPDF(doc.Flyer(*input))
}

// FlyerPDFFor renders a flyer from a store and bird the caller already has, so
// the command line can record the document on the same connection.
func FlyerPDFFor(s *store.Store, bird *store.Pigeon, templateID string, labels FlyerLabels) ([]byte, error) {
	return FlyerPDFForOptions(s, bird, templateID, labels, 0, nil)
}

// FlyerPDFForOptions renders a flyer with optional pedigree lines and contacts.
func FlyerPDFForOptions(s *store.Store, bird *store.Pigeon, templateID string, labels FlyerLabels, generations int, contactLines []string) ([]byte, error) {
	style, err := flyerStyle(templateID)
	if err != nil {
		return nil, err
	}
	return doc.RenderPDF(doc.Flyer(*flyerInput(s, bird, style, labels, generations, contactLines)))
}

// flyerStyle loads and validates one declarative flyer template. Both the
// data and the render entry points use it so a bad template cannot be bypassed.
func flyerStyle(templateID string) (doc.FlyerStyle, error) {
	if strings.TrimSpace(templateID) == "" {
		templateID = "flyer-a4"
	}
	raw, err := assets.Template(templateID + ".json")
	if err != nil {
		return doc.FlyerStyle{}, fmt.Errorf("%w: %s", ErrFlyerTemplate, templateID)
	}
	tpl, err := doc.ParseTemplate(raw)
	if err != nil {
		return doc.FlyerStyle{}, err
	}
	if tpl.Kind != doc.KindFlyer {
		return doc.FlyerStyle{}, fmt.Errorf("%w: %s", ErrFlyerTemplate, templateID)
	}
	return tpl.Flyer, nil
}

// flyerInput gathers one bird, its loft and its contacts into the layout model.
func flyerInput(s *store.Store, bird *store.Pigeon, style doc.FlyerStyle, labels FlyerLabels, generations int, contactLines []string) *doc.FlyerInput {
	details := make([]string, 0, 16)
	for _, line := range []string{bird.Strain, bird.Sex, bird.Notes} {
		details = append(details, line)
	}
	contacts := make([]string, 0, 8)
	if loft, err := s.GetLoft(bird.LoftID); err == nil {
		details = append(details, loft.Name, loft.Owner, loft.Address)
		if contactLines == nil {
			contacts = append(contacts, loft.Phone, loft.Email)
			contacts = append(contacts, contactsFor(s, store.AttachmentLoft, bird.LoftID)...)
		}
	}
	if contactLines != nil {
		contacts = append(contacts, contactLines...)
	}
	var tree *doc.Tree
	coi := 0.0
	if generations == 3 || generations == 4 {
		tree = pedigreeTree(s, bird, generations)
		if v, err := s.COI(bird.ID, generations); err == nil {
			coi = v
		}
		details = append(details, offspringLines(s, bird)...)
	}

	owners := OwnerNames(s, bird.LoftID)
	footerInfo := make([]string, 0, 2)
	if len(owners) > 0 && labels.Owner != "" {
		footerInfo = append(footerInfo, labels.Owner+": "+strings.Join(owners, ", "))
	}
	loftName := ""
	if loft, err := s.GetLoft(bird.LoftID); err == nil {
		loftName = loft.Name
		if loftName != "" && labels.Loft != "" {
			footerInfo = append(footerInfo, labels.Loft+": "+loftName)
		}
	}
	if line := saleLine(s); line != "" {
		footerInfo = append(footerInfo, line)
	}
	return &doc.FlyerInput{
		Title:       labels.Title,
		Name:        bird.Name,
		Ring:        bird.Ring,
		Details:     compactLines(details),
		Contacts:    compactLines(contacts),
		Footer:      labels.Contacts,
		FooterInfo:  footerInfo,
		Photo:       PhotoImage(s, bird.PhotoID),
		Style:       style,
		Tree:        tree,
		Generations: generations,
		COI:         coi,
	}
}

// OwnerNames returns the loft owner plus any loft contacts whose role names
// an owner, de-duplicated case-insensitively.
func OwnerNames(s *store.Store, loftID string) []string {
	loft, err := s.GetLoft(loftID)
	if err != nil {
		return nil
	}
	var names []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		for _, existing := range names {
			if strings.EqualFold(existing, name) {
				return
			}
		}
		names = append(names, name)
	}
	add(loft.Owner)
	if rows, err := s.Contacts(store.AttachmentLoft, loftID); err == nil {
		for _, c := range rows {
			role := strings.ToLower(strings.TrimSpace(c.Role))
			if strings.Contains(role, "owner") || strings.Contains(role, "propriet") {
				add(c.Name)
			}
		}
	}
	return names
}

// LoftFooterLines formats the owner(s) and loft lines printed at the bottom
// of flyers and pedigrees.
func LoftFooterLines(s *store.Store, bird *store.Pigeon, ownerLabel, loftLabel string) []string {
	var lines []string
	if owners := OwnerNames(s, bird.LoftID); len(owners) > 0 && ownerLabel != "" {
		lines = append(lines, ownerLabel+": "+strings.Join(owners, ", "))
	}
	if loft, err := s.GetLoft(bird.LoftID); err == nil && loft.Name != "" && loftLabel != "" {
		lines = append(lines, loftLabel+": "+loft.Name)
	}
	return lines
}

func offspringLines(s *store.Store, bird *store.Pigeon) []string {
	kids, err := s.Offspring(bird.ID)
	if err != nil || len(kids) == 0 {
		return nil
	}
	out := make([]string, 0, len(kids))
	for _, k := range kids {
		name := k.Name
		if name == "" {
			name = k.Ring
		} else {
			name = name + " (" + k.Ring + ")"
		}
		out = append(out, "Filho: "+name)
	}
	return out
}

func pedigreeLines(s *store.Store, bird *store.Pigeon, generations int) []string {
	lines := []string{}
	var walk func(*store.Pigeon, int, string)
	walk = func(current *store.Pigeon, depth int, prefix string) {
		if current == nil || depth >= generations {
			return
		}
		for _, side := range []struct {
			id    string
			label string
		}{{current.SireID, "S"}, {current.DamID, "D"}} {
			if side.id == "" {
				continue
			}
			parent, err := s.GetPigeon(side.id)
			if err != nil {
				continue
			}
			mark := prefix + side.label
			name := parent.Name
			if name == "" {
				name = parent.Ring
			} else {
				name = name + " (" + parent.Ring + ")"
			}
			lines = append(lines, mark+": "+name)
			walk(parent, depth+1, mark)
		}
	}
	walk(bird, 1, "")
	return lines
}

// compactLines drops empty, whitespace-only and repeated lines so an absent
// loft, phone or note never prints a blank row in the fixed A4 boxes.
func compactLines(lines []string) []string {
	seen := make(map[string]bool, len(lines))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.Join(strings.Fields(line), " ")
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		out = append(out, line)
	}
	return out
}
