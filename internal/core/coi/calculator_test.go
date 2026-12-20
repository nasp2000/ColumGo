// SPDX-License-Identifier: MIT

package coi

import (
	"errors"
	"math"
	"testing"
)

func TestCalculatorFirstCousins(t *testing.T) {
	in := CalculatorInput{
		Male: CalculatorSide{
			Self: "Macho Exemplo", Sire: "Irmão 1", SireSire: "Avô Paterno", SireDam: "Avó Paterna",
		},
		Female: CalculatorSide{
			Self: "Fêmea Exemplo", Sire: "Irmão 2", SireSire: "Avô Paterno", SireDam: "Avó Paterna",
		},
	}
	got, err := in.Inbreeding()
	if err != nil || math.Abs(got-0.0625) > 1e-9 {
		t.Fatalf("first cousins = %v, %v; want 0.0625", got, err)
	}
	if shared := in.SharedAncestors(); len(shared) != 2 || shared[0] != "avo paterna" || shared[1] != "avo paterno" {
		t.Fatalf("shared ancestors = %v, want [avo paterna avo paterno]", shared)
	}
}

func TestCalculatorNamesIgnoreCaseAccentsAndSpaces(t *testing.T) {
	in := CalculatorInput{
		Male: CalculatorSide{
			Self: "  RAIO  ", Sire: "Pai Comum", SireSire: "Avô",
		},
		Female: CalculatorSide{
			Self: "Nuvem", Sire: "PAI   COMUM", SireSire: "AVO",
		},
	}
	got, err := in.Inbreeding()
	if err != nil || math.Abs(got-0.125) > 1e-9 {
		t.Fatalf("half siblings = %v, %v; want 0.125", got, err)
	}
	if shared := in.SharedAncestors(); len(shared) != 2 || shared[0] != "avo" || shared[1] != "pai comum" {
		t.Fatalf("shared = %v, want [avo pai comum]", shared)
	}
}

func TestCalculatorUnrelatedAndInvalid(t *testing.T) {
	unrelated := CalculatorInput{
		Male:   CalculatorSide{Self: "A", Sire: "B"},
		Female: CalculatorSide{Self: "C", Sire: "D"},
	}
	if got, err := unrelated.Inbreeding(); err != nil || got != 0 {
		t.Fatalf("unrelated = %v, %v; want 0", got, err)
	}
	if _, err := (CalculatorInput{}).Inbreeding(); !errors.Is(err, ErrCalculatorParents) {
		t.Fatalf("missing parents error = %v", err)
	}
	same := CalculatorInput{Male: CalculatorSide{Self: "A"}, Female: CalculatorSide{Self: " a "}}
	if _, err := same.Inbreeding(); !errors.Is(err, ErrCalculatorSame) {
		t.Fatalf("same parents error = %v", err)
	}
	conflict := CalculatorInput{
		Male:   CalculatorSide{Self: "M", Sire: "P", SireSire: "X"},
		Female: CalculatorSide{Self: "F", Sire: "P", SireSire: "Y"},
	}
	if _, err := conflict.Inbreeding(); !errors.Is(err, ErrCalculatorConflict) {
		t.Fatalf("conflict error = %v", err)
	}
}
