// SPDX-License-Identifier: MIT

package main

import (
	"sort"

	"fyne.io/fyne/v2"

	"github.com/nasp2000/columgo/internal/service"
)

const (
	treeCardW  float32 = 170
	treeCardH  float32 = 72
	treeColGap float32 = 40
	treeRowGap float32 = 16
	treeMargin float32 = 20
)

// treeDefaultPositions computes default card positions for a genealogical graph.
// Subject at center column. Ancestors go to the right (gen1, gen2...) like a pedigree;
// descendants go to the left (gen1 children closer). Each generation is stacked vertically.
func treeDefaultPositions(nodes []service.TreeNode) map[string]fyne.Position {
	byRoleGen := map[string][]service.TreeNode{}
	for _, n := range nodes {
		key := n.Role
		byRoleGen[key] = append(byRoleGen[key], n)
	}
	for k := range byRoleGen {
		sort.Slice(byRoleGen[k], func(i, j int) bool {
			if byRoleGen[k][i].Generation != byRoleGen[k][j].Generation {
				return byRoleGen[k][i].Generation < byRoleGen[k][j].Generation
			}
			return byRoleGen[k][i].Ring < byRoleGen[k][j].Ring
		})
	}
	pos := map[string]fyne.Position{}
	// find subject
	var subject *service.TreeNode
	anc := []service.TreeNode{}
	desc := []service.TreeNode{}
	for i := range nodes {
		n := nodes[i]
		switch n.Role {
		case "subject":
			subject = &n
		case "ancestor":
			anc = append(anc, n)
		case "descendant":
			desc = append(desc, n)
		default:
			// relative from directional tree: treat as ancestor/desc by direction? fallback ancestor
			anc = append(anc, n)
		}
	}
	// layout columns: descendants ... subject ... ancestors
	// compute max generation counts for vertical spacing
	maxAncGen := 0
	for _, n := range anc {
		if n.Generation > maxAncGen {
			maxAncGen = n.Generation
		}
	}
	maxDescGen := 0
	for _, n := range desc {
		if n.Generation > maxDescGen {
			maxDescGen = n.Generation
		}
	}
	subjectCol := float32(maxDescGen)
	// place subject
	centerY := treeMargin + float32(max(1, maxSlots(maxAncGen, desc)))*(treeCardH+treeRowGap)/2
	if subject != nil {
		pos[subject.ID] = fyne.NewPos(treeMargin+subjectCol*(treeCardW+treeColGap), centerY)
	}
	// ancestors: right of subject, column = subjectCol + generation
	placeGeneration(pos, anc, subjectCol, +1, centerY)
	// descendants: left of subject, column = subjectCol - generation
	placeGeneration(pos, desc, subjectCol, -1, centerY)
	// resolve overlaps with simple stacking per column
	resolveOverlaps(pos, nodes)
	return pos
}

func maxSlots(maxAncGen int, desc []service.TreeNode) int {
	// rough height: max of 2^maxAncGen or number of descendants
	slots := 1
	for i := 0; i < maxAncGen; i++ {
		slots *= 2
		if slots > 16 {
			slots = 16
			break
		}
	}
	if len(desc) > slots {
		slots = len(desc)
	}
	if slots < 1 {
		slots = 1
	}
	return slots
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func placeGeneration(pos map[string]fyne.Position, nodes []service.TreeNode, subjectCol float32, dir int, centerY float32) {
	byGen := map[int][]service.TreeNode{}
	maxGen := 0
	for _, n := range nodes {
		byGen[n.Generation] = append(byGen[n.Generation], n)
		if n.Generation > maxGen {
			maxGen = n.Generation
		}
	}
	for g := 1; g <= maxGen; g++ {
		group := byGen[g]
		sort.Slice(group, func(i, j int) bool { return group[i].Ring < group[j].Ring })
		col := subjectCol + float32(dir*g)
		totalH := float32(len(group))*(treeCardH+treeRowGap) - treeRowGap
		startY := centerY - totalH/2
		if startY < treeMargin {
			startY = treeMargin
		}
		for i, n := range group {
			pos[n.ID] = fyne.NewPos(treeMargin+col*(treeCardW+treeColGap), startY+float32(i)*(treeCardH+treeRowGap))
		}
	}
}

func resolveOverlaps(pos map[string]fyne.Position, nodes []service.TreeNode) {
	// simple: ensure no two cards share same position; nudge down.
	used := map[string]bool{}
	// stable order
	ids := make([]string, 0, len(nodes))
	for _, n := range nodes {
		ids = append(ids, n.ID)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p, ok := pos[id]
		if !ok {
			continue
		}
		for {
			k := posKey(p)
			if !used[k] {
				used[k] = true
				pos[id] = p
				break
			}
			p.Y += treeCardH + treeRowGap
		}
	}
}

func posKey(p fyne.Position) string {
	return fmtPos(p.X) + ":" + fmtPos(p.Y)
}

func fmtPos(v float32) string {
	return strconvI(int(v))
}

func strconvI(v int) string {
	// small helper to avoid strconv import clutter
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// applyTreeOffsets applies manual drag offsets over default positions.
func applyTreeOffsets(defaults map[string]fyne.Position, offsets map[string]fyne.Position) map[string]fyne.Position {
	out := map[string]fyne.Position{}
	for k, v := range defaults {
		out[k] = v
	}
	for k, v := range offsets {
		out[k] = v
	}
	return out
}
