// SPDX-License-Identifier: MIT

package store

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func tempDB(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

// Typical case for a first run: several views open the same fresh database at
// once. Every opener must see a fully migrated schema, never a duplicate column
// from two connections applying the same migration.
func TestConcurrentOpenMigratesOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.sqlite")
	errors := make(chan error, 8)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, err := Open(path)
			if err == nil {
				err = s.Close()
			}
			errors <- err
		}()
	}
	wg.Wait()
	close(errors)
	for err := range errors {
		if err != nil {
			t.Fatalf("concurrent Open: %v", err)
		}
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	version, err := s.Version()
	if err != nil || version < 4 {
		t.Fatalf("schema version = %d, %v; want >= 4", version, err)
	}
	if _, err := s.AllContacts(); err != nil {
		t.Fatalf("contact table is unusable: %v", err)
	}
}

func TestMigrateCreatesSchema(t *testing.T) {
	s, _ := tempDB(t)
	v, err := s.Version()
	if err != nil {
		t.Fatal(err)
	}
	if v < 1 {
		t.Fatalf("schema version = %d, want >= 1", v)
	}
	var n int
	if err := s.DB().QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='pigeon'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("pigeon table missing")
	}
}

func TestMigrateIsIdempotent(t *testing.T) {
	s, path := tempDB(t)
	if err := s.Migrate(); err != nil {
		t.Fatalf("second Migrate: %v", err)
	}
	s.Close()
	s2, err := Open(path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer s2.Close()
	v, err := s2.Version()
	if err != nil || v < 1 {
		t.Fatalf("version after reopen = %d, %v", v, err)
	}
}

func TestForeignKeysAreEnforced(t *testing.T) {
	s, _ := tempDB(t)
	now := Timestamp(time.Now())
	_, err := s.DB().Exec(
		`INSERT INTO pigeon (id, loft_id, ring_number, created_at, updated_at)
		 VALUES ('p1', 'no-such-loft', '1234567', ?, ?)`, now, now)
	if err == nil {
		t.Fatal("expected a foreign key error")
	}
}

func TestInsertAndQueryPigeon(t *testing.T) {
	s, _ := tempDB(t)
	now := Timestamp(time.Now())
	mustExec(t, s, `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', 'Pombal', ?, ?)`, now, now)
	mustExec(t, s, `INSERT INTO pigeon (id, loft_id, ring, ring_number, name, sex, created_at, updated_at)
	                VALUES ('p1', 'l1', 'POR 24 1234567', '1234567', 'Alcance', 'M', ?, ?)`, now, now)

	var name string
	if err := s.DB().QueryRow("SELECT name FROM pigeon WHERE id = 'p1'").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "Alcance" {
		t.Fatalf("name = %q", name)
	}
}

func TestSelfParentIsRejected(t *testing.T) {
	s, _ := tempDB(t)
	now := Timestamp(time.Now())
	mustExec(t, s, `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', 'Pombal', ?, ?)`, now, now)
	mustExec(t, s, `INSERT INTO pigeon (id, loft_id, ring_number, created_at, updated_at) VALUES ('p1', 'l1', '123', ?, ?)`, now, now)
	if _, err := s.DB().Exec("UPDATE pigeon SET sire_id = 'p1' WHERE id = 'p1'"); err == nil {
		t.Fatal("a pigeon must not be its own sire")
	}
}

func TestBackupAndIntegrity(t *testing.T) {
	s, _ := tempDB(t)
	now := Timestamp(time.Now())
	mustExec(t, s, `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', 'Pombal', ?, ?)`, now, now)

	out := filepath.Join(t.TempDir(), "backup.sqlite")
	if err := s.Backup(out); err != nil {
		t.Fatalf("Backup: %v", err)
	}
	info, err := os.Stat(out)
	if err != nil || info.Size() == 0 {
		t.Fatalf("backup file missing or empty: %v", err)
	}

	restored, err := Open(out)
	if err != nil {
		t.Fatalf("opening backup: %v", err)
	}
	defer restored.Close()
	if err := restored.IntegrityCheck(); err != nil {
		t.Fatalf("IntegrityCheck: %v", err)
	}
	var n int
	if err := restored.DB().QueryRow("SELECT count(*) FROM loft").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("loft rows in backup = %d", n)
	}
}

func mustExec(t *testing.T, s *Store, query string, args ...any) {
	t.Helper()
	if _, err := s.DB().Exec(query, args...); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
