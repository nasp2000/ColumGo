// SPDX-License-Identifier: MIT

package service

import (
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: the seeded subject returns real ancestors in both directions
// with a readable COI.
func TestFamilyTreeTypical(t *testing.T) {
	db := desktopFixture(t)
	asc, err := FamilyTree(db, "POR 2024 1234567", TreeAscending, 4)
	if err != nil {
		t.Fatal(err)
	}
	if asc.Subject == nil || asc.Subject.Name != "Alcance" || asc.Direction != TreeAscending ||
		asc.Generations != 4 || len(asc.Entries) == 0 {
		t.Fatalf("ascending tree = %+v", asc)
	}
	if asc.Entries[0].Generation != 1 || asc.Entries[0].Ring == "" {
		t.Fatalf("first entry = %+v", asc.Entries[0])
	}
	if asc.COI < 0 || asc.COI > 1 {
		t.Fatalf("COI = %v", asc.COI)
	}
	desc, err := FamilyTree(db, "POR 2022 4455667", TreeDescending, 3)
	if err != nil {
		t.Fatal(err)
	}
	if desc.Direction != TreeDescending || len(desc.Entries) == 0 {
		t.Fatalf("descending tree = %+v", desc)
	}
}

// Limit case: three and six generations are both accepted, and an isolated
// bird has an empty tree with a valid subject.
func TestFamilyTreeLimits(t *testing.T) {
	db := desktopFixture(t)
	three, err := FamilyTree(db, "POR 2024 1234567", TreeAscending, 3)
	if err != nil || three.Generations != 3 {
		t.Fatalf("three generations = %+v, %v", three, err)
	}
	six, err := FamilyTree(db, "POR 2024 1234567", TreeAscending, 6)
	if err != nil || six.Generations != 6 {
		t.Fatalf("six generations = %+v, %v", six, err)
	}
	if len(six.Entries) < len(three.Entries) {
		t.Fatalf("six generations has fewer entries: %d < %d", len(six.Entries), len(three.Entries))
	}
	emptyDB := t.TempDir() + "/empty.sqlite"
	birdDB := emptyDB
	s, err := store.Open(birdDB)
	if err != nil {
		t.Fatal(err)
	}
	loft, err := s.CreateLoft(store.LoftInput{Name: "Norte"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePigeon(store.PigeonInput{LoftID: loft.ID, Ring: "POR 2024 9999999", Sex: "M"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	isolated, err := FamilyTree(birdDB, "POR 2024 9999999", TreeDescending, 3)
	if err != nil || isolated.Subject == nil || len(isolated.Entries) != 0 {
		t.Fatalf("isolated tree = %+v, %v", isolated, err)
	}
}

// Invalid case: a bad direction, generation bounds and an unknown ring keep
// their neutral keys so the interface can translate them.
func TestFamilyTreeInvalid(t *testing.T) {
	db := desktopFixture(t)
	if key := errorKey(FamilyTreeError(t, db, "POR 2024 1234567", "lateral", 4)); key != store.KeyTreeDirectionInvalid {
		t.Fatalf("direction key = %q", key)
	}
	if key := errorKey(FamilyTreeError(t, db, "POR 2024 1234567", TreeAscending, 2)); key != store.KeyGenerationsInvalid {
		t.Fatalf("low generations key = %q", key)
	}
	if key := errorKey(FamilyTreeError(t, db, "POR 2024 1234567", TreeAscending, 7)); key != store.KeyGenerationsInvalid {
		t.Fatalf("high generations key = %q", key)
	}
	if key := errorKey(FamilyTreeError(t, db, "POR 2024 0000000", TreeAscending, 3)); key != store.KeyPigeonMissing {
		t.Fatalf("unknown ring key = %q", key)
	}
}

func FamilyTreeError(t *testing.T, db, ring, direction string, generations int) error {
	t.Helper()
	_, err := FamilyTree(db, ring, direction, generations)
	return err
}
