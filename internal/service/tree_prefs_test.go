// SPDX-License-Identifier: MIT

package service

import (
	"path/filepath"
	"testing"

	"github.com/nasp2000/columgo/internal/store"
)

// Typical case: the chosen bird, direction and depth are stored and read back.
func TestTreePrefsTypical(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	want := TreePrefs{Ring: "POR 2024 1234567", Direction: TreeDescending, Generations: 5}
	if err := SaveTreePrefs(db, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadTreePrefs(db)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("prefs = %+v, want %+v", got, want)
	}
}

// Limit case: a fresh database has no prefs and reports zero values instead
// of an error.
func TestTreePrefsEmpty(t *testing.T) {
	db := filepath.Join(t.TempDir(), "empty.sqlite")
	got, err := LoadTreePrefs(db)
	if err != nil {
		t.Fatal(err)
	}
	if got != (TreePrefs{}) {
		t.Fatalf("prefs = %+v, want zero", got)
	}
}

// Invalid case: a malformed stored generation is ignored and saving again
// replaces every value, so no stale subject survives.
func TestTreePrefsOverwrite(t *testing.T) {
	db := filepath.Join(t.TempDir(), "data.sqlite")
	if err := SaveTreePrefs(db, TreePrefs{Ring: "A", Direction: TreeAscending, Generations: 3}); err != nil {
		t.Fatal(err)
	}
	if err := SaveTreePrefs(db, TreePrefs{Ring: "B", Direction: TreeDescending, Generations: 6}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadTreePrefs(db)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ring != "B" || got.Direction != TreeDescending || got.Generations != 6 {
		t.Fatalf("prefs = %+v", got)
	}
	s, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetSetting(TreeSettingGenerations, "not-a-number"); err != nil {
		t.Fatal(err)
	}
	got, err = LoadTreePrefs(db)
	if err != nil {
		t.Fatal(err)
	}
	if got.Generations != 0 {
		t.Fatalf("malformed generations = %d, want 0", got.Generations)
	}
}
