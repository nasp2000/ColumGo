// SPDX-License-Identifier: MIT

package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/nasp2000/columgo/assets"
	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

// ErrPedigreeTemplate marks a template that exists but is not a pedigree. It
// mirrors ErrFlyerTemplate so headless callers can translate both the same way.
var ErrPedigreeTemplate = errors.New("pedigree: template is not a pedigree")

// GeneratedDocument is the recorded file plus its size, returned by the
// document generation entry points. Metadata stays in the store; callers get
// the record id, path and checksum without reading the PDF again.
type GeneratedDocument struct {
	Record *store.Document
	Bytes  int
}

// Documents lists the recorded PDFs of one ring, or every recorded PDF when
// ring is empty. The caller supplies a ring, never an internal entity id.
func Documents(dbPath, ring string) ([]store.Document, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if strings.TrimSpace(ring) == "" {
		return s.Documents("")
	}
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	return s.Documents(bird.ID)
}

// PedigreeDocument renders a pedigree from a declarative template and records
// the A4 PDF before returning. A zero generation count uses the template value.
func PedigreeDocument(dbPath, ring, template, title string, generations int) (*GeneratedDocument, error) {
	return PedigreeDocumentWithLabels(dbPath, ring, template, title, generations, PedigreeLabels{})
}

// PedigreeDocumentWithLabels is PedigreeDocument with translated footer labels.
func PedigreeDocumentWithLabels(dbPath, ring, template, title string, generations int, labels PedigreeLabels) (*GeneratedDocument, error) {
	if strings.TrimSpace(template) == "" {
		template = "pedigree-4"
	}
	raw, err := assets.Template(template + ".json")
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrPedigreeTemplate, template)
	}
	tpl, err := doc.ParseTemplate(raw)
	if err != nil {
		return nil, err
	}
	if tpl.Kind != doc.KindPedigree {
		return nil, fmt.Errorf("%w: %s", ErrPedigreeTemplate, template)
	}
	if generations == 0 {
		generations = tpl.Generations
	}
	if generations < 3 || generations > 6 {
		return nil, &store.Error{Key: store.KeyGenerationsInvalid, Value: strconv.Itoa(generations)}
	}
	input, err := PedigreeDataWithLabels(dbPath, ring, title, generations, labels)
	if err != nil {
		return nil, err
	}
	input.Style = tpl.Style
	input.Style.Generations = generations
	pdf, err := doc.RenderPDF(doc.Pedigree(*input))
	if err != nil {
		return nil, err
	}
	params, err := json.Marshal(struct {
		Template    string `json:"template"`
		Generations int    `json:"generations"`
	}{tpl.ID, generations})
	if err != nil {
		return nil, err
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
	return recordGenerated(s, store.DocumentInput{
		Kind: store.DocumentPedigree, TemplateID: tpl.ID, EntityID: bird.ID,
		Params: string(params), Data: pdf,
	}, pdf)
}

// FlyerDocument renders the A4 flyer from a declarative template and records
// the PDF. All visible text arrives in labels from the chosen catalogue.
func FlyerDocument(dbPath, ring, template string, labels FlyerLabels) (*GeneratedDocument, error) {
	return FlyerDocumentWithOptions(dbPath, ring, template, labels, 0, nil)
}

// FlyerDocumentWithOptions renders and records a flyer with the same tree
// generation count and contact selection offered by the desktop wizard.
func FlyerDocumentWithOptions(dbPath, ring, template string, labels FlyerLabels, generations int, contactLines []string) (*GeneratedDocument, error) {
	if strings.TrimSpace(template) == "" {
		template = "flyer-a4"
	}
	pdf, err := FlyerPDFWithOptions(dbPath, ring, template, labels, generations, contactLines)
	if err != nil {
		return nil, err
	}
	params, err := json.Marshal(struct {
		Template     string   `json:"template"`
		Generations  int      `json:"generations,omitempty"`
		ContactLines []string `json:"contact_lines,omitempty"`
	}{template, generations, contactLines})
	if err != nil {
		return nil, err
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
	return recordGenerated(s, store.DocumentInput{
		Kind: store.DocumentFlyer, TemplateID: template, EntityID: bird.ID,
		Params: string(params), Data: pdf,
	}, pdf)
}

func recordGenerated(s *store.Store, in store.DocumentInput, pdf []byte) (*GeneratedDocument, error) {
	record, err := s.RecordDocument(in)
	if err != nil {
		return nil, err
	}
	return &GeneratedDocument{Record: record, Bytes: len(pdf)}, nil
}
