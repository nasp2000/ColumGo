// SPDX-License-Identifier: MIT

package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"strconv"
)

// PigeonDeleteBlockers reports how many direct children and how many other
// records still point at the bird. Both counts are data for translated error
// messages; the store never renders the message itself.
func (s *Store) PigeonDeleteBlockers(id string) (children, references int, err error) {
	found, err := s.exists("pigeon", id)
	if err != nil {
		return 0, 0, err
	}
	if !found {
		return 0, 0, invalid(KeyPigeonMissing, id)
	}
	if err := s.db.QueryRow(`SELECT count(DISTINCT id) FROM pigeon
		WHERE sire_id = ? OR dam_id = ?`, id, id).Scan(&children); err != nil {
		return 0, 0, err
	}
	queries := []struct {
		statement string
		args      []any
	}{
		{`SELECT count(*) FROM transfer WHERE pigeon_id = ?`, []any{id}},
		{`SELECT count(*) FROM breeding_pair WHERE cock_id = ? OR hen_id = ?`, []any{id, id}},
		{`SELECT count(*) FROM race_entry WHERE pigeon_id = ?`, []any{id}},
		{`SELECT count(*) FROM team_member WHERE pigeon_id = ?`, []any{id}},
		{`SELECT count(*) FROM health_record WHERE pigeon_id = ?`, []any{id}},
		{`SELECT count(*) FROM band WHERE pigeon_id = ?`, []any{id}},
	}
	for _, q := range queries {
		var n int
		if err := s.db.QueryRow(q.statement, q.args...).Scan(&n); err != nil {
			return 0, 0, err
		}
		references += n
	}
	return children, references, nil
}

// DeletePigeon removes a bird and every file it owns. Parent birds and birds
// used by other records are kept: archive is the safe way to retire them.
// Files are removed only after the database commit so a failed transaction
// never leaves the record pointing at missing bytes.
func (s *Store) DeletePigeon(id string) error {
	children, references, err := s.PigeonDeleteBlockers(id)
	if err != nil {
		return err
	}
	if children > 0 {
		return invalid(KeyPigeonHasOffspring, strconv.Itoa(children))
	}
	if references > 0 {
		return invalid(KeyPigeonInUse, strconv.Itoa(references))
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	paths, err := attachmentPaths(tx, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM attachment WHERE entity_type = ? AND entity_id = ?`,
		AttachmentPigeon, id); err != nil {
		tx.Rollback()
		return err
	}
	result, err := tx.Exec(`DELETE FROM pigeon WHERE id = ?`, id)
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
		return invalid(KeyPigeonMissing, id)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	dir := filepath.Dir(s.Path())
	for _, rel := range paths {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(rel))); err != nil &&
			!os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// attachmentPaths reads the relative file names inside the deletion
// transaction, so the list always matches the rows about to be removed.
func attachmentPaths(tx *sql.Tx, pigeonID string) ([]string, error) {
	rows, err := tx.Query(`SELECT path FROM attachment WHERE entity_type = ? AND entity_id = ?`,
		AttachmentPigeon, pigeonID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var rel string
		if err := rows.Scan(&rel); err != nil {
			return nil, err
		}
		out = append(out, rel)
	}
	return out, rows.Err()
}
