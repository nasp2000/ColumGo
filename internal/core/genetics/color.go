// SPDX-License-Identifier: MIT

// Package genetics holds the pure inheritance rules behind the colour
// calculator.
package genetics

import (
	"errors"
	"sort"
)

// Base colours, in dominance order from strongest to weakest.
const (
	BaseAshRed = "ash_red"
	BaseBlue   = "blue"
	BaseBrown  = "brown"
)

// Patterns, in dominance order from strongest to weakest.
const (
	PatternDarkCheck = "dark_check"
	PatternCheck     = "check"
	PatternBar       = "bar"
	PatternBarless   = "barless"
)

// Offspring sexes.
const (
	SexMale   = "male"
	SexFemale = "female"
)

var (
	ErrBaseColor    = errors.New("genetics: invalid base colour")
	ErrHiddenColor  = errors.New("genetics: hidden colour must be less dominant")
	ErrPattern      = errors.New("genetics: invalid pattern")
	ErrHiddenFemCol = errors.New("genetics: a female cannot hide a base colour")
)

// Parent describes the visible colours and optional hidden recessive alleles
// of one parent. An empty hidden value means no second allele is hidden.
type Parent struct {
	Base          string
	HiddenBase    string
	Pattern       string
	HiddenPattern string
	Spread        bool
}

// Input is one pair of parents. Spread is treated as heterozygous when set,
// matching a single dominant copy with one non-spread copy.
type Input struct {
	Male   Parent
	Female Parent
}

// Outcome is one possible visible colour of an offspring.
type Outcome struct {
	Sex         string  `json:"sex"`
	Base        string  `json:"base"`
	Pattern     string  `json:"pattern"` // empty when spread hides the pattern
	Spread      bool    `json:"spread"`
	Probability float64 `json:"probability"`
}

var baseRank = map[string]int{BaseAshRed: 3, BaseBlue: 2, BaseBrown: 1}
var patternRank = map[string]int{PatternDarkCheck: 4, PatternCheck: 3, PatternBar: 2, PatternBarless: 1}

// Calculate lists every possible offspring colour with its probability.
func Calculate(in Input) ([]Outcome, error) {
	if _, ok := baseRank[in.Male.Base]; !ok {
		return nil, ErrBaseColor
	}
	if _, ok := baseRank[in.Female.Base]; !ok {
		return nil, ErrBaseColor
	}
	if in.Female.HiddenBase != "" {
		return nil, ErrHiddenFemCol
	}
	if err := checkHidden(in.Male.Base, in.Male.HiddenBase, baseRank); err != nil {
		return nil, err
	}
	if _, ok := patternRank[in.Male.Pattern]; !ok {
		return nil, ErrPattern
	}
	if _, ok := patternRank[in.Female.Pattern]; !ok {
		return nil, ErrPattern
	}
	if err := checkHidden(in.Male.Pattern, in.Male.HiddenPattern, patternRank); err != nil {
		return nil, err
	}
	if err := checkHidden(in.Female.Pattern, in.Female.HiddenPattern, patternRank); err != nil {
		return nil, err
	}

	maleBase := pair(in.Male.Base, in.Male.HiddenBase)
	malePattern := pair(in.Male.Pattern, in.Male.HiddenPattern)
	femalePattern := pair(in.Female.Pattern, in.Female.HiddenPattern)
	maleSpread := spreadPair(in.Male.Spread)
	femaleSpread := spreadPair(in.Female.Spread)

	type key struct {
		sex     string
		base    string
		pattern string
		spread  bool
	}
	counts := map[key]int{}
	total := 0
	for _, sex := range []string{SexMale, SexFemale} {
		for _, mb := range maleBase {
			for _, mp := range malePattern {
				for _, fp := range femalePattern {
					for _, ms := range maleSpread {
						for _, fs := range femaleSpread {
							total++
							spread := ms || fs
							base := mb
							if sex == SexMale {
								base = dominant(mb, in.Female.Base, baseRank)
							}
							pattern := ""
							if !spread {
								pattern = dominant(mp, fp, patternRank)
							}
							counts[key{sex, base, pattern, spread}]++
						}
					}
				}
			}
		}
	}
	out := make([]Outcome, 0, len(counts))
	for k, n := range counts {
		out = append(out, Outcome{
			Sex: k.sex, Base: k.base, Pattern: k.pattern, Spread: k.spread,
			Probability: float64(n) / float64(total),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Sex != b.Sex {
			return a.Sex == SexMale
		}
		if a.Probability != b.Probability {
			return a.Probability > b.Probability
		}
		if a.Base != b.Base {
			return baseRank[a.Base] > baseRank[b.Base]
		}
		if a.Spread != b.Spread {
			return !a.Spread
		}
		return patternRank[a.Pattern] > patternRank[b.Pattern]
	})
	return out, nil
}

func checkHidden(visible, hidden string, ranks map[string]int) error {
	if hidden == "" {
		return nil
	}
	rank, ok := ranks[hidden]
	if !ok || rank >= ranks[visible] {
		return ErrHiddenColor
	}
	return nil
}

func pair(visible, hidden string) [2]string {
	if hidden == "" {
		return [2]string{visible, visible}
	}
	return [2]string{visible, hidden}
}

func spreadPair(spread bool) [2]bool {
	if spread {
		return [2]bool{true, false}
	}
	return [2]bool{false, false}
}

func dominant(a, b string, ranks map[string]int) string {
	if ranks[a] >= ranks[b] {
		return a
	}
	return b
}
