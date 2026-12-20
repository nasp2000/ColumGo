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
	docPaths, err := documentPaths(tx, id)
	if err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM attachment WHERE entity_type = ? AND entity_id = ?`,
		AttachmentPigeon, id); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`DELETE FROM document WHERE entity_id = ?`, id); err != nil {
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
	return removeStoredPaths(dir, paths, docPaths)
}

// DeleteAllPigeons clears every bird in one transaction, including their
// attachments and generated documents. Parent links inside the table are
// dropped first; birds referenced by other records are kept so history is
// never silently destroyed.
func (s *Store) DeleteAllPigeons() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	var references int
	err = tx.QueryRow(`SELECT
		(SELECT count(*) FROM transfer) +
		(SELECT count(*) FROM breeding_pair) +
		(SELECT count(*) FROM race_entry) +
		(SELECT count(*) FROM team_member) +
		(SELECT count(*) FROM health_record WHERE pigeon_id IS NOT NULL) +
		(SELECT count(*) FROM band WHERE pigeon_id IS NOT NULL)`).Scan(&references)
	if err != nil {
		tx.Rollback()
		return err
	}
	if references > 0 {
		tx.Rollback()
		return invalid(KeyPigeonsInUse, strconv.Itoa(references))
	}
	paths, err := attachmentPaths(tx, "")
	if err != nil {
		tx.Rollback()
		return err
	}
	docPaths, err := documentPathsForPigeons(tx)
	if err != nil {
		tx.Rollback()
		return err
	}
	for _, statement := range []string{
		`DELETE FROM document WHERE entity_id IN (SELECT id FROM pigeon)`,
		`DELETE FROM attachment WHERE entity_type = 'pigeon'`,
		`UPDATE pigeon SET sire_id = NULL, dam_id = NULL, photo_id = NULL`,
		`DELETE FROM pigeon`,
	} {
		if _, err := tx.Exec(statement); err != nil {
			tx.Rollback()
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return removeStoredPaths(filepath.Dir(s.Path()), paths, docPaths)
}

// attachmentPaths reads the relative file names inside the deletion
// transaction, so the list always matches the rows about to be removed.
// An empty pigeonID selects every pigeon attachment.
func attachmentPaths(tx *sql.Tx, pigeonID string) ([]string, error) {
	if pigeonID == "" {
		rows, err := tx.Query(`SELECT path FROM attachment WHERE entity_type = ?`, AttachmentPigeon)
		return collectPaths(rows, err)
	}
	rows, err := tx.Query(`SELECT path FROM attachment WHERE entity_type = ? AND entity_id = ?`,
		AttachmentPigeon, pigeonID)
	return collectPaths(rows, err)
}

// documentPaths reads generated document files for one pigeon, or for every
// pigeon when pigeonID is empty.
func documentPaths(tx *sql.Tx, pigeonID string) ([]string, error) {
	if pigeonID == "" {
		rows, err := tx.Query(`SELECT path FROM document`)
		return collectPaths(rows, err)
	}
	rows, err := tx.Query(`SELECT path FROM document WHERE entity_id = ?`, pigeonID)
	return collectPaths(rows, err)
}

// documentPathsForPigeons reads only the documents owned by birds that are
// about to be cleared, leaving documents for any future entity type alone.
func documentPathsForPigeons(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(`SELECT path FROM document WHERE entity_id IN (SELECT id FROM pigeon)`)
	return collectPaths(rows, err)
}

func collectPaths(rows *sql.Rows, err error) ([]string, error) {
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

func removeStoredPaths(dir string, groups ...[]string) error {
	var firstErr error
	for _, group := range groups {
		for _, rel := range group {
			full, err := storedPath(dir, rel)
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			err = os.Remove(full)
			if err != nil && !os.IsNotExist(err) && firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}
