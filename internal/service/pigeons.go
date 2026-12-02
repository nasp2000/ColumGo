// SPDX-License-Identifier: MIT

package service

import "github.com/nasp2000/columgo/internal/store"

// AddPigeon stores one manually entered bird and returns the saved row. The
// store validates the ring, sex and loft, so the interface never writes an
// invalid bird.
func AddPigeon(dbPath string, in store.PigeonInput) (*store.Pigeon, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.CreatePigeon(in)
}

// UpdatePigeon replaces the editable fields of an existing bird. The caller
// passes the full stored row so fields that the simple form does not show
// (parents, phenotype, notes) are preserved.
func UpdatePigeon(dbPath string, bird store.Pigeon) (*store.Pigeon, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	if err := s.UpdatePigeon(bird); err != nil {
		return nil, err
	}
	return s.GetPigeon(bird.ID)
}

// ArchivePigeon keeps the bird and its history but marks it archived. A bird
// that is already archived is left as it is.
func ArchivePigeon(dbPath, ring string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return err
	}
	if bird.Status == "arquivado" {
		return nil
	}
	return s.ArchivePigeon(bird.ID)
}

// AddLoft stores a loft, used when the first manually entered bird needs an
// owner and the database has none yet.
func AddLoft(dbPath string, in store.LoftInput) (*store.Loft, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.CreateLoft(in)
}
