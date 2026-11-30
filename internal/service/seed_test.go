// SPDX-License-Identifier: MIT

package service

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/i18n"
	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: a fresh database receives real rows with the sample rings,
// valid links and the marker that makes a second load a no-op.
func TestSeedDemoTypical(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	data, err := SeedDemo(db)
	if err != nil {
		t.Fatal(err)
	}
	if data.Loft == nil || len(data.Pigeons) != 20 || len(data.Contacts) != 1 {
		t.Fatalf("seed = loft %v, pigeons %d, contacts %d", data.Loft, len(data.Pigeons), len(data.Contacts))
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	root, err := s.GetPigeonByRing("POR 2024 1234567")
	if err != nil {
		t.Fatal(err)
	}
	sire, err := s.GetPigeon(root.SireID)
	if err != nil {
		t.Fatal(err)
	}
	dam, err := s.GetPigeon(root.DamID)
	if err != nil {
		t.Fatal(err)
	}
	if sire.Ring != "POR 2022 4455667" || dam.Ring != "POR 2022 7788990" {
		t.Fatalf("parents = %q and %q", sire.Ring, dam.Ring)
	}
	if root.Status != "reprodutor" {
		t.Fatalf("root status = %q, want reprodutor", root.Status)
	}
	if err := s.IntegrityCheck(); err != nil {
		t.Fatal(err)
	}
}

// Limit cases: a nested path is created on demand and a second call returns
// the same rows without duplicating them.
func TestSeedDemoLimit(t *testing.T) {
	db := filepath.Join(t.TempDir(), "nested", "data.sqlite")
	first, err := SeedDemo(db)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SeedDemo(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Pigeons) != len(second.Pigeons) || len(first.Pigeons) != 20 {
		t.Fatalf("pigeons = %d then %d", len(first.Pigeons), len(second.Pigeons))
	}
	if first.Loft.ID != second.Loft.ID {
		t.Fatalf("loft id = %q then %q", first.Loft.ID, second.Loft.ID)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var marker int
	if err := s.DB().QueryRow(`SELECT count(*) FROM setting WHERE key = ?`, seedMarker).Scan(&marker); err != nil {
		t.Fatal(err)
	}
	if marker != 1 {
		t.Fatalf("markers = %d, want 1", marker)
	}
}

// Invalid case: an unrelated record blocks the load before any write, and the
// rejection key is translated in both catalogues.
func TestSeedDemoInvalid(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateLoft(store.LoftInput{Name: "Alheio"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := SeedDemo(db); errorKey(err) != seedNotEmpty {
		t.Fatalf("error key = %q, want %q", errorKey(err), seedNotEmpty)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	birds, err := s.ListPigeons(store.PigeonFilter{})
	if err != nil || len(birds) != 0 {
		t.Fatalf("pigeons = %d, %v; want none", len(birds), err)
	}
	var marked int
	if err := s.DB().QueryRow(`SELECT count(*) FROM setting WHERE key = ?`, seedMarker).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	if marked != 0 {
		t.Fatalf("markers = %d, want 0", marked)
	}
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SeedDemo(filepath.Join(blocker, "data.sqlite")); err == nil {
		t.Fatal("SeedDemo under a file path should fail")
	}
	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		if got := cat.T(seedNotEmpty); got == seedNotEmpty {
			t.Fatalf("%s: missing translation for %s", lang, seedNotEmpty)
		}
	}
}
