// SPDX-License-Identifier: MIT

package service

import (
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

func desktopFixture(t *testing.T) string {
	t.Helper()
	db := filepath.Join(t.TempDir(), "data.sqlite")
	if _, err := SeedDemo(db); err != nil {
		t.Fatal(err)
	}
	return db
}

// Typical case: the dashboard and the table read the seeded rows.
func TestDesktopReadsRealData(t *testing.T) {
	db := desktopFixture(t)
	view, err := Overview(db)
	if err != nil {
		t.Fatal(err)
	}
	if view.Pigeons != 20 || view.Active < 1 || view.Pairs != 0 {
		t.Fatalf("overview = %+v", view)
	}
	rows, err := Pigeons(db, "Alcance")
	if err != nil || len(rows) != 1 || rows[0].Ring != "POR 2024 1234567" {
		t.Fatalf("pigeons = %+v, %v", rows, err)
	}
}

// Limit case: one generation has a complete tree and an empty query lists
// every bird.
func TestDesktopLimits(t *testing.T) {
	db := desktopFixture(t)
	rows, err := Pigeons(db, "")
	if err != nil || len(rows) != 20 {
		t.Fatalf("pigeons = %d, %v", len(rows), err)
	}
	input, err := PedigreeData(db, "POR 2024 1234567", "Pedigree", 1)
	if err != nil {
		t.Fatal(err)
	}
	if input.Tree == nil || input.Completeness != 1 {
		t.Fatalf("tree = %v, completeness = %v", input.Tree, input.Completeness)
	}
	if input.Loft == "" || len(input.Contacts) != 1 {
		t.Fatalf("footer = %q, %v", input.Loft, input.Contacts)
	}
	if input.COI < 0 || input.COI > 1 {
		t.Fatalf("COI = %v", input.COI)
	}
}

// Invalid case: an unknown ring is rejected with the store key, and the
// selector label falls back to the ring when a bird has no name.
func TestDesktopInvalid(t *testing.T) {
	db := desktopFixture(t)
	if _, err := PedigreeData(db, "POR 99 9999999", "Pedigree", 4); errorKey(err) != store.KeyPigeonMissing {
		t.Fatalf("error key = %q, want %q", errorKey(err), store.KeyPigeonMissing)
	}
	if got := PigeonLabel(store.Pigeon{Ring: "POR 24 0000001"}); got != "POR 24 0000001" {
		t.Fatalf("label = %q", got)
	}
}
