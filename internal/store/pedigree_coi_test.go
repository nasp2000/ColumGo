// SPDX-License-Identifier: MIT

package store

import (
	"math"
	"testing"
)

func coiTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	s, _ := tempDB(t)
	loft, err := s.CreateLoft(LoftInput{Name: "Pombal"})
	if err != nil {
		t.Fatal(err)
	}
	return s, loft.ID
}

func addCoiBird(t *testing.T, s *Store, loftID, ring, sire, dam string) *Pigeon {
	t.Helper()
	bird, err := s.CreatePigeon(PigeonInput{
		LoftID: loftID, Ring: ring, SireID: sire, DamID: dam,
	})
	if err != nil {
		t.Fatal(err)
	}
	return bird
}

func nearlyCOI(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("COI = %.9f, want %.9f", got, want)
	}
}

// Reference cases: parent x offspring and full siblings give 0.25, half
// siblings give 0.125 and unrelated parents give 0. These are the standard
// Wright values for the simplest pedigrees.
func TestCOIReferenceCases(t *testing.T) {
	s, loft := coiTestStore(t)
	p := addCoiBird(t, s, loft, "POR 24 7000401", "", "")
	q := addCoiBird(t, s, loft, "POR 24 7000402", "", "")
	d := addCoiBird(t, s, loft, "POR 24 7000403", p.ID, q.ID)
	parentOffspring := addCoiBird(t, s, loft, "POR 24 7000404", p.ID, d.ID)

	h1 := addCoiBird(t, s, loft, "POR 24 7000405", p.ID, "")
	h2 := addCoiBird(t, s, loft, "POR 24 7000406", p.ID, "")
	half := addCoiBird(t, s, loft, "POR 24 7000407", h1.ID, h2.ID)

	u1 := addCoiBird(t, s, loft, "POR 24 7000408", "", "")
	u2 := addCoiBird(t, s, loft, "POR 24 7000409", "", "")
	unrelated := addCoiBird(t, s, loft, "POR 24 7000410", u1.ID, u2.ID)

	s1 := addCoiBird(t, s, loft, "POR 24 7000411", p.ID, q.ID)
	s2 := addCoiBird(t, s, loft, "POR 24 7000412", p.ID, q.ID)
	siblings := addCoiBird(t, s, loft, "POR 24 7000413", s1.ID, s2.ID)

	cases := []struct {
		name string
		id   string
		want float64
	}{
		{"parent and offspring", parentOffspring.ID, 0.25},
		{"half siblings", half.ID, 0.125},
		{"unrelated parents", unrelated.ID, 0},
		{"full siblings", siblings.ID, 0.25},
		{"founder", p.ID, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := s.COI(tc.id, 4)
			if err != nil {
				t.Fatal(err)
			}
			nearlyCOI(t, got, tc.want)
		})
	}
}

// Boundary case: a common ancestor just outside the window is dropped and
// the coefficient falls to zero; one generation more brings it back.
func TestCOIGenerationLimit(t *testing.T) {
	s, loft := coiTestStore(t)
	ancient := addCoiBird(t, s, loft, "POR 24 7000420", "", "")
	sire := ancient
	for _, ring := range []string{
		"POR 24 7000421", "POR 24 7000422", "POR 24 7000423", "POR 24 7000424",
	} {
		sire = addCoiBird(t, s, loft, ring, sire.ID, "")
	}
	dam := ancient
	for _, ring := range []string{
		"POR 24 7000425", "POR 24 7000426", "POR 24 7000427", "POR 24 7000428",
	} {
		dam = addCoiBird(t, s, loft, ring, dam.ID, "")
	}
	x := addCoiBird(t, s, loft, "POR 24 7000429", sire.ID, dam.ID)

	short, err := s.COI(x.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	nearlyCOI(t, short, 0)

	long, err := s.COI(x.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	// (1/2)^(4+4+1) for one shared founder four steps up each side.
	nearlyCOI(t, long, 1.0/512.0)
}

// Invalid case: limits outside 3..6 and unknown birds are rejected with
// catalogue keys.
func TestCOIRejectsBadInput(t *testing.T) {
	s, loft := coiTestStore(t)
	bird := addCoiBird(t, s, loft, "POR 24 7000430", "", "")

	if _, err := s.COI(bird.ID, 2); errorKey(t, err) != KeyGenerationsInvalid {
		t.Fatal("two generations must be rejected")
	}
	if _, err := s.COI(bird.ID, 7); errorKey(t, err) != KeyGenerationsInvalid {
		t.Fatal("seven generations must be rejected")
	}
	if _, err := s.COI("ausente", 4); errorKey(t, err) != KeyPigeonMissing {
		t.Fatal("an unknown bird must be rejected")
	}
}

// Invalid case: a cycle written before the guard existed still terminates and
// returns the same bounded value for either window containing the cycle.
func TestCOIOldCycleTerminates(t *testing.T) {
	s, loft := coiTestStore(t)
	ancient := addCoiBird(t, s, loft, "POR 24 7000440", "", "")
	mid := addCoiBird(t, s, loft, "POR 24 7000441", ancient.ID, "")
	d := addCoiBird(t, s, loft, "POR 24 7000442", ancient.ID, "")
	x := addCoiBird(t, s, loft, "POR 24 7000443", mid.ID, d.ID)

	clean, err := s.COI(x.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	nearlyCOI(t, clean, 0.125)

	if _, err := s.DB().Exec(`UPDATE pigeon SET sire_id = ? WHERE id = ?`,
		x.ID, ancient.ID); err != nil {
		t.Fatal(err)
	}
	five, err := s.COI(x.ID, 5)
	if err != nil {
		t.Fatal(err)
	}
	six, err := s.COI(x.ID, 6)
	if err != nil {
		t.Fatal(err)
	}
	// The coefficient of cyclic data has no meaning, but the walk must stop
	// and return the same bounded value whichever window contains the cycle.
	for _, value := range []float64{five, six} {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 || value > 1 {
			t.Fatalf("cyclic pedigree returned %v", value)
		}
	}
	nearlyCOI(t, five, six)
}
