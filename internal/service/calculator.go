// SPDX-License-Identifier: MIT

package service

import (
	"strings"

	"github.com/nasp2000/columgo/internal/core/coi"
	"github.com/nasp2000/columgo/internal/store"
)

// PigeonCalculatorSide returns the three ancestor generations of a stored
// pigeon, ready to pre-fill one side of the consanguinity calculator. Linked
// parents contribute their own linked or typed parents; unlinked parents use
// the typed text stored on the pigeon.
func PigeonCalculatorSide(dbPath, ring string) (coi.CalculatorSide, string, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return coi.CalculatorSide{}, "", err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return coi.CalculatorSide{}, "", err
	}
	side := coi.CalculatorSide{Self: bird.Ring}
	resolve := func(id, fallback string) (string, *store.Pigeon) {
		if strings.TrimSpace(id) != "" {
			if p, err := s.GetPigeon(id); err == nil {
				return p.Ring, p
			}
		}
		return strings.TrimSpace(fallback), nil
	}
	sireName, sire := resolve(bird.SireID, bird.SireOrigin)
	damName, dam := resolve(bird.DamID, bird.DamOrigin)
	side.Sire, side.Dam = sireName, damName
	if sire != nil {
		side.SireSire, _ = resolve(sire.SireID, sire.SireOrigin)
		side.SireDam, _ = resolve(sire.DamID, sire.DamOrigin)
	}
	if dam != nil {
		side.DamSire, _ = resolve(dam.SireID, dam.SireOrigin)
		side.DamDam, _ = resolve(dam.DamID, dam.DamOrigin)
	}
	return side, bird.Sex, nil
}
