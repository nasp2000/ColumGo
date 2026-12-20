// SPDX-License-Identifier: MIT

// Package store owns the SQLite database: opening it, applying migrations,
// running integrity checks and producing consistent backups.
package store

import (
	"database/sql"
	"embed"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // pure Go driver, no cgo
)

//go:embed migrations/*.sql
var migrations embed.FS

// migrateMu serialises schema initialisation inside one process. Several
// windows can open the same fresh database at startup; without this guard two
// connections can both read version 0 and try to apply the same migration.
var migrateMu sync.Mutex

// Store is an open database.
type Store struct {
	db   *sql.DB
	path string
}

// Open creates or opens the database at path and applies pending migrations.
func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("store: creating %s: %w", dir, err)
		}
	}
	dsn := "file:" + url.PathEscape(path) +
		"?_pragma=foreign_keys(1)" +
		"&_pragma=busy_timeout(5000)" +
		"&_pragma=synchronous(FULL)" +
		"&_pragma=journal_mode(WAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: opening %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	s := &Store{db: db, path: path}
	if err := s.Migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// DB exposes the connection for repositories.
func (s *Store) DB() *sql.DB { return s.db }

// Path returns the database file.
func (s *Store) Path() string { return s.path }

// Version returns the applied schema version.
func (s *Store) Version() (int, error) {
	var v int
	err := s.db.QueryRow("PRAGMA user_version").Scan(&v)
	return v, err
}

// Migrate applies every migration newer than the stored schema version, in
// order, each inside its own transaction.
func (s *Store) Migrate() error {
	migrateMu.Lock()
	defer migrateMu.Unlock()
	current, err := s.Version()
	if err != nil {
		return fmt.Errorf("store: reading schema version: %w", err)
	}
	entries, err := migrations.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("store: reading migrations: %w", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sql") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	for _, name := range names {
		version, err := versionOf(name)
		if err != nil {
			return err
		}
		if version <= current {
			continue
		}
		body, err := migrations.ReadFile("migrations/" + name)
		if err != nil {
			return fmt.Errorf("store: reading %s: %w", name, err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("store: starting migration %s: %w", name, err)
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: applying %s: %w", name, err)
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: setting version after %s: %w", name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: committing %s: %w", name, err)
		}
	}
	return nil
}

// IntegrityCheck runs the SQLite integrity pragma and reports the result.
func (s *Store) IntegrityCheck() error {
	var result string
	if err := s.db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("store: integrity check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("store: integrity check failed: %s", result)
	}
	return nil
}

// Backup writes a consistent copy of the database to path using
// VACUUM INTO. The previous file, if any, is left untouched.
func (s *Store) Backup(path string) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("store: creating %s: %w", dir, err)
		}
	}
	tmp := path + ".tmp"
	os.Remove(tmp)
	if _, err := s.db.Exec("VACUUM INTO ?", tmp); err != nil {
		return fmt.Errorf("store: backup to %s: %w", tmp, err)
	}
	return os.Rename(tmp, path)
}

// Check verifies that path is an intact ColumGo database without changing
// it. The doctor command and restore use it before touching any file.
func Check(path string) error { return validateBackup(path) }

const sqliteHeader = "SQLite format 3\x00"

// validateBackup checks that path is an intact ColumGo database without
// changing it. A plain SQLite file from another application is rejected.
func validateBackup(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("store: opening database %s: %w", path, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("store: inspecting database %s: %w", path, err)
	}
	if info.Size() < int64(len(sqliteHeader)) {
		return fmt.Errorf("store: database %s is too short", path)
	}
	var head [len(sqliteHeader)]byte
	if _, err := io.ReadFull(f, head[:]); err != nil {
		return fmt.Errorf("store: reading database %s: %w", path, err)
	}
	if string(head[:]) != sqliteHeader {
		return fmt.Errorf("store: %s is not a SQLite database", path)
	}

	db, err := sql.Open("sqlite", "file:"+url.PathEscape(path)+"?mode=ro")
	if err != nil {
		return fmt.Errorf("store: opening backup read-only: %w", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	var result string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("store: integrity check of %s: %w", path, err)
	}
	if result != "ok" {
		return fmt.Errorf("store: integrity check of %s failed: %s", path, result)
	}
	var tables int
	if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name IN ('loft','pigeon')").Scan(&tables); err != nil {
		return fmt.Errorf("store: checking schema of %s: %w", path, err)
	}
	if tables != 2 {
		return fmt.Errorf("store: %s is not a ColumGo database", path)
	}
	for _, table := range []string{"attachment", "document"} {
		var exists int
		if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&exists); err != nil {
			return fmt.Errorf("store: checking schema of %s: %w", path, err)
		}
		if exists == 0 {
			continue
		}
		rows, err := db.Query(`SELECT COALESCE(path, '') FROM ` + table)
		if err != nil {
			return fmt.Errorf("store: checking paths of %s: %w", path, err)
		}
		for rows.Next() {
			var rel string
			if err := rows.Scan(&rel); err != nil {
				rows.Close()
				return fmt.Errorf("store: reading stored path of %s: %w", path, err)
			}
			if _, err := cleanStoredPath(rel); err != nil {
				rows.Close()
				return fmt.Errorf("store: unsafe stored path in %s: %w", table, err)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return fmt.Errorf("store: reading stored paths of %s: %w", path, err)
		}
		rows.Close()
	}
	return nil
}

// Restore replaces target with a validated backup. When target exists it is
// checkpointed and copied to target+".before-restore" first. Validation
// happens before anything is written, so a bad file leaves the target alone.
func Restore(backupPath, target string) error {
	backup, err := filepath.Abs(backupPath)
	if err != nil {
		return fmt.Errorf("store: resolving %s: %w", backupPath, err)
	}
	dest, err := filepath.Abs(target)
	if err != nil {
		return fmt.Errorf("store: resolving %s: %w", target, err)
	}
	if backup == dest {
		return fmt.Errorf("store: backup and target are the same file: %s", dest)
	}
	if err := validateBackup(backup); err != nil {
		return err
	}
	if dir := filepath.Dir(dest); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("store: creating %s: %w", dir, err)
		}
	}

	tmp := dest + ".restore.tmp"
	os.Remove(tmp)
	src, err := os.Open(backup)
	if err != nil {
		return fmt.Errorf("store: opening %s: %w", backup, err)
	}
	defer src.Close()
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("store: creating %s: %w", tmp, err)
	}
	if _, err := io.Copy(out, src); err != nil {
		out.Close()
		os.Remove(tmp)
		return fmt.Errorf("store: copying backup to %s: %w", tmp, err)
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("store: closing %s: %w", tmp, err)
	}

	if _, err := os.Stat(dest); err == nil {
		s, err := Open(dest)
		if err != nil {
			os.Remove(tmp)
			return err
		}
		var busy, logged, checkpointed int
		if err := s.DB().QueryRow("PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logged, &checkpointed); err != nil {
			s.Close()
			os.Remove(tmp)
			return fmt.Errorf("store: checkpointing %s: %w", dest, err)
		}
		if busy != 0 {
			s.Close()
			os.Remove(tmp)
			return fmt.Errorf("store: %s is in use", dest)
		}
		safety := dest + ".before-restore"
		os.Remove(safety)
		if err := s.Backup(safety); err != nil {
			s.Close()
			os.Remove(tmp)
			return err
		}
		if err := s.Close(); err != nil {
			os.Remove(tmp)
			return err
		}
		for _, suffix := range []string{"-wal", "-shm"} {
			os.Remove(dest + suffix)
		}
	} else if !os.IsNotExist(err) {
		os.Remove(tmp)
		return fmt.Errorf("store: inspecting %s: %w", dest, err)
	}

	if err := os.Rename(tmp, dest); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("store: replacing %s: %w", dest, err)
	}
	return nil
}

// Timestamp is the canonical textual form of an instant, stored in UTC.
func Timestamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func versionOf(name string) (int, error) {
	base := strings.TrimSuffix(name, ".sql")
	prefix, _, ok := strings.Cut(base, "_")
	if !ok {
		return 0, fmt.Errorf("store: migration %q must start with a number and an underscore", name)
	}
	v, err := strconv.Atoi(prefix)
	if err != nil {
		return 0, fmt.Errorf("store: migration %q has no numeric prefix: %w", name, err)
	}
	return v, nil
}
