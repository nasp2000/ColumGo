// SPDX-License-Identifier: MIT

package coi

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Calculator errors reported for incomplete or contradictory input.
var (
	ErrCalculatorParents  = errors.New("coi: both parents are required")
	ErrCalculatorSame     = errors.New("coi: the male and female must be different")
	ErrCalculatorConflict = errors.New("coi: conflicting ancestry for the same name")
)

// CalculatorSide holds the visible names of one parent and its known
// ancestors up to the grandparents (three generations of ancestors).
type CalculatorSide struct {
	Self     string
	Sire     string
	Dam      string
	SireSire string
	SireDam  string
	DamSire  string
	DamDam   string
}

// CalculatorInput is the pair of birds being compared for a hypothetical
// offspring.
type CalculatorInput struct {
	Male   CalculatorSide
	Female CalculatorSide
}

// NormalizeName folds case, accents and repeated spaces so the same bird
// always matches the same ancestor, however it was typed.
func NormalizeName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.NewReplacer(
		"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "å", "a",
		"é", "e", "è", "e", "ê", "e", "ë", "e",
		"í", "i", "ì", "i", "î", "i", "ï", "i",
		"ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
		"ú", "u", "ù", "u", "û", "u", "ü", "u",
		"ç", "c", "ñ", "n", "ý", "y", "ÿ", "y",
	).Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// Inbreeding computes Wright's inbreeding coefficient expected for the
// offspring of the two sides, using only the ancestors supplied.
func (in CalculatorInput) Inbreeding() (float64, error) {
	male, female := NormalizeName(in.Male.Self), NormalizeName(in.Female.Self)
	if male == "" || female == "" {
		return 0, ErrCalculatorParents
	}
	if male == female {
		return 0, ErrCalculatorSame
	}
	nodes := map[ID]Node{}
	add := func(self, sire, dam string) error {
		self = NormalizeName(self)
		if self == "" {
			return nil
		}
		next := Node{Sire: ID(NormalizeName(sire)), Dam: ID(NormalizeName(dam))}
		existing, ok := nodes[ID(self)]
		if !ok {
			nodes[ID(self)] = next
			return nil
		}
		if next.Sire != "" {
			if existing.Sire != "" && existing.Sire != next.Sire {
				return fmt.Errorf("%w: %s", ErrCalculatorConflict, self)
			}
			existing.Sire = next.Sire
		}
		if next.Dam != "" {
			if existing.Dam != "" && existing.Dam != next.Dam {
				return fmt.Errorf("%w: %s", ErrCalculatorConflict, self)
			}
			existing.Dam = next.Dam
		}
		nodes[ID(self)] = existing
		return nil
	}
	for _, side := range []CalculatorSide{in.Male, in.Female} {
		if err := add(side.Self, side.Sire, side.Dam); err != nil {
			return 0, err
		}
		if err := add(side.Sire, side.SireSire, side.SireDam); err != nil {
			return 0, err
		}
		if err := add(side.Dam, side.DamSire, side.DamDam); err != nil {
			return 0, err
		}
	}
	const offspring ID = "\x00columgo-offspring"
	nodes[offspring] = Node{Sire: ID(male), Dam: ID(female)}
	return Pedigree{Nodes: nodes}.Inbreeding(offspring), nil
}

// SharedAncestors returns the normalised names that appear as known
// ancestors on both sides, sorted for stable presentation.
func (in CalculatorInput) SharedAncestors() []string {
	left := ancestorSet(in.Male)
	right := ancestorSet(in.Female)
	out := make([]string, 0)
	for name := range left {
		if right[name] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func ancestorSet(side CalculatorSide) map[string]bool {
	set := map[string]bool{}
	for _, raw := range []string{side.Sire, side.Dam, side.SireSire, side.SireDam, side.DamSire, side.DamDam} {
		if name := NormalizeName(raw); name != "" {
			set[name] = true
		}
	}
	return set
}
