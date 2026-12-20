// SPDX-License-Identifier: MIT

package service

import (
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
	if data.Loft == nil || len(data.Pigeons) != 60 || len(data.Contacts) != 1 {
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
	if len(first.Pigeons) != len(second.Pigeons) || len(first.Pigeons) != 60 {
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

// TestSeedToggleAndSafety tests seed toggle scenarios:
// (i) seed -> remove -> 0 pigeons/lofts, marker 0;
// (ii) seed + real new pigeon -> remove -> real pigeon remains, samples removed;
// (iii) seed + real pigeon -> remove -> re-enable -> 60 samples + 1 real (61) and marker 1;
// (iv) real pigeon linked to sample pigeon -> remove fails with seedInUse and removes nothing;
// (v) re-enable with samples.loaded=1 keeps 60.
func TestSeedToggleAndSafety(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")

	// (i) seed -> remove -> 0 pigeons/lofts
	data, err := SeedDemo(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(data.Pigeons) != 60 {
		t.Fatalf("pigeons = %d, want 60", len(data.Pigeons))
	}
	if err := RemoveSeed(db); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	birds, _ := s.ListPigeons(store.PigeonFilter{})
	lofts, _ := s.ListLofts()
	s.Close()
	if len(birds) != 0 || len(lofts) != 0 {
		t.Fatalf("after remove: birds = %d, lofts = %d", len(birds), len(lofts))
	}

	// (ii) seed + real new pigeon -> remove -> real remains
	_, err = SeedDemo(db)
	if err != nil {
		t.Fatal(err)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	lofts, _ = s.ListLofts()
	_, err = s.CreatePigeon(store.PigeonInput{LoftID: lofts[0].ID, Ring: "POR 2025 9999999", Name: "Real"})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if err := RemoveSeed(db); err != nil {
		t.Fatal(err)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	birds, _ = s.ListPigeons(store.PigeonFilter{})
	s.Close()
	if len(birds) != 1 || birds[0].Ring != "POR 2025 9999999" {
		t.Fatalf("real pigeon lost: %+v", birds)
	}

	// (iii) re-enable alongside real pigeon
	if _, err := SeedDemo(db); err != nil {
		t.Fatal(err)
	}
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	birds, _ = s.ListPigeons(store.PigeonFilter{})
	s.Close()
	if len(birds) != 61 {
		t.Fatalf("re-enabled total = %d, want 61", len(birds))
	}

	// (iv) real pigeon linked to sample pigeon -> remove fails with seedInUse
	s, err = store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	sampleBird := birds[0]
	_, err = s.CreatePigeon(store.PigeonInput{
		LoftID: lofts[0].ID, Ring: "POR 2026 8888888", Name: "Dependent",
		SireID: sampleBird.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	if err := RemoveSeed(db); errorKey(err) != seedInUse {
		t.Fatalf("remove with dependent got error = %v, want key %s", err, seedInUse)
	}

	// (v) re-enable when already loaded returns readDemo count (61 including real)
	data1, err := SeedDemo(db)
	if err != nil {
		t.Fatal(err)
	}
	if len(data1.Pigeons) != 62 {
		t.Fatalf("no-op seed pigeons = %d, want 62", len(data1.Pigeons))
	}

	for _, lang := range i18n.Languages {
		cat := i18n.New(lang)
		if got := cat.T(seedInUse); got == seedInUse {
			t.Fatalf("%s: missing translation for %s", lang, seedInUse)
		}
		if got := cat.T(seedConflict); got == seedConflict {
			t.Fatalf("%s: missing translation for %s", lang, seedConflict)
		}
	}
}
