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

// DeletePigeon removes a bird that has no offspring and no linked records,
// along with its attachments and generated documents.
func DeletePigeon(dbPath, ring string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return err
	}
	return s.DeletePigeon(bird.ID)
}

// DeleteAllPigeons removes every bird when no external record references one.
func DeleteAllPigeons(dbPath string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	return s.DeleteAllPigeons()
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

// SetPigeonParents links an existing bird to a sire and dam by ring. An empty
// ring clears that side, so the call can repair a partial pedigree.
func SetPigeonParents(dbPath, ring, sireRing, damRing string) error {
	s, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer s.Close()
	bird, err := s.GetPigeonByRing(ring)
	if err != nil {
		return err
	}
	sire := ""
	if sireRing != "" {
		parent, err := s.GetPigeonByRing(sireRing)
		if err != nil {
			return err
		}
		sire = parent.ID
	}
	dam := ""
	if damRing != "" {
		parent, err := s.GetPigeonByRing(damRing)
		if err != nil {
			return err
		}
		dam = parent.ID
	}
	return s.SetPigeonParents(bird.ID, sire, dam)
}

// GetPigeon returns one stored bird by its full ring.
func GetPigeon(dbPath, ring string) (*store.Pigeon, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	return s.GetPigeonByRing(ring)
}
