// SPDX-License-Identifier: MIT

package genetics

import (
	"errors"
	"math"
	"testing"
)

func findOutcome(t *testing.T, out []Outcome, sex, base, pattern string, spread bool) float64 {
	t.Helper()
	for _, o := range out {
		if o.Sex == sex && o.Base == base && o.Pattern == pattern && o.Spread == spread {
			return o.Probability
		}
	}
	return 0
}

func TestCalculateBluePair(t *testing.T) {
	out, err := Calculate(Input{
		Male:   Parent{Base: BaseBlue, Pattern: PatternBar},
		Female: Parent{Base: BaseBlue, Pattern: PatternBar},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("outcomes = %+v, want 2", out)
	}
	if p := findOutcome(t, out, SexMale, BaseBlue, PatternBar, false); math.Abs(p-0.5) > 1e-9 {
		t.Fatalf("male blue bar = %v", p)
	}
	if p := findOutcome(t, out, SexFemale, BaseBlue, PatternBar, false); math.Abs(p-0.5) > 1e-9 {
		t.Fatalf("female blue bar = %v", p)
	}
}

func TestCalculateSexLinkedBaseAndDominance(t *testing.T) {
	out, err := Calculate(Input{
		Male:   Parent{Base: BaseAshRed, HiddenBase: BaseBlue, Pattern: PatternBar},
		Female: Parent{Base: BaseBlue, Pattern: PatternBar},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct {
		sex, base string
		p         float64
	}{
		{SexMale, BaseAshRed, 0.25}, {SexMale, BaseBlue, 0.25},
		{SexFemale, BaseAshRed, 0.25}, {SexFemale, BaseBlue, 0.25},
	} {
		if got := findOutcome(t, out, want.sex, want.base, PatternBar, false); math.Abs(got-want.p) > 1e-9 {
			t.Fatalf("%s %s = %v, want %v", want.sex, want.base, got, want.p)
		}
	}
}

func TestCalculatePatternAndSpread(t *testing.T) {
	out, err := Calculate(Input{
		Male:   Parent{Base: BaseBlue, Pattern: PatternCheck, HiddenPattern: PatternBar, Spread: true},
		Female: Parent{Base: BaseBlue, Pattern: PatternBar},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Spread hides the pattern: black and blue bar are each half overall.
	var spread, plain float64
	for _, o := range out {
		if o.Spread {
			spread += o.Probability
		} else {
			plain += o.Probability
		}
	}
	if math.Abs(spread-0.5) > 1e-9 || math.Abs(plain-0.5) > 1e-9 {
		t.Fatalf("spread=%v plain=%v, want half each", spread, plain)
	}
	if p := findOutcome(t, out, SexMale, BaseBlue, PatternBar, false); math.Abs(p-0.125) > 1e-9 {
		t.Fatalf("plain male blue bar = %v, want 0.125", p)
	}
	if p := findOutcome(t, out, SexMale, BaseBlue, PatternCheck, false); math.Abs(p-0.125) > 1e-9 {
		t.Fatalf("plain male blue check = %v, want 0.125", p)
	}
}

func TestCalculateInvalid(t *testing.T) {
	bad := []Input{
		{Male: Parent{Base: "green", Pattern: PatternBar}, Female: Parent{Base: BaseBlue, Pattern: PatternBar}},
		{Male: Parent{Base: BaseBlue, Pattern: PatternBar}, Female: Parent{Base: BaseBlue, Pattern: PatternBar, HiddenBase: BaseBrown}},
		{Male: Parent{Base: BaseBrown, HiddenBase: BaseBlue, Pattern: PatternBar}, Female: Parent{Base: BaseBlue, Pattern: PatternBar}},
		{Male: Parent{Base: BaseBlue, Pattern: "striped"}, Female: Parent{Base: BaseBlue, Pattern: PatternBar}},
		{Male: Parent{Base: BaseBlue, Pattern: PatternBar, HiddenPattern: PatternDarkCheck}, Female: Parent{Base: BaseBlue, Pattern: PatternBar}},
	}
	for i, in := range bad {
		if _, err := Calculate(in); err == nil {
			t.Fatalf("case %d accepted invalid input", i)
		}
	}
	if _, err := Calculate(Input{Male: Parent{Base: "green"}}); !errors.Is(err, ErrBaseColor) {
		t.Fatalf("invalid base error = %v", err)
	}
}
