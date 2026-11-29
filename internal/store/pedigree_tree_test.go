// SPDX-License-Identifier: MIT

package store

import "testing"

type treeFixtureResult struct {
	oldest, first, second, third, fourth, other *Pigeon
}

// treeFixture builds oldest -> first -> second -> third -> fourth, plus an
// unrelated dam for fourth. Four ancestors are therefore known from fourth.
func treeFixture(t *testing.T) (*Store, treeFixtureResult) {
	t.Helper()
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	create := func(ring, sire, dam string) *Pigeon {
		t.Helper()
		bird, err := s.CreatePigeon(PigeonInput{
			LoftID: loft.ID, Ring: ring, Name: "Veterano", SireID: sire, DamID: dam,
		})
		if err != nil {
			t.Fatal(err)
		}
		return bird
	}
	oldest := create("POR 24 7000200", "", "")
	first := create("POR 24 7000201", oldest.ID, "")
	second := create("POR 24 7000202", first.ID, "")
	third := create("POR 24 7000203", second.ID, "")
	other := create("POR 24 7000205", "", "")
	fourth := create("POR 24 7000204", third.ID, other.ID)
	return s, treeFixtureResult{oldest, first, second, third, fourth, other}
}

// Typical case: three full generations of ancestors are returned in level
// order, including both parents at the first level.
func TestAncestorsThreeGenerations(t *testing.T) {
	s, f := treeFixture(t)
	got, err := s.Ancestors(f.fourth.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		level int
		ring  string
	}{
		{1, "POR 2024 7000203"}, {1, "POR 2024 7000205"},
		{2, "POR 2024 7000202"}, {3, "POR 2024 7000201"},
		{4, "POR 2024 7000200"},
	}
	if len(got) != len(want) {
		t.Fatalf("ancestors = %+v, want %d entries", got, len(want))
	}
	for i, w := range want {
		if got[i].Generation != w.level || got[i].Ring != w.ring {
			t.Errorf("entry %d = %d/%s, want %d/%s", i,
				got[i].Generation, got[i].Ring, w.level, w.ring)
		}
	}
	if got[0].ID != f.third.ID || got[2].ID != f.second.ID {
		t.Fatalf("ancestor ids do not match the links: %+v", got)
	}
}

// Boundary case: the requested limit truncates both walks, six is accepted,
// and limits outside 3..6 are rejected with a catalogue key.
func TestTreeGenerationLimit(t *testing.T) {
	s, f := treeFixture(t)

	short, err := s.Ancestors(f.fourth.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(short) != 4 {
		t.Fatalf("three-generation ancestors = %+v, want 4 entries", short)
	}
	for _, entry := range short {
		if entry.Generation > 3 {
			t.Fatalf("generation %d exceeds the limit", entry.Generation)
		}
		if entry.ID == f.oldest.ID {
			t.Fatal("the fourth generation was included")
		}
	}

	long, err := s.Ancestors(f.fourth.ID, 6)
	if err != nil || len(long) != 5 {
		t.Fatalf("six-generation ancestors = %+v, %v", long, err)
	}

	down, err := s.Descendants(f.oldest.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(down) != 4 {
		t.Fatalf("four-generation descendants = %+v, want 4 entries", down)
	}
	for i, want := range []string{f.first.ID, f.second.ID, f.third.ID, f.fourth.ID} {
		if down[i].Generation != i+1 || down[i].ID != want {
			t.Fatalf("descendant %d = %+v, want generation %d of %s",
				i, down[i], i+1, want)
		}
	}

	limited, err := s.Descendants(f.oldest.ID, 3)
	if err != nil || len(limited) != 3 {
		t.Fatalf("three-generation descendants = %+v, %v", limited, err)
	}
	if _, err := s.Ancestors(f.fourth.ID, 2); errorKey(t, err) != KeyGenerationsInvalid {
		t.Fatal("two generations must be rejected")
	}
	if _, err := s.Descendants(f.oldest.ID, 7); errorKey(t, err) != KeyGenerationsInvalid {
		t.Fatal("seven generations must be rejected")
	}
}

// Boundary case: a bird with no parents has an empty ancestry, a dam is
// followed just like a sire, an isolated bird has no relatives, and an unknown
// id is rejected.
func TestTreeWithoutRelatives(t *testing.T) {
	s, f := treeFixture(t)

	ancestors, err := s.Ancestors(f.oldest.ID, 4)
	if err != nil || len(ancestors) != 0 {
		t.Fatalf("ancestors of a bird without parents = %+v, %v", ancestors, err)
	}
	descendants, err := s.Descendants(f.other.ID, 4)
	if err != nil || len(descendants) != 1 || descendants[0].ID != f.fourth.ID {
		t.Fatalf("descendants through the dam = %+v, %v", descendants, err)
	}

	isolated, err := s.CreatePigeon(PigeonInput{
		LoftID: f.oldest.LoftID, Ring: "POR 24 7000209",
	})
	if err != nil {
		t.Fatal(err)
	}
	ancestors, err = s.Ancestors(isolated.ID, 4)
	if err != nil || len(ancestors) != 0 {
		t.Fatalf("ancestors of an isolated bird = %+v, %v", ancestors, err)
	}
	descendants, err = s.Descendants(isolated.ID, 4)
	if err != nil || len(descendants) != 0 {
		t.Fatalf("descendants of an isolated bird = %+v, %v", descendants, err)
	}
	if _, err := s.Ancestors("ausente", 4); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown pigeon must be rejected")
	}
}

// Invalid case: a dangling parent ends the branch and an old cycle stops at
// the visited set instead of looping for ever.
func TestTreeStopsAtMissingRowsAndOldCycles(t *testing.T) {
	s, f := treeFixture(t)
	setOldestSire := func(value string) {
		t.Helper()
		if _, err := s.DB().Exec(`PRAGMA foreign_keys = OFF`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB().Exec(`UPDATE pigeon SET sire_id = ? WHERE id = ?`,
			value, f.oldest.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := s.DB().Exec(`PRAGMA foreign_keys = ON`); err != nil {
			t.Fatal(err)
		}
	}

	setOldestSire("ausente")
	ancestors, err := s.Ancestors(f.fourth.ID, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(ancestors) != 5 {
		t.Fatalf("ancestors with a missing parent row = %+v, want 5", ancestors)
	}

	setOldestSire(f.fourth.ID)
	ancestors, err = s.Ancestors(f.fourth.ID, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(ancestors) != 5 {
		t.Fatalf("ancestors with an old cycle = %+v, want 5", ancestors)
	}
	for _, entry := range ancestors {
		if entry.ID == f.fourth.ID {
			t.Fatal("the subject reappeared in its own ancestry")
		}
	}

	descendants, err := s.Descendants(f.fourth.ID, 6)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range descendants {
		if entry.ID == f.fourth.ID {
			t.Fatal("the subject reappeared among its own descendants")
		}
	}
}
