// SPDX-License-Identifier: MIT

package main

import (
	"image/color"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/nasp2000/columgo/internal/service"
)

// treeGraph is a draggable canvas of pigeon cards with connector lines.
type treeGraph struct {
	widget.BaseWidget
	mu        sync.Mutex
	view      *FamilyTreeView
	nodes     []service.TreeNode
	positions map[string]fyne.Position
	cards     map[string]*treeCard
	lines     []*canvas.Line
	body      *fyne.Container
}

func newTreeGraph(v *FamilyTreeView) *treeGraph {
	g := &treeGraph{view: v, positions: map[string]fyne.Position{}, cards: map[string]*treeCard{}}
	g.body = container.NewWithoutLayout()
	g.ExtendBaseWidget(g)
	return g
}

func (g *treeGraph) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(g.body)
}

func (g *treeGraph) setData(nodes []service.TreeNode, defaults map[string]fyne.Position, photos map[string]fyne.Resource) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.nodes = nodes
	g.positions = applyTreeOffsets(defaults, g.view.offsets)
	g.cards = map[string]*treeCard{}
	g.lines = nil
	g.body.Objects = nil
	// lines first (behind)
	for _, n := range nodes {
		_ = n
	}
	g.rebuildLinesLocked()
	for _, n := range nodes {
		card := newTreeCard(g.view, n, photos[n.ID])
		g.cards[n.ID] = card
		p := g.positions[n.ID]
		card.Move(p)
		card.Resize(fyne.NewSize(treeCardW, treeCardH))
		g.body.Add(card)
	}
	g.body.Refresh()
}

func (g *treeGraph) rebuildLinesLocked() {
	// remove old lines
	kept := []fyne.CanvasObject{}
	for _, o := range g.body.Objects {
		if _, ok := o.(*treeCard); ok {
			kept = append(kept, o)
		}
	}
	g.body.Objects = kept
	g.lines = nil
	// build lookup
	byID := map[string]service.TreeNode{}
	for _, n := range g.nodes {
		byID[n.ID] = n
	}
	// draw parent/child connectors based on roles and generations using subject relations from entries is hard without links;
	// instead connect subject->ancestors by generation chain and subject->descendants.
	// Simple: connect subject to every generation-1 ancestor, and gen1 ancestor to gen2 etc is unknown without links.
	// Better: connect by known IDs: we have subjectID and entries but no parent links in TreeNode.
	// We'll connect using lines based on subject role: subject <-> each ancestor gen1, and chain by proximity.
	// Pragmatic: connect subject to all gen1 ancestors; connect each gen1 descendant to subject; connect genN to nearest genN-1 in same role.
	addLine := func(a, b fyne.Position) {
		ln := canvas.NewLine(color.NRGBA{R: 140, G: 140, B: 140, A: 255})
		ln.StrokeWidth = 1
		ln.Position1 = a
		ln.Position2 = b
		g.lines = append(g.lines, ln)
		g.body.Objects = append([]fyne.CanvasObject{ln}, g.body.Objects...) // behind
	}
	// helper center-right/left
	center := func(id string) (fyne.Position, bool) {
		p, ok := g.positions[id]
		if !ok {
			return fyne.Position{}, false
		}
		return fyne.NewPos(p.X+treeCardW/2, p.Y+treeCardH/2), true
	}
	// find subject
	var subjectID string
	for _, n := range g.nodes {
		if n.Role == "subject" {
			subjectID = n.ID
			break
		}
	}
	if subjectID == "" {
		return
	}
	sc, ok := center(subjectID)
	if !ok {
		return
	}
	// connect ancestors by generation to previous generation (or subject)
	byRoleGen := map[string]map[int][]string{}
	for _, n := range g.nodes {
		if byRoleGen[n.Role] == nil {
			byRoleGen[n.Role] = map[int][]string{}
		}
		byRoleGen[n.Role][n.Generation] = append(byRoleGen[n.Role][n.Generation], n.ID)
	}
	// ancestors
	maxG := 0
	for gen := range byRoleGen["ancestor"] {
		if gen > maxG {
			maxG = gen
		}
	}
	for gen := 1; gen <= maxG; gen++ {
		for _, id := range byRoleGen["ancestor"][gen] {
			from, ok := center(id)
			if !ok {
				continue
			}
			// connect to subject if gen1 else to nearest in gen-1
			target := sc
			prev := byRoleGen["ancestor"][gen-1]
			if gen == 1 {
				target = sc
			} else if len(prev) > 0 {
				// pick nearest previous by y
				best := prev[0]
				bestD := float32(1e9)
				for _, pid := range prev {
					pc, ok := center(pid)
					if !ok {
						continue
					}
					d := from.Y - pc.Y
					if d < 0 {
						d = -d
					}
					if d < bestD {
						bestD = d
						best = pid
					}
				}
				if pc, ok := center(best); ok {
					target = pc
				}
			}
			addLine(from, target)
		}
	}
	// descendants
	maxD := 0
	for gen := range byRoleGen["descendant"] {
		if gen > maxD {
			maxD = gen
		}
	}
	for gen := 1; gen <= maxD; gen++ {
		for _, id := range byRoleGen["descendant"][gen] {
			from, ok := center(id)
			if !ok {
				continue
			}
			target := sc
			prev := byRoleGen["descendant"][gen-1]
			if gen > 1 && len(prev) > 0 {
				best := prev[0]
				bestD := float32(1e9)
				for _, pid := range prev {
					pc, ok := center(pid)
					if !ok {
						continue
					}
					d := from.Y - pc.Y
					if d < 0 {
						d = -d
					}
					if d < bestD {
						bestD = d
						best = pid
					}
				}
				if pc, ok := center(best); ok {
					target = pc
				}
			}
			addLine(from, target)
		}
	}
}

func (g *treeGraph) moveNode(id string, delta fyne.Delta) {
	g.mu.Lock()
	defer g.mu.Unlock()
	p := g.positions[id]
	p = p.Add(delta)
	g.positions[id] = p
	if g.view != nil {
		g.view.offsets[id] = p
	}
	if c := g.cards[id]; c != nil {
		c.Move(p)
	}
	// reposition lines
	g.rebuildLinesLocked()
	// ensure cards are on top
	for _, n := range g.nodes {
		if c := g.cards[n.ID]; c != nil {
			c.Refresh()
		}
	}
	g.body.Refresh()
}

func (g *treeGraph) MinSize() fyne.Size {
	g.mu.Lock()
	defer g.mu.Unlock()
	maxX, maxY := float32(400), float32(300)
	for _, p := range g.positions {
		if p.X+treeCardW+treeMargin > maxX {
			maxX = p.X + treeCardW + treeMargin
		}
		if p.Y+treeCardH+treeMargin > maxY {
			maxY = p.Y + treeCardH + treeMargin
		}
	}
	return fyne.NewSize(maxX, maxY)
}
