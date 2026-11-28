// SPDX-License-Identifier: MIT

// Package coi computes inbreeding and relationship coefficients from a
// pedigree graph.
//
// The method is the tabular (Wright) method: the additive relationship
// matrix A is filled once, parents before offspring, and
//
//	F(x) = 0.5 * A[sire, dam]
//	A(i,j) = 0.5 * (A(i, sire(j)) + A(i, dam(j)))
//
// with unknown parents treated as unrelated founders of F = 0.
package coi

// ID identifies an individual inside a pedigree.
type ID string

// Node is one individual and its known parents. Empty IDs mean unknown.
type Node struct {
	Sire ID
	Dam  ID
}

// Pedigree is the graph the coefficients are computed on.
type Pedigree struct {
	Nodes map[ID]Node
}

// Inbreeding returns the coefficient of inbreeding of x, in [0, 1].
//
// A pedigree with cycles is handled by breaking the cycle; the caller should
// have rejected such data before asking for a coefficient.
func (p Pedigree) Inbreeding(x ID) float64 {
	m := p.matrix()
	if _, ok := m.index[x]; !ok {
		return 0
	}
	s, sok := m.index[p.Nodes[x].Sire]
	d, dok := m.index[p.Nodes[x].Dam]
	if !sok || !dok {
		return 0
	}
	return 0.5 * m.at(s, d)
}

// Relationship returns the additive relationship between a and b, in [0, 1].
func (p Pedigree) Relationship(a, b ID) float64 {
	m := p.matrix()
	i, ok1 := m.index[a]
	j, ok2 := m.index[b]
	if !ok1 || !ok2 {
		return 0
	}
	return m.at(i, j)
}

// Completeness returns the fraction of known ancestor slots up to the given
// number of generations (1 = only the parents, 2 = parents and grandparents).
func (p Pedigree) Completeness(x ID, generations int) float64 {
	if generations <= 0 {
		return 0
	}
	known, total := 0, 0
	frontier := []ID{x}
	for g := 0; g < generations; g++ {
		total += 2 * len(frontier)
		next := make([]ID, 0, 2*len(frontier))
		for _, id := range frontier {
			n, ok := p.Nodes[id]
			if !ok {
				next = append(next, "", "")
				continue
			}
			if n.Sire != "" {
				known++
				next = append(next, n.Sire)
			} else {
				next = append(next, "")
			}
			if n.Dam != "" {
				known++
				next = append(next, n.Dam)
			} else {
				next = append(next, "")
			}
		}
		frontier = next
	}
	if total == 0 {
		return 0
	}
	return float64(known) / float64(total)
}

type matrix struct {
	order []ID
	index map[ID]int
	a     []float64
}

func (m *matrix) at(i, j int) float64 { return m.a[i*len(m.order)+j] }

func (p Pedigree) matrix() *matrix {
	m := &matrix{index: make(map[ID]int, len(p.Nodes))}
	seen := make(map[ID]int, len(p.Nodes)) // 0 unvisited, 1 in stack, 2 done
	var visit func(ID)
	visit = func(id ID) {
		if id == "" {
			return
		}
		switch seen[id] {
		case 2:
			return
		case 1:
			return // cycle: stop here
		}
		seen[id] = 1
		n := p.Nodes[id]
		visit(n.Sire)
		visit(n.Dam)
		seen[id] = 2
		m.index[id] = len(m.order)
		m.order = append(m.order, id)
	}
	for id := range p.Nodes {
		visit(id)
	}

	n := len(m.order)
	m.a = make([]float64, n*n)
	for j, id := range m.order {
		node := p.Nodes[id]
		s, sok := m.index[node.Sire]
		d, dok := m.index[node.Dam]
		if sok && dok {
			m.a[j*n+j] = 1 + 0.5*m.a[s*n+d]
		} else {
			m.a[j*n+j] = 1
		}
		for i := 0; i < j; i++ {
			var v float64
			if sok {
				v += 0.5 * m.a[i*n+s]
			}
			if dok {
				v += 0.5 * m.a[i*n+d]
			}
			m.a[i*n+j] = v
			m.a[j*n+i] = v
		}
	}
	return m
}
