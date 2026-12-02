// SPDX-License-Identifier: MIT

package store

import (
	"strconv"
	"time"
)

// Loft is one pigeon loft. Optional text fields are empty strings rather
// than nulls when read back.
type Loft struct {
	ID        string
	Name      string
	Owner     string
	Address   string
	Country   string
	Phone     string
	Email     string
	Notes     string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// LoftInput is the data a caller supplies when creating or updating a loft.
type LoftInput struct {
	Name    string
	Owner   string
	Address string
	Country string
	Phone   string
	Email   string
	Notes   string
}

const loftColumns = `id, name, COALESCE(owner,''), COALESCE(address,''),
	COALESCE(country,''), COALESCE(phone,''), COALESCE(email,''),
	COALESCE(notes,''), created_at, updated_at`

func (s *Store) scanLoft(row interface{ Scan(...any) error }) (*Loft, error) {
	var l Loft
	var owner, address, country, phone, email, notes, created, updated string
	err := row.Scan(&l.ID, &l.Name, &owner, &address, &country, &phone,
		&email, &notes, &created, &updated)
	if err != nil {
		return nil, err
	}
	l.Owner, l.Address, l.Country = owner, address, country
	l.Phone, l.Email, l.Notes = phone, email, notes
	l.CreatedAt, l.UpdatedAt = stamp(created), stamp(updated)
	return &l, nil
}

// CreateLoft stores a new loft and returns it with its generated id.
func (s *Store) CreateLoft(in LoftInput) (*Loft, error) {
	name, err := required(in.Name, KeyLoftNameRequired)
	if err != nil {
		return nil, err
	}
	id, now := newID(), nowStamp()
	_, err = s.db.Exec(`INSERT INTO loft
		(id, name, owner, address, country, phone, email, notes, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, name, in.Owner, in.Address, in.Country, in.Phone, in.Email, in.Notes, now, now)
	if err != nil {
		return nil, err
	}
	return s.GetLoft(id)
}

// GetLoft returns the loft with id, or sql.ErrNoRows when it does not exist.
func (s *Store) GetLoft(id string) (*Loft, error) {
	return s.scanLoft(s.db.QueryRow(`SELECT `+loftColumns+` FROM loft WHERE id = ?`, id))
}

// ListLofts returns every loft ordered by name.
func (s *Store) ListLofts() ([]Loft, error) {
	rows, err := s.db.Query(`SELECT ` + loftColumns + ` FROM loft ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Loft
	for rows.Next() {
		l, err := s.scanLoft(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	return out, rows.Err()
}

// UpdateLoft replaces the editable fields of an existing loft.
func (s *Store) UpdateLoft(id string, in LoftInput) error {
	name, err := required(in.Name, KeyLoftNameRequired)
	if err != nil {
		return err
	}
	result, err := s.db.Exec(`UPDATE loft SET name=?, owner=?, address=?, country=?,
		phone=?, email=?, notes=?, updated_at=? WHERE id=?`,
		name, in.Owner, in.Address, in.Country, in.Phone, in.Email, in.Notes, nowStamp(), id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyLoftMissing, id)
	}
	return nil
}

// DeleteLoft removes an empty loft. A loft with pigeons is kept so that no
// bird silently loses its owner.
func (s *Store) DeleteLoft(id string) error {
	found, err := s.exists("loft", id)
	if err != nil {
		return err
	}
	if !found {
		return invalid(KeyLoftMissing, id)
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM pigeon WHERE loft_id = ?`, id).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return invalid(KeyLoftNotEmpty, id)
	}
	_, err = s.db.Exec(`DELETE FROM loft WHERE id = ?`, id)
	return err
}

// Contact is a person or organisation linked to a loft or kept as a general
// address book entry.
type Contact struct {
	ID       string
	Name     string
	Entity   string
	EntityID string
	Role     string
	Team     string
	Phone    string
	Email    string
	Address  string
	Notes    string
	PhotoID  string
}

// ContactInput is the data supplied when adding a contact.
type ContactInput struct {
	Name     string
	Entity   string
	EntityID string
	Role     string
	Team     string
	Phone    string
	Email    string
	Address  string
	Notes    string
}

const contactColumns = `id, name, COALESCE(entity,''), COALESCE(entity_id,''),
	COALESCE(role,''), COALESCE(team,''), COALESCE(phone,''), COALESCE(email,''),
	COALESCE(address,''), COALESCE(notes,''), COALESCE(photo_id,'')`

func (s *Store) scanContact(row interface{ Scan(...any) error }) (*Contact, error) {
	var c Contact
	err := row.Scan(&c.ID, &c.Name, &c.Entity, &c.EntityID, &c.Role,
		&c.Team, &c.Phone, &c.Email, &c.Address, &c.Notes, &c.PhotoID)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// AddContact stores a contact. A contact for a loft must name an existing one.
func (s *Store) AddContact(in ContactInput) (*Contact, error) {
	name, err := required(in.Name, KeyContactNameRequired)
	if err != nil {
		return nil, err
	}
	if in.Entity == "loft" {
		found, err := s.exists("loft", in.EntityID)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, invalid(KeyContactEntityMissing, in.EntityID)
		}
	}
	id := newID()
	_, err = s.db.Exec(`INSERT INTO contact
		(id, name, entity, entity_id, role, team, phone, email, address, notes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, name, in.Entity, in.EntityID, in.Role, in.Team, in.Phone,
		in.Email, in.Address, in.Notes)
	if err != nil {
		return nil, err
	}
	return s.GetContact(id)
}

// GetContact returns a contact by id.
func (s *Store) GetContact(id string) (*Contact, error) {
	return s.scanContact(s.db.QueryRow(`SELECT `+contactColumns+` FROM contact WHERE id = ?`, id))
}

// AllContacts returns every contact, general and loft-bound, ordered by name.
func (s *Store) AllContacts() ([]Contact, error) {
	rows, err := s.db.Query(`SELECT ` + contactColumns + ` FROM contact ORDER BY name, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		c, err := s.scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// Contacts lists the contacts of one entity, ordered by name.
func (s *Store) Contacts(entity, entityID string) ([]Contact, error) {
	rows, err := s.db.Query(`SELECT `+contactColumns+`
		FROM contact WHERE entity = ? AND entity_id = ? ORDER BY name, id`, entity, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		c, err := s.scanContact(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

// UpdateContact replaces the editable fields of an existing contact. A
// contact for a loft must keep naming an existing one.
func (s *Store) UpdateContact(id string, in ContactInput) error {
	name, err := required(in.Name, KeyContactNameRequired)
	if err != nil {
		return err
	}
	if in.Entity == "loft" {
		found, err := s.exists("loft", in.EntityID)
		if err != nil {
			return err
		}
		if !found {
			return invalid(KeyContactEntityMissing, in.EntityID)
		}
	}
	result, err := s.db.Exec(`UPDATE contact SET name=?, entity=?, entity_id=?,
		role=?, team=?, phone=?, email=?, address=?, notes=? WHERE id=?`,
		name, in.Entity, in.EntityID, in.Role, in.Team, in.Phone, in.Email,
		in.Address, in.Notes, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyContactMissing, id)
	}
	return nil
}

// DeleteContact removes an unreferenced contact. A contact used as a breeder,
// owner or transfer party is kept so history is not silently rewritten.
func (s *Store) DeleteContact(id string) error {
	found, err := s.exists("contact", id)
	if err != nil {
		return err
	}
	if !found {
		return invalid(KeyContactMissing, id)
	}
	queries := []string{
		`SELECT count(*) FROM pigeon WHERE breeder_id = ?`,
		`SELECT count(*) FROM pigeon WHERE owner_id = ?`,
		`SELECT count(*) FROM transfer WHERE from_contact = ?`,
		`SELECT count(*) FROM transfer WHERE to_contact = ?`,
	}
	references := 0
	for _, query := range queries {
		var n int
		if err := s.db.QueryRow(query, id).Scan(&n); err != nil {
			return err
		}
		references += n
	}
	if references > 0 {
		return invalid(KeyContactInUse, strconv.Itoa(references))
	}
	result, err := s.db.Exec(`DELETE FROM contact WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyContactMissing, id)
	}
	return nil
}
