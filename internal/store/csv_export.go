// SPDX-License-Identifier: MIT

package store

import (
	"encoding/csv"
	"io"
)

// ExportCSV writes the pigeons matching filter with the same columns the
// importer reads. Rings are written in their canonical form, which parses
// back unchanged, and the loft is written by name so a file can be imported
// into another database with the same lofts.
func (s *Store) ExportCSV(w io.Writer, filter PigeonFilter) error {
	birds, err := s.ListPigeons(filter)
	if err != nil {
		return err
	}
	out := csv.NewWriter(w)
	if err := out.Write(CSVColumns); err != nil {
		return err
	}
	for _, p := range birds {
		loft, err := s.GetLoft(p.LoftID)
		if err != nil {
			return err
		}
		if err := out.Write([]string{
			p.Ring, p.Name, p.Sex, p.Strain, loft.Name,
			p.BirthDate, p.Colour, p.Notes,
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}
