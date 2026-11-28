// SPDX-License-Identifier: MIT

package coi

import (
	"math"
	"testing"
)

// base builds a pedigree: two unrelated founders P and Q, siblings S1 and S2,
// and an individual X whose parents are given by the caller.
func base() Pedigree {
	return Pedigree{Nodes: map[ID]Node{
		"P":  {},
		"Q":  {},
		"S1": {Sire: "P", Dam: "Q"},
		"S2": {Sire: "P", Dam: "Q"},
	}}
}

func nearly(t *testing.T, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestInbreedingSiblings(t *testing.T) {
	p := base()
	p.Nodes["X"] = Node{Sire: "S1", Dam: "S2"}
	nearly(t, p.Inbreeding("X"), 0.25)
}

func TestInbreedingHalfSiblings(t *testing.T) {
	p := Pedigree{Nodes: map[ID]Node{
		"P": {},
		"A": {Sire: "P"},
		"B": {Sire: "P"},
		"X": {Sire: "A", Dam: "B"},
	}}
	nearly(t, p.Inbreeding("X"), 0.125)
}

func TestInbreedingFirstCousins(t *testing.T) {
	p := base()
	p.Nodes["C1"] = Node{Sire: "S1"}
	p.Nodes["C2"] = Node{Sire: "S2"}
	p.Nodes["X"] = Node{Sire: "C1", Dam: "C2"}
	nearly(t, p.Inbreeding("X"), 0.0625)
}

func TestInbreedingParentOffspring(t *testing.T) {
	p := Pedigree{Nodes: map[ID]Node{
		"P": {},
		"Q": {},
		"D": {Sire: "P", Dam: "Q"},
		"X": {Sire: "P", Dam: "D"},
	}}
	nearly(t, p.Inbreeding("X"), 0.25)
}

func TestUnrelatedAndFounders(t *testing.T) {
	p := Pedigree{Nodes: map[ID]Node{
		"A": {},
		"B": {},
		"X": {Sire: "A", Dam: "B"},
	}}
	nearly(t, p.Inbreeding("X"), 0)
	nearly(t, p.Inbreeding("A"), 0)
	nearly(t, p.Relationship("A", "B"), 0)
	nearly(t, p.Relationship("X", "A"), 0.5)
}

func TestSiblingRelationship(t *testing.T) {
	p := base()
	nearly(t, p.Relationship("S1", "S2"), 0.5)
	nearly(t, p.Relationship("S1", "P"), 0.5)
	nearly(t, p.Relationship("S1", "Q"), 0.5)
}

func TestUnknownParentsDoNotCrash(t *testing.T) {
	p := Pedigree{Nodes: map[ID]Node{"X": {Sire: "MISSING"}}}
	nearly(t, p.Inbreeding("X"), 0)
	nearly(t, p.Inbreeding("UNKNOWN"), 0)
}

func TestCycleDoesNotHang(t *testing.T) {
	p := Pedigree{Nodes: map[ID]Node{
		"A": {Sire: "B"},
		"B": {Sire: "A"},
	}}
	// The value is meaningless for cyclic data, but it must terminate.
	_ = p.Inbreeding("A")
}

func TestCompleteness(t *testing.T) {
	p := Pedigree{Nodes: map[ID]Node{
		"P":  {},
		"S1": {Sire: "P", Dam: "Q"},
		"X":  {Sire: "S1"},
	}}
	nearly(t, p.Completeness("X", 1), 0.5)
	nearly(t, p.Completeness("X", 2), 0.5)
	nearly(t, p.Completeness("X", 0), 0)
}
