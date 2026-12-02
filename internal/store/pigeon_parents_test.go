// SPDX-License-Identifier: MIT

package store

import (
	"strings"
	"testing"
)

// parentLinksFixture makes three unrelated birds in one loft.
func parentLinksFixture(t *testing.T) (*Store, *Pigeon, *Pigeon, *Pigeon) {
	t.Helper()
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	rings := []string{"POR 24 7000101", "POR 24 7000102", "POR 24 7000103"}
	birds := make([]*Pigeon, 0, 3)
	for _, r := range rings {
		bird, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: r})
		if err != nil {
			t.Fatal(err)
		}
		birds = append(birds, bird)
	}
	return s, birds[0], birds[1], birds[2]
}

// Typical case: both links are stored and can be cleared together.
func TestSetPigeonParentsRoundTrip(t *testing.T) {
	s, a, b, c := parentLinksFixture(t)

	if err := s.SetPigeonParents(c.ID, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPigeon(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.SireID != a.ID || p.DamID != b.ID {
		t.Fatalf("parents = %q/%q, want %q/%q", p.SireID, p.DamID, a.ID, b.ID)
	}

	if err := s.SetPigeonParents(c.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	p, err = s.GetPigeon(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.SireID != "" || p.DamID != "" {
		t.Fatalf("cleared parents = %q/%q", p.SireID, p.DamID)
	}
}

// Boundary case: one link can be set alone; an unknown id is rejected without
// changing the existing link.
func TestSetPigeonParentsSingleLinkAndMissing(t *testing.T) {
	s, a, _, c := parentLinksFixture(t)

	if err := s.SetPigeonParents(c.ID, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonParents(c.ID, "ausente", ""); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown parent must be rejected")
	}
	p, err := s.GetPigeon(c.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.SireID != a.ID || p.DamID != "" {
		t.Fatalf("parents after rejection = %q/%q", p.SireID, p.DamID)
	}
}

// Invalid case: a bird cannot be its own sire or dam, in either write path.
func TestSetPigeonParentsRejectsSelf(t *testing.T) {
	s, a, _, _ := parentLinksFixture(t)

	err := s.SetPigeonParents(a.ID, a.ID, "")
	if errorKey(t, err) != KeyPigeonParentSelf {
		t.Fatal("self sire must be rejected")
	}
	if !strings.Contains(err.Error(), a.Ring) {
		t.Fatalf("self error has no readable ring: %v", err)
	}
	err = s.SetPigeonParents(a.ID, "", a.ID)
	if errorKey(t, err) != KeyPigeonParentSelf {
		t.Fatal("self dam must be rejected")
	}

	p, err := s.GetPigeon(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.SireID = a.ID
	if err := s.UpdatePigeon(*p); errorKey(t, err) != KeyPigeonParentSelf {
		t.Fatal("the shared edit path must also reject a self sire")
	}
	p, err = s.GetPigeon(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.SireID != "" || p.DamID != "" {
		t.Fatalf("self link was written: %q/%q", p.SireID, p.DamID)
	}
}

// Invalid case: a three-step chain is refused through both parent slots, and
// the same guard runs when an existing record is edited.
func TestSetPigeonParentsRejectsIndirectCycle(t *testing.T) {
	s, a, b, c := parentLinksFixture(t)
	if err := s.SetPigeonParents(b.ID, a.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonParents(c.ID, b.ID, ""); err != nil {
		t.Fatal(err)
	}

	err := s.SetPigeonParents(a.ID, c.ID, "")
	if errorKey(t, err) != KeyPigeonParentCycle {
		t.Fatal("a cycle through the sire must be rejected")
	}
	if !strings.Contains(err.Error(), c.Ring) {
		t.Fatalf("cycle error has no readable ring: %v", err)
	}
	if err := s.SetPigeonParents(a.ID, "", c.ID); errorKey(t, err) != KeyPigeonParentCycle {
		t.Fatal("a cycle through the dam must be rejected")
	}

	p, err := s.GetPigeon(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.SireID = c.ID
	if err := s.UpdatePigeon(*p); errorKey(t, err) != KeyPigeonParentCycle {
		t.Fatal("the shared edit path must also reject a cycle")
	}
	p, err = s.GetPigeon(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p.SireID != "" || p.DamID != "" {
		t.Fatalf("cycle was written: %q/%q", p.SireID, p.DamID)
	}
}

// Typical case: a male sire and a female dam are accepted. Invalid case: the
// roles are swapped, while an unknown parent sex stays allowed for imported
// pedigrees.
func TestSetPigeonParentsChecksSex(t *testing.T) {
	s, _, _, _ := parentLinksFixture(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Sexo"})
	if err != nil {
		t.Fatal(err)
	}
	male, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7100001", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	female, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7100002", Sex: "F"})
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7100003", Sex: "?"})
	if err != nil {
		t.Fatal(err)
	}
	child, err := s.CreatePigeon(PigeonInput{LoftID: loft.ID, Ring: "POR 24 7100004", Sex: "M"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetPigeonParents(child.ID, male.ID, female.ID); err != nil {
		t.Fatalf("correct roles rejected: %v", err)
	}
	if err := s.SetPigeonParents(child.ID, female.ID, male.ID); errorKey(t, err) != KeyPigeonSireFemale {
		t.Fatalf("female sire error = %v", err)
	}
	if err := s.SetPigeonParents(child.ID, male.ID, male.ID); errorKey(t, err) != KeyPigeonDamMale {
		t.Fatalf("male dam error = %v", err)
	}
	if err := s.SetPigeonParents(child.ID, unknown.ID, unknown.ID); err != nil {
		t.Fatalf("unknown parent sex rejected: %v", err)
	}
	if err := s.SetPigeonParents(child.ID, male.ID, female.ID); err != nil {
		t.Fatalf("correct roles rejected after unknown sex: %v", err)
	}
	got, err := s.GetPigeonByRing("POR 24 7100004")
	if err != nil {
		t.Fatal(err)
	}
	if got.SireID != male.ID || got.DamID != female.ID {
		t.Fatalf("links after rejected writes = %q, %q", got.SireID, got.DamID)
	}
}
