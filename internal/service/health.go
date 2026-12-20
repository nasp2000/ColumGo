// SPDX-License-Identifier: MIT

package service

import (
	"github.com/nasp2000/columgo/internal/store"
)

// HealthView is one vaccine or health record with the bird ring for display.
type HealthView struct {
	ID          string `json:"id"`
	Ring        string `json:"ring"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Date        string `json:"date"`
	Product     string `json:"product"`
	Procedure   string `json:"procedure"`
	Dose        string `json:"dose"`
	Unit        string `json:"unit"`
	Vet         string `json:"vet"`
	BoosterDate string `json:"booster_date"`
	Notes       string `json:"notes"`
}

func viewHealth(s *store.Store, h store.HealthRecord) HealthView {
	v := HealthView{ID: h.ID, Kind: h.Kind, Date: h.Date, Product: h.Product, Procedure: h.Procedure,
		Dose: h.Dose, Unit: h.Unit, Vet: h.Vet, BoosterDate: h.BoosterDate, Notes: h.Notes}
	if bird, err := s.GetPigeon(h.PigeonID); err == nil {
		v.Ring, v.Name = bird.Ring, bird.Name
	}
	return v
}

func AddHealthRecord(dbPath, ring string, in store.HealthRecordInput) (*HealthView, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return nil, err
	}
	h, err := s.AddHealthRecord(bird.ID, in)
	if err != nil {
		return nil, err
	}
	view := viewHealth(s, *h)
	return &view, nil
}

func HealthRecords(dbPath, ring string) ([]HealthView, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	id := ""
	if ring != "" {
		bird, err := s.GetPigeonByRing(ring)
		if err != nil {
			return nil, err
		}
		id = bird.ID
	}
	rows, err := s.HealthRecords(id)
	if err != nil {
		return nil, err
	}
	out := make([]HealthView, 0, len(rows))
	for _, row := range rows {
		out = append(out, viewHealth(s, row))
	}
	return out, nil
}

func DeleteHealthRecord(dbPath, id string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.DeleteHealthRecord(id)
}
