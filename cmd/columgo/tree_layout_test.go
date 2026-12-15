// SPDX-License-Identifier: MIT

package main

import (
	"testing"

	"fyne.io/fyne/v2"

	"github.com/nasp2000/columgo/internal/service"
)

func TestTreeDefaultPositionsSubjectAncDesc(t *testing.T) {
	nodes := []service.TreeNode{
		{ID: "s", Ring: "S", Role: "subject", Generation: 0},
		{ID: "a1", Ring: "A1", Role: "ancestor", Generation: 1},
		{ID: "a2", Ring: "A2", Role: "ancestor", Generation: 1},
		{ID: "d1", Ring: "D1", Role: "descendant", Generation: 1},
	}
	pos := treeDefaultPositions(nodes)
	if len(pos) != 4 {
		t.Fatalf("positions=%d want 4", len(pos))
	}
	// subject between descendant (left) and ancestors (right)
	if !(pos["d1"].X < pos["s"].X && pos["s"].X < pos["a1"].X) {
		t.Fatalf("expected desc left, subject middle, ancestor right: d=%v s=%v a=%v", pos["d1"], pos["s"], pos["a1"])
	}
	// two ancestors same generation stacked vertically, different Y
	if pos["a1"].X != pos["a2"].X {
		t.Fatalf("ancestors same gen should share column: %v %v", pos["a1"], pos["a2"])
	}
	if pos["a1"].Y == pos["a2"].Y {
		t.Fatalf("ancestors should not overlap: %v %v", pos["a1"], pos["a2"])
	}
}

func TestTreeDefaultPositionsEmpty(t *testing.T) {
	pos := treeDefaultPositions(nil)
	if len(pos) != 0 {
		t.Fatalf("expected empty, got %v", pos)
	}
}

func TestApplyTreeOffsets(t *testing.T) {
	defaults := map[string]fyne.Position{"a": fyne.NewPos(10, 10), "b": fyne.NewPos(20, 20)}
	offsets := map[string]fyne.Position{"b": fyne.NewPos(99, 88)}
	got := applyTreeOffsets(defaults, offsets)
	if got["a"] != (fyne.Position{X: 10, Y: 10}) {
		t.Fatalf("default lost: %v", got["a"])
	}
	if got["b"] != (fyne.Position{X: 99, Y: 88}) {
		t.Fatalf("offset not applied: %v", got["b"])
	}
	// defaults unchanged
	if defaults["b"].X != 20 {
		t.Fatalf("defaults mutated: %v", defaults["b"])
	}
}

func TestResolveOverlapsNudges(t *testing.T) {
	nodes := []service.TreeNode{{ID: "a", Ring: "A", Role: "subject"}, {ID: "b", Ring: "B", Role: "subject"}}
	pos := map[string]fyne.Position{"a": fyne.NewPos(10, 10), "b": fyne.NewPos(10, 10)}
	resolveOverlaps(pos, nodes)
	if pos["a"] == pos["b"] {
		t.Fatalf("positions still overlap: %v %v", pos["a"], pos["b"])
	}
}
