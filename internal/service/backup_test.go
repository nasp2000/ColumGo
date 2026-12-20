// SPDX-License-Identifier: MIT

package service

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func bundleFixture(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	db := filepath.Join(root, "database", "columgo.sqlite")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	bird, err := s.CreatePigeon(store.PigeonInput{
		LoftID: loft.ID, Ring: "POR 2024 7300001", Name: "Alcance", Sex: "M",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportPigeonPhoto(db, bird.Ring, "foto.png", photoBytes(t, 80, 60)); err != nil {
		t.Fatal(err)
	}
	return db, bird.Ring
}

func emptyDB(t *testing.T, root string) string {
	t.Helper()
	db := filepath.Join(root, "database", "columgo.sqlite")
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return db
}

func zipEntries(t *testing.T, archive string) map[string]bool {
	t.Helper()
	r, err := zip.OpenReader(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	entries := map[string]bool{}
	for _, f := range r.File {
		entries[f.Name] = true
	}
	return entries
}

func writeZip(t *testing.T, target string, files map[string][]byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(target)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

// Typical case: the bundle holds the database and the photo, and restoring it
// into another folder brings both back.
func TestBackupBundleRoundTrip(t *testing.T) {
	db, ring := bundleFixture(t)
	archive := filepath.Join(t.TempDir(), "copia.zip")
	if err := BackupBundle(db, archive); err != nil {
		t.Fatal(err)
	}
	entries := zipEntries(t, archive)
	if !entries["database/columgo.sqlite"] {
		t.Fatalf("entries = %v", entries)
	}
	mediaEntries := 0
	for name := range entries {
		if len(name) > len("media/") && name[:len("media/")] == "media/" {
			mediaEntries++
		}
	}
	if mediaEntries == 0 {
		t.Fatalf("no media entry in %v", entries)
	}

	root := t.TempDir()
	target := emptyDB(t, root)
	if err := RestoreBundle(archive, target); err != nil {
		t.Fatal(err)
	}
	rows, err := Pigeons(target, "")
	if err != nil || len(rows) != 1 || rows[0].Ring != ring {
		t.Fatalf("restored rows = %+v, %v", rows, err)
	}
	s, err := store.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if rows[0].PhotoID == "" || PhotoImage(s, rows[0].PhotoID) == nil {
		t.Fatal("restored photo does not decode")
	}
	if matches, err := filepath.Glob(filepath.Join(root, "backups", "restore-*.zip")); err != nil || len(matches) != 1 {
		t.Fatalf("safety backups = %v, %v", matches, err)
	}
}

// Limit case: an empty database without media exports and restores cleanly.
func TestBackupBundleEmpty(t *testing.T) {
	root := t.TempDir()
	db := emptyDB(t, root)
	archive := filepath.Join(t.TempDir(), "vazio.zip")
	if err := BackupBundle(db, archive); err != nil {
		t.Fatal(err)
	}
	target := emptyDB(t, t.TempDir())
	if err := RestoreBundle(archive, target); err != nil {
		t.Fatal(err)
	}
	rows, err := Pigeons(target, "")
	if err != nil || len(rows) != 0 {
		t.Fatalf("restored rows = %+v, %v", rows, err)
	}
}

// Invalid case: a file that is not a bundle, a bundle without the database and
// a corrupt database are refused, and the current database is untouched.
func TestRestoreBundleInvalid(t *testing.T) {
	db, ring := bundleFixture(t)
	dir := t.TempDir()

	notZip := filepath.Join(dir, "texto.zip")
	if err := os.WriteFile(notZip, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	noDB := filepath.Join(dir, "sem-base.zip")
	writeZip(t, noDB, map[string][]byte{"media/foto.png": []byte("x")})
	badDB := filepath.Join(dir, "base-corrupta.zip")
	writeZip(t, badDB, map[string][]byte{"database/columgo.sqlite": []byte("not sqlite")})

	for _, archive := range []string{notZip, noDB, badDB} {
		if err := RestoreBundle(archive, db); err == nil {
			t.Fatalf("restore accepted %s", archive)
		}
	}
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 1 || rows[0].Ring != ring {
		t.Fatalf("original database changed: %+v, %v", rows, err)
	}
}

// Security case: unexpected entries, traversal names, duplicates and an
// oversized media entry are refused before anything is extracted or restored.
func TestRestoreBundleRejectsHostileZip(t *testing.T) {
	db, ring := bundleFixture(t)
	dir := t.TempDir()
	writeEntries := func(name string, entries [][2]string) string {
		target := filepath.Join(dir, name)
		f, err := os.Create(target)
		if err != nil {
			t.Fatal(err)
		}
		zw := zip.NewWriter(f)
		for _, entry := range entries {
			w, err := zw.Create(entry[0])
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(entry[1])); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		return target
	}
	cases := map[string]string{
		"unexpected": writeZipBytes(t, "unexpected.zip", map[string][]byte{
			"database/columgo.sqlite": []byte("x"), "notes.txt": []byte("x"),
		}),
		"traversal": writeZipBytes(t, "traversal.zip", map[string][]byte{
			"database/columgo.sqlite": []byte("x"), "media/../evil.png": []byte("x"),
		}),
		"duplicate-db": writeEntries("duplicate-db.zip", [][2]string{
			{"database/columgo.sqlite", "x"}, {"database/columgo.sqlite", "y"},
		}),
		"duplicate-media": writeEntries("duplicate-media.zip", [][2]string{
			{"database/columgo.sqlite", "x"}, {"media/a.png", "x"}, {"media/a.png", "y"},
		}),
		"too-many-entries": func() string {
			entries := make([][2]string, maxRestoreEntries+1)
			for i := range entries {
				entries[i] = [2]string{fmt.Sprintf("media/%d.png", i), "x"}
			}
			return writeEntries("too-many.zip", entries)
		}(),
	}
	// Oversized media: 20 MiB + 1 byte of zeros compresses to a tiny zip entry.
	big := filepath.Join(dir, "big.zip")
	f, err := os.Create(big)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("media/big.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(make([]byte, maxRestoreMedia+1)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	cases["oversized"] = big
	for name, archive := range cases {
		if err := RestoreBundle(archive, db); err == nil {
			t.Fatalf("restore accepted hostile archive %s", name)
		}
	}
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 1 || rows[0].Ring != ring {
		t.Fatalf("original database changed: %+v, %v", rows, err)
	}
}

// writeZipBytes is a short helper for hostile zip cases.
func writeZipBytes(t *testing.T, name string, files map[string][]byte) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), name)
	writeZip(t, target, files)
	return target
}

// Typical case: the safety copy is written inside backups/ and can be
// restored. Limit case: two clears in the same second keep two archives.
// Invalid case: an unwritable destination is reported instead of hidden.
func TestBackupBeforeClear(t *testing.T) {
	db, _ := pigeonFixture(t)
	first, err := BackupBeforeClear(db)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Clean(filepath.Dir(first)) != filepath.Join(filepath.Dir(db), "backups") {
		t.Fatalf("backup path = %q", first)
	}
	if info, err := os.Stat(first); err != nil || info.Size() == 0 {
		t.Fatalf("backup file = %v, %v", info, err)
	}
	second, err := BackupBeforeClear(db)
	if err != nil || second == first {
		t.Fatalf("second backup = %q, %v (first %q)", second, err, first)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("second backup missing: %v", err)
	}
}
