// SPDX-License-Identifier: MIT

package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	// AttachmentPigeon, AttachmentLoft and AttachmentContact are the entity
	// types that can own files. Unknown types are rejected instead of leaving
	// orphan rows.
	AttachmentPigeon  = "pigeon"
	AttachmentLoft    = "loft"
	AttachmentContact = "contact"

	// MaxAttachmentBytes keeps a portable database folder manageable.
	MaxAttachmentBytes = 20 << 20
)

var imageMIME = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
	"image/tiff": true,
}

var mimeExtension = map[string]string{
	"image/jpeg":       ".jpg",
	"image/png":        ".png",
	"image/gif":        ".gif",
	"image/webp":       ".webp",
	"image/tiff":       ".tif",
	"application/pdf":  ".pdf",
	"text/plain":       ".txt",
	"text/csv":         ".csv",
	"application/json": ".json",
}

// Attachment is a file owned by one entity. Path is relative to the folder
// that holds the database, so a backup of the whole folder stays portable.
type Attachment struct {
	ID           string
	EntityType   string
	EntityID     string
	Path         string
	OriginalName string
	MIME         string
	Size         int64
	SHA256       string
	CreatedAt    time.Time
}

// AddAttachmentInput describes a file to store. Data is copied, never moved.
type AddAttachmentInput struct {
	EntityType   string
	EntityID     string
	OriginalName string
	MIME         string
	Data         []byte
}

const attachmentColumns = `id, entity_type, entity_id, path,
	COALESCE(original_name,''), mime, size, COALESCE(sha256,''), created_at`

func (s *Store) scanAttachment(row interface{ Scan(...any) error }) (*Attachment, error) {
	var a Attachment
	var created string
	err := row.Scan(&a.ID, &a.EntityType, &a.EntityID, &a.Path, &a.OriginalName,
		&a.MIME, &a.Size, &a.SHA256, &created)
	if err != nil {
		return nil, err
	}
	a.CreatedAt = stamp(created)
	return &a, nil
}

func existsIn(tx *sql.Tx, table, id string) (bool, error) {
	var n int
	err := tx.QueryRow("SELECT count(*) FROM "+table+" WHERE id = ?", id).Scan(&n)
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

func safeName(name string) (string, error) {
	clean := path.Base(strings.TrimSpace(strings.ReplaceAll(name, "\\", "/")))
	if clean == "" || clean == "." || clean == "/" || clean == ".." {
		return "", invalid(KeyAttachmentName, name)
	}
	return clean, nil
}

func fileExtension(mediaType, original string) string {
	if ext, ok := mimeExtension[mediaType]; ok {
		return ext
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(original)), ".")
	if ext == "" || len(ext) > 5 {
		return ""
	}
	for _, r := range ext {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return ""
		}
	}
	return "." + ext
}

// AttachmentPath returns the absolute location of a stored file. Paths that
// would escape the data folder yield an empty path instead of being joined.
func (s *Store) AttachmentPath(a *Attachment) string {
	p, err := storedPath(filepath.Dir(s.Path()), a.Path)
	if err != nil {
		return ""
	}
	return p
}

// addAttachment validates and stores a file, then inserts its row in tx.
// The caller owns the transaction and removes the file if it rolls back.
func (s *Store) addAttachment(tx *sql.Tx, in AddAttachmentInput) (*Attachment, error) {
	if in.EntityType != AttachmentPigeon && in.EntityType != AttachmentLoft &&
		in.EntityType != AttachmentContact {
		return nil, invalid(KeyAttachmentTypeInvalid, in.EntityType)
	}
	name, err := safeName(in.OriginalName)
	if err != nil {
		return nil, err
	}
	mediaType, _, err := mime.ParseMediaType(in.MIME)
	if err != nil || mediaType == "" || len(mediaType) > 100 {
		return nil, invalid(KeyAttachmentMIME, in.MIME)
	}
	if len(in.Data) == 0 {
		return nil, invalid(KeyAttachmentEmpty, name)
	}
	if len(in.Data) > MaxAttachmentBytes {
		return nil, invalid(KeyAttachmentLarge, name)
	}
	table := "pigeon"
	switch in.EntityType {
	case AttachmentLoft:
		table = "loft"
	case AttachmentContact:
		table = "contact"
	}
	found, err := existsIn(tx, table, in.EntityID)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, invalid(KeyAttachmentEntity, in.EntityID)
	}

	id := newID()
	rel := path.Join("media", id+fileExtension(mediaType, name))
	abs := s.AttachmentPath(&Attachment{Path: rel})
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
	inserted := false
	defer func() {
		if !inserted {
			os.Remove(abs)
		}
	}()

	sum := sha256.Sum256(in.Data)
	created := nowStamp()
	_, err = tx.Exec(`INSERT INTO attachment
		(id, entity_type, entity_id, path, original_name, mime, size, sha256, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.EntityType, in.EntityID, rel, name, mediaType,
		len(in.Data), hex.EncodeToString(sum[:]), created)
	if err != nil {
		return nil, err
	}
	inserted = true
	return &Attachment{
		ID: id, EntityType: in.EntityType, EntityID: in.EntityID,
		Path: rel, OriginalName: name, MIME: mediaType,
		Size: int64(len(in.Data)), SHA256: hex.EncodeToString(sum[:]),
		CreatedAt: stamp(created),
	}, nil
}

// AddAttachment stores one file for an existing pigeon or loft.
func (s *Store) AddAttachment(in AddAttachmentInput) (*Attachment, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	a, err := s.addAttachment(tx, in)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return a, nil
}

// GetAttachment returns one file record by id. An unknown id is a store.Error
// carrying KeyAttachmentMissing, so callers can render a translated message.
func (s *Store) GetAttachment(id string) (*Attachment, error) {
	a, err := s.scanAttachment(s.db.QueryRow(`SELECT `+attachmentColumns+` FROM attachment WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, invalid(KeyAttachmentMissing, id)
	}
	return a, err
}

// ListAttachments lists the files of one entity, oldest first.
func (s *Store) ListAttachments(entityType, entityID string) ([]Attachment, error) {
	rows, err := s.db.Query(`SELECT `+attachmentColumns+`
		FROM attachment WHERE entity_type = ? AND entity_id = ?
		ORDER BY created_at, id`, entityType, entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Attachment
	for rows.Next() {
		a, err := s.scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

// setPhoto points the pigeon at one of its own image attachments.
func (s *Store) setPhoto(tx *sql.Tx, pigeonID, attachmentID string) error {
	found, err := existsIn(tx, "pigeon", pigeonID)
	if err != nil {
		return err
	}
	if !found {
		return invalid(KeyPigeonMissing, pigeonID)
	}
	var entityType, entityID, mediaType string
	err = tx.QueryRow(`SELECT entity_type, entity_id, mime FROM attachment WHERE id = ?`,
		attachmentID).Scan(&entityType, &entityID, &mediaType)
	if err == sql.ErrNoRows {
		return invalid(KeyAttachmentMissing, attachmentID)
	}
	if err != nil {
		return err
	}
	if entityType != AttachmentPigeon || entityID != pigeonID {
		return invalid(KeyPhotoWrongBird, attachmentID)
	}
	if !imageMIME[mediaType] {
		return invalid(KeyPhotoNotImage, mediaType)
	}
	_, err = tx.Exec(`UPDATE pigeon SET photo_id = ?, updated_at = ? WHERE id = ?`,
		attachmentID, nowStamp(), pigeonID)
	return err
}

// SetPigeonPhoto uses an existing image attachment as the bird's photo.
func (s *Store) SetPigeonPhoto(pigeonID, attachmentID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := s.setPhoto(tx, pigeonID, attachmentID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AddPigeonPhoto stores an image and makes it the bird's photo in one
// transaction. If the second step fails, the file is removed again.
func (s *Store) AddPigeonPhoto(pigeonID string, in AddAttachmentInput) (*Attachment, error) {
	in.EntityType, in.EntityID = AttachmentPigeon, pigeonID
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	a, err := s.addAttachment(tx, in)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := s.setPhoto(tx, pigeonID, a.ID); err != nil {
		tx.Rollback()
		os.Remove(s.AttachmentPath(a))
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		os.Remove(s.AttachmentPath(a))
		return nil, err
	}
	return a, nil
}

// ClearPigeonPhoto removes the photo link but keeps the file and its history.
func (s *Store) ClearPigeonPhoto(pigeonID string) error {
	result, err := s.db.Exec(`UPDATE pigeon SET photo_id = NULL, updated_at = ? WHERE id = ?`,
		nowStamp(), pigeonID)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return invalid(KeyPigeonMissing, pigeonID)
	}
	return nil
}

// setContactPhoto points a contact at one of its own image attachments.
func (s *Store) setContactPhoto(tx *sql.Tx, contactID, attachmentID string) error {
	found, err := existsIn(tx, "contact", contactID)
	if err != nil {
		return err
	}
	if !found {
		return invalid(KeyContactMissing, contactID)
	}
	var entityType, entityID, mediaType string
	err = tx.QueryRow(`SELECT entity_type, entity_id, mime FROM attachment WHERE id = ?`,
		attachmentID).Scan(&entityType, &entityID, &mediaType)
	if err == sql.ErrNoRows {
		return invalid(KeyAttachmentMissing, attachmentID)
	}
	if err != nil {
		return err
	}
	if entityType != AttachmentContact || entityID != contactID {
		return invalid(KeyPhotoWrongContact, attachmentID)
	}
	if !imageMIME[mediaType] {
		return invalid(KeyPhotoNotImage, mediaType)
	}
	_, err = tx.Exec(`UPDATE contact SET photo_id = ? WHERE id = ?`, attachmentID, contactID)
	return err
}

// SetContactPhoto uses an existing image attachment as the contact's photo.
func (s *Store) SetContactPhoto(contactID, attachmentID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	if err := s.setContactPhoto(tx, contactID, attachmentID); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// AddContactPhoto stores an image and makes it the contact's photo in one
// transaction. If the second step fails, the file is removed again.
func (s *Store) AddContactPhoto(contactID string, in AddAttachmentInput) (*Attachment, error) {
	in.EntityType, in.EntityID = AttachmentContact, contactID
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	a, err := s.addAttachment(tx, in)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	if err := s.setContactPhoto(tx, contactID, a.ID); err != nil {
		tx.Rollback()
		os.Remove(s.AttachmentPath(a))
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		os.Remove(s.AttachmentPath(a))
		return nil, err
	}
	return a, nil
}

// DeleteAttachment removes a file record and its bytes. A photo in use by a
// pigeon must be unlinked first.
func (s *Store) DeleteAttachment(id string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	var inUse int
	if err := tx.QueryRow(`SELECT count(*) FROM pigeon WHERE photo_id = ?`, id).Scan(&inUse); err != nil {
		tx.Rollback()
		return err
	}
	if inUse > 0 {
		tx.Rollback()
		return invalid(KeyAttachmentInUse, id)
	}
	if err := tx.QueryRow(`SELECT count(*) FROM contact WHERE photo_id = ?`, id).Scan(&inUse); err != nil {
		tx.Rollback()
		return err
	}
	if inUse > 0 {
		tx.Rollback()
		return invalid(KeyAttachmentInUse, id)
	}
	var rel string
	if err := tx.QueryRow(`SELECT path FROM attachment WHERE id = ?`, id).Scan(&rel); err != nil {
		tx.Rollback()
		if err == sql.ErrNoRows {
			return invalid(KeyAttachmentMissing, id)
		}
		return err
	}
	result, err := tx.Exec(`DELETE FROM attachment WHERE id = ?`, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		tx.Rollback()
		return err
	}
	if n == 0 {
		tx.Rollback()
		return invalid(KeyAttachmentMissing, id)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return os.Remove(filepath.Join(filepath.Dir(s.Path()), filepath.FromSlash(rel)))
}
