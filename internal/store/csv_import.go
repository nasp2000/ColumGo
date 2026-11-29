// SPDX-License-Identifier: MIT

package store

import (
	"bytes"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/nasp2000/columgo/internal/core/ring"
	"github.com/nasp2000/columgo/internal/i18n"
)

// CSVColumns is the canonical header for pigeon files. Export writes exactly
// these columns, and SuggestMapping recognises every one of them, so an
// exported file can be imported again without changing the mapping.
var CSVColumns = []string{
	"Anilha", "Nome", "Sexo", "Linhagem", "Pombal",
	"Data Nascimento", "Cor", "Notas",
}

// CSVSheet is a parsed file: the first record is the header, the rest are
// data rows. Delimiters and a UTF-8 BOM are handled by ParseCSV.
type CSVSheet struct {
	Header []string
	Rows   [][]string
}

// ColumnMapping links field names to indexes in CSVSheet.Header. A negative
// index means the field is not present in the file.
type ColumnMapping struct {
	Ring      int
	Name      int
	Sex       int
	Strain    int
	Loft      int
	BirthDate int
	Colour    int
	Notes     int
}

// NewColumnMapping returns a mapping with every field unmapped.
func NewColumnMapping() ColumnMapping {
	return ColumnMapping{
		Ring: -1, Name: -1, Sex: -1, Strain: -1,
		Loft: -1, BirthDate: -1, Colour: -1, Notes: -1,
	}
}

// ImportRequest is a sheet plus the mapping chosen for it. LoftID is used
// when there is no loft column; otherwise each row names its loft.
type ImportRequest struct {
	Sheet   CSVSheet
	Mapping ColumnMapping
	LoftID  string
}

// ImportIssue is a catalogue key and the value that failed. Text renders it
// in the language chosen by the interface.
type ImportIssue struct {
	Key   string
	Value string
}

func (i ImportIssue) Text(cat *i18n.Catalog) string {
	msg := cat.T(i.Key)
	if i.Value != "" && strings.Contains(msg, "%s") {
		return fmt.Sprintf(msg, i.Value)
	}
	return msg
}

// ImportRow is one previewed line. Input is kept so the import writes exactly
// what the preview validated.
type ImportRow struct {
	Line   int
	Ring   string
	Name   string
	Valid  bool
	Issues []ImportIssue

	input PigeonInput
}

// ImportReport counts what was written and keeps every rejected row with its
// reasons.
type ImportReport struct {
	Total    int
	Imported int
	Rejected []ImportRow
	IDs      []string
}

var accent = strings.NewReplacer(
	"á", "a", "à", "a", "ã", "a", "â", "a",
	"é", "e", "ê", "e", "í", "i",
	"ó", "o", "ô", "o", "õ", "o", "ú", "u", "ç", "c",
)

var headerAliases = map[string][]string{
	"ring":      {"anilha", "ring", "numero anilha", "nr anilha", "numero", "nr"},
	"name":      {"nome", "name"},
	"sex":       {"sexo", "sex"},
	"strain":    {"linhagem", "strain", "raca", "linha"},
	"loft":      {"pombal", "loft", "pombal id"},
	"birthDate": {"data nascimento", "nascimento", "birth date", "birth"},
	"colour":    {"cor", "colour", "color"},
	"notes":     {"notas", "notes", "observacoes"},
}

func normalHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = accent.Replace(s)
	s = strings.NewReplacer("_", " ", "-", " ", "nº", "nr", ".", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

func matchesAlias(value string, aliases []string) bool {
	for _, alias := range aliases {
		if value == alias || (len(alias) >= 5 && strings.Contains(value, alias)) {
			return true
		}
	}
	return false
}

// SuggestMapping guesses a mapping from header names. The user can change the
// result before previewing or importing.
func SuggestMapping(header []string) ColumnMapping {
	m := NewColumnMapping()
	for i, h := range header {
		v := normalHeader(h)
		switch {
		case m.Ring < 0 && matchesAlias(v, headerAliases["ring"]):
			m.Ring = i
		case m.Name < 0 && matchesAlias(v, headerAliases["name"]):
			m.Name = i
		case m.Sex < 0 && matchesAlias(v, headerAliases["sex"]):
			m.Sex = i
		case m.Strain < 0 && matchesAlias(v, headerAliases["strain"]):
			m.Strain = i
		case m.Loft < 0 && matchesAlias(v, headerAliases["loft"]):
			m.Loft = i
		case m.BirthDate < 0 && matchesAlias(v, headerAliases["birthDate"]):
			m.BirthDate = i
		case m.Colour < 0 && matchesAlias(v, headerAliases["colour"]):
			m.Colour = i
		case m.Notes < 0 && matchesAlias(v, headerAliases["notes"]):
			m.Notes = i
		}
	}
	return m
}

// ParseCSV reads a comma or semicolon separated file. A wrong number of
// fields is kept as a row so the preview can report it.
func ParseCSV(r io.Reader) (*CSVSheet, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, invalid(KeyImportEmpty, "")
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	comma := ','
	if bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		comma = ';'
	}
	cr := csv.NewReader(bytes.NewReader(data))
	cr.Comma = comma
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	records, err := cr.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return nil, invalid(KeyImportEmpty, "")
	}
	sheet := &CSVSheet{Header: make([]string, len(records[0]))}
	for i, h := range records[0] {
		sheet.Header[i] = strings.TrimSpace(h)
	}
	for _, rec := range records[1:] {
		sheet.Rows = append(sheet.Rows, rec)
	}
	return sheet, nil
}

func field(row []string, index int) string {
	if index < 0 || index >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[index])
}

// ResolveLoft accepts either an internal id or a loft name. The bool is false
// when neither matches; callers report the rejection in their own language.
func (s *Store) ResolveLoft(value string) (string, bool, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", false, nil
	}
	found, err := s.exists("loft", value)
	if err != nil {
		return "", false, err
	}
	if found {
		return value, true, nil
	}
	var id string
	err = s.db.QueryRow(`SELECT id FROM loft WHERE lower(name) = lower(?) ORDER BY id LIMIT 1`,
		value).Scan(&id)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

func issueOf(err error) (ImportIssue, bool) {
	var e *Error
	if !errors.As(err, &e) {
		return ImportIssue{}, false
	}
	return ImportIssue{Key: e.Key, Value: e.Value}, true
}

// PreviewImport validates every row without writing anything. It also finds
// repeated rings inside the file, which a row-by-row database check cannot
// see before the first row is inserted.
func (s *Store) PreviewImport(req ImportRequest) ([]ImportRow, error) {
	if req.Mapping.Ring < 0 {
		return nil, invalid(KeyImportMappingMissing, "ring")
	}
	if len(req.Sheet.Rows) == 0 {
		return nil, invalid(KeyImportEmpty, "")
	}
	if req.Mapping.Loft < 0 {
		found, err := s.exists("loft", req.LoftID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, invalid(KeyImportLoftMissing, req.LoftID)
		}
	}

	preview := make([]ImportRow, 0, len(req.Sheet.Rows))
	seen := make(map[string]int)
	for i, raw := range req.Sheet.Rows {
		row := ImportRow{Line: i + 2}
		if len(raw) != len(req.Sheet.Header) {
			row.Issues = append(row.Issues, ImportIssue{
				Key: KeyImportRowLength, Value: strconv.Itoa(len(raw)),
			})
		}
		loftID, loftOK := req.LoftID, true
		if req.Mapping.Loft >= 0 {
			value := field(raw, req.Mapping.Loft)
			id, ok, err := s.ResolveLoft(value)
			if err != nil {
				return nil, err
			}
			loftOK = ok
			if ok {
				loftID = id
			} else {
				row.Issues = append(row.Issues, ImportIssue{
					Key: KeyImportLoftMissing, Value: value,
				})
			}
		}
		row.input = PigeonInput{
			LoftID:    loftID,
			Ring:      field(raw, req.Mapping.Ring),
			Name:      field(raw, req.Mapping.Name),
			Sex:       field(raw, req.Mapping.Sex),
			Strain:    field(raw, req.Mapping.Strain),
			BirthDate: field(raw, req.Mapping.BirthDate),
			Colour:    field(raw, req.Mapping.Colour),
			Notes:     field(raw, req.Mapping.Notes),
		}
		row.Ring, row.Name = row.input.Ring, row.input.Name

		if loftOK {
			if _, err := s.preparePigeon(row.input, "ativo", ""); err != nil {
				issue, ok := issueOf(err)
				if !ok {
					return nil, err
				}
				row.Issues = append(row.Issues, issue)
			} else {
				r, _ := ring.Parse(strings.TrimSpace(row.input.Ring))
				key := strings.ToUpper(r.String())
				if first, repeated := seen[key]; repeated {
					row.Issues = append(row.Issues, ImportIssue{
						Key: KeyImportDuplicateInFile, Value: strconv.Itoa(first),
					})
				} else {
					seen[key] = row.Line
				}
			}
		}
		row.Valid = len(row.Issues) == 0
		preview = append(preview, row)
	}
	return preview, nil
}

// ImportPigeons writes only the rows that passed the preview. Each insert is
// checked again, so a change between preview and import cannot write a bad
// bird.
func (s *Store) ImportPigeons(req ImportRequest) (*ImportReport, error) {
	preview, err := s.PreviewImport(req)
	if err != nil {
		return nil, err
	}
	report := &ImportReport{Total: len(preview)}
	for _, row := range preview {
		if !row.Valid {
			report.Rejected = append(report.Rejected, row)
			continue
		}
		bird, err := s.CreatePigeon(row.input)
		if err != nil {
			issue, ok := issueOf(err)
			if !ok {
				return nil, err
			}
			row.Issues = append(row.Issues, issue)
			row.Valid = false
			report.Rejected = append(report.Rejected, row)
			continue
		}
		report.IDs = append(report.IDs, bird.ID)
	}
	report.Imported = len(report.IDs)
	return report, nil
}
