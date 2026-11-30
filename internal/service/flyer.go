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
}

// FlyerData gathers one pigeon, its loft and its contacts from the store and
// applies the declarative flyer template. Missing optional data simply leaves
// a line out; the bird itself is required.
func FlyerData(dbPath, ringName, templateID string, labels FlyerLabels) (*doc.FlyerInput, error) {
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
	return flyerInput(s, bird, style, labels), nil
}

// FlyerPDF composes the flyer and renders the A4 PDF from stored data.
func FlyerPDF(dbPath, ringName, templateID string, labels FlyerLabels) ([]byte, error) {
	input, err := FlyerData(dbPath, ringName, templateID, labels)
	if err != nil {
		return nil, err
	}
	return doc.RenderPDF(doc.Flyer(*input))
}

// FlyerPDFFor renders a flyer from a store and bird the caller already has, so
// the command line can record the document on the same connection.
func FlyerPDFFor(s *store.Store, bird *store.Pigeon, templateID string, labels FlyerLabels) ([]byte, error) {
	style, err := flyerStyle(templateID)
	if err != nil {
		return nil, err
	}
	return doc.RenderPDF(doc.Flyer(*flyerInput(s, bird, style, labels)))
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
func flyerInput(s *store.Store, bird *store.Pigeon, style doc.FlyerStyle, labels FlyerLabels) *doc.FlyerInput {
	details := make([]string, 0, 5)
	for _, line := range []string{bird.Strain, bird.Sex, bird.Notes} {
		details = append(details, line)
	}
	contacts := make([]string, 0, 8)
	if loft, err := s.GetLoft(bird.LoftID); err == nil {
		details = append(details, loft.Name, loft.Owner, loft.Address)
		contacts = append(contacts, loft.Phone, loft.Email)
	}
	contacts = append(contacts, contactsFor(s, store.AttachmentLoft, bird.LoftID)...)

	return &doc.FlyerInput{
		Title:    labels.Title,
		Name:     bird.Name,
		Ring:     bird.Ring,
		Details:  compactLines(details),
		Contacts: compactLines(contacts),
		Footer:   labels.Contacts,
		Photo:    PhotoImage(s, bird.PhotoID),
		Style:    style,
	}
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
