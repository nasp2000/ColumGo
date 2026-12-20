// SPDX-License-Identifier: MIT

package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Generated document kinds. Both are A4 PDFs recorded against one pigeon;
// the layout engine and the store treat them identically apart from the kind.
const (
	DocumentPedigree = "pedigree"
	DocumentFlyer    = "flyer"
)

// Document is a generated file recorded against one pigeon. Path is relative
// to the folder that holds the database, so the whole folder stays portable.
type Document struct {
	ID         string
	Kind       string
	TemplateID string
	EntityID   string
	Path       string
	SHA256     string
	Params     string
	CreatedAt  time.Time
}

// DocumentInput describes a generated file to store. Data is copied, never
// moved; Params is an optional JSON object with the generation settings.
type DocumentInput struct {
	Kind       string
	TemplateID string
	EntityID   string
	Params     string
	Data       []byte
}

const documentColumns = `id, kind, COALESCE(template_id,''), COALESCE(entity_id,''),
	path, COALESCE(sha256,''), COALESCE(params,''), created_at`

func (s *Store) scanDocument(row interface{ Scan(...any) error }) (*Document, error) {
	var d Document
	var created string
	err := row.Scan(&d.ID, &d.Kind, &d.TemplateID, &d.EntityID, &d.Path,
		&d.SHA256, &d.Params, &created)
	if err != nil {
		return nil, err
	}
	d.CreatedAt = stamp(created)
	return &d, nil
}

// DocumentPath returns the absolute location of a recorded document. Paths
// outside the data folder are refused by returning an empty path.
func (s *Store) DocumentPath(d *Document) string {
	p, err := storedPath(filepath.Dir(s.Path()), d.Path)
	if err != nil {
		return ""
	}
	return p
}

// RecordDocument writes a generated file beside the database and records its
// identity, checksum and settings. A failed insert removes the file, so the
// table never points at a missing document.
func (s *Store) RecordDocument(in DocumentInput) (*Document, error) {
	kind := strings.TrimSpace(in.Kind)
	if kind != DocumentPedigree && kind != DocumentFlyer {
		return nil, invalid(KeyDocumentKindInvalid, kind)
	}
	template := strings.TrimSpace(in.TemplateID)
	if template == "" {
		return nil, invalid(KeyDocumentTemplateRequired, template)
	}
	entity := strings.TrimSpace(in.EntityID)
	if entity == "" {
		return nil, invalid(KeyDocumentEntityMissing, entity)
	}
	found, err := s.exists("pigeon", entity)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyPigeonMissing, entity)
	}
	if len(in.Data) == 0 {
		return nil, invalid(KeyDocumentEmpty, template)
	}
	if len(in.Data) > MaxAttachmentBytes {
		return nil, invalid(KeyDocumentTooLarge, template)
	}
	if in.Params != "" && !json.Valid([]byte(in.Params)) {
		return nil, invalid(KeyDocumentParamsInvalid, in.Params)
	}

	id := newID()
	rel := path.Join("documents", id+".pdf")
	abs := s.DocumentPath(&Document{Path: rel})
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return nil, err
	}
	tmp := abs + ".tmp"
	os.Remove(tmp)
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	if _, err := out.Write(in.Data); err != nil {
		out.Close()
		os.Remove(tmp)
		return nil, err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	if err := os.Rename(tmp, abs); err != nil {
		os.Remove(tmp)
		return nil, err
	}

	sum := sha256.Sum256(in.Data)
	created := nowStamp()
	_, err = s.db.Exec(`INSERT INTO document
		(id, kind, template_id, entity_id, path, sha256, params, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, kind, template, entity, rel, hex.EncodeToString(sum[:]), in.Params, created)
	if err != nil {
		os.Remove(abs)
		return nil, err
	}
	return &Document{
		ID: id, Kind: kind, TemplateID: template, EntityID: entity,
		Path: rel, SHA256: hex.EncodeToString(sum[:]), Params: in.Params,
		CreatedAt: stamp(created),
	}, nil
}

// Documents lists the recorded files of one pigeon, newest first. An empty
// entity id lists every recorded document.
func (s *Store) Documents(entityID string) ([]Document, error) {
	query := `SELECT ` + documentColumns + ` FROM document`
	var args []any
	if entityID != "" {
		query += ` WHERE entity_id = ?`
		args = append(args, entityID)
	}
	query += ` ORDER BY created_at DESC, id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Document
	for rows.Next() {
		d, err := s.scanDocument(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *d)
	}
	return out, rows.Err()
}
