// SPDX-License-Identifier: MIT

package service

import (
	"fmt"
	"strings"

	"github.com/nasp2000/columgo/internal/doc"
	"github.com/nasp2000/columgo/internal/store"
)

type DocumentCardLabels struct {
	Pigeon, Date, Kind, Product, Dose, Vet, Booster, Footer                string
	Nest, Pair, Season, Start, Status, Clutches, Eggs, Hatched, Lay, Hatch string
}

func cardBase(title string, profile LoftProfile) *doc.Document {
	d := &doc.Document{Page: doc.A4}
	ink := doc.MustHex("#111111")
	muted := doc.MustHex("#555555")
	rule := doc.MustHex("#999999")
	m := 14.0
	x := m
	y := m
	if profile.Logo != nil {
		d.Add(doc.Image{X: x, Y: y, W: 18, H: 18, Img: profile.Logo})
		x += 22
	}
	lines := []doc.TextLine{{Text: title, Font: doc.SansBold, Size: 18, Color: ink}}
	if profile.Name != "" {
		lines = append(lines, doc.TextLine{Text: profile.Name, Font: doc.Sans, Size: 10, Color: muted, Space: 1})
	}
	if profile.Contacts != "" {
		lines = append(lines, doc.TextLine{Text: profile.Contacts, Font: doc.Sans, Size: 8, Color: muted})
	}
	d.Add(doc.Text{X: x, Y: y, W: 190 - x, H: 20, Lines: lines})
	d.Add(doc.Rect{X: m, Y: 37, W: 182, H: 0.5, Fill: &rule})
	return d
}

// HealthCertificatePDF prints the given health records on one A4 sheet with
// the loft profile header.
func HealthCertificatePDF(dbPath, title string, labels DocumentCardLabels) ([]byte, error) {
	rows, err := HealthRecords(dbPath, "")
	if err != nil {
		return nil, err
	}
	profile, err := LoadLoftProfile(dbPath)
	if err != nil {
		return nil, err
	}
	d := cardBase(title, profile)
	ink, muted := doc.MustHex("#111111"), doc.MustHex("#555555")
	y := 44.0
	d.Add(doc.Text{X: 14, Y: y, W: 182, H: 8, Lines: []doc.TextLine{
		{Text: fmt.Sprintf("%s  |  %s  |  %s  |  %s  |  %s  |  %s", labels.Pigeon, labels.Date, labels.Kind, labels.Product, labels.Dose, labels.Vet), Font: doc.SansBold, Size: 9, Color: muted},
	}})
	y += 8
	for _, h := range rows {
		line := strings.TrimSpace(fmt.Sprintf("%s %s — %s  %s  %s %s  %s", h.Ring, h.Name, h.Kind, h.Date, h.Product, h.Dose, h.Vet))
		if h.BoosterDate != "" {
			line += fmt.Sprintf("  (%s: %s)", labels.Booster, h.BoosterDate)
		}
		if y > 270 {
			break
		}
		d.Add(doc.Text{X: 14, Y: y, W: 182, H: 7, Lines: []doc.TextLine{{Text: line, Font: doc.Sans, Size: 9, Color: ink, Wrap: true}}})
		y += 7
	}
	if len(rows) == 0 {
		d.Add(doc.Text{X: 14, Y: y, W: 182, H: 7, Lines: []doc.TextLine{{Text: "—", Font: doc.Sans, Size: 10, Color: muted}}})
	}
	d.Add(doc.Rect{X: 14, Y: 280, W: 182, H: 0.3, Fill: &muted})
	d.Add(doc.Text{X: 14, Y: 282, W: 182, H: 8, Lines: []doc.TextLine{{Text: labels.Footer, Font: doc.Sans, Size: 8, Color: muted}}})
	return doc.RenderPDF(d)
}

// NestCardPDF prints the nest card for a breeding pair: identity, nest,
// dates, status, notes and every recorded clutch.
func NestCardPDF(dbPath, pairID, title string, labels DocumentCardLabels) ([]byte, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	pair, found, err := s.FindBreedingPair(pairID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, &store.Error{Key: store.KeyPairMissing, Value: pairID}
	}
	cockRing, henRing := pair.CockID, pair.HenID
	if p, err := s.GetPigeon(pair.CockID); err == nil {
		cockRing = PigeonLabel(*p)
	}
	if p, err := s.GetPigeon(pair.HenID); err == nil {
		henRing = PigeonLabel(*p)
	}
	clutches, err := s.Clutches(pairID)
	if err != nil {
		return nil, err
	}
	profile := readProfile(s, dbPath)
	d := cardBase(title, profile)
	ink, muted := doc.MustHex("#111111"), doc.MustHex("#555555")
	lines := []string{
		fmt.Sprintf("%s: %s  x  %s", labels.Pair, cockRing, henRing),
		fmt.Sprintf("%s: %s    %s: %s    %s: %s", labels.Nest, pair.Nest, labels.Status, pair.Status, labels.Start, pair.StartDate),
	}
	if pair.Notes != "" {
		lines = append(lines, pair.Notes)
	}
	y := 44.0
	for _, line := range lines {
		d.Add(doc.Text{X: 14, Y: y, W: 182, H: 8, Lines: []doc.TextLine{{Text: line, Font: doc.Sans, Size: 10, Color: ink, Wrap: true}}})
		y += 9
	}
	d.Add(doc.Text{X: 14, Y: y, W: 182, H: 8, Lines: []doc.TextLine{{Text: labels.Clutches, Font: doc.SansBold, Size: 11, Color: ink}}})
	y += 9
	d.Add(doc.Text{X: 14, Y: y, W: 182, H: 7, Lines: []doc.TextLine{{Text: fmt.Sprintf("%s  |  %s  |  %s  |  %s  |  %s", labels.Lay, labels.Eggs, labels.Hatched, labels.Hatch, labels.Date), Font: doc.SansBold, Size: 9, Color: muted}}})
	y += 8
	for _, c := range clutches {
		d.Add(doc.Text{X: 14, Y: y, W: 182, H: 7, Lines: []doc.TextLine{{Text: fmt.Sprintf("%s  |  %d  |  %d  |  %s  |  %s", c.LayDate, c.Eggs, c.Hatched, c.HatchDate, c.Notes), Font: doc.Sans, Size: 9, Color: ink}}})
		y += 7
	}
	d.Add(doc.Rect{X: 14, Y: 280, W: 182, H: 0.3, Fill: &muted})
	d.Add(doc.Text{X: 14, Y: 282, W: 182, H: 8, Lines: []doc.TextLine{{Text: labels.Footer, Font: doc.Sans, Size: 8, Color: muted}}})
	return doc.RenderPDF(d)
}
