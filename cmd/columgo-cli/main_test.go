// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

func catalog() *i18n.Catalog { return i18n.New(i18n.DefaultLang) }

func seedDB(t *testing.T, path, name string) {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := store.Timestamp(time.Now())
	loft := `INSERT INTO loft (id, name, created_at, updated_at) VALUES ('l1', ?, ?, ?)`
	if _, err := s.DB().Exec(loft, name, now, now); err != nil {
		t.Fatal(err)
	}
	bird := `INSERT INTO pigeon (id, loft_id, ring, ring_number, name, sex, created_at, updated_at)
	         VALUES ('p1', 'l1', 'POR 24 1234567', '1234567', ?, 'M', ?, ?)`
	if _, err := s.DB().Exec(bird, name, now, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func birdName(t *testing.T, path string) string {
	t.Helper()
	s, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var name string
	if err := s.DB().QueryRow("SELECT name FROM pigeon WHERE id = 'p1'").Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// Typical case: a backup restores the data over a different database and
// keeps a safety copy of the overwritten one.
func TestBackupRestoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source.sqlite")
	seedDB(t, source, "Alcance")
	backup := filepath.Join(dir, "backup.sqlite")
	if err := backupCommand([]string{"--db", source, backup}, catalog()); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(dir, "target", "data.sqlite")
	seedDB(t, target, "Errado")
	if err := restoreCommand([]string{"--db", target, backup}, catalog()); err != nil {
		t.Fatal(err)
	}
	if got := birdName(t, target); got != "Alcance" {
		t.Fatalf("restored bird = %q, want Alcance", got)
	}
	if got := birdName(t, target+".before-restore"); got != "Errado" {
		t.Fatalf("safety copy bird = %q, want Errado", got)
	}
}

// Boundary case: an empty database can be backed up and restored into a path
// that does not exist yet; no safety copy is needed there.
func TestBackupRestoreEmptyDatabase(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "empty.sqlite")
	s, err := store.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(dir, "empty-backup.sqlite")
	if err := backupCommand([]string{"--db", source, backup}, catalog()); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(dir, "new", "empty.sqlite")
	if err := restoreCommand([]string{"--db", target, backup}, catalog()); err != nil {
		t.Fatal(err)
	}
	r, err := store.Open(target)
	if err != nil {
		t.Fatalf("opening restored database: %v", err)
	}
	defer r.Close()
	var n int
	if err := r.DB().QueryRow("SELECT count(*) FROM pigeon").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("pigeon rows = %d, want 0", n)
	}
	v, err := r.Version()
	if err != nil || v < 1 {
		t.Fatalf("schema version = %d, %v", v, err)
	}
	if _, err := os.Stat(target + ".before-restore"); !os.IsNotExist(err) {
		t.Fatalf("unexpected safety copy: %v", err)
	}
}

// Invalid case: a file that is not a ColumGo backup is rejected before the
// target is created, and a file cannot be restored over itself.
func TestRestoreRejectsInvalidFile(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.sqlite")
	if err := os.WriteFile(bad, []byte("not a database"), 0o644); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "target.sqlite")
	if err := restoreCommand([]string{"--db", target, bad}, catalog()); err == nil {
		t.Fatal("a non-SQLite file must be rejected")
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("target must not be created: %v", err)
	}

	source := filepath.Join(dir, "source.sqlite")
	seedDB(t, source, "Alcance")
	if err := restoreCommand([]string{"--db", source, source}, catalog()); err == nil {
		t.Fatal("restoring over the same file must be rejected")
	}
	if got := birdName(t, source); got != "Alcance" {
		t.Fatalf("source changed = %q", got)
	}
}
