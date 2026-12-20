// SPDX-License-Identifier: MIT

package store

import (
	"os"
	"path/filepath"
	"testing"
)

// Typical case: generated media/documents paths stay beneath the database
// folder. Invalid case: absolute, parent-traversing, Windows-drive and empty
// paths are refused before use.
func TestStoredPathConfinement(t *testing.T) {
	root := t.TempDir()
	got, err := storedPath(root, "media/foto.png")
	if err != nil || got != filepath.Join(root, "media", "foto.png") {
		t.Fatalf("typical path = %q, %v", got, err)
	}
	for _, rel := range []string{"", "..", "../fora.txt", "media/../../fora.txt", "/etc/passwd", `C:\Windows\x`, "media\\..\\x", "a\x00b"} {
		if _, err := storedPath(root, rel); err == nil {
			t.Fatalf("unsafe path %q accepted", rel)
		}
	}
}

func TestRemoveStoredPathsKeepsOutsideFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "media"), 0o700); err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(root, "media", "ok.png")
	if err := os.WriteFile(inside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filepath.Dir(root), "outside-"+filepath.Base(root))
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	relOutside, err := filepath.Rel(root, outside)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeStoredPaths(root, []string{"media/ok.png", relOutside}); err == nil {
		t.Fatal("unsafe path was not reported")
	}
	if _, err := os.Stat(inside); !os.IsNotExist(err) {
		t.Fatalf("inside file kept: %v", err)
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "keep" {
		t.Fatalf("outside file touched: %q, %v", data, err)
	}
}

// Invalid case: a database whose attachment row points outside the data
// folder is rejected by Check before any restore.
func TestCheckRejectsEscapingStoredPath(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "columgo.sqlite")
	s, err := Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO attachment
		(id, entity_type, entity_id, path, original_name, mime, size, created_at)
		VALUES ('a1', 'pigeon', 'p1', '../fora.txt', 'x.png', 'image/png', 1, 'now')`); err != nil {
		// Older schema may enforce foreign keys; use a path it accepts.
		if _, err := s.DB().Exec(`PRAGMA foreign_keys=OFF`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB().Exec(`INSERT INTO attachment
			(id, entity_type, entity_id, path, original_name, mime, size, created_at)
			VALUES ('a1', 'pigeon', 'p1', '../fora.txt', 'x.png', 'image/png', 1, 'now')`); err != nil {
			s.Close()
			t.Skipf("schema requires entity rows: %v", err)
		}
	}
	_ = s.Close()
	if err := Check(db); err == nil {
		t.Fatal("database with escaping stored path accepted")
	}
}
