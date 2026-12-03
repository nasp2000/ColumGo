// SPDX-License-Identifier: MIT

package service

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"

	"github.com/nasp2000/columgo/internal/core/ring"
	"github.com/nasp2000/columgo/internal/store"
)

// PigeonCSVResult reports what an import changed.
type PigeonCSVResult struct {
	Created        int
	Updated        int
	MissingParents int
}

type importedPigeon struct {
	id   string
	sire string
	dam  string
}

const pigeonCSVHeader = "ring,name,sex,birth_date,colour,pattern,strain,loft,sire,dam,notes"

// ImportPigeons reads the documented CSV layout, creates or updates each bird
// and then links the parents by ring. Parent rings that are not in the file or
// the database are left empty and counted, so a partial pedigree imports.
func ImportPigeons(dbPath string, data []byte) (PigeonCSVResult, error) {
	var result PigeonCSVResult
	records, err := parsePigeonCSV(data)
	if err != nil {
		return result, err
	}
	s, err := store.Open(dbPath)
	if err != nil {
		return result, err
	}
	defer s.Close()
	lofts, err := s.ListLofts()
	if err != nil {
		return result, err
	}
	loftIDs := make(map[string]string, len(lofts))
	for _, loft := range lofts {
		loftIDs[strings.ToLower(loft.Name)] = loft.ID
	}
	var fallbackLoft string
	if len(lofts) > 0 {
		fallbackLoft = lofts[0].ID
	}

	seen := make(map[string]importedPigeon, len(records))
	order := make([]importedPigeon, 0, len(records))
	for _, rec := range records {
		loftID := fallbackLoft
		if name := strings.TrimSpace(rec["loft"]); name != "" {
			key := strings.ToLower(name)
			id, ok := loftIDs[key]
			if !ok {
				loft, err := s.CreateLoft(store.LoftInput{Name: name})
				if err != nil {
					return result, err
				}
				loftIDs[key] = loft.ID
				id = loft.ID
			}
			loftID = id
		}
		if loftID == "" {
			return result, errors.New("import: add a loft before importing pigeons")
		}
		in := store.PigeonInput{
			LoftID: loftID, Ring: rec["ring"], Name: rec["name"],
			Sex:       strings.ToUpper(strings.TrimSpace(rec["sex"])),
			BirthDate: rec["birth_date"], Colour: rec["colour"],
			Pattern: rec["pattern"], Strain: rec["strain"], Notes: rec["notes"],
		}
		if in.Sex == "" {
			in.Sex = "?"
		}
		existing, err := s.GetPigeonByRing(rec["ring"])
		if err == nil {
			existing.Name = in.Name
			existing.Sex = in.Sex
			existing.BirthDate = in.BirthDate
			existing.Colour = in.Colour
			existing.Pattern = in.Pattern
			existing.Strain = in.Strain
			existing.Notes = in.Notes
			if in.LoftID != "" {
				existing.LoftID = in.LoftID
			}
			if err := s.UpdatePigeon(*existing); err != nil {
				return result, err
			}
			result.Updated++
			item := importedPigeon{id: existing.ID, sire: rec["sire"], dam: rec["dam"]}
			seen[keyRing(existing.Ring)] = item
			order = append(order, item)
			continue
		}
		var rejection *store.Error
		if !errors.As(err, &rejection) || rejection.Key != store.KeyPigeonMissing {
			return result, err
		}
		bird, err := s.CreatePigeon(in)
		if err != nil {
			return result, err
		}
		result.Created++
		item := importedPigeon{id: bird.ID, sire: rec["sire"], dam: rec["dam"]}
		seen[keyRing(bird.Ring)] = item
		order = append(order, item)
	}

	for _, item := range order {
		sire := lookupRing(s, seen, item.sire)
		dam := lookupRing(s, seen, item.dam)
		if strings.TrimSpace(item.sire) != "" && sire == "" {
			result.MissingParents++
		}
		if strings.TrimSpace(item.dam) != "" && dam == "" {
			result.MissingParents++
		}
		if sire == "" && dam == "" {
			continue
		}
		if err := s.SetPigeonParents(item.id, sire, dam); err != nil {
			return result, err
		}
	}
	return result, nil
}

// ExportPigeons writes every stored bird in the same layout the importer
// accepts, using readable loft names and parent rings.
func ExportPigeons(dbPath string) ([]byte, error) {
	s, err := store.Open(dbPath)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil {
		return nil, err
	}
	lofts, err := s.ListLofts()
	if err != nil {
		return nil, err
	}
	loftNames := make(map[string]string, len(lofts))
	for _, loft := range lofts {
		loftNames[loft.ID] = loft.Name
	}
	rings := make(map[string]string, len(birds))
	for _, bird := range birds {
		rings[bird.ID] = bird.Ring
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if err := w.Write(strings.Split(pigeonCSVHeader, ",")); err != nil {
		return nil, err
	}
	for _, bird := range birds {
		row := []string{
			bird.Ring, bird.Name, bird.Sex, bird.BirthDate, bird.Colour,
			bird.Pattern, bird.Strain, loftNames[bird.LoftID],
			rings[bird.SireID], rings[bird.DamID], bird.Notes,
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	return out.Bytes(), w.Error()
}

func parsePigeonCSV(data []byte) ([]map[string]string, error) {
	sheet, err := store.ParseCSV(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	index := make(map[string]int, len(sheet.Header))
	for i, name := range sheet.Header {
		index[strings.ToLower(strings.TrimSpace(name))] = i
	}
	if _, ok := index["ring"]; !ok {
		return nil, errors.New("import: ring column missing")
	}
	rows := make([]map[string]string, 0, len(sheet.Rows))
	for line, record := range sheet.Rows {
		row := make(map[string]string, len(index))
		blank := true
		for name, col := range index {
			if col < len(record) {
				value := strings.TrimSpace(record[col])
				row[name] = value
				if value != "" {
					blank = false
				}
			}
		}
		if blank {
			continue
		}
		raw := row["ring"]
		if _, err := ring.Parse(raw); err != nil {
			return nil, fmt.Errorf("import: line %d: invalid ring %q", line+2, raw)
		}
		if sex := strings.ToUpper(row["sex"]); sex != "" && sex != "M" && sex != "F" && sex != "?" {
			return nil, fmt.Errorf("import: line %d: invalid sex %q", line+2, row["sex"])
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, errors.New("import: no pigeon rows")
	}
	return rows, nil
}

func keyRing(value string) string {
	parsed, err := ring.Parse(value)
	if err != nil {
		return strings.ToUpper(strings.TrimSpace(value))
	}
	return parsed.String()
}

func lookupRing(s *store.Store, seen map[string]importedPigeon, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if item, ok := seen[keyRing(raw)]; ok {
		return item.id
	}
	bird, err := s.GetPigeonByRing(raw)
	if err != nil {
		return ""
	}
	return bird.ID
}
