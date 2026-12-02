// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/nasp2000/columgo/internal/core/ring"
)

// Pigeon is one bird. Its ring is data: it can be searched and corrected,
// while internal identity is the generated id.
type Pigeon struct {
	ID             string
	LoftID         string
	Code           string
	Ring           string
	RingCountry    string
	RingYear       int
	RingSeries     string
	RingNumber     string
	ERing          string
	Name           string
	Sex            string
	BirthDate      string
	BirthPrecision string
	Colour         string
	Pattern        string
	Strain         string
	Race           string
	Eyes           string
	Feather        string
	Wing           string
	Aspect         string
	OriginCountry  string
	SireID         string
	DamID          string
	SireOrigin     string
	DamOrigin      string
	Status         string
	EntryDate      string
	ExitDate       string
	PhotoID        string
	Notes          string
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// PigeonInput is the data a caller supplies for a new or edited bird. Empty
// sex and birth precision get the documented defaults.
type PigeonInput struct {
	LoftID         string
	Ring           string
	ERing          string
	Name           string
	Sex            string
	BirthDate      string
	BirthPrecision string
	Colour         string
	Pattern        string
	Strain         string
	Race           string
	Eyes           string
	Feather        string
	Wing           string
	Aspect         string
	OriginCountry  string
	SireID         string
	DamID          string
	SireOrigin     string
	DamOrigin      string
	Notes          string
}

// PigeonFilter narrows a list; Query matches ring, ring number, name and code.
type PigeonFilter struct {
	LoftID string
	Query  string
	Sex    string
	Status string
}

const pigeonColumns = `id, loft_id, COALESCE(code,''), COALESCE(ring,''),
	COALESCE(ring_country,''), COALESCE(ring_year,0), COALESCE(ring_series,''),
	COALESCE(ring_number,''), COALESCE(e_ring,''), COALESCE(name,''), sex,
	COALESCE(birth_date,''), birth_precision, COALESCE(colour,''),
	COALESCE(pattern,''), COALESCE(strain,''), COALESCE(race,''),
	COALESCE(eyes,''), COALESCE(feather,''), COALESCE(wing,''),
	COALESCE(aspect,''), COALESCE(origin_country,''), COALESCE(sire_id,''),
	COALESCE(dam_id,''), COALESCE(sire_origin,''), COALESCE(dam_origin,''),
	status, COALESCE(entry_date,''),
	COALESCE(exit_date,''), COALESCE(photo_id,''), COALESCE(notes,''),
	created_at, updated_at`

var (
	validSex       = map[string]bool{"M": true, "F": true, "?": true}
	validPrecision = map[string]bool{
		"dia": true, "mes": true, "ano": true, "desconhecida": true,
	}
	validStatus = map[string]bool{
		"ativo": true, "reprodutor": true, "voador": true, "vendido": true,
		"oferecido": true, "perdido": true, "falecido": true, "arquivado": true,
	}
)

type pigeonValues struct {
	input     PigeonInput
	ringText  string
	country   string
	year      int
	series    string
	number    string
	sex       string
	precision string
	status    string
}

// preparePigeon validates a write and returns the normalised values. The
// duplicate check skips excludeID so an unchanged edit stays valid.
func (s *Store) preparePigeon(in PigeonInput, status, excludeID string) (*pigeonValues, error) {
	raw := strings.TrimSpace(in.Ring)
	if raw == "" {
		return nil, invalid(KeyRingRequired, in.Ring)
	}
	r, err := ring.Parse(raw)
	if err != nil {
		return nil, invalid(KeyRingInvalid, in.Ring)
	}
	if err := r.Validate(); err != nil {
		return nil, invalid(KeyRingInvalid, in.Ring)
	}

	var duplicates int
	err = s.db.QueryRow(`SELECT count(*) FROM pigeon
		WHERE (upper(COALESCE(ring,'')) = upper(?)
		       OR (COALESCE(ring_number,'') <> '' AND upper(ring_number) = upper(?)))
		  AND id <> ?`, r.String(), r.Number, excludeID).Scan(&duplicates)
	if err != nil {
		return nil, err
	}
	if duplicates > 0 {
		return nil, invalid(KeyRingDuplicate, in.Ring)
	}

	loftID := strings.TrimSpace(in.LoftID)
	found, err := s.exists("loft", loftID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyLoftMissing, in.LoftID)
	}

	sex := strings.ToUpper(strings.TrimSpace(in.Sex))
	if sex == "" {
		sex = "?"
	}
	if !validSex[sex] {
		return nil, invalid(KeySexInvalid, in.Sex)
	}

	precision := strings.TrimSpace(in.BirthPrecision)
	if precision == "" {
		precision = "desconhecida"
	}
	if !validPrecision[precision] {
		return nil, invalid(KeyPrecisionInvalid, in.BirthPrecision)
	}

	if status == "" {
		status = "ativo"
	}
	if !validStatus[status] {
		return nil, invalid(KeyStatusInvalid, status)
	}
	if err := s.validateParentLinks(excludeID, in.SireID, in.DamID); err != nil {
		return nil, err
	}
	if err := preparePedigreeFields(&in); err != nil {
		return nil, err
	}

	return &pigeonValues{
		input:     in,
		ringText:  r.String(),
		country:   r.Country,
		year:      r.Year,
		series:    r.Series,
		number:    r.Number,
		sex:       sex,
		precision: precision,
		status:    status,
	}, nil
}

type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// preparePedigreeFields normalises the D17 fields. A textual parent origin is
// only kept while that parent is unlinked: a linked bird is the single source
// of its own origin, so supplying both is rejected instead of silently
// choosing one.
func preparePedigreeFields(in *PigeonInput) error {
	in.OriginCountry = strings.TrimSpace(in.OriginCountry)
	in.SireOrigin = strings.TrimSpace(in.SireOrigin)
	in.DamOrigin = strings.TrimSpace(in.DamOrigin)
	if strings.TrimSpace(in.SireID) != "" && in.SireOrigin != "" {
		return invalid(KeySireOriginLinked, in.SireOrigin)
	}
	if strings.TrimSpace(in.DamID) != "" && in.DamOrigin != "" {
		return invalid(KeyDamOriginLinked, in.DamOrigin)
	}
	for _, field := range []struct {
		dimension string
		value     *string
	}{
		{PhenotypeRace, &in.Race},
		{PhenotypeEyes, &in.Eyes},
		{PhenotypeFeather, &in.Feather},
		{PhenotypeWing, &in.Wing},
		{PhenotypeAspect, &in.Aspect},
	} {
		code, err := normalisePhenotype(field.dimension, *field.value)
		if err != nil {
			return err
		}
		*field.value = code
	}
	return nil
}

// insertPigeon writes an already validated bird. Both *sql.DB and *sql.Tx
// satisfy sqlExecer, so a clutch of offspring is written atomically.
func insertPigeon(exec sqlExecer, v *pigeonValues, id, now string) error {
	_, err := exec.Exec(`INSERT INTO pigeon
		(id, loft_id, ring, ring_country, ring_year, ring_series, ring_number,
		 e_ring, name, sex, birth_date, birth_precision, colour, pattern,
		 strain, race, eyes, feather, wing, aspect, origin_country,
		 sire_id, dam_id, sire_origin, dam_origin, status, notes,
		 created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,
		 ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, v.input.LoftID, v.ringText, v.country, v.year, v.series, v.number,
		v.input.ERing, v.input.Name, v.sex, v.input.BirthDate, v.precision,
		v.input.Colour, v.input.Pattern, v.input.Strain, v.input.Race,
		v.input.Eyes, v.input.Feather, v.input.Wing, v.input.Aspect,
		v.input.OriginCountry, nullableText(v.input.SireID),
		nullableText(v.input.DamID), v.input.SireOrigin, v.input.DamOrigin,
		v.status, v.input.Notes, now, now)
	if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
		return invalid(KeyRingDuplicate, v.input.Ring)
	}
	return err
}

// CreatePigeon stores a new bird after validating its ring, sex and loft.
func (s *Store) CreatePigeon(in PigeonInput) (*Pigeon, error) {
	v, err := s.preparePigeon(in, "ativo", "")
	if err != nil {
		return nil, err
	}
	id, now := newID(), nowStamp()
	if err := insertPigeon(s.db, v, id, now); err != nil {
		return nil, err
	}
	return s.GetPigeon(id)
}

func (s *Store) scanPigeon(row interface{ Scan(...any) error }) (*Pigeon, error) {
	var p Pigeon
	var created, updated string
	err := row.Scan(&p.ID, &p.LoftID, &p.Code, &p.Ring, &p.RingCountry,
		&p.RingYear, &p.RingSeries, &p.RingNumber, &p.ERing, &p.Name, &p.Sex,
		&p.BirthDate, &p.BirthPrecision, &p.Colour, &p.Pattern, &p.Strain,
		&p.Race, &p.Eyes, &p.Feather, &p.Wing, &p.Aspect, &p.OriginCountry,
		&p.SireID, &p.DamID, &p.SireOrigin, &p.DamOrigin, &p.Status, &p.EntryDate,
		&p.ExitDate, &p.PhotoID, &p.Notes, &created, &updated)
	if err != nil {
		return nil, err
	}
	p.CreatedAt, p.UpdatedAt = stamp(created), stamp(updated)
	return &p, nil
}

// GetPigeon returns a bird by id, or sql.ErrNoRows when it is unknown.
func (s *Store) GetPigeon(id string) (*Pigeon, error) {
	return s.scanPigeon(s.db.QueryRow(`SELECT `+pigeonColumns+` FROM pigeon WHERE id = ?`, id))
}

// GetPigeonByRing finds a bird by its ring in any written form. An unknown
// ring is a store.Error carrying KeyPigeonMissing.
func (s *Store) GetPigeonByRing(raw string) (*Pigeon, error) {
	r, err := ring.Parse(strings.TrimSpace(raw))
	if err != nil {
		return nil, invalid(KeyRingInvalid, raw)
	}
	if err := r.Validate(); err != nil {
		return nil, invalid(KeyRingInvalid, raw)
	}
	p, err := s.scanPigeon(s.db.QueryRow(`SELECT `+pigeonColumns+` FROM pigeon
		WHERE upper(COALESCE(ring,'')) = upper(?)
		   OR (COALESCE(ring_number,'') <> '' AND upper(ring_number) = upper(?))
		ORDER BY id LIMIT 1`, r.String(), r.Number))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, invalid(KeyPigeonMissing, raw)
	}
	if err != nil {
		return nil, err
	}
	return p, nil
}

// ParentOrigins resolves the origin of a bird's sire and dam for display. A
// linked parent supplies its own origin_country, so the textual field is only
// read while that parent stays unlinked (D17).
func (s *Store) ParentOrigins(p *Pigeon) (sireOrigin, damOrigin string, err error) {
	sireOrigin, err = s.parentOrigin(p.SireID, p.SireOrigin)
	if err != nil {
		return "", "", err
	}
	damOrigin, err = s.parentOrigin(p.DamID, p.DamOrigin)
	if err != nil {
		return "", "", err
	}
	return sireOrigin, damOrigin, nil
}

func (s *Store) parentOrigin(parentID, text string) (string, error) {
	if strings.TrimSpace(parentID) == "" {
		return text, nil
	}
	parent, err := s.GetPigeon(parentID)
	if err != nil {
		return "", err
	}
	return parent.OriginCountry, nil
}

// UpdatePigeon replaces the editable fields of an existing bird, including
// its code and status. Use ArchivePigeon for the conventional archive path.
func (s *Store) UpdatePigeon(p Pigeon) error {
	in := PigeonInput{
		LoftID: p.LoftID, Ring: p.Ring, ERing: p.ERing, Name: p.Name,
		Sex: p.Sex, BirthDate: p.BirthDate, BirthPrecision: p.BirthPrecision,
		Colour: p.Colour, Pattern: p.Pattern, Strain: p.Strain,
		Race: p.Race, Eyes: p.Eyes, Feather: p.Feather, Wing: p.Wing,
		Aspect: p.Aspect, OriginCountry: p.OriginCountry,
		SireID: p.SireID, DamID: p.DamID, SireOrigin: p.SireOrigin,
		DamOrigin: p.DamOrigin, Notes: p.Notes,
	}
	v, err := s.preparePigeon(in, p.Status, p.ID)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(`UPDATE pigeon SET code=?, loft_id=?, ring=?, ring_country=?,
		ring_year=?, ring_series=?, ring_number=?, e_ring=?, name=?, sex=?,
		birth_date=?, birth_precision=?, colour=?, pattern=?, strain=?,
		race=?, eyes=?, feather=?, wing=?, aspect=?, origin_country=?,
		sire_id=?, dam_id=?, sire_origin=?, dam_origin=?, status=?, notes=?,
		updated_at=? WHERE id=?`,
		nullableText(p.Code), v.input.LoftID, v.ringText, v.country, v.year, v.series, v.number,
		v.input.ERing, v.input.Name, v.sex, v.input.BirthDate, v.precision,
		v.input.Colour, v.input.Pattern, v.input.Strain, v.input.Race,
		v.input.Eyes, v.input.Feather, v.input.Wing, v.input.Aspect,
		v.input.OriginCountry, nullableText(v.input.SireID),
		nullableText(v.input.DamID), v.input.SireOrigin, v.input.DamOrigin,
		v.status, v.input.Notes, nowStamp(), p.ID)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return invalid(KeyRingDuplicate, in.Ring)
		}
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyPigeonMissing, p.ID)
	}
	return nil
}

// ArchivePigeon keeps the bird and its history but takes it out of active
// lists. Birds with history are never physically deleted.
func (s *Store) ArchivePigeon(id string) error {
	result, err := s.db.Exec(`UPDATE pigeon SET status='arquivado', updated_at=? WHERE id=?`,
		nowStamp(), id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyPigeonMissing, id)
	}
	return nil
}

// ListPigeons returns birds matching every non-empty filter, ordered by ring.
func (s *Store) ListPigeons(f PigeonFilter) ([]Pigeon, error) {
	query := `SELECT ` + pigeonColumns + ` FROM pigeon WHERE 1=1`
	var args []any
	if v := strings.TrimSpace(f.LoftID); v != "" {
		query += ` AND loft_id = ?`
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Sex); v != "" {
		query += ` AND sex = ?`
		args = append(args, strings.ToUpper(v))
	}
	if v := strings.TrimSpace(f.Status); v != "" {
		query += ` AND status = ?`
		args = append(args, v)
	}
	if v := strings.TrimSpace(f.Query); v != "" {
		query += ` AND (instr(lower(COALESCE(ring,'')), lower(?)) > 0
			OR instr(lower(COALESCE(ring_number,'')), lower(?)) > 0
			OR instr(lower(COALESCE(name,'')), lower(?)) > 0
			OR instr(lower(COALESCE(code,'')), lower(?)) > 0)`
		for i := 0; i < 4; i++ {
			args = append(args, v)
		}
	}
	query += ` ORDER BY COALESCE(ring_number,''), COALESCE(ring,''), id`

	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Pigeon
	for rows.Next() {
		p, err := s.scanPigeon(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}
