// SPDX-License-Identifier: MIT

package doc

// OutlineRow is one line of the textual pedigree preview. Unknown ancestors
// are returned with Known false and no ring or name.
type OutlineRow struct {
	Generation int
	Ring       string
	Name       string
	Known      bool
}

// Outline walks the same slots the printable document uses, in printing
// order: subject, then the sire branch, then the dam branch. A repeated
// ancestor appears in every slot, just as it does on the page. The generation
// limit bounds the walk, so old data with cycles cannot make it loop.
func Outline(t *Tree, generations int) []OutlineRow {
	if generations <= 0 {
		generations = 4
	}
	rows := []OutlineRow{}
	var walk func(*Tree, int)
	walk = func(node *Tree, gen int) {
		if gen >= generations {
			return
		}
		if node == nil {
			rows = append(rows, OutlineRow{Generation: gen})
			return
		}
		rows = append(rows, OutlineRow{
			Generation: gen, Ring: node.Self.Ring, Name: node.Self.Name, Known: true,
		})
		walk(node.Sire, gen+1)
		walk(node.Dam, gen+1)
	}
	walk(t, 0)
	return rows
}
