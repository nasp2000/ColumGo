// SPDX-License-Identifier: MIT

package store

import "testing"

type commonFixtureResult struct {
	ancient, root, sireShared, damShared, otherDam, a, b, b2, isolated *Pigeon
}

// commonAncestorFixture builds a shared chain (ancient -> root -> sireShared)
// used by a and b, a deeper chain leading to the same root for b2, and an
// isolated bird with no ancestry at all.
func commonAncestorFixture(t *testing.T) (*Store, commonFixtureResult) {
	t.Helper()
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	create := func(ring, name, sire, dam string) *Pigeon {
		t.Helper()
		bird, err := s.CreatePigeon(PigeonInput{
			LoftID: loft.ID, Ring: ring, Name: name, SireID: sire, DamID: dam,
		})
		if err != nil {
			t.Fatal(err)
		}
		return bird
	}
	ancient := create("POR 24 7000300", "Antigo", "", "")
	root := create("POR 24 7000301", "Raiz", ancient.ID, "")
	sireShared := create("POR 24 7000302", "Pai Comum", root.ID, "")
	damShared := create("POR 24 7000303", "Mae Comum", "", "")
	otherDam := create("POR 24 7000304", "", "", "")
	a := create("POR 24 7000305", "A", sireShared.ID, damShared.ID)
	b := create("POR 24 7000306", "B", sireShared.ID, otherDam.ID)
	mid := create("POR 24 7000307", "", root.ID, "")
	sireB := create("POR 24 7000308", "", mid.ID, "")
	b2 := create("POR 24 7000309", "B2", sireB.ID, "")
	isolated := create("POR 24 7000310", "", "", "")
	return s, commonFixtureResult{ancient, root, sireShared, damShared, otherDam, a, b, b2, isolated}
}

// Typical case: both birds share the same chain, returned nearest first with
// the distance from each side and the stored readable fields.
func TestCommonAncestorsSharedChain(t *testing.T) {
	s, f := commonAncestorFixture(t)
	got, err := s.CommonAncestors(f.a.ID, f.b.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		genA, genB int
		id, ring   string
	}{
		{1, 1, f.sireShared.ID, "POR 2024 7000302"},
		{2, 2, f.root.ID, "POR 2024 7000301"},
		{3, 3, f.ancient.ID, "POR 2024 7000300"},
	}
	if len(got) != len(want) {
		t.Fatalf("common ancestors = %+v, want %d entries", got, len(want))
	}
	for i, w := range want {
		if got[i].GenerationA != w.genA || got[i].GenerationB != w.genB ||
			got[i].ID != w.id || got[i].Ring != w.ring {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], w)
		}
	}
	if got[0].Name != "Pai Comum" || got[1].Name != "Raiz" {
		t.Fatalf("readable fields missing: %+v", got)
	}
}

// Boundary case: the same ancestor can be near to one bird and far from the
// other, and the generation limit drops ancestors beyond the requested depth.
func TestCommonAncestorsGenerations(t *testing.T) {
	s, f := commonAncestorFixture(t)

	short, err := s.CommonAncestors(f.a.ID, f.b2.ID, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(short) != 1 || short[0].ID != f.root.ID ||
		short[0].GenerationA != 2 || short[0].GenerationB != 3 {
		t.Fatalf("three-generation common ancestors = %+v", short)
	}

	long, err := s.CommonAncestors(f.a.ID, f.b2.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(long) != 2 {
		t.Fatalf("four-generation common ancestors = %+v, want 2 entries", long)
	}
	if long[0].ID != f.root.ID || long[0].GenerationA != 2 || long[0].GenerationB != 3 ||
		long[1].ID != f.ancient.ID || long[1].GenerationA != 3 || long[1].GenerationB != 4 {
		t.Fatalf("asymmetric distances = %+v", long)
	}

	if _, err := s.CommonAncestors(f.a.ID, f.b.ID, 2); errorKey(t, err) != KeyGenerationsInvalid {
		t.Fatal("two generations must be rejected")
	}
	if _, err := s.CommonAncestors(f.a.ID, f.b.ID, 7); errorKey(t, err) != KeyGenerationsInvalid {
		t.Fatal("seven generations must be rejected")
	}
}

// Boundary case: unrelated birds have no common ancestor and an unknown id is
// rejected from either side.
func TestCommonAncestorsNoneAndMissing(t *testing.T) {
	s, f := commonAncestorFixture(t)

	got, err := s.CommonAncestors(f.a.ID, f.isolated.ID, 4)
	if err != nil || len(got) != 0 {
		t.Fatalf("unrelated birds = %+v, %v", got, err)
	}
	got, err = s.CommonAncestors(f.isolated.ID, f.isolated.ID, 4)
	if err != nil || len(got) != 0 {
		t.Fatalf("a bird without ancestors = %+v, %v", got, err)
	}
	if _, err := s.CommonAncestors("ausente", f.b.ID, 4); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown first bird must be rejected")
	}
	if _, err := s.CommonAncestors(f.a.ID, "ausente", 4); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown second bird must be rejected")
	}
}

// Invalid case: an old cycle among ancestors terminates the walk on both
// sides, does not repeat an ancestor and never returns either subject as its
// own ancestor.
func TestCommonAncestorsOldCycleTerminates(t *testing.T) {
	s, f := commonAncestorFixture(t)
	// sireShared -> root -> ancient -> sireShared was written before the
	// cycle guard existed, so the links themselves are still in the database.
	if _, err := s.DB().Exec(`UPDATE pigeon SET sire_id = ? WHERE id = ?`,
		f.sireShared.ID, f.ancient.ID); err != nil {
		t.Fatal(err)
	}

	got, err := s.CommonAncestors(f.a.ID, f.b.ID, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("common ancestors with an old cycle = %+v, want 3 entries", got)
	}
	seen := map[string]bool{}
	for _, entry := range got {
		if seen[entry.ID] {
			t.Fatalf("ancestor %s was repeated", entry.ID)
		}
		seen[entry.ID] = true
		if entry.ID == f.a.ID || entry.ID == f.b.ID {
			t.Fatalf("a subject appeared in its own ancestry: %s", entry.ID)
		}
	}
}
